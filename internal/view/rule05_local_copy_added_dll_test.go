package view_test

import (
	"path/filepath"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/source"
	"github.com/ToumanLin/RimArcho/internal/testkit"
	"github.com/ToumanLin/RimArcho/internal/view"
)

// TestRule05LocalCopyWithAddedDLL: a folder in Mods/ that copies a Workshop Mod and adds a
// flagged DLL is "a changed copy" of that Mod (05 §5.7 "Modified copies"), whether or not it
// still declares the original's Workshop ID (About/PublishedFileId.txt): copied by hand or
// from outside Steam, that file proves nothing. Another version of the same Workshop item
// (a SteamCMD download of it) may add a DLL in an update and is not paired with it.
func TestRule05LocalCopyWithAddedDLL(t *testing.T) {
	t.Parallel()
	orig := testkit.Mod{PackageID: "author.tweaks", Name: "Tweaks", Workshop: "4001"}
	for _, c := range []struct {
		name, declared string
		steamcmd, want bool
	}{
		{"Mods copy, no Workshop ID", "", false, true},
		{"Mods copy, the original's Workshop ID", "4001", false, true},
		{"SteamCMD version of the item", "4001", true, false},
	} {
		view.SetLang("en")
		e := testkit.New(t)
		o := orig
		o.Files = map[string]string{"Assemblies/Tweaks.dll": secDLL(t, "SecCopybase"), "Assemblies/Helper.dll": secDLL(t, "SecBenign")}
		e.AddWorkshop("4001", o)
		cp := orig
		cp.Workshop = c.declared
		cp.Files = map[string]string{"Assemblies/Tweaks.dll": secDLL(t, "SecCopybase"), "Assemblies/Helper.dll": secDLL(t, "SecBenign"), "Assemblies/Maple.dll": secDLL(t, "SecMemload")}
		dir := filepath.Join(e.Game, "Mods", "TweaksCopy")
		if c.steamcmd {
			dir = filepath.Join(e.SteamCMD, "4001")
		}
		e.WriteMod(dir, cp)
		e.WriteModsConfig("1.6.4633 rev1261", "ludeon.rimworld")
		e.AddEnv(c.steamcmd)
		e.MustRun("scan")
		kind := source.Local
		if c.steamcmd {
			kind = source.SteamCMD
		}
		e.MustRun("enable", tweaksRef(t, e, kind))
		got := secCodes(t, e)
		if got["security.memory-run"] == nil {
			t.Fatalf("%s: no memory-run (all %v)", c.name, got)
		}
		if p := got["security.modified-copy"]; (p != nil) != c.want {
			t.Errorf("%s: modified-copy %+v, want %v", c.name, p, c.want)
		}
	}
}

// tweaksRef is the reference of the copy of author.tweaks from a source of kind.
func tweaksRef(t *testing.T, e *testkit.Env, kind source.Kind) string {
	t.Helper()
	ix, err := e.App.Index()
	if err != nil {
		t.Fatal(err)
	}
	for _, m := range ix.Mods {
		if m.PackageID == "author.tweaks" && m.Kind == kind {
			return ix.Ref(m.ID)
		}
	}
	t.Fatalf("no %s copy", kind)
	return ""
}
