package app_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/testkit"
)

const overrides = "\ufeff<?xml version=\"1.0\" encoding=\"utf-8\"?>\r\n<Overrides><IndividualItemOverrides><item defName=\"Steel\" stackLimit=\"900\"/></IndividualItemOverrides></Overrides>"

func frameworkEntry(pkg, on string) string {
	return "<li>\n\t\t\t\t\t<packageID>" + pkg + "</packageID>\n\t\t\t\t\t<patchOperationStates>\n\t\t\t\t\t\t<keys>\n\t\t\t\t\t\t\t<li>x</li>\n\t\t\t\t\t\t</keys>\n\t\t\t\t\t\t<values>\n\t\t\t\t\t\t\t<li>" + on + "</li>\n\t\t\t\t\t\t</values>\n\t\t\t\t\t</patchOperationStates>\n\t\t\t\t</li>"
}

func frameworkFile(pairs ...string) string {
	keys, values := "", ""
	for i := 0; i < len(pairs); i += 2 {
		keys += "\n\t\t\t\t<li>" + pairs[i] + "</li>"
		values += "\n\t\t\t\t" + frameworkEntry(pairs[i], pairs[i+1])
	}
	return "<?xml version=\"1.0\" encoding=\"utf-8\"?>\n<SettingsBlock>\n\t<ModSettings Class=\"ModSettingsFramework.ModSettingsFrameworkSettings\">\n\t\t<modSettingsPerModId>\n\t\t\t<keys>" + keys +
		"\n\t\t\t</keys>\n\t\t\t<values>" + values + "\n\t\t\t</values>\n\t\t</modSettingsPerModId>\n\t</ModSettings>\n</SettingsBlock>"
}

// ownEnv is a list with OgreStack, RimHUD, Useful Marks and A, each with its settings.
func ownEnv(t *testing.T) *testkit.Env {
	t.Helper()
	e := loadoutEnv(t)
	for id, m := range map[string]testkit.Mod{"1447140290": testkit.Sample("Ogre.OgreStack", "OgreStack"), "1508850027": testkit.Sample("Jaxe.RimHUD", "RimHUD"),
		"3506573327": testkit.Sample("Andromeda.UsefulMarks", "Useful Marks")} {
		e.AddWorkshop(id, m)
	}
	scanNow(t, e)
	e.MustRun("disable", "pkg:gone.mod")
	e.MustRun("enable", "pkg:ogre.ogrestack")
	e.MustRun("enable", "pkg:jaxe.rimhud")
	e.MustRun("enable", "pkg:andromeda.usefulmarks")
	e.MustRun("save")
	put := func(rel, text string) { e.WriteFile(filepath.Join(e.UserData, filepath.FromSlash(rel)), text) }
	put("OgreStack/Overrides.xml", overrides)
	put("OgreStack/debug.csv", "a,b")
	put("Config/RimHUD/Config.xml", `<Config Version="1.18.0"><Preset>Mine</Preset></Config>`)
	put("Config/RimHUD/Presets/Mine.xml", `<Preset/>`)
	put("Config/UsefulMarks_Presets.xml", `<PresetManager/>`)
	put("Config/ModSettingsFrameworkMod_Settings.xml", frameworkFile("tester.a", "True", "other.mod", "True"))
	return e
}

func exportOwn(t *testing.T, e *testkit.Env) (string, app.Pack) {
	t.Helper()
	file := filepath.Join(e.Root, "own.archolist.json")
	e.MustRun("loadout", "export", "--format", "archo", "--settings", "--out", file)
	var p app.Pack
	if err := json.Unmarshal([]byte(readFile(t, file)), &p); err != nil {
		t.Fatal(err)
	}
	return file, p
}

