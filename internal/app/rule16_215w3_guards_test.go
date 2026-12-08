package app_test

import (
	"path/filepath"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/testkit"
)

// 16 §2.15 "read the mods": with the shared Mod folders already read, a new game's scan
// reads only its own Data and Mods (scan --game-only); a shared folder never read yet makes
// it read them too (App.SharedUnread decides).
func TestRule16215SharedUnreadDecidesGameOnly(t *testing.T) {
	e := testkit.New(t)
	e.AddWorkshop("1001", testkit.Sample("tester.a", "Alpha"))
	e.AddEnv(false)
	if !e.App.SharedUnread() {
		t.Fatal("nothing read yet, but SharedUnread is false")
	}
	e.MustRun("scan")
	if e.App.SharedUnread() {
		t.Fatal("every shared folder was read, but SharedUnread is true")
	}
	extra := filepath.Join(e.Root, "extra-mods")
	e.WriteMod(filepath.Join(extra, "X"), testkit.Sample("tester.x", "X"))
	e.MustRun("folder", "add", "extra", extra)
	if !e.App.SharedUnread() {
		t.Fatal("a new shared folder was never read, but SharedUnread is false")
	}
}
