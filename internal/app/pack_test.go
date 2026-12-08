package app_test

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/source"
	"github.com/ToumanLin/RimArcho/internal/testkit"
)

func packEnv(t *testing.T) *testkit.Env {
	t.Helper()
	e := loadoutEnv(t)
	v := testkit.Sample("tester.versions", "Versions")
	v.Files = map[string]string{
		"1.5/Defs/Old.xml":      "<Defs><ThingDef><defName>Old</defName></ThingDef></Defs>",
		"1.6/Defs/New.xml":      "<Defs><ThingDef><defName>New</defName></ThingDef></Defs>",
		"Common/Textures/x.txt": strings.Repeat("t", 100),
	}
	e.WriteMod(filepath.Join(e.Game, "Mods", "Versions"), v)
	scanNow(t, e)
	e.MustRun("env", "set", "main", "--launch", "direct")
	return e
}

// K2, K1, K3, K4, K6: a pack is not built while something needs fixing (a list entry not
// installed); build without other versions' folders; a dry-run launch writes nothing; a
// launch links the copies, writes the pack's own list and leaves the environment's alone; a
// scan ignores the pack's links; saving the normal list removes them.
func TestPackBuildAndLaunch(t *testing.T) {
	t.Parallel()
	e := packEnv(t)
	if out, code := e.Run("pack", "build", "first"); code == 0 || !strings.Contains(out, "not installed: pkg:gone.mod") {
		t.Fatalf("K2: exit %d\n%s", code, out)
	}
	if _, err := os.Stat(filepath.Join(e.App.PacksDir(), "first")); err == nil {
		t.Fatal("K2: a blocked build wrote a pack")
	}
	e.MustRun("disable", "pkg:gone.mod")
	e.MustRun("enable", "pkg:tester.versions")
	e.MustRun("save")
	envCfg := e.ReadModsConfig()

	if out := e.MustRun("pack", "build", "first", "--dry-run"); !strings.Contains(out, "Versions: 1.5") {
		t.Fatalf("dry run:\n%s", out)
	}
	e.MustRun("pack", "build", "first")
	dir := filepath.Join(e.App.PacksDir(), "first")
	var p app.Pack
	b, err := os.ReadFile(filepath.Join(dir, "pack.json"))
	if err != nil || json.Unmarshal(b, &p) != nil {
		t.Fatalf("pack.json: %v", err)
	}
	var ver *app.PackEntry
	for i := range p.Entries {
		if p.Entries[i].PackageID == "tester.versions" {
			ver = &p.Entries[i]
		}
	}
	if ver == nil || len(ver.TrimmedDir) != 1 || ver.TrimmedDir[0] != "1.5" || p.Trimmed == 0 {
		t.Fatalf("K1 trimmed: %+v", ver)
	}
	mod := filepath.Join(dir, "mods", ver.Folder)
	for path, want := range map[string]bool{"1.6/Defs/New.xml": true, "1.5": false, "Common/Textures/x.txt": true, "About/About.xml": true, ".rimarcho/origin.json": true} {
		if _, err := os.Stat(filepath.Join(mod, filepath.FromSlash(path))); (err == nil) != want {
			t.Errorf("K1: %s present=%v", path, err == nil)
		}
	}
	if !p.Entries[0].Official || p.Entries[0].PackageID != "ludeon.rimworld" {
		t.Fatalf("Core first and official: %+v", p.Entries[0])
	}

	mods := filepath.Join(e.Game, "Mods")
	out := e.MustRun("pack", "launch", "first", "--dry-run")
	if !strings.Contains(out, "+ !ArchoPack_first_") {
		t.Fatalf("K3:\n%s", out)
	}
	if links, _ := filepath.Glob(filepath.Join(mods, "!ArchoPack_*")); len(links) != 0 || len(e.Launched) != 0 {
		t.Fatal("K3: the dry run changed something")
	}

	e.MustRun("pack", "launch", "first")
	// Versions is in Mods/ as it was built (the same content): its copy there stands in, so
	// Mods/ never holds it twice (10 §3).
	links, _ := filepath.Glob(filepath.Join(mods, "!ArchoPack_first_*"))
	if len(links) != len(p.Entries)-2 {
		t.Fatalf("K4: %d links for %d carried mods, one of them already in Mods/", len(links), len(p.Entries)-1)
	}
	if dups := app.ModsDuplicates(e.App.ModsCopies(mustIndex(t, e))); len(dups) != 0 {
		t.Fatalf("K4: Mods/ holds a mod twice: %+v", dups)
	}
	for _, l := range links {
		if !source.IsLink(l) {
			t.Fatalf("%s is not a link", l)
		}
	}
	if e.ReadModsConfig() != envCfg {
		t.Fatal("K4: the Game Config's ModsConfig.xml changed")
	}
	packCfg, err := os.ReadFile(filepath.Join(dir, "userdata", "Config", "ModsConfig.xml"))
	if err != nil || !strings.Contains(string(packCfg), "<li>tester.versions</li>") || !strings.Contains(string(packCfg), "<li>tester.a</li>") {
		t.Fatalf("pack list: %v\n%s", err, packCfg)
	}
	if len(e.Launched) != 1 || !strings.Contains(e.Launched[0], "-savedatafolder="+filepath.Join(dir, "userdata")) || !strings.Contains(e.Launched[0], "-logfile") || !strings.Contains(e.Launched[0], filepath.Join(dir, "userdata", "Player.log")) {
		t.Fatalf("launched: %v", e.Launched)
	}
	if out := e.MustRun("pack", "list"); !strings.Contains(out, "first") || strings.Contains(out, "never played") {
		t.Fatalf("pack list:\n%s", out)
	}

	before := len(allMods(t, e))
	scanNow(t, e)
	if after := len(allMods(t, e)); after != before {
		t.Fatalf("K6: the scan picked up the pack's copies (%d → %d instances)", before, after)
	}
	e.MustRun("enable", "pkg:tester.b")
	if out := e.MustRun("save"); !strings.Contains(out, "- !ArchoPack_first_") {
		t.Fatalf("save does not remove the pack's links:\n%s", out)
	}
	if links, _ := filepath.Glob(filepath.Join(mods, "!ArchoPack_*")); len(links) != 0 {
		t.Fatalf("links left: %v", links)
	}
}