// TestRule07OwnSettingsTravel: 07 §7.3, 10 §1: a list's settings carry the files that known
// Mods keep for themselves and each listed Mod's entry of ModSettingsFramework's file, count
// them under their Mod, and name the Mods whose own files stay. Applying keeps what is here
// unless replace, puts what it replaces in the recycle bin, and leaves other Mods' entries.
func TestRule07OwnSettingsTravel(t *testing.T) {
	t.Parallel()
	e := ownEnv(t)
	trashed := fakeRecycle(e)
	file, p := exportOwn(t, e)
	var paths []string
	for _, f := range p.Settings.Own {
		paths = append(paths, f.PackageID+" "+f.Path)
	}
	slices.Sort(paths)
	want := []string{"jaxe.rimhud Config/RimHUD/Config.xml", "jaxe.rimhud Config/RimHUD/Presets/Mine.xml", "ogre.ogrestack OgreStack/Overrides.xml", "tester.a Config/ModSettingsFrameworkMod_Settings.xml"}
	if !slices.Equal(paths, want) || p.Settings.Mods() != 3 || !slices.Equal(p.Settings.Left, []string{"Useful Marks"}) {
		t.Fatalf("carried %v, %d Mods, left %v", paths, p.Settings.Mods(), p.Settings.Left)
	}
	if strings.Contains(readFile(t, file), "other.mod") {
		t.Fatal("an entry of a Mod outside the list travels")
	}

	ogre := filepath.Join(e.UserData, "OgreStack", "Overrides.xml")
	shared := filepath.Join(e.UserData, "Config", "ModSettingsFrameworkMod_Settings.xml")
	os.Remove(ogre)
	mine := frameworkFile("other.mod", "False", "tester.a", "False")
	e.WriteFile(shared, mine)
	out := e.MustRun("mod-settings", "apply", file, "--dry-run")
	if !strings.Contains(out, "OgreStack/Overrides.xml  (new)") || !strings.Contains(out, "(its entry)  (kept") || !strings.Contains(out, "1 Mod with settings in files of their own: Useful Marks") {
		t.Fatalf("preview:\n%s", out)
	}
	if _, err := os.Stat(ogre); err == nil {
		t.Fatal("the preview wrote a file")
	}
	e.MustRun("mod-settings", "apply", file)
	if readFile(t, ogre) != overrides || readFile(t, shared) != mine || len(*trashed) != 0 {
		t.Fatalf("apply: trashed %v\n%s", *trashed, readFile(t, shared))
	}
	e.MustRun("mod-settings", "apply", file, "--replace")
	if got := readFile(t, shared); got != frameworkFile("other.mod", "False", "tester.a", "True") {
		t.Fatalf("merged:\n%s", got)
	}
	if !slices.Equal(*trashed, []string{"ModSettingsFrameworkMod_Settings.xml"}) {
		t.Fatalf("trashed %v", *trashed)
	}
	// a Mod the file does not have yet is added
	e.WriteFile(shared, frameworkFile("other.mod", "False"))
	e.MustRun("mod-settings", "apply", file)
	if got := readFile(t, shared); got != frameworkFile("other.mod", "False", "tester.a", "True") {
		t.Fatalf("added:\n%s", got)
	}
	// a file of another form is left alone, and said so
	e.WriteFile(shared, "<SettingsBlock><ModSettings><modSettingsPerModId><keys><li>a</li></keys><values/></modSettingsPerModId></ModSettings></SettingsBlock>")
	if out, _ := e.Run("mod-settings", "apply", file, "--replace"); !strings.Contains(out, "failed: ModSettingsFramework's settings file has an unknown form") {
		t.Fatalf("unknown form:\n%s", out)
	}
	os.Remove(shared)
	e.MustRun("mod-settings", "apply", file)
	if got := readFile(t, shared); !strings.Contains(got, "<li>tester.a</li>") || !strings.Contains(got, frameworkEntry("tester.a", "True")) {
		t.Fatalf("first:\n%s", got)
	}
}

// TestRule07OwnSettingsRimHUDVersion: 07 §7.3: RimHUD resets a config of a version it does
// not take, so such a config is not written over one that is here, nor are its presets.
func TestRule07OwnSettingsRimHUDVersion(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		carried, here string
		writes        bool
	}{{"1.18.0", "1.17.5", true}, {"1.17.5", "1.18.0", true}, {"1.16.3", "1.18.0", false}, {"1.17.5", "1.16.3", false}, {"1.16.3", "1.16.3", true}, {"1.16.3", "", true}} {
		e := ownEnv(t)
		fakeRecycle(e)
		cfg := filepath.Join(e.UserData, "Config", "RimHUD", "Config.xml")
		e.WriteFile(cfg, `<Config Version="`+c.carried+`"><Theme>list</Theme></Config>`)
		file, _ := exportOwn(t, e)
		os.Remove(cfg)
		if c.here != "" {
			e.WriteFile(cfg, `<Config Version="`+c.here+`"/>`)
		}
		out := e.MustRun("mod-settings", "apply", file, "jaxe.rimhud", "--replace")
		if got := strings.Contains(readFile(t, cfg), "list"); got != c.writes || !c.writes && !strings.Contains(out, "here would reset it") {
			t.Errorf("%s over %q: written %v\n%s", c.carried, c.here, got, out)
		}
	}
}

