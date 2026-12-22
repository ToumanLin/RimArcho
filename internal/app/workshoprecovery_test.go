package app

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/scan"
)

// TestRule11WorkshopRecovery: 11 §2, only verified installed records may be
// recovered. Neither a preview nor a stale or damaged copy may change Steam's file.
func TestRule11WorkshopRecovery(t *testing.T) {
	a := &App{Home: t.TempDir()}
	root := filepath.Join(unlinkedTemp(t), "steamapps", "workshop", "content", "294100")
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
		entries, _, err := recoveryCandidates(root, scan.ReadACF(root), h)
		if err != nil {
			t.Fatal(err)
		}
		run := func(apply bool, mode string) error {
			_, err := a.restoreVerified(context.Background(), root, raw, entries, nil, apply, guard, func(target, id string, pin uint64) (verifyReceipt, error) {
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

// TestRule11WorkshopRecoverySkips: 11 §2, an item that does not verify (edited, removed from
// the Workshop, without About.xml) gets no installation record, so Steam downloads only it
// again. A lost connection looks the same to the helper and must write nothing.
func TestRule11WorkshopRecoverySkips(t *testing.T) {
	a := &App{Home: t.TempDir()}
	root := filepath.Join(unlinkedTemp(t), "steamapps", "workshop", "content", "294100")
	details := ""
	for id := 1001; id <= 1006; id++ {
		about := filepath.Join(root, fmt.Sprint(id), "About")
		if err := os.MkdirAll(about, 0700); err != nil {
			t.Fatal(err)
		}
		if id != 1006 {
			if err := os.WriteFile(filepath.Join(about, "About.xml"), []byte("<ModMetaData/>"), 0600); err != nil {
				t.Fatal(err)
			}
		}
		details += fmt.Sprintf(`"%d" { "manifest" "7" "timeupdated" "75" } `, id)
	}
	raw := []byte(`"AppWorkshop" { "appid" "294100" "WorkshopItemsInstalled" { } "WorkshopItemDetails" { ` + details + `} }`)
	path := scan.ACFPathFor(root)
	if err := os.WriteFile(path, raw, 0600); err != nil {
		t.Fatal(err)
	}
	run := func(outageFrom string) (string, error) {
		entries, skipped, err := recoveryCandidates(root, scan.ReadACF(root), nil)
		if err != nil {
			t.Fatal(err)
		}
		lost := false
		return a.restoreVerified(context.Background(), root, raw, entries, skipped, true, func() error { return recoveryGuard(path, raw) }, func(_, id string, pin uint64) (verifyReceipt, error) {
			lost = lost || id == outageFrom
			if lost || id == "1001" || id == "1003" {
				return verifyReceipt{}, errors.New("revision unavailable")
			}
			r := verifyReceipt{report: connectorEvent{Bytes: 43, Manifest: pin}}
			if id == "1004" {
				r.report.Damaged = 1
			}
			return r, nil
		})
	}
	for _, from := range []string{"1001", "1003", "1005"} {
		if _, err := run(from); err == nil || recoveryGuard(path, raw) != nil {
			t.Fatalf("outage from %s: wrote or succeeded (%v)", from, err)
		}
	}
	msg, err := run("")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(msg, "2 Workshop items verified") || !strings.Contains(msg, "download them again: 1001, 1003, 1004, 1006") {
		t.Fatal(msg)
	}
	for id, it := range scan.ReadACF(root).Items {
		if it.Installed != (id == "1002" || id == "1005") || !it.Subscribed {
			t.Fatalf("%s: %+v", id, it)
		}
	}
}

// unlinkedTemp is t.TempDir without links on its way: macOS's is under /var, a link, and
// recoveryGuard refuses a linked path.
func unlinkedTemp(t *testing.T) string {
	t.Helper()
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	return dir
}
