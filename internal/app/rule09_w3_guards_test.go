package app_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/finding"
	"github.com/ToumanLin/RimArcho/internal/source"
	"github.com/ToumanLin/RimArcho/internal/testkit"
)

// 09 §1: a launch records a snapshot of the installation, the data root and the Game
// Config's name, with the method and the command line it ran.
func TestRule09LaunchRecordSnapshot(t *testing.T) {
	t.Parallel()
	e := loadoutEnv(t)
	scanNow(t, e)
	e.MustRun("env", "set", "main", "--launch", "direct")
	e.MustRun("launch")
	en, err := e.App.Env()
	if err != nil {
		t.Fatal(err)
	}
	ls := launches(t, e)
	if len(ls) != 1 {
		t.Fatalf("launch records: %d", len(ls))
	}
	r := ls[0]
	if r.EnvID != en.ID || r.EnvName != "main" || r.GameID != en.GameID || r.UserDataRoot != en.UserDataRoot || r.UserDataRoot == "" {
		t.Fatalf("snapshot %+v, env %+v", r, en)
	}
	if r.Method != "direct" || !strings.Contains(r.Command, "RimWorldWin64.exe") || r.Started.IsZero() {
		t.Fatalf("method %q command %q started %v", r.Method, r.Command, r.Started)
	}
}

// 09 §2 steps 3-4, 09 §3: a save's link plan removes before it creates, so a stale link
// under the name of a link the list needs is replaced in one save.
func TestRule09LinkPlanRemovesBeforeCreating(t *testing.T) {
	t.Parallel()
	e := loadoutEnv(t)
	cmdDir := filepath.Join(e.SteamCMD, "8888")
	e.WriteMod(cmdDir, testkit.Sample("tester.cmd", "CmdOnly"))
	scanNow(t, e)
	e.MustRun("enable", refOf(t, e, "CmdOnly", ""))
	link := filepath.Join(e.Game, "Mods", "_Archo_steamcmd_8888")
	stale := filepath.Join(e.Root, "stale-target")
	e.WriteFile(filepath.Join(stale, "readme.txt"), "not a Mod")
	e.Junction(link, stale)
	if out, code := e.Run("save"); code != 0 {
		t.Fatalf("save over a stale link of the same name: exit %d\n%s", code, out)
	}
	if !source.IsLink(link) {
		t.Fatal("no link after the save")
	}
	if got, want := mustReal(t, link), mustReal(t, cmdDir); !strings.EqualFold(got, want) {
		t.Fatalf("link -> %s, want %s", got, want)
	}
}

// 09 §3: other tools' links in Mods/ are never managed: a save and a launch leave them
// where they are.
func TestRule09WriteLeavesOtherToolsLinks(t *testing.T) {
	t.Parallel()
	e := loadoutEnv(t)
	scanNow(t, e)
	e.MustRun("env", "set", "main", "--launch", "direct")
	target := filepath.Join(e.Root, "OtherTool", "Kept")
	e.WriteMod(target, testkit.Sample("tester.other", "OtherToolMod"))
	link := filepath.Join(e.Game, "Mods", "_Link_9999")
	e.Junction(link, target)
	e.MustRun("save")
	e.MustRun("launch")
	if !source.IsLink(link) {
		t.Fatal("another tool's link was taken out of Mods/")
	}
	if got, want := mustReal(t, link), mustReal(t, target); !strings.EqualFold(got, want) {
		t.Fatalf("link -> %s, want %s", got, want)
	}
}

// 09 §2: the notices before a launch leave out problems that come from a game log; only
// the list's own problems of the LaunchChecks codes are listed.
func TestRule09LaunchChecksSkipLogProblems(t *testing.T) {
	t.Parallel()
	fromLog := &app.Problem{Finding: &finding.Finding{Code: app.CodeCoreMissing, Severity: finding.Error}, Log: &app.LogRun{}}
	ofList := &app.Problem{Finding: &finding.Finding{Code: app.CodeCoreMissing, Severity: finding.Error}}
	ws := app.LaunchWarningsOf(&app.ProblemSet{List: []*app.Problem{fromLog, ofList}})
	if len(ws) != 1 || len(ws[0].Problems) != 1 || ws[0].Problems[0] != ofList {
		t.Fatalf("launch warnings %+v", ws)
	}
	if ws := app.LaunchWarningsOf(&app.ProblemSet{List: []*app.Problem{fromLog}}); len(ws) != 0 {
		t.Fatalf("a log problem alone was listed: %+v", ws)
	}
}