// TestRule07OwnSettingsPaths: 02 §1: only files on the list are written, below the save data
// root and through no link; a newer RimArcho's unknown files are ignored.
func TestRule07OwnSettingsPaths(t *testing.T) {
	t.Parallel()
	e := ownEnv(t)
	fakeRecycle(e)
	own := func(pkg, path, text string) *app.PackSettings {
		return &app.PackSettings{Files: []app.PackSettingsFile{{PackageID: "tester.a", Class: "AMod", XML: "<a/>"}}, Own: []app.PackOwnFile{{PackageID: pkg, Path: path, Text: text}}}
	}
	for _, p := range []string{"../x.xml", "OgreStack/../../x.xml", "/x.xml", `OgreStack\Overrides.xml`, "C:/x.xml", "Config/RimHUD/Presets/a:b.xml", ""} {
		if _, err := e.App.ApplyListSettings(own("jaxe.rimhud", p, "<a/>"), nil, true, true); err == nil {
			t.Errorf("%q was accepted", p)
		}
	}
	for name, s := range map[string]*app.PackSettings{
		"not XML":       own("ogre.ogrestack", "OgreStack/Overrides.xml", "hello"),
		"two roots":     own("ogre.ogrestack", "OgreStack/Overrides.xml", "<a/><b/>"),
		"other's entry": {Own: []app.PackOwnFile{{PackageID: "tester.a", Path: "Config/ModSettingsFrameworkMod_Settings.xml", Entry: true, Text: "<li><packageID>other.mod</packageID></li>"}}},
	} {
		if _, err := e.App.ApplyListSettings(s, nil, true, true); err == nil {
			t.Errorf("%s was accepted", name)
		}
	}
	for _, s := range []*app.PackSettings{own("ogre.ogrestack", "Config/Prefs.xml", "<a/>"), own("tester.a", "OgreStack/Overrides.xml", "<a/>"), own("tester.a", "New/File.dat", "x")} {
		p, err := e.App.ApplyListSettings(s, nil, true, true)
		if err != nil || p.Writes() != 1 {
			t.Errorf("%s of %s: %v %+v", s.Own[0].Path, s.Own[0].PackageID, err, p)
		}
	}

	// the Mod's folder is a link: not read, not written
	elsewhere := filepath.Join(e.Root, "elsewhere")
	e.MkdirAll(elsewhere)
	os.RemoveAll(filepath.Join(e.UserData, "OgreStack"))
	e.Junction(filepath.Join(e.UserData, "OgreStack"), elsewhere)
	p, err := e.App.ApplyListSettings(own("ogre.ogrestack", "OgreStack/Overrides.xml", "<a/>"), []string{"ogre.ogrestack"}, true, false)
	if err != nil || p.Writes() != 0 || !strings.Contains(p.Mods[0].Files[0].Err, "not a plain folder") {
		t.Fatalf("through a link: %v %+v", err, p)
	}
	e.WriteFile(filepath.Join(elsewhere, "Overrides.xml"), overrides)
	if _, q := exportOwn(t, e); slices.ContainsFunc(q.Settings.Own, func(f app.PackOwnFile) bool { return f.PackageID == "ogre.ogrestack" }) {
		t.Fatal("a file behind a link travels")
	}
}

// TestRule10SettingsCarryNoSecrets: 10 §1: what looks like a key, a token or a password does
// not travel: its value is emptied in the game's settings files, and a Mod's own file that
// has one stays and is named.
func TestRule10SettingsCarryNoSecrets(t *testing.T) {
	t.Parallel()
	e := ownEnv(t)
	key := "sk-" + strings.Repeat("x", 20)
	e.WriteFile(filepath.Join(e.UserData, "Config", "Mod_1001_AMod.xml"), "<SettingsBlock><ModSettings><cloud><li><apiKey>hello1</apiKey><model>m</model></li></cloud><note>"+key+"</note><on>True</on></ModSettings></SettingsBlock>")
	e.WriteFile(filepath.Join(e.UserData, "HugsLib", "ModSettings.xml"), "<settings><tester.a><token>hello2</token><x>1</x></tester.a></settings>")
	e.WriteFile(filepath.Join(e.UserData, "OgreStack", "Overrides.xml"), `<Overrides note="`+key+`"/>`)
	file, p := exportOwn(t, e)
	if b := readFile(t, file); strings.Contains(b, key) || strings.Contains(b, "hello1") || strings.Contains(b, "hello2") {
		t.Fatalf("a key travels:\n%s", b)
	}
	if len(p.Settings.Files) != 1 || p.Settings.Files[0].XML != "<SettingsBlock><ModSettings><cloud><li><apiKey></apiKey><model>m</model></li></cloud><note></note><on>True</on></ModSettings></SettingsBlock>" {
		t.Fatalf("files: %+v", p.Settings.Files)
	}
	if len(p.Settings.Cleared) != 1 || p.Settings.Cleared[0] == "" { // once, though two of its files had one
		t.Fatalf("cleared: %q", p.Settings.Cleared)
	}
	if !slices.Contains(p.Settings.Left, "OgreStack") {
		t.Fatalf("left: %v", p.Settings.Left)
	}
}

