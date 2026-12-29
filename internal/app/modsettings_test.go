package app_test

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/source"
	"github.com/ToumanLin/RimArcho/internal/testkit"
	"github.com/ToumanLin/RimArcho/internal/view"
)

// 09 §3: a Mod played from its Workshop folder and then from a SteamCMD copy (an _Archo_
// link) keeps its settings; going back never replaces the Workshop file.
func TestSettingsFollowDeployedCopy(t *testing.T) {
	t.Parallel()
	e := loadoutEnv(t)
	e.WriteMod(filepath.Join(e.SteamCMD, "1001"), testkit.Sample("tester.a", "A"))
	scanNow(t, e)
	cfg := filepath.Join(e.UserData, "Config")
	e.WriteFile(filepath.Join(cfg, "Mod_1001_AMod.xml"), "<SettingsBlock>workshop</SettingsBlock>")
	carried := filepath.Join(cfg, "Mod__Archo_steamcmd_1001_AMod.xml")

	e.MustRun("swap", refOf(t, e, "A", source.Workshop), refOf(t, e, "A", source.SteamCMD))
	out := e.MustRun("save", "--dry-run")
	if !strings.Contains(out, "would copy 1 settings file") || !strings.Contains(out, "A: Mod_1001_AMod.xml → Mod__Archo_steamcmd_1001_AMod.xml") {
		t.Fatalf("dry run:\n%s", out)
	}
	if _, err := os.Stat(carried); !os.IsNotExist(err) {
		t.Fatal("the dry run copied")
	}
	if out := e.MustRun("save"); !strings.Contains(out, "copied 1 settings file") {
		t.Fatalf("save:\n%s", out)
	}
	if got := readFile(t, carried); got != "<SettingsBlock>workshop</SettingsBlock>" {
		t.Fatalf("carried %q", got)
	}

	// Played as the copy, its settings change; back on the Workshop folder, its own file stays.
	e.WriteFile(carried, "<SettingsBlock>copy</SettingsBlock>")
	e.MustRun("swap", refOf(t, e, "A", source.SteamCMD), refOf(t, e, "A", source.Workshop))
	if out := e.MustRun("save"); strings.Contains(out, "Mod options") {
		t.Fatalf("copied over an existing file:\n%s", out)
	}
	if got := readFile(t, filepath.Join(cfg, "Mod_1001_AMod.xml")); got != "<SettingsBlock>workshop</SettingsBlock>" {
		t.Fatalf("the Workshop file changed: %q", got)
	}
	e.MustRun("env", "set", "main", "--launch", "direct")
	if out := e.MustRun("launch", "--dry-run"); strings.Contains(out, "Mod options") {
		t.Fatalf("launch preview:\n%s", out)
	}
}

