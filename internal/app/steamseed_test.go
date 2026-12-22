package app

import (
	"context"
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/scan"
)

// TestRule11WorkshopSeed: 11 §2, seed only a fully verified batch, preserving
// originals, existing destinations and Steam's subscription list.
func TestRule11WorkshopSeed(t *testing.T) {
	a := &App{Home: t.TempDir()}
	root := filepath.Join(unlinkedTemp(t), "workshop", "content", "294100")
	mkdir := func(p string) {
		t.Helper()
		if err := os.MkdirAll(p, 0700); err != nil {
			t.Fatal(err)
		}
	}
	mkdir(root)
	path := scan.ACFPathFor(root)
	raw := []byte(`"AppWorkshop" { "appid" "294100" "WorkshopItemsInstalled" { "99" { "manifest" "10" "size" "2" "timeupdated" "75" } } "WorkshopItemDetails" { "99" { "manifest" "10" "timeupdated" "75" } } }`)
	write := func(p, s string) {
		t.Helper()
		if err := os.WriteFile(p, []byte(s), 0600); err != nil {
			t.Fatal(err)
		}
	}
	read := func(p string) string {
		t.Helper()
		b, err := os.ReadFile(p)
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	write(path, string(raw))
	ids := []string{"101", "102"}
	dirs := map[string]string{}
	entries := workshopSnapshot{}
	for _, id := range ids {
		dir := t.TempDir()
		dirs[id] = dir
		mkdir(filepath.Join(dir, ".rimarcho"))
		write(filepath.Join(dir, ".rimarcho", "source.json"), "private")
		write(filepath.Join(dir, "data"), id)
		entries[id] = scan.ACFItem{Manifest: "42", TimeUpdated: 80}
	}
	mode := ""
	run := func(apply bool) error {
		_, err := a.seedVerified(context.Background(), root, raw, ids, dirs, entries, apply, func() error { return recoveryGuard(path, raw) }, func(dir, id string, pin uint64) (verifyReceipt, error) {
			if pin != 42 || read(filepath.Join(dir, "data")) != id {
				t.Fatal("wrong verification target")
			}
			r := verifyReceipt{report: connectorEvent{Manifest: pin, Files: 1, Bytes: 3}}
			if id == "102" && dir != dirs[id] {
				switch mode {
				case "damage":
					r.report.Damaged = 1
				case "change":
					write(path, "external")
				case "edit":
					write(filepath.Join(root, "101", "data"), "edited")
				}
			}
			return r, nil
		})
		return err
	}
	absent := func(p string) {
		t.Helper()
		if _, err := os.Lstat(p); !os.IsNotExist(err) {
			t.Fatalf("unexpected %s", p)
		}
	}
	if err := run(false); err != nil {
		t.Fatal(err)
	}
	for _, id := range ids {
		absent(filepath.Join(root, id))
	}
	for _, mode = range []string{"damage", "change", "edit"} {
		if err := run(true); err == nil {
			t.Fatal(mode)
		}
		want := string(raw)
		if mode == "change" {
			want = "external"
		}
		if read(path) != want {
			t.Fatal("manifest overwritten")
		}
		write(path, string(raw))
		if mode == "edit" {
			changed := filepath.Join(root, "101")
			if read(filepath.Join(changed, "data")) != "edited" {
				t.Fatal("deleted external change")
			}
			if err := os.Rename(changed, filepath.Join(root, "saved-edit")); err != nil {
				t.Fatal(err)
			}
		}
		for _, id := range ids {
			absent(filepath.Join(root, id))
		}
	}
	mode = ""
	if err := run(true); err != nil {
		t.Fatal(err)
	}
	if read(filepath.Join(a.workshopArchive(root), fmt.Sprintf("original-%x.acf", sha256.Sum256(raw)))) != string(raw) {
		t.Fatal("wrong backup")
	}
	acf := scan.ReadACF(root)
	if acf == nil || !acf.Items["99"].Subscribed {
		t.Fatal("lost subscription")
	}
	for _, id := range ids {
		item := acf.Items[id]
		if item == nil || !item.Installed || item.Subscribed || item.Manifest != "42" || item.Size != 3 || item.TimeUpdated != 80 {
			t.Fatal(item)
		}
		absent(filepath.Join(root, id, ".rimarcho"))
		if read(filepath.Join(dirs[id], "data")) != id || read(filepath.Join(root, id, "data")) != id {
			t.Fatal("missing files")
		}
	}
	if err := run(true); err == nil {
		t.Fatal("accepted occupied destination")
	}
}

// TestRule11WorkshopSeedStopped: 11 §2, a copy stopped halfway leaves nothing behind, so the
// batch can run again. A file another process put there stays.
func TestRule11WorkshopSeedStopped(t *testing.T) {
	src := t.TempDir()
	for _, p := range []string{"About/About.xml", "b/1", "b/2", "c"} {
		p = filepath.Join(src, filepath.FromSlash(p))
		if err := os.MkdirAll(filepath.Dir(p), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte("x"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	for _, foreign := range []bool{false, true} {
		root := filepath.Join(unlinkedTemp(t), "workshop", "content", "294100")
		dst := filepath.Join(root, "101")
		if err := os.MkdirAll(dst, 0700); err != nil {
			t.Fatal(err)
		}
		created, err := revisionFolderInfo(dst)
		if err != nil {
			t.Fatal(err)
		}
		ctx, cancel := context.WithCancel(context.Background())
		var made []string
		_, _, err = seedTree(ctx, src, dst, func(p string) {
			made = append(made, p)
			if filepath.Base(p) == "1" {
				if foreign {
					if err := os.WriteFile(filepath.Join(dst, "b", "other"), nil, 0600); err != nil {
						t.Fatal(err)
					}
				}
				cancel()
			}
		})
		if err == nil {
			t.Fatal("not stopped")
		}
		err = rollbackSeed(dst, root, created, "", made)
		_, left := os.Lstat(filepath.Join(dst, "b", "other"))
		_, dir := os.Lstat(dst)
		if foreign != (err != nil) || foreign != (left == nil) || foreign != (dir == nil) {
			t.Fatalf("foreign %v: %v, file %v, folder %v", foreign, err, left, dir)
		}
	}
}