// TestRule07OwnSettingsOldFormats: 07 §7.3: an older RimArcho reads a new list's other
// settings, and a list of an older one applies here as before.
func TestRule07OwnSettingsOldFormats(t *testing.T) {
	t.Parallel()
	e := ownEnv(t)
	e.WriteFile(filepath.Join(e.UserData, "Config", "Mod_1001_AMod.xml"), "<SettingsBlock/>")
	file, p := exportOwn(t, e)
	if p.Format != 3 {
		t.Fatalf("format %d: an older RimArcho reads up to 3", p.Format)
	}
	// what 1.3 read of "settings"
	var old struct {
		Settings struct {
			Files   []app.PackSettingsFile `json:"files,omitempty"`
			HugsLib []app.PackHugsLib      `json:"hugslib,omitempty"`
		} `json:"settings"`
	}
	b := readFile(t, file)
	if err := json.Unmarshal([]byte(b), &old); err != nil || len(old.Settings.Files) != 1 {
		t.Fatalf("%v %+v", err, old)
	}
	p.Settings = &app.PackSettings{Files: old.Settings.Files}
	was, _ := json.Marshal(p)
	e.WriteFile(file, string(was))
	os.Remove(filepath.Join(e.UserData, "Config", "Mod_1001_AMod.xml"))
	if out := e.MustRun("mod-settings", "apply", file); !strings.Contains(out, "wrote 1 file") || strings.Contains(out, "not included") {
		t.Fatalf("old list:\n%s", out)
	}
}

// TestRule10PackOwnSettings: 10 §3 step 4: a pack's first launch writes its Mods' own files
// where the pack has none, not the receiver's.
func TestRule10PackOwnSettings(t *testing.T) {
	t.Parallel()
	e := ownEnv(t)
	e.MustRun("env", "set", "main", "--launch", "direct")
	if out := e.MustRun("pack", "build", "first"); !strings.Contains(out, "carries the settings of 3 Mods") || !strings.Contains(out, "of their own: Useful Marks") {
		t.Fatalf("build:\n%s", out)
	}
	e.WriteFile(filepath.Join(e.UserData, "OgreStack", "Overrides.xml"), "<receiver/>")
	e.WriteFile(filepath.Join(e.UserData, "Config", "ModSettingsFrameworkMod_Settings.xml"), frameworkFile("tester.a", "False", "other.mod", "False"))
	e.MustRun("pack", "launch", "first")
	data := filepath.Join(e.App.PacksDir(), "first", "userdata")
	if readFile(t, filepath.Join(data, "OgreStack", "Overrides.xml")) != overrides {
		t.Fatal("the pack did not get its own file")
	}
	shared := readFile(t, filepath.Join(data, "Config", "ModSettingsFrameworkMod_Settings.xml"))
	if !strings.Contains(shared, frameworkEntry("tester.a", "True")) || strings.Contains(shared, "other.mod") {
		t.Fatalf("shared:\n%s", shared)
	}
	e.WriteFile(filepath.Join(data, "OgreStack", "Overrides.xml"), "<played/>")
	e.MustRun("pack", "launch", "first")
	if readFile(t, filepath.Join(data, "OgreStack", "Overrides.xml")) != "<played/>" {
		t.Fatal("the player's change was replaced")
	}

	e.MustRun("pack", "build", "bare", "--no-settings")
	e.MustRun("pack", "launch", "bare")
	if readFile(t, filepath.Join(e.App.PacksDir(), "bare", "userdata", "OgreStack", "Overrides.xml")) != "<receiver/>" {
		t.Fatal("a pack without settings does not start with the player's")
	}
}