// 10 §3 step 4: a pack's links read their own names; the first play copies each Mod's
// settings to them, and HugsLib's; later plays keep the pack's own.
func TestPackSettingsFollowTheMod(t *testing.T) {
	t.Parallel()
	e := packEnv(t)
	e.MustRun("disable", "pkg:gone.mod")
	e.MustRun("enable", "pkg:tester.versions")
	e.MustRun("save")
	e.MustRun("pack", "build", "first")
	dir := filepath.Join(e.App.PacksDir(), "first")
	var p app.Pack
	if err := json.Unmarshal([]byte(readFile(t, filepath.Join(dir, "pack.json"))), &p); err != nil {
		t.Fatal(err)
	}
	folder := ""
	for _, pe := range p.Entries {
		if pe.PackageID == "tester.a" {
			folder = pe.Folder
		}
	}
	cfg := filepath.Join(e.UserData, "Config")
	e.WriteFile(filepath.Join(cfg, "Mod_1001_AMod.xml"), "<SettingsBlock>env</SettingsBlock>")
	e.WriteFile(filepath.Join(cfg, "Mod_Versions_VMod.xml"), "<SettingsBlock>versions</SettingsBlock>")
	e.WriteFile(filepath.Join(e.UserData, "HugsLib", "ModSettings.xml"), "<settings/>")
	to := app.SettingsFile("!ArchoPack_first_"+folder, "AMod")
	packCfg := filepath.Join(dir, "userdata", "Config")

	out := e.MustRun("pack", "launch", "first", "--dry-run")
	if !strings.Contains(out, "would copy 1 settings file") || !strings.Contains(out, "Mod_1001_AMod.xml → "+to) {
		t.Fatalf("dry run (%s):\n%s", to, out)
	}
	out = e.MustRun("pack", "launch", "first")
	if !strings.Contains(out, "copied 1 settings file") || !strings.Contains(out, "HugsLib/ModSettings.xml") {
		t.Fatalf("launch:\n%s", out)
	}
	if got := readFile(t, filepath.Join(packCfg, to)); got != "<SettingsBlock>env</SettingsBlock>" {
		t.Fatalf("pack copy %q", got)
	}
	// Versions is used from Mods/ (the same content): its file keeps its name.
	if got := readFile(t, filepath.Join(packCfg, "Mod_Versions_VMod.xml")); got != "<SettingsBlock>versions</SettingsBlock>" {
		t.Fatalf("reused copy's settings %q", got)
	}
	if got := readFile(t, filepath.Join(dir, "userdata", "HugsLib", "ModSettings.xml")); got != "<settings/>" {
		t.Fatalf("HugsLib %q", got)
	}

	e.WriteFile(filepath.Join(packCfg, to), "<SettingsBlock>pack</SettingsBlock>")
	e.WriteFile(filepath.Join(cfg, "Mod_1001_AMod.xml"), "<SettingsBlock>env later</SettingsBlock>")
	if out := e.MustRun("pack", "launch", "first"); strings.Contains(out, "Mod options") || strings.Contains(out, "HugsLib") {
		t.Fatalf("second launch copied again:\n%s", out)
	}
	if got := readFile(t, filepath.Join(packCfg, to)); got != "<SettingsBlock>pack</SettingsBlock>" {
		t.Fatalf("the pack's settings were replaced: %q", got)
	}
}

// 19 §2, 09 §3: a folder only Archo Monitor saw (a copy since deleted) still leads to the
// Mod's settings, also after its log has rotated away.
func TestSettingsFromMonitorRecord(t *testing.T) {
	t.Parallel()
	e := loadoutEnv(t)
	scanNow(t, e)
	e.WriteFile(filepath.Join(e.UserData, "ArchoMonitor-prev.log"),
		`{"timestamp":"2026-10-01 10:00:00.000","level":"INFO","message":"[Archo Monitor] session 0123456789ab","details":"","count":1,"context":{"session":"0123456789ab","version":"0.10.0","game":"1.6.4633 rev1261"},"source":"archo-monitor","schema":1,"kind":"session"}`+"\n"+
			`{"timestamp":"2026-10-01 10:01:00.000","level":"INFO","message":"[Archo Monitor] settings 1","details":"","count":1,"context":{"settings":[{"packageId":"tester.a","folder":"A old copy","class":"AMod","file":"Mod_A old copy_AMod.xml","title":"A","stored":true}]},"source":"archo-monitor","schema":1,"kind":"settings"}`+"\n")
	cfg := filepath.Join(e.UserData, "Config")
	e.WriteFile(filepath.Join(cfg, "Mod_A old copy_AMod.xml"), "<SettingsBlock>old copy</SettingsBlock>")

	if out := e.MustRun("save"); !strings.Contains(out, "A: Mod_A old copy_AMod.xml → Mod_1001_AMod.xml") {
		t.Fatalf("save:\n%s", out)
	}
	seen := e.App.MonitorSettings(e.UserData)
	if len(seen) != 1 || seen[0].Folder != "A old copy" || seen[0].Title != "A" || seen[0].Game != "1.6.4633 rev1261" {
		t.Fatalf("kept record %+v", seen)
	}

	os.Remove(filepath.Join(e.UserData, "ArchoMonitor-prev.log"))
	os.Remove(filepath.Join(cfg, "Mod_1001_AMod.xml"))
	e.MustRun("disable", "pkg:tester.a")
	e.MustRun("save")
	e.MustRun("enable", "pkg:tester.a")
	if out := e.MustRun("save"); !strings.Contains(out, "Mod_A old copy_AMod.xml → Mod_1001_AMod.xml") {
		t.Fatalf("after the log rotated away:\n%s", out)
	}
	if got := readFile(t, filepath.Join(cfg, "Mod_1001_AMod.xml")); got != "<SettingsBlock>old copy</SettingsBlock>" {
		t.Fatalf("copy %q", got)
	}
}

