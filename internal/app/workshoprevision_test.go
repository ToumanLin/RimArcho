package app

import (
	"context"
	"errors"
	"github.com/ToumanLin/RimArcho/internal/subscribe"
	"os"
	"path/filepath"
	"testing"
)

// TestRule11InstalledRevision: 11 §1 verification never substitutes the latest
// manifest when installed evidence is missing, invalid or for a different Mod.
func TestRule11InstalledRevision(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "42")
	for _, s := range []string{"", "00", "0", "18446744073709551615", "1x", "01"} {
		if _, err := revisionNumber(s); err == nil {
			t.Fatal(s)
		}
	}
	for _, id := range []string{"42", "99"} {
		if err := subscribe.Write(dir, &subscribe.Record{Kind: "steamcmd", WorkshopID: id, ConnectorManifest: "18446744073709551614"}); err != nil {
			t.Fatal(err)
		}
		pin, err := localRevision(dir, "42")
		if (id == "42") != (err == nil && pin == ^uint64(0)-1) {
			t.Fatal(id, pin, err)
		}
	}
}

// TestRule11RevisionBatch: 11 §1 per-copy failure does not lose other
// results; cancellation stops the next repair before any writes.
func TestRule11RevisionBatch(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	out, err := workshopChecks(ctx, []string{"42", "43", "44"}, true, func(id string) (*SubscribeOp, error) {
		switch id {
		case "42":
			return nil, errors.New("expired")
		case "43":
			cancel()
		default:
			t.Fatal("started after cancellation")
		}
		return &SubscribeOp{Items: []SubscribeItem{{Name: "good"}}}, nil
	})
	if !errors.Is(err, context.Canceled) || len(out.Items) != 2 || out.Items[0].ID != "42" || out.Items[1].ID != "43" {
		t.Fatal(out, err)
	}
}

func (a *App) FixtureWorkshopVersion(ref string, swap bool) (*PinResult, error) {
	return a.FixtureWorkshopVersionContext(context.Background(), ref, swap, nil)
}

func (a *App) FixtureWorkshopVersionContext(ctx context.Context, ref string, swap bool, fetched func()) (*PinResult, error) {
	return a.saveWorkshopVersion(ctx, ref, "87", swap, func(_ context.Context, basis, id string, pin uint64) (string, error) {
		if id != "5100" || pin != 87 {
			return "", errors.New("unexpected item")
		}
		base := a.cacheDir("workshop-snapshots")
		if err := os.MkdirAll(base, 0700); err != nil {
			return "", err
		}
		dir, err := os.MkdirTemp(base, "5100-87-")
		if err != nil {
			return "", err
		}
		dst := filepath.Join(dir, id)
		if err := os.CopyFS(dst, os.DirFS(basis)); err != nil {
			return "", err
		}
		if fetched != nil {
			fetched()
		}
		return dst, os.WriteFile(filepath.Join(dst, "revision.txt"), []byte("87"), 0600)
	})
}

type cancelOnWorkspaceLock struct {
	context.Context
	app    *App
	cancel context.CancelFunc
}

func (c cancelOnWorkspaceLock) Err() error {
	if c.app.launchHeld() {
		c.cancel()
	}
	return c.Context.Err()
}

func (a *App) FixtureWorkshopSwitch(before *LoadoutState, backup *PinResult, cancelLocked bool) (*PinResult, error) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	if cancelLocked {
		ctx = cancelOnWorkspaceLock{ctx, a, cancel}
	}
	r := &PinResult{Replaced: backup.From, CopyMod: backup.CopyMod}
	return r, a.switchWorkshopCopy(ctx, before, r, "5100", "87")
}

func TestRevisionNotesAndAvailability(t *testing.T) {
	e := connectorEvent{Stage: "revision", Version: 17, Manifest: 45, Notes: "old notes"}
	rows, _, bad := appendRevision(nil, e)
	if bad {
		t.Fatal(rows)
	}
	e.Stage = "history"
	e.Notes = ""
	rows, done, bad := appendRevision(rows, e)
	if bad || !done || len(rows) != 1 || !rows[0].Current || rows[0].Notes != "old notes" {
		t.Fatal(rows)
	}
	e.Manifest = 0
	if _, _, bad := appendRevision(rows, e); !bad {
		t.Fatal("invalid current manifest accepted")
	}
}