// K5 and export/import: a pack's list (a RimArcho list) compared with the installed mods; a
// pack exported, removed and unpacked again.
func TestPackExportImport(t *testing.T) {
	t.Parallel()
	e := packEnv(t)
	e.MustRun("disable", "pkg:gone.mod")
	e.MustRun("pack", "build", "first")
	list := filepath.Join(e.Root, "first.archolist.json")
	if out := e.MustRun("pack", "export", "first", list, "--list"); !strings.Contains(out, "exported the list of pack first") {
		t.Fatalf("export --list:\n%s", out)
	}
	if b, _ := os.ReadFile(list); strings.Contains(string(b), `"folder"`) || strings.Contains(string(b), `"bytes"`) {
		t.Fatalf("the list carries file details:\n%s", b)
	}
	out := e.MustRun("pack", "import", list)
	if !strings.Contains(out, "list first: ") || !strings.Contains(out, "same version installed: 2") || !strings.Contains(out, "not installed: 0") {
		t.Fatalf("K5:\n%s", out)
	}
	e.WriteFile(filepath.Join(e.Workshop, "1001", "Defs", "Changed.xml"), "<Defs><ThingDef><defName>C</defName></ThingDef></Defs>")
	scanNow(t, e)
	if out := e.MustRun("pack", "import", list, "--as-plan"); !strings.Contains(out, "another version installed: 1") || !strings.Contains(out, "now holds the list") {
		t.Fatalf("K5 after an update:\n%s", out)
	}
	// loadout import reads the same file and names the mods in another version
	if out := e.MustRun("loadout", "import", list); !strings.Contains(out, "from a RimArcho list") || !strings.Contains(out, "another version installed: 1") {
		t.Fatalf("loadout import of the list:\n%s", out)
	}

	full := filepath.Join(e.Root, "first.archopack")
	e.MustRun("pack", "export", "first", full)
	e.App.TrashFunc = func(string) error { return errors.New("synthetic unsafe trash directory") }
	if out, code := e.Run("pack", "remove", "first"); code == 0 || strings.Contains(out, "to the recycle bin") {
		t.Fatalf("failed pack trash reported success: exit %d\n%s", code, out)
	}
	var trashed []string
	e.App.TrashFunc = func(p string) error { trashed = append(trashed, p); return os.RemoveAll(p) }
	e.MustRun("pack", "remove", "first")
	if len(trashed) != 1 {
		t.Fatalf("remove: %v", trashed)
	}
	e.MustRun("pack", "import", full)
	if _, err := os.Stat(filepath.Join(e.App.PacksDir(), "first", "mods")); err != nil {
		t.Fatal("unpacked pack has no mods")
	}
	if _, code := e.Run("pack", "import", full); code == 0 {
		t.Fatal("importing over an existing pack must be refused")
	}
}

func mustIndex(t *testing.T, e *testkit.Env) *app.Index {
	t.Helper()
	ix, err := e.App.Index()
	if err != nil {
		t.Fatal(err)
	}
	return ix
}

// TestPackSkipsRootLinkOutsideTheMod (10 §2): a link at a Mod's root that points outside the
// Mod folder is left out of the pack copy, like a link below the root; one inside the Mod is followed.
func TestPackSkipsRootLinkOutsideTheMod(t *testing.T) {
	t.Parallel()
	e := packEnv(t)
	outside := filepath.Join(e.Root, "outside")
	e.WriteFile(filepath.Join(outside, "secret.txt"), "not the mod's")
	mod := filepath.Join(e.Game, "Mods", "Versions")
	e.Junction(filepath.Join(mod, "Leak"), outside)
	e.Junction(filepath.Join(mod, "Inner"), filepath.Join(mod, "Common"))
	e.MustRun("disable", "pkg:gone.mod")
	e.MustRun("enable", "pkg:tester.versions")
	e.MustRun("save")
	e.MustRun("pack", "build", "links")
	var copy string
	filepath.WalkDir(filepath.Join(e.App.PacksDir(), "links"), func(p string, d os.DirEntry, err error) error {
		if err == nil && d.IsDir() && d.Name() == "Common" {
			copy = filepath.Dir(p)
		}
		return nil
	})
	if copy == "" {
		t.Fatal("the Mod's copy is missing from the pack")
	}
	if _, err := os.Stat(filepath.Join(copy, "Leak")); !os.IsNotExist(err) {
		t.Fatalf("a root link outside the Mod was followed: %v", err)
	}
	if _, err := os.Stat(filepath.Join(copy, "Inner", "Textures", "x.txt")); err != nil {
		t.Fatalf("a root link inside the Mod was not followed: %v", err)
	}
}