// 16 §2.9 "Mod settings", 13 §4: the current list's Mods with settings (a file, or a window
// Archo Monitor saw), one Mod's stored values, and the same in archo mod.
func TestModSettingsCommand(t *testing.T) {
	t.Parallel()
	e := loadoutEnv(t)
	scanNow(t, e)
	e.MustRun("enable", "pkg:tester.b")
	e.WriteFile(filepath.Join(e.UserData, "ArchoMonitor.log"),
		`{"timestamp":"2026-11-03 10:00:00.000","level":"INFO","message":"[Archo Monitor] session 0123456789ab","details":"","count":1,"context":{"session":"0123456789ab","version":"0.10.0","game":"1.6.4633 rev1261"},"source":"archo-monitor","schema":1,"kind":"session"}`+"\n"+
			`{"timestamp":"2026-11-03 10:01:00.000","level":"INFO","message":"[Archo Monitor] settings 2","details":"","count":1,"context":{"settings":[{"packageId":"tester.a","folder":"1001","class":"AMod","file":"Mod_1001_AMod.xml","title":"A settings","stored":true},{"packageId":"tester.b","folder":"B","class":"BMod","file":"Mod_B_BMod.xml","title":"B options","stored":true}]},"source":"archo-monitor","schema":1,"kind":"settings"}`+"\n")
	e.WriteFile(filepath.Join(e.UserData, "Config", "Mod_1001_AMod.xml"),
		`<SettingsBlock><ModSettings Class="A.Settings"><fast>True</fast><speed>2.5</speed><things><li>x</li></things></ModSettings></SettingsBlock>`)

	out := e.MustRun("mod-settings")
	if !strings.Contains(out, "mod options: 2 Mods in plan:") || !strings.Contains(out, "A settings") || !strings.Contains(out, "Mod_1001_AMod.xml") ||
		!strings.Contains(out, "B options") || !strings.Contains(out, "defaults (no file yet)") || strings.Contains(out, "Harmony") {
		t.Fatalf("list:\n%s", out)
	}
	out = e.MustRun("mod-settings", "pkg:tester.a")
	for _, want := range []string{`"A settings"  Mod_1001_AMod.xml:`, "stored values (3;", "fast: True (on/off)", "speed: 2.5", "things: 1 item (list)", "read only: change them in the game"} {
		if !strings.Contains(out, want) {
			t.Fatalf("missing %q in:\n%s", want, out)
		}
	}
	if out := e.MustRun("mod-settings", "pkg:tester.b"); !strings.Contains(out, "the Mod uses its defaults") {
		t.Fatalf("B:\n%s", out)
	}
	if out := e.MustRun("mod", "pkg:tester.a"); !strings.Contains(out, "settings:") || !strings.Contains(out, "speed: 2.5") {
		t.Fatalf("archo mod:\n%s", out)
	}
	if out := e.MustRun("mod", "pkg:brrainz.harmony"); strings.Contains(out, "settings:") {
		t.Fatalf("Harmony has no settings:\n%s", out)
	}
}