// 09 §2: when the stored analysis no longer matches the list, the launch preview adds a
// checks: line saying the def and patch layers are stale.
func TestRule09LaunchPreviewSaysStaleAnalysis(t *testing.T) {
	t.Parallel()
	e := loadoutEnv(t)
	scanNow(t, e)
	e.MustRun("env", "set", "main", "--launch", "direct")
	e.MustRun("analyze")
	if out := e.MustRun("launch", "--dry-run"); strings.Contains(out, "stale analysis") {
		t.Fatalf("fresh analysis called stale:\n%s", out)
	}
	e.MustRun("enable", refOf(t, e, "B", ""))
	if out := e.MustRun("launch", "--dry-run"); !strings.Contains(out, "checks: the def and patch layers are from a stale analysis") {
		t.Fatalf("no stale checks: line:\n%s", out)
	}
}

// 09 §3 "Broken links before a start": a save while the game runs takes no broken link
// out of Mods/; it still saves and says what the next start will do.
func TestRule09SaveWhileRunningWarnsAboutBrokenLinks(t *testing.T) {
	t.Parallel()
	b := brokenLinksEnv(t)
	// (an _Archo_ link the list does not use is the save's own to remove, which a running
	// game refuses: planLinks; only the broken links' own handling is checked here)
	if err := source.RemoveLink(b.unowned); err != nil {
		t.Fatal(err)
	}
	b.e.App.GameProbe = func(string) *app.GameRun { return &app.GameRun{PID: 42} }
	out, code := b.e.Run("save")
	if code != 0 || !strings.Contains(out, "takes it out of Mods/ first") {
		t.Fatalf("save while the game runs: exit %d\n%s", code, out)
	}
	if !source.IsLink(b.owned) || !source.IsLink(b.theirs) {
		t.Fatal("a link was taken out while the game runs")
	}
}

// 09 §3: the first link into a game without Mods/ creates only Mods/, and only inside a
// game folder that exists.
func TestRule09ModsFolderOnlyInsideExistingGame(t *testing.T) {
	t.Parallel()
	game := filepath.Join(t.TempDir(), "NoGame")
	mods := filepath.Join(game, "Mods")
	if err := app.EnsureModsDir(mods); err == nil {
		t.Fatal("Mods/ made without a game folder")
	}
	if _, err := os.Stat(game); !os.IsNotExist(err) {
		t.Fatalf("the game folder was created: %v", err)
	}
	if err := os.Mkdir(game, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := app.EnsureModsDir(mods); err != nil {
		t.Fatal(err)
	}
	if fi, err := os.Stat(mods); err != nil || !fi.IsDir() {
		t.Fatalf("Mods/ not created: %v", err)
	}
}

// 09 §3: InspectGameLinks reads the Mods/ folder of every local source too, not only the
// registered games' folders.
func TestRule09LinkCheckReadsLocalSourceMods(t *testing.T) {
	t.Parallel()
	e, _, _ := linkHealthEnv(t)
	mods := filepath.Join(e.Root, "Unregistered", "RimWorld", "Mods")
	e.MkdirAll(mods)
	if err := e.App.Store.InsertSource(&source.Source{ID: e.App.NewID(), EnvID: "rule09-none", Kind: source.Local, Label: "local-w3", Root: mods, Status: source.StatusOK}); err != nil {
		t.Fatal(err)
	}
	e.Junction(filepath.Join(mods, "_Archo_rule09_gone"), filepath.Join(e.Root, "gone"))
	all, err := e.App.InspectGameLinks()
	if err != nil {
		t.Fatal(err)
	}
	for _, l := range all {
		if filepath.Base(l.Path) == "_Archo_rule09_gone" && l.Code == app.CodeLinkDangling {
			return
		}
	}
	t.Fatalf("the local source's broken link was not inspected: %+v", all)
}
