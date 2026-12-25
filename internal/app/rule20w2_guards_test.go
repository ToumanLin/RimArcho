package app_test

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/store"
	"github.com/ToumanLin/RimArcho/internal/testkit"
)

// rule20NoGame is a test game start that fails at once: the run prepares everything and
// reports, but no game runs.
func rule20NoGame(*exec.Cmd) error { return errors.New("no game in a test") }

// rule20Exists reports whether path exists (a link counts).
func rule20Exists(path string) bool {
	_, err := os.Lstat(path)
	return err == nil
}

// 20 §2: before Mods/ changes, a plan write recovers the interrupted test journal of every
// environment on that Mods path, a removed environment's included; a preview (dry run)
// refuses and writes nothing.
func TestRule20RemovedEnvJournalRecoveredPreviewRefuses(t *testing.T) {
	t.Parallel()
	e := loadoutEnv(t)
	scanNow(t, e)
	mods := filepath.Join(e.Game, "Mods")
	aside := filepath.Join(e.Game, "_ArchoTestHidden", "restored")
	e.WriteFile(filepath.Join(aside, "marker"), "restore")
	rec, _ := json.Marshal(map[string]any{"mods": mods, "links": []any{}, "hidden": []map[string]string{{"name": "restored", "to": aside}}})
	journal := filepath.Join(e.Home, "tests", "a-removed-environment", "links.json")
	e.WriteFile(journal, string(rec))
	if _, err := e.App.Save(true); err == nil || !strings.Contains(err.Error(), "needs recovery") {
		t.Fatalf("preview: %v", err)
	}
	if !rule20Exists(journal) || !rule20Exists(filepath.Join(aside, "marker")) || rule20Exists(filepath.Join(mods, "restored")) {
		t.Fatal("the preview recovered the journal")
	}
	if _, err := e.App.Save(false); err != nil {
		t.Fatal(err)
	}
	if !rule20Exists(filepath.Join(mods, "restored", "marker")) || rule20Exists(journal) {
		t.Fatal("the removed environment's journal was not recovered")
	}
}

// 20 §2: only an unfinished link operation in the ledger (mods.link-recovery) stops a test
// run: status links-blocked with that link, no test data created, Mods/ unchanged and no
// game launched.
func TestRule20LinkRecoveryBlocksTheRun(t *testing.T) {
	t.Parallel()
	e := testRunEnv(t)
	extra := filepath.Join(e.Root, "extra")
	e.WriteMod(filepath.Join(extra, "Pinned"), testkit.Sample("test.pinned", "Pinned"))
	e.MustRun("folder", "add", "extra", extra)
	e.MustRun("scan")
	e.MustRun("enable", "pkg:test.pinned")
	mods := mustReal(t, filepath.Join(e.Game, "Mods"))
	if err := e.App.Store.RecordLinkIntent([]store.ManagedLink{{Operation: "unfinished", Mods: mods, Name: "_Archo_pending", Kind: "junction", Target: filepath.Join(extra, "away")}}); err != nil {
		t.Fatal(err)
	}
	before, _ := os.ReadDir(mods)
	started := false
	e.App.TestGameStart = func(*exec.Cmd) error { started = true; return errors.New("no game") }
	r, err := e.App.TestRun(context.Background(), app.TestRunOptions{Timeout: time.Second, Settle: time.Millisecond})
	if err != nil || r == nil || r.Status != "links-blocked" || len(r.Links) != 1 || r.Links[0].Code != app.CodeLinkRecovery {
		t.Fatalf("report %+v, %v", r, err)
	}
	st, _ := e.App.Loadout()
	if started || rule20Exists(filepath.Join(e.Home, "tests", st.Ix.Env.ID, "userdata")) {
		t.Fatalf("started %v, or test data created", started)
	}
	if after, _ := os.ReadDir(mods); len(after) != len(before) {
		t.Fatalf("Mods/ changed: %d entries, was %d", len(after), len(before))
	}
}

// 20 §2 "Saves and ticks": --save takes a saves list reference, a save name or a .rws path
// (here one outside the saves folder).
func TestRule20SaveRunReferenceForms(t *testing.T) {
	t.Parallel()
	e := playEnv(t)
	e.App.TestGameStart = rule20NoGame
	mods := []string{"ludeon.rimworld", "test.played"}
	inList := e.WriteSave("Colony.rws", testkit.SaveSpec{Mods: mods})
	elsewhere := filepath.Join(e.Root, "elsewhere", "Loose.rws")
	e.WriteFile(elsewhere, testkit.SaveXML(testkit.SaveSpec{Mods: mods}))
	l, err := e.App.ListSaves()
	if err != nil {
		t.Fatal(err)
	}
	ref := ""
	for _, s := range l.Saves() {
		if s.Path == inList {
			ref = s.Ref
		}
	}
	if ref == "" || ref == "Colony" {
		t.Fatalf("save reference %q", ref)
	}
	for ref, want := range map[string]string{ref: inList, "Colony": inList, elsewhere: elsewhere} {
		r, _ := e.App.TestRun(context.Background(), app.TestRunOptions{Save: ref, Timeout: time.Second, Settle: time.Millisecond})
		if r == nil || r.Save == nil || !strings.EqualFold(mustReal(t, r.Save.Path), mustReal(t, want)) {
			t.Errorf("%s: report %+v", ref, r)
		}
	}
}