// 19 §2, 16 §2.9: a settings window Archo Monitor saw shows in archo mod-settings, read
// from where the last read of the live log stopped; it stays after its log is gone, and a
// window alone puts its Mod in the list.
func TestModSettingsWindow(t *testing.T) {
	t.Parallel()
	e := loadoutEnv(t)
	scanNow(t, e)
	e.MustRun("enable", "pkg:tester.b")
	session := `{"timestamp":"2026-11-03 10:00:00.000","level":"INFO","message":"[Archo Monitor] session 0123456789ab","details":"","count":1,"context":{"session":"0123456789ab","version":"0.11.0","game":"1.6.4633 rev1261"},"source":"archo-monitor","schema":1,"kind":"session"}` + "\n" +
		`{"timestamp":"2026-11-03 10:01:00.000","level":"INFO","message":"[Archo Monitor] settings 1","details":"","count":1,"context":{"settings":[{"packageId":"tester.a","folder":"1001","class":"AMod","file":"Mod_1001_AMod.xml","title":"A settings","stored":true}]},"source":"archo-monitor","schema":1,"kind":"settings"}` + "\n"
	log := filepath.Join(e.UserData, "ArchoMonitor.log")
	e.WriteFile(log, session)
	if out := e.MustRun("mod-settings"); strings.Contains(out, "B window") {
		t.Fatalf("before any window:\n%s", out)
	}
	// the file as A's window opened (Monitor's fileHash)
	opened := `<?xml version="1.0" encoding="utf-8"?><SettingsBlock><ModSettings Class="AMod"><raids>False</raids></ModSettings></SettingsBlock>`
	sum := sha256.Sum256([]byte(opened))
	windows := `{"timestamp":"2026-11-03 10:05:00.000","level":"INFO","message":"[Archo Monitor] settings window A settings","details":"","count":1,"context":{"window":{"packageId":"tester.a","folder":"1001","class":"AMod","file":"Mod_1001_AMod.xml","title":"A settings","full":true,"fileHash":"sha256:` + hex.EncodeToString(sum[:]) + `","controls":[{"kind":"label","label":"General"},{"kind":"checkbox","label":"Raids","value":"False"},{"kind":"slider","label":"Scale","value":"0.75","min":"0","max":"2"},{"kind":"button","label":"Reset"},{"kind":"text","label":"Search:","value":""}]}},"source":"archo-monitor","schema":1,"kind":"settings-window"}` + "\n" +
		`{"timestamp":"2026-11-03 10:06:00.000","level":"INFO","message":"[Archo Monitor] settings window B window","details":"","count":1,"context":{"window":{"packageId":"tester.b","folder":"B","class":"BMod","file":"Mod_B_BMod.xml","title":"B window","full":false,"controls":[{"kind":"text","label":"Name","value":"Bob"}]}},"source":"archo-monitor","schema":1,"kind":"settings-window"}` + "\n"
	e.WriteFile(log, session+windows)
	out := e.MustRun("mod-settings", "pkg:tester.a")
	for _, want := range []string{"the game's window (seen 2026-11-03", "General:", "Raids: False (checkbox)", "Scale: 0.75 (slider 0 to 2)", "[Reset] (button)", `Search: "" (text)`} {
		if !strings.Contains(out, want) {
			t.Fatalf("missing %q in:\n%s", want, out)
		}
	}
	if out := e.MustRun("mod-settings"); !strings.Contains(out, "B window") {
		t.Fatalf("a window alone lists its Mod:\n%s", out)
	}
	if strings.Contains(out, "changed since") {
		t.Fatalf("no file yet, nothing changed since:\n%s", out)
	}
	// closing the window writes the file again (Dialog_ModSettings.PreClose): with the same
	// values it is the same file, however new its time
	cfg := filepath.Join(e.UserData, "Config", "Mod_1001_AMod.xml")
	e.WriteFile(cfg, opened)
	seen := time.Date(2026, 11, 3, 10, 5, 0, 0, time.Local)
	if err := os.Chtimes(cfg, seen.Add(time.Minute), seen.Add(time.Minute)); err != nil {
		t.Fatal(err)
	}
	if out := e.MustRun("mod-settings", "pkg:tester.a"); strings.Contains(out, "changed since") {
		t.Fatalf("a file rewritten with the same values:\n%s", out)
	}
	// a value changed in that opening (or here): the window's values may be out of date
	e.WriteFile(cfg, strings.Replace(opened, "False", "True", 1))
	if out := e.MustRun("mod-settings", "pkg:tester.a"); !strings.Contains(out, "changed since: the values stored in the file are the current ones") {
		t.Fatalf("a value changed since the window:\n%s", out)
	}
	// a record without the hash (Monitor before 0.11.1) cannot tell: never changed since
	cfgB := filepath.Join(e.UserData, "Config", "Mod_B_BMod.xml")
	e.WriteFile(cfgB, `<?xml version="1.0" encoding="utf-8"?><SettingsBlock><ModSettings Class="BMod"><name>Al</name></ModSettings></SettingsBlock>`)
	if out := e.MustRun("mod-settings", "pkg:tester.b"); strings.Contains(out, "changed since") {
		t.Fatalf("a record without a hash:\n%s", out)
	}
	os.Remove(cfgB)
	// the next run rotates the log away: the window stays
	e.WriteFile(filepath.Join(e.UserData, "ArchoMonitor-prev.log"), "")
	e.WriteFile(log, strings.ReplaceAll(session, "0123456789ab", "ba9876543210"))
	out = e.MustRun("mod-settings", "pkg:tester.b")
	for _, want := range []string{`Name: "Bob" (text)`, "the window draws more than Archo Monitor keeps", "the Mod uses its defaults"} {
		if !strings.Contains(out, want) {
			t.Fatalf("missing %q after the log rotated:\n%s", want, out)
		}
	}
}