// TestRule16OwnSettingsCopyFrom: 16 §2.9: "copy settings from…" takes the files known Mods
// keep for themselves too, and only the listed Mods' entries of the shared file.
func TestRule16OwnSettingsCopyFrom(t *testing.T) {
	t.Parallel()
	e := ownEnv(t)
	trashed := fakeRecycle(e)
	other := filepath.Join(e.Root, "other-data")
	e.MustRun("env", "add", "other", "--game", e.Game, "--user-data", other)
	e.MustRun("env", "use", "main")
	e.WriteFile(filepath.Join(other, "OgreStack", "Overrides.xml"), "<Overrides/>")
	e.WriteFile(filepath.Join(other, "Config", "UsefulMarks_Presets.xml"), "<other/>")
	e.WriteFile(filepath.Join(other, "Config", "ModSettingsFrameworkMod_Settings.xml"), frameworkFile("tester.a", "False", "other.mod", "False"))
	out := e.MustRun("mod-settings", "copy-from", "other", "--dry-run")
	if !strings.Contains(out, "OgreStack/Overrides.xml  (replaces the file here)") || strings.Contains(out, "UsefulMarks") || len(*trashed) != 0 {
		t.Fatalf("preview:\n%s", out)
	}
	e.MustRun("mod-settings", "copy-from", "other")
	if readFile(t, filepath.Join(e.UserData, "OgreStack", "Overrides.xml")) != "<Overrides/>" {
		t.Fatal("not copied")
	}
	if got := readFile(t, filepath.Join(e.UserData, "Config", "ModSettingsFrameworkMod_Settings.xml")); got != frameworkFile("tester.a", "False", "other.mod", "True") {
		t.Fatalf("shared:\n%s", got)
	}
	slices.Sort(*trashed)
	if !slices.Equal(*trashed, []string{"ModSettingsFrameworkMod_Settings.xml", "Overrides.xml"}) {
		t.Fatalf("trashed %v", *trashed)
	}
}

// TestRule16OwnSettingsNoOrphan: 16 §2.9: an installed Mod's own file whose fixed name looks
// like the game's (Mod_…) is that Mod's, never an orphan to clean up.
func TestRule16OwnSettingsNoOrphan(t *testing.T) {
	t.Parallel()
	e, cfg := configEnv(t)
	name := "Mod_Caravan Item Selection Enhanced_Settings_CaravanUI.xml"
	e.WriteFile(filepath.Join(cfg, name), "<SettingsBlock/>")
	if out := e.MustRun("mod-settings", "files", "--filter", "orphans"); !strings.Contains(out, name) {
		t.Fatalf("not installed:\n%s", out)
	}
	e.AddWorkshop("2854310627", testkit.Sample("Kopp.CaravanItemSelectionEnhanced", "Caravan Item Selection Enhanced"))
	scanNow(t, e)
	if out := e.MustRun("mod-settings", "files", "--filter", "orphans"); strings.Contains(out, name) {
		t.Fatalf("an orphan:\n%s", out)
	}
}

// An incomplete source search never means the Mod has no settings.
func TestSettingsCopySourceFailures(t *testing.T) {
	e := ownEnv(t)
	other := filepath.Join(e.Root, "other-data")
	e.MustRun("env", "add", "other", "--game", e.Game, "--user-data", other)
	e.MustRun("env", "use", "main")
	cfg := filepath.Join(other, "Config")
	e.WriteFile(cfg, "not a directory")
	for _, dry := range []bool{true, false} {
		if p, err := e.App.CopyModSettingsFrom("other", nil, dry); err == nil {
			t.Errorf("unreadable directory: %+v", p)
		}
	}
	e.Remove(cfg)
	e.MkdirAll(cfg)
	e.WriteFile(filepath.Join(other, "OgreStack", "Overrides.xml"), "<incomplete")
	for _, dry := range []bool{true, false} {
		p, err := e.App.CopyModSettingsFrom("other", nil, dry)
		if err != nil {
			t.Fatal(err)
		}
		if len(p.Copies) != 1 || p.Copies[0].Err == "" || p.Copies[0].From != "OgreStack/Overrides.xml" {
			t.Errorf("missing failed row: %+v", p.Copies)
		}
		if readFile(t, filepath.Join(e.UserData, "OgreStack", "Overrides.xml")) != overrides {
			t.Fatal("overwrote settings")
		}
	}
}
