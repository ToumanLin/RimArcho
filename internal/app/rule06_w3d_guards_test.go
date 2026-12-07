package app_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/logs"
	"github.com/ToumanLin/RimArcho/internal/store"
	"github.com/ToumanLin/RimArcho/internal/testkit"
)

// rule06w3dProblems are a live log's clusters that are not informational.
func rule06w3dProblems(lv *app.LiveLog) []*app.LiveCluster {
	var out []*app.LiveCluster
	for _, c := range lv.Clusters() {
		if !logs.Informational(c.Class) {
			out = append(out, c)
		}
	}
	return out
}

// 06 §6.1: live tracking holds an incomplete last line until its newline arrives; a line
// split across two polls is one line.
func TestRule06W3DLiveHoldsIncompleteLine(t *testing.T) {
	t.Parallel()
	e := testkit.New(t)
	e.HarmonyLogFixture()
	path := filepath.Join(e.Root, "live", "Player.log")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	lv := e.App.FollowLog(path, "")
	appendFile(t, path, "RimWorld 1.6.4633 rev1261\nException in Thing: System.InvalidOperation")
	if _, err := lv.Poll(e.App); err != nil {
		t.Fatal(err)
	}
	appendFile(t, path, "Exception: boom\n  at Foo.Bar.Baz () [0x0] in <0>:0\n\n")
	if _, err := lv.Poll(e.App); err != nil {
		t.Fatal(err)
	}
	if _, err := lv.Close(e.App); err != nil {
		t.Fatal(err)
	}
	cs := rule06w3dProblems(lv)
	if len(cs) != 1 || cs[0].Report == nil || !strings.HasPrefix(cs[0].Report.First.Message, "Exception in Thing: System.InvalidOperationException: boom") {
		var got []string
		for _, c := range cs {
			got = append(got, c.Template)
		}
		t.Fatalf("a line split across polls: %q", got)
	}
}

// 06 §6.1: live tracking reads at most 8 MiB per poll; the rest comes on the next poll.
func TestRule06W3DLiveReadsAtMost8MiBPerPoll(t *testing.T) {
	t.Parallel()
	e := testkit.New(t)
	path := filepath.Join(e.Root, "live", "Player.log")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	line := strings.Repeat("x", 1023) + "\n"
	const n = 9 << 10 // 9 MiB of 1 KiB lines
	appendFile(t, path, "RimWorld 1.6.4633 rev1261\n"+strings.Repeat(line, n))
	lv := e.App.FollowLog(path, "")
	if _, err := lv.Poll(e.App); err != nil {
		t.Fatal(err)
	}
	if lv.Lines >= n {
		t.Fatalf("one poll read %d of %d lines (more than 8 MiB)", lv.Lines, n+1)
	}
	if _, err := lv.Poll(e.App); err != nil {
		t.Fatal(err)
	}
	if lv.Lines != n+1 {
		t.Fatalf("the next poll did not read the rest: %d of %d lines", lv.Lines, n+1)
	}
}

// 06 §7: a live cluster attributed before its companion entry was read is attributed again
// once the entry arrives: the files the monitor names become evidence.
func TestRule06W3DLiveReattributesWithLateCompanion(t *testing.T) {
	t.Parallel()
	e := loadoutEnv(t)
	scanNow(t, e)
	ix, _ := e.App.Index()
	var aDir string
	for _, m := range ix.Mods {
		if m.Name == "A" {
			aDir = ix.ModDir(m)
		}
	}
	root := filepath.Join(e.Root, "userdata")
	am := filepath.Join(root, "ArchoMonitor.log")
	pl := filepath.Join(root, "Player.log")
	e.WriteFile(am, sessionLine(t, "aaaaaaaaaaaa"))
	e.WriteFile(pl, unityHead+marker("aaaaaaaaaaaa", am))
	lv := e.App.FollowRun(pl, root)
	if _, err := lv.Poll(e.App); err != nil {
		t.Fatal(err)
	}
	msg := "Config error in a_Thing: has no label"
	appendFile(t, pl, msg+"\n(Filename: C:/x.cpp Line: 0)\n\nSome later message\n")
	if _, err := lv.Poll(e.App); err != nil {
		t.Fatal(err)
	}
	evidence := func() string {
		for _, c := range rule06w3dProblems(lv) {
			if c.Report != nil && strings.HasPrefix(c.Report.First.Message, "Config error") {
				var ev []string
				for _, at := range c.Report.Attr {
					ev = append(ev, at.Evidence...)
				}
				return strings.Join(ev, ";")
			}
		}
		t.Fatal("no config error cluster")
		return ""
	}
	if strings.Contains(evidence(), "ArchoMonitor.log") {
		t.Fatal("evidence from a companion entry not written yet")
	}
	file := filepath.Join(aDir, "Defs", "ThingDefs", "a.xml")
	appendFile(t, am, monitorLine(t, "", "ERROR", msg, "  at Verse.Log.Error ()", 1, 1, "11111111",
		map[string]any{"relatedModIds": []string{"tester.a"}, "relatedFiles": []string{file}, "inferredType": "DefConfigError", "roles": map[string]string{"tester.a": "xml"}, "def": "a_Thing"}))
	if _, err := lv.Poll(e.App); err != nil {
		t.Fatal(err)
	}
	if ev := evidence(); !strings.Contains(ev, "log file (ArchoMonitor.log)") {
		t.Fatalf("not attributed again with the late companion entry: %s", ev)
	}
}