// 19 §2, 16 §2.9: every settings window of a large list is kept, not only the last ones
// opened: a list of 483 Mods had 200.
func TestModSettingsWindowsOfALargeList(t *testing.T) {
	t.Parallel()
	e := loadoutEnv(t)
	scanNow(t, e)
	e.MustRun("enable", "pkg:tester.b")
	var log strings.Builder
	log.WriteString(`{"timestamp":"2026-11-03 10:00:00.000","level":"INFO","message":"[Archo Monitor] session 0123456789ab","details":"","count":1,"context":{"session":"0123456789ab","version":"0.15.0","game":"1.7.5041"},"source":"archo-monitor","schema":1,"kind":"session"}` + "\n")
	window := func(sec int, pkg, class, title string) {
		fmt.Fprintf(&log, `{"timestamp":"2026-11-03 10:%02d:%02d.000","level":"INFO","message":"[Archo Monitor] settings window","details":"","count":1,"context":{"window":{"packageId":%q,"folder":"B","class":%q,"file":"Mod_B_%s.xml","title":%q,"full":true,"controls":[{"kind":"checkbox","label":"Raids","value":"False"}]}},"source":"archo-monitor","schema":1,"kind":"settings-window"}`+"\n", 1+sec/60, sec%60, pkg, class, class, title)
	}
	window(0, "tester.b", "BMod", "The first window")
	for i := 1; i < 200; i++ {
		window(i, fmt.Sprintf("tester.m%d", i), "M", "Another")
	}
	e.WriteFile(filepath.Join(e.UserData, "ArchoMonitor.log"), log.String())
	if out := e.MustRun("mod-settings", "pkg:tester.b"); !strings.Contains(out, "Raids: False (checkbox)") {
		t.Fatalf("the first of 200 windows is gone:\n%s", out)
	}
}

// 16 §2.9: a window whose Mod draws each checkbox before its text (Level Up!) shows every
// checkbox with the text on its own line, and the heading above them as a text; what a Mod
// drew outside the window to measure it does not show.
func TestModSettingsWindowLabelsOnTheirLine(t *testing.T) {
	t.Parallel()
	e := loadoutEnv(t)
	scanNow(t, e)
	e.MustRun("enable", "pkg:tester.b")
	e.WriteFile(filepath.Join(e.UserData, "ArchoMonitor.log"), `{"timestamp":"2026-11-03 10:00:00.000","level":"INFO","message":"[Archo Monitor] session 0123456789ab","details":"","count":1,"context":{"session":"0123456789ab","version":"0.16.0","game":"1.7.5041"},"source":"archo-monitor","schema":1,"kind":"session"}
{"timestamp":"2026-11-03 10:05:00.000","level":"INFO","message":"[Archo Monitor] settings window B","details":"","count":1,"context":{"window":{"packageId":"tester.b","folder":"B","class":"BMod","file":"Mod_B_BMod.xml","title":"B","full":true,"size":[864,664],"controls":[{"kind":"checkbox","label":"Measured","value":"True","r":[-9999,-9999,846,22]},{"kind":"checkbox","label":"Actions","value":"True","r":[239,64,24,24],"lr":[0,40,263,24]},{"kind":"checkbox","label":"Animation","value":"False","r":[239,88,24,24],"lr":[10,64,229,24]},{"kind":"label","label":"Sound","r":[10,88,229,24]},{"kind":"checkbox","label":"Below","value":"True","r":[239,120,24,24],"lr":[10,120,229,24]}]}},"source":"archo-monitor","schema":1,"kind":"settings-window"}
`)
	out := e.MustRun("mod-settings", "pkg:tester.b")
	if strings.Contains(out, "Measured") {
		t.Fatalf("a control outside the window shows:\n%s", out)
	}
	for _, want := range []string{"Actions:", "Animation: True (checkbox)", "Sound: False (checkbox)", "Below: True (checkbox)"} {
		if !strings.Contains(out, want) {
			t.Fatalf("missing %q in:\n%s", want, out)
		}
	}
}