// A save name that several Game Configs have (Autosave-1) means the current one's: only its
// game lists that save.
func TestSaveRunSameNameInOtherConfig(t *testing.T) {
	t.Parallel()
	e := playEnv(t)
	e.App.TestGameStart = rule20NoGame
	spec := testkit.SaveSpec{Mods: []string{"ludeon.rimworld", "test.played"}}
	own := e.WriteSave("Autosave-1.rws", spec)
	e.MustRun("env", "add", "sibling", "--game", e.Game, "--saves", "own")
	envs, err := e.App.Store.Envs()
	if err != nil {
		t.Fatal(err)
	}
	for _, o := range envs {
		if o.Name == "sibling" {
			e.WriteFile(filepath.Join(o.UserDataRoot, "Saves", "Autosave-1.rws"), testkit.SaveXML(spec))
		}
	}
	if _, _, err := e.App.FindSave("Autosave-1"); err == nil {
		t.Fatal("the name is not in both configs")
	}
	r, err := e.App.TestRun(context.Background(), app.TestRunOptions{Save: "Autosave-1", Timeout: time.Second, Settle: time.Millisecond})
	if r == nil || r.Save == nil || !strings.EqualFold(mustReal(t, r.Save.Path), mustReal(t, own)) {
		t.Fatalf("report %+v, %v", r, err)
	}
}

// 20 §2 "Refusal": a save run is refused while the save is being written; the save's Mods
// are compared with the plan's without case and _steam, official content included.
func TestRule20SaveRunWritingAndModComparison(t *testing.T) {
	t.Parallel()
	e := playEnv(t)
	e.App.TestGameStart = rule20NoGame
	e.WriteSave("Fresh.rws", testkit.SaveSpec{Mods: []string{"ludeon.rimworld", "test.played"}, ModTime: e.Now()})
	e.WriteSave("Cased.rws", testkit.SaveSpec{Mods: []string{"Ludeon.RimWorld", "TEST.Played_steam"}})
	e.WriteSave("Royal.rws", testkit.SaveSpec{Mods: []string{"ludeon.rimworld", "ludeon.rimworld.royalty", "test.played"}})
	if _, err := e.App.TestRun(context.Background(), app.TestRunOptions{Save: "Fresh"}); err == nil || !strings.Contains(err.Error(), "is being written") {
		t.Errorf("a save being written: %v", err)
	}
	if r, err := e.App.TestRun(context.Background(), app.TestRunOptions{Save: "Cased", Timeout: time.Second, Settle: time.Millisecond}); r == nil || r.Save == nil {
		t.Errorf("packageIds compared with case or _steam: %+v %v", r, err)
	}
	if _, err := e.App.TestRun(context.Background(), app.TestRunOptions{Save: "Royal"}); err == nil || !strings.Contains(err.Error(), "ludeon.rimworld.royalty") {
		t.Errorf("official content the plan lacks: %v", err)
	}
}

// rule20ClashEnv is a test run fixture whose plan links Clash from an extra folder while
// Mods/ClashCopy has its packageId, so the run moves ClashCopy aside.
func rule20ClashEnv(t *testing.T) *testkit.Env {
	t.Helper()
	e := testRunEnv(t)
	extra := filepath.Join(e.Root, "extra")
	e.WriteMod(filepath.Join(extra, "Clash"), testkit.Sample("test.clash", "Clash"))
	e.MustRun("folder", "add", "extra", extra)
	e.MustRun("scan")
	e.MustRun("enable", "pkg:test.clash")
	e.WriteMod(filepath.Join(e.Game, "Mods", "ClashCopy"), testkit.Sample("test.clash", "Clash copy"))
	return e
}

// 20 §2 "Game-invisible Mods": an entry moved aside whose name _ArchoTestHidden already
// holds gets -2 (then -3, …), and comes back under its own name.
func TestRule20HiddenNameSuffix(t *testing.T) {
	t.Parallel()
	e := rule20ClashEnv(t)
	aside := filepath.Join(e.Game, "_ArchoTestHidden")
	e.WriteFile(filepath.Join(aside, "ClashCopy", "stray"), "not this run's")
	start := fakeTestGame(t, "menu", "")
	var during []string
	e.App.TestGameStart = func(cmd *exec.Cmd) error {
		ents, _ := os.ReadDir(aside)
		for _, d := range ents {
			during = append(during, d.Name())
		}
		return start(cmd)
	}
	r, err := e.App.TestRun(context.Background(), app.TestRunOptions{Timeout: 5 * time.Second, Settle: time.Millisecond})
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(during, []string{"ClashCopy", "ClashCopy-2"}) || !slices.Equal(r.Hidden, []string{"ClashCopy"}) {
		t.Fatalf("aside during the run %v, hidden %v", during, r.Hidden)
	}
	if !rule20Exists(filepath.Join(e.Game, "Mods", "ClashCopy", "About", "About.xml")) || !rule20Exists(filepath.Join(aside, "ClashCopy", "stray")) {
		t.Fatal("ClashCopy not back, or the stray folder touched")
	}
}

