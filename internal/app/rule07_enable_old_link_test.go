package app_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/source"
	"github.com/ToumanLin/RimArcho/internal/testkit"
)

// TestRule07EnableOverOldLink: a copy RimArcho links into Mods/ is enabled even while
// another copy of its package sits in Mods/ only through RimArcho's own link left by an
// earlier list: the save that deploys it removes that link, so the game loads the copy
// enabled (07 §2.1, 09 §3). A copy that does lose to a folder the game reads is refused
// with that folder's copy named in words (reference, name, where), never a raw @{…} id.
func TestRule07EnableOverOldLink(t *testing.T) {
	t.Parallel()
	e := loadoutEnv(t)
	e.WriteMod(filepath.Join(e.SteamCMD, "8887"), testkit.Sample("tester.cmd", "Cmd"))
	e.WriteMod(filepath.Join(e.SteamCMD, "8888"), testkit.Sample("tester.cmd", "Cmd"))
	e.WriteMod(filepath.Join(e.SteamCMD, "9999"), testkit.Sample("tester.b", "B"))
	scanNow(t, e)
	ix, err := e.App.Index()
	if err != nil {
		t.Fatal(err)
	}
	var older, newer, b2, b string
	for _, m := range ix.Mods {
		switch {
		case m.Name == "Cmd" && m.Rel == "8887":
			older = ix.Ref(m.ID)
		case m.Name == "Cmd" && m.Rel == "8888":
			newer = ix.Ref(m.ID)
		case m.Name == "B" && m.Kind == source.SteamCMD:
			b2 = ix.Ref(m.ID)
		case m.Name == "B":
			b = ix.Ref(m.ID)
		}
	}
	if older == "" || newer == "" || b == "" || b2 == "" {
		t.Fatalf("refs %q %q %q %q", older, newer, b, b2)
	}
	e.MustRun("enable", older)
	e.MustRun("save")
	oldLink := filepath.Join(e.Game, "Mods", "_Archo_steamcmd_8887")
	if !source.IsLink(oldLink) {
		t.Fatal("no link for the older copy")
	}
	// another list's choice: the older copy's link stays in Mods/ until the next save
	e.MustRun("disable", older)
	if out, code := e.Run("enable", newer); code != 0 || strings.Contains(out, "wins") {
		t.Fatalf("enable the newer copy: %d\n%s", code, out)
	}
	e.MustRun("save")
	if _, err := os.Lstat(oldLink); err == nil {
		t.Fatal("the older copy's link stayed")
	}
	if !source.IsLink(filepath.Join(e.Game, "Mods", "_Archo_steamcmd_8888")) {
		t.Fatal("no link for the newer copy")
	}

	// B in Mods/ wins over its SteamCMD copy: refused, the winner named in words
	e.MustRun("disable", b)
	out, code := e.Run("enable", b2)
	if code == 0 || strings.Contains(out, "@{") || !strings.Contains(out, "it loads "+b+" B (") {
		t.Fatalf("enable the losing copy: %d\n%s", code, out)
	}
}