// 16 §2.9: HugsLib's settings packs. Without Archo Monitor's HugsLib record a pack is a
// Mod's only under its package id and shows what the file stores; the record maps a pack
// under another name and adds titles and defaults, and stays after its log is gone.
func TestModSettingsHugsLib(t *testing.T) {
	t.Parallel()
	e := loadoutEnv(t)
	scanNow(t, e)
	e.MustRun("enable", "pkg:tester.b")
	e.WriteFile(filepath.Join(e.UserData, "HugsLib", "ModSettings.xml"), `<?xml version="1.0" encoding="utf-8"?>
<settings>
  <tester.a><raids>True</raids></tester.a>
  <BPack><scale>2</scale><seen>5</seen><gone>x</gone><news>True</news></BPack>
</settings>`)
	out := e.MustRun("mod-settings")
	if !strings.Contains(out, "HugsLib (tester.a)") || strings.Contains(out, "BPack") {
		t.Fatalf("before the record:\n%s", out)
	}
	if out := e.MustRun("mod-settings", "pkg:tester.a"); !strings.Contains(out, "HugsLib settings tester.a") || !strings.Contains(out, "raids: True (on/off)") {
		t.Fatalf("a pack under the package id:\n%s", out)
	}

	log := filepath.Join(e.UserData, "ArchoMonitor.log")
	session := `{"timestamp":"2026-11-03 10:00:00.000","level":"INFO","message":"[Archo Monitor] session 0123456789ab","details":"","count":1,"context":{"session":"0123456789ab","version":"0.11.0","game":"1.6.4633 rev1261"},"source":"archo-monitor","schema":1,"kind":"session"}` + "\n"
	record := `{"timestamp":"2026-11-03 10:01:00.000","level":"INFO","message":"[Archo Monitor] hugslib 1","details":"","count":1,"context":{"hugslib":[{"id":"BPack","packageId":"tester.b","folder":"B","title":"B options","full":true,"settings":[{"name":"scale","title":"Scale","value":"2","default":"1","type":"Single"},{"name":"mode","title":"Mode","description":"How B works","value":"Normal","default":"Normal","type":"BMode"},{"name":"seen","value":"5","default":"0","type":"Int32","hidden":true},{"name":"news","title":"Show all news","value":"False","default":"False","type":"Boolean","unsaved":true}]}]},"source":"archo-monitor","schema":1,"kind":"hugslib"}` + "\n"
	e.WriteFile(log, session+record)
	if out := e.MustRun("mod-settings"); !strings.Contains(out, "HugsLib: B options") {
		t.Fatalf("the record maps a pack:\n%s", out)
	}
	// the next run rotates the log away: the record stays
	e.WriteFile(filepath.Join(e.UserData, "ArchoMonitor-prev.log"), "")
	e.WriteFile(log, strings.ReplaceAll(session, "0123456789ab", "ba9876543210"))
	out = e.MustRun("mod-settings", "pkg:tester.b")
	for _, want := range []string{`HugsLib "B options" (BPack)`, "2 changed", "Scale (scale): 2  [default 1]", `Mode (mode): "Normal"  [default]`, "gone: \"x\"", "1 setting the Mod keeps out of its window not shown"} {
		if !strings.Contains(out, want) {
			t.Fatalf("missing %q in:\n%s", want, out)
		}
	}
	if strings.Contains(out, "seen") {
		t.Fatalf("a hidden setting is shown:\n%s", out)
	}
	if strings.Contains(out, "news") {
		t.Fatalf("a setting HugsLib never saves is shown:\n%s", out)
	}
}