// 20 §2 "Game-invisible Mods": a Mods/ entry with the link's name but another packageId keeps
// the Mod out: missing, with the reason.
func TestRule20LinkNameTakenKeepsModOut(t *testing.T) {
	t.Parallel()
	e := testRunEnv(t)
	extra := filepath.Join(e.Root, "extra")
	e.WriteMod(filepath.Join(extra, "Pinned"), testkit.Sample("test.pinned", "Pinned"))
	e.MustRun("folder", "add", "extra", extra)
	e.MustRun("scan")
	e.MustRun("enable", "pkg:test.pinned")
	st, err := e.App.Loadout()
	if err != nil {
		t.Fatal(err)
	}
	var m *store.Mod
	for _, x := range st.Ix.ByID {
		if x.PackageID == "test.pinned" {
			m = x
		}
	}
	if m == nil {
		t.Fatal("no test.pinned")
	}
	e.WriteMod(filepath.Join(e.Game, "Mods", app.DeployName(m)), testkit.Sample("test.other", "Other"))
	e.MustRun("scan")
	e.App.TestGameStart = rule20NoGame
	r, _ := e.App.TestRun(context.Background(), app.TestRunOptions{Timeout: time.Second, Settle: time.Millisecond})
	if r == nil || len(r.Linked) != 0 || len(r.Missing) != 1 || r.Missing[0].PackageID != "test.pinned" || !strings.Contains(r.Missing[0].Reason, "is not this copy") {
		t.Fatalf("report %+v", r)
	}
}

// 20 §2 "Consequences": in fixed, a failed def file's consequences are listed only through
// their root, with its count; player_log.fixed counts every cluster.
func TestRule20FixedListsTheRootOfConsequences(t *testing.T) {
	t.Parallel()
	e := conseqEnv(t)
	e.App.GameProbe = func(string) *app.GameRun { return nil }
	writePlayerLog(e, conseqLog)
	r := testRunWith(t, e, "menu", "")
	if r.PlayerLog == nil || r.PlayerLog.Fixed != 6 || len(r.Fixed) != 2 || r.Fixed[0].Consequences != 4 || r.Fixed[1].Consequences != 0 {
		t.Fatalf("player log %+v, fixed %+v", r.PlayerLog, r.Fixed)
	}
}

// 20 §2 "Report": ticks_estimated of a map run without ticks is at most map_seconds × 60; a
// menu run has none.
func TestRule20TicksEstimated(t *testing.T) {
	t.Parallel()
	e := testRunEnv(t)
	e.App.TestGameStart = fakeTestGame(t, "idle", "Initializing new game with mods:\n  - ludeon.rimworld\n\n")
	r, _ := e.App.TestRun(context.Background(), app.TestRunOptions{Map: true, Timeout: 1500 * time.Millisecond, Settle: time.Millisecond})
	if r == nil || r.TicksEstimated <= 0 || r.TicksEstimated != int(r.MapSeconds*60) || r.TicksReached != 0 {
		t.Fatalf("report %+v", r)
	}
	e.App.TestGameStart = fakeTestGame(t, "menu", "")
	if r, _ := e.App.TestRun(context.Background(), app.TestRunOptions{Timeout: 5 * time.Second, Settle: time.Millisecond}); r == nil || r.TicksEstimated != 0 {
		t.Fatalf("menu run %+v", r)
	}
}

// 20 §2 "Comparison with the player's log": fixed counts the player's non-informational
// clusters this run lacks, preference errors excluded.
func TestRule20FixedExcludesPreferencesAndInfo(t *testing.T) {
	t.Parallel()
	e := testRunEnv(t)
	writePlayerLog(e, "XML error: <badPref>1</badPref> doesn't correspond to any field in type PrefsData. Context: <PrefsData><badPref>1</badPref></PrefsData>\n\n"+
		"[Some Mod] hello from a mod\n\n"+comparisonLog("Gone"))
	r := testRunWith(t, e, "menu", "")
	if r.PlayerLog == nil || r.PlayerLog.Fixed != 1 || len(r.Fixed) != 1 || !strings.Contains(r.Fixed[0].Message, "Gone") {
		t.Fatalf("player log %+v, fixed %+v", r.PlayerLog, r.Fixed)
	}
}
