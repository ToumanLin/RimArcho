package app

import (
	"crypto/sha1"
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

// TestRule11SteamRepair: 11 §1 only manifest differences are installed.
// Bad payloads, local changes since inspection and unsafe paths abort before
// any replacement. Extra files and the subscription record are untouched.
func TestRule11SteamRepair(t *testing.T) {
	root, err := filepath.EvalSymlinks(t.TempDir()) // macOS may route temporary files through /var -> /private/var.
	if err != nil {
		t.Fatal(err)
	}
	stage := t.TempDir()
	write := func(dir, name, data string) {
		file := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(file), 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(file, []byte(data), 0644); err != nil {
			t.Fatal(err)
		}
	}
	check := func(name, want string) {
		b, err := os.ReadFile(filepath.Join(root, name))
		if err != nil || string(b) != want {
			t.Fatalf("%s: %q %v", name, b, err)
		}
	}
	write(root, "extra", "user")
	write(root, "About/About.xml", "bad")
	write(stage, "About/About.xml", "good")
	write(stage, "Defs/new.xml", "wrong")
	modified := connectorEvent{Kind: "modified", Name: "About/About.xml", Bytes: 4, Before: fmt.Sprintf("%x", sha256.Sum256([]byte("bad"))), Expected: fmt.Sprintf("%X", sha1.Sum([]byte("good")))}
	missing := connectorEvent{Kind: "missing", Name: "Defs/new.xml", Bytes: 3, Expected: fmt.Sprintf("%X", sha1.Sum([]byte("new")))}
	apply := func(events ...connectorEvent) error { return applySteamFiles(t.Context(), root, stage, events) }
	if apply(modified, missing) == nil {
		t.Fatal("accepted corrupt staging")
	}
	check(modified.Name, "bad")
	write(stage, missing.Name, "new")
	for _, name := range []string{"../extra", "About/../extra", ".", "NUL:stream"} {
		bad := missing
		bad.Name = name
		if apply(modified, bad) == nil {
			t.Fatal(name)
		}
		check(modified.Name, "bad")
	}
	write(root, modified.Name, "edited")
	if apply(modified) == nil {
		t.Fatal("overwrote a concurrent edit")
	}
	check(modified.Name, "edited")
	write(root, modified.Name, "bad")
	// A link inside the fixture must still fail, even with a verified payload.
	alias := filepath.Join(filepath.Dir(root), "linked")
	if err := os.Symlink(root, alias); err == nil {
		if applySteamFiles(t.Context(), alias, stage, []connectorEvent{modified, missing}) == nil {
			t.Fatal("accepted linked Workshop directory")
		}
		check(modified.Name, "bad")
	}
	if err := apply(modified, missing); err != nil {
		t.Fatal(err)
	}
	check(modified.Name, "good")
	check(missing.Name, "new")
	check("extra", "user")
	if apply(missing) == nil {
		t.Fatal("replayed a stale missing-file result")
	}
}

func TestSteamRepairPin(t *testing.T) {
	base := t.TempDir()
	folder := filepath.Join(base, "content", "294100")
	for _, c := range []struct {
		installed, details string
		pin                uint64
		ok                 bool
	}{
		{"17", "17", 0, true}, {"17", "17", 17, true}, {"17", "18", 17, false}, {"17", "17", 18, false}, {"", "17", 0, false}, {"17", "", 0, false},
	} {
		details := ""
		if c.details != "" {
			details = fmt.Sprintf(`"42" { "latest_manifest" "%s" }`, c.details)
		}
		s := fmt.Sprintf(`"AppWorkshop" { "appid" "294100" "WorkshopItemsInstalled" { "42" { "manifest" "%s" } } "WorkshopItemDetails" { %s } }`, c.installed, details)
		if err := os.WriteFile(filepath.Join(base, "appworkshop_294100.acf"), []byte(s), 0600); err != nil {
			t.Fatal(err)
		}
		if c.details == "18" {
			if got, err := steamRecordedManifest(folder, "42", 0, false); err != nil || got != 17 {
				t.Fatal("verification followed latest instead of installed", got, err)
			}
		}
		got, err := steamRepairPin(folder, "42", c.pin)
		if (err == nil) != c.ok || c.ok && got != 17 {
			t.Fatal(c, got, err)
		}
	}
}