// 16 §2.9, 02 §1: archo mod-settings set changes stored simple values after a backup; a dry
// run writes nothing; a Mod with several files names one; a running game refuses.
func TestModSettingsSet(t *testing.T) {
	t.Parallel()
	e := loadoutEnv(t)
	scanNow(t, e)
	cfg := filepath.Join(e.UserData, "Config", "Mod_1001_AMod.xml")
	const file = `<?xml version="1.0" encoding="utf-8"?>
<SettingsBlock>
  <ModSettings Class="A.Settings">
    <on>True</on>
    <scale>0.5</scale>
    <count>3</count>
    <names>
      <li>x</li>
    </names>
  </ModSettings>
</SettingsBlock>
`
	e.WriteFile(cfg, file)
	out := e.MustRun("mod-settings", "set", "pkg:tester.a", "on=off", "--dry-run")
	if !strings.Contains(out, "would change 1 value in Mod_1001_AMod.xml") || !strings.Contains(out, "on: True → False") || !strings.Contains(out, "archo mod-settings set "+strings.TrimPrefix(refOf(t, e, "A", source.Workshop), "#")+" on=off") {
		t.Fatalf("dry run:\n%s", out)
	}
	if readFile(t, cfg) != file {
		t.Fatal("the dry run wrote")
	}
	out = e.MustRun("mod-settings", "set", "pkg:tester.a", "on=off", "scale=2", "--reset", "count")
	for _, want := range []string{"changed 3 values", "scale: 0.5 → 2.0", "count: 3 → removed (the Mod uses its default)", "backup:"} {
		if !strings.Contains(out, want) {
			t.Fatalf("missing %q in:\n%s", want, out)
		}
	}
	want := strings.NewReplacer("<on>True</on>", "<on>False</on>", "<scale>0.5</scale>", "<scale>2.0</scale>", "\n    <count>3</count>", "").Replace(file)
	if got := readFile(t, cfg); got != want {
		t.Fatalf("file:\n%s\nwant\n%s", got, want)
	}
	if readFile(t, cfg+".rimarcho.bak") != file {
		t.Fatal("the backup is not the file before the change")
	}
	for _, c := range []struct {
		args []string
		want string
	}{
		{[]string{"names=y"}, "change it in the game"},
		{[]string{"other=1"}, "does not store it"},
		{[]string{"scale=1,5"}, "decimal point"},
		{[]string{"scale"}, "write <name>=<value>"},
		{nil, "nothing to change"},
	} {
		if out, code := e.Run(append([]string{"mod-settings", "set", "pkg:tester.a"}, c.args...)...); code == 0 || !strings.Contains(out, c.want) {
			t.Fatalf("%v: %d\n%s", c.args, code, out)
		}
	}
	// with a HugsLib pack too, the file is named
	e.WriteFile(filepath.Join(e.UserData, "HugsLib", "ModSettings.xml"), `<settings><tester.a><raids>True</raids></tester.a></settings>`)
	if out, code := e.Run("mod-settings", "set", "pkg:tester.a", "raids=off"); code == 0 || !strings.Contains(out, "has 2 settings files; name one: AMod, hugslib:tester.a") {
		t.Fatalf("two files: %d\n%s", code, out)
	}
	if out := e.MustRun("mod-settings", "set", "pkg:tester.a", "raids=off", "--file", "hugslib:tester.a"); !strings.Contains(out, "raids: True → False") {
		t.Fatalf("a HugsLib value:\n%s", out)
	}
	e.App.GameProbe = func(string) *app.GameRun { return &app.GameRun{PID: 9} }
	if out, code := e.Run("mod-settings", "set", "pkg:tester.a", "on=on", "--file", "AMod"); code == 0 || !strings.Contains(out, "the game is running") {
		t.Fatalf("a running game: %d\n%s", code, out)
	}
}

// A copy failure remains visible even though the list was saved and the game can start.
func TestSettingsCarryWarning(t *testing.T) {
	e := loadoutEnv(t)
	e.MustRun("env", "set", "main", "--launch", "direct")
	e.WriteMod(filepath.Join(e.SteamCMD, "1001"), testkit.Sample("tester.a", "A"))
	scanNow(t, e)
	cfg := filepath.Join(e.UserData, "Config")
	e.WriteFile(filepath.Join(cfg, "Mod_1001_AMod.xml"), "<SettingsBlock/>")
	e.MkdirAll(filepath.Join(cfg, "Mod__Archo_steamcmd_1001_AMod.xml.rimarcho-tmp", "block"))
	e.MustRun("swap", refOf(t, e, "A", source.Workshop), refOf(t, e, "A", source.SteamCMD))
	for _, what := range []string{view.ListSave, view.ListLaunch} {
		o := view.Run(e.App, what)
		if o.Refused != nil || !strings.Contains(strings.Join(o.Warnings, " "), "AMod.xml") {
			t.Errorf("%s: %+v", what, o)
		}
	}
}
