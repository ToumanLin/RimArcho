package app

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/scan"
)

// TestRule11WorkshopRecovery: 11 §2, only verified installed records may be
// recovered. Neither a preview nor a stale or damaged copy may change Steam's file.
func TestRule11WorkshopRecovery(t *testing.T) {
	a := &App{Home: t.TempDir()}
	root := filepath.Join(t.TempDir(), "steamapps", "workshop", "content", "294100")
	about := filepath.Join(root, "1001", "About")
	if err := os.MkdirAll(about, 0700); err != nil {
		t.Fatal(err)
	}
	write := func(p, s string) {
		t.Helper()
		if err := os.WriteFile(p, []byte(s), 0600); err != nil {
			t.Fatal(err)
		}
	}
	read := func(p string) []byte {
		t.Helper()
		b, err := os.ReadFile(p)
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
	write(filepath.Join(about, "About.xml"), "<ModMetaData/>")
	path := scan.ACFPathFor(root)
	fixture := func(n int, installed bool) string {
		item := fmt.Sprintf("\"1001\" { \"manifest\" \"%d\" \"timeupdated\" \"75\" }", n)
		block := ""
		if installed {
			block = fmt.Sprintf("\"1001\" { \"manifest\" \"%d\" \"size\" \"43\" \"timeupdated\" \"75\" }", n)
		}
		return fmt.Sprintf("\"AppWorkshop\" { \"appid\" \"294100\" \"WorkshopItemsInstalled\" { %s } \"WorkshopItemDetails\" { %s } }", block, item)
	}
	for n := 1; n <= 7; n++ {
		write(path, fixture(n, true))
		a.rememberWorkshop(root)
		a.rememberWorkshop(root)
	}
	file := filepath.Join(a.workshopArchive(root), "installed.json")
	data := read(file)
	var history []workshopSnapshot
	if json.Unmarshal(data, &history) != nil || len(history) != 5 || history[4]["1001"].Manifest != "3" {
		t.Fatal(string(data))
	}
	raw := []byte(fixture(7, false))
	write(path, string(raw))
	a.rememberWorkshop(root)
	if !bytes.Equal(data, read(file)) {
		t.Fatal("fault replaced backup")
	}
	guard := func() error { return recoveryGuard(path, raw) }
	verify := func(target, id string, pin uint64) (verifyReceipt, error) {
		if target != filepath.Join(root, "1001") || id != "1001" || pin != 7 {
			t.Fatal("wrong target")
		}
		return verifyReceipt{report: connectorEvent{Bytes: 43, Manifest: 7}}, nil
	}
	for _, h := range [][]workshopSnapshot{history, nil} {
		write(path, string(raw))
		entries, err := recoveryCandidates(root, scan.ReadACF(root), h)
		if err != nil {
			t.Fatal(err)
		}
		run := func(apply bool, mode string) error {
			_, err := a.restoreVerified(context.Background(), root, raw, entries, apply, guard, func(target, id string, pin uint64) (verifyReceipt, error) {
				r, err := verify(target, id, pin)
				if mode == "edited" {
					write(filepath.Join(about, "About.xml"), "<ModMetaData>changed</ModMetaData>")
				}
				if mode == "damaged" {
					r.report.Damaged = 1
				}
				if mode == "stale" {
					write(path, "changed")
				}
				return r, err
			})
			return err
		}
		if err := run(false, ""); err != nil || guard() != nil {
			t.Fatal("preview", err)
		}
		if run(true, "damaged") == nil || guard() != nil {
			t.Fatal("damaged")
		}
		if run(true, "edited") == nil || guard() != nil {
			t.Fatal("accepted changed files")
		}
		write(filepath.Join(about, "About.xml"), "<ModMetaData/>")
		if run(true, "stale") == nil || string(read(path)) != "changed" {
			t.Fatal("stale")
		}
		write(path, string(raw))
		if err := run(true, ""); err != nil {
			t.Fatal(err)
		}
		after := scan.ReadACF(root)
		if after == nil || !after.Items["1001"].Installed || !after.Items["1001"].Subscribed || after.Items["1001"].Size != 43 {
			t.Fatal("wrong result")
		}
		backups, _ := filepath.Glob(filepath.Join(a.workshopArchive(root), "original-*.acf"))
		if len(backups) != 1 || !bytes.Equal(read(backups[0]), raw) {
			t.Fatal("rollback")
		}
	}
}