// 06 §7.2: without a session marker, generation pairing: Player-prev.log pairs with the
// previous RimCrow log, never with the current one.
func TestRule06W3DPrevPairsWithPrevWithoutMarker(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	line := `{"timestamp":"2026-10-21 14:05:03.120","level":"ERROR","message":"x","count":1,"context":{}}` + "\n"
	cur, prev := filepath.Join(dir, "RimCrow_Realtime.log"), filepath.Join(dir, "RimCrow_Realtime-prev.log")
	pl := filepath.Join(dir, "Player-prev.log")
	writeLog(t, cur, line)
	writeLog(t, prev, line)
	writeLog(t, pl, unityHead)
	at := time.Now().Add(time.Second)
	for _, p := range []string{cur, prev, pl} {
		if err := os.Chtimes(p, at, at); err != nil {
			t.Fatal(err)
		}
	}
	if got := app.CompanionFor(pl); got != prev {
		t.Fatalf("Player-prev.log paired with %q, want the previous RimCrow log", got)
	}
}

// 06 §4: game identity is checked before analysis: AnalyzeLog itself refuses another game's
// log, whatever caller reaches it.
func TestRule06W3DAnalyzeLogRefusesForeign(t *testing.T) {
	t.Parallel()
	e := testkit.New(t)
	e.HarmonyLogFixture()
	cur := filepath.Join(e.UserData, "Player.log")
	e.MustRun("log")
	addSharedLogGame(t, e, "1.7.4979 rev109")
	other, _ := e.App.Store.EnvByName("other")
	if err := e.App.Store.AddLaunchRecord(&store.LaunchRecord{EnvID: other.ID, Started: e.Now().Add(-5 * time.Minute), Method: "direct"}); err != nil {
		t.Fatal(err)
	}
	foreign := "=== Waylith log ===\n2026-10-28 12:00:00.000  INFO [Verse] RimWorld 1.7.4979 rev109\n" +
		"2026-10-28 12:00:01.000 ERROR [Verse] Exception ticking ForeignPawn: System.NullReferenceException: foreign-only\n"
	writeLogAt(t, e, cur, foreign, e.Now())
	writeLogAt(t, e, filepath.Join(e.UserData, "Logs", "Player.log"), foreign, e.Now())
	if rep, err := e.App.AnalyzeLog(cur); err == nil {
		t.Fatalf("another game's log analysed: %d clusters", len(rep.Clusters))
	}
}

// 06 §4: a log of unknown owner (its header names a game folder no Game Config has) is
// attributed here without starting an analysis of its own, other game version.
func TestRule06W3DUnknownOwnerStartsNoOtherVersion(t *testing.T) {
	t.Parallel()
	e := testkit.New(t)
	e.WriteModsConfig("1.6.4633 rev1261", "ludeon.rimworld")
	e.AddEnv(false)
	e.MustRun("scan")
	elsewhere := filepath.Join(e.Root, "OtherPC", "RimWorld")
	p := filepath.Join(e.UserData, "Player.log")
	writeLogAt(t, e, p, "Mono path[0] = '"+filepath.ToSlash(filepath.Join(elsewhere, "RimWorldWin64_Data", "Managed"))+"'\nRimWorld 1.5.4409 rev1118\n", e.Now())
	var versions []string
	e.App.AnalyzeRunner = func(x *app.App, _ func(string)) error { versions = append(versions, x.GameVersion); return nil }
	st, err := e.App.Loadout()
	if err != nil {
		t.Fatal(err)
	}
	if err := e.App.EnsureAttributionAnalysis(st, p, "", nil); err != nil {
		t.Fatal(err)
	}
	for _, v := range versions {
		if v == "1.5" {
			t.Fatalf("an unknown-owner 1.5 log started a 1.5 analysis: %q", versions)
		}
	}
}

// 06 §2: in an xml-load error, the Mod that defines the def named in the Context or Full
// node is the source.
func TestRule06W3DXmlLoadContextDefiner(t *testing.T) {
	t.Parallel()
	e := testkit.New(t)
	e.WriteMod(filepath.Join(e.Game, "Mods", "X"), testkit.Mod{PackageID: "tester.x", Name: "X", Author: "Tester",
		Files: map[string]string{"Defs/ThingDefs/x.xml": `<?xml version="1.0" encoding="utf-8"?><Defs><ThingDef><defName>Rule06W3D_Thing</defName><label>x</label></ThingDef></Defs>`}})
	e.WriteModsConfig("1.6.4633 rev1261", "ludeon.rimworld", "tester.x")
	e.AddEnv(false)
	e.MustRun("scan")
	e.MustRun("analyze")
	rep, err := e.App.AnalyzeLogText("RimWorld 1.6.4633 rev1261\nXML error: <labl>x</labl> doesn't correspond to any field in type ThingDef. Context: <ThingDef><defName>Rule06W3D_Thing</defName><labl>x</labl></ThingDef>\n")
	if err != nil {
		t.Fatal(err)
	}
	for _, lc := range rep.Clusters {
		for _, at := range lc.Attr {
			if at.Role == app.RoleSource && strings.Contains(strings.Join(at.Evidence, ";"), "is the def the XML error is in") {
				return
			}
		}
	}
	var got []string
	for _, lc := range rep.Clusters {
		got = append(got, lc.Class+" "+lc.Template)
	}
	t.Fatalf("no source for the def in the Context node: %q", got)
}
