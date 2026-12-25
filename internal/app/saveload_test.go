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
	"github.com/ToumanLin/RimArcho/internal/view"
)

// The run's saves from its phase marks (06 §7): which it loaded, which it played last.
func TestLogRunSaves(t *testing.T) {
	t.Parallel()
	p := func(name, save string) *logs.Phase { return &logs.Phase{Name: name, Save: save} }
	r := &app.LogRun{Marks: []*logs.Phase{p("menu", ""), p("save", "Ashfall.rws"), p("play", ""), p("menu", ""), p("save", "Tundra"), p("play", ""), p("menu", "")}}
	if got := r.LoadedSaves(); len(got) != 2 || got[0] != "Ashfall.rws" || got[1] != "Tundra" {
		t.Fatalf("loaded %q", got)
	}
	if r.PlayedSave() != "Tundra" || r.LastSave() != "Tundra" {
		t.Fatalf("played %q last %q", r.PlayedSave(), r.LastSave())
	}
	r.Marks = append(r.Marks, p("new", ""), p("play", ""))
	if r.PlayedSave() != "" || r.LastSave() != "Tundra" {
		t.Fatalf("new colony: played %q last %q", r.PlayedSave(), r.LastSave())
	}
	if (*app.LogRun)(nil).LastSave() != "" || app.SaveKey("Colony1.RWS") != app.SaveKey("colony1") {
		t.Fatal("nil run or save key")
	}
}

// TestLagSaveAfterRunWithoutLoad: the save Analyse loads (19 §10) is the last loaded one;
// after a run that loaded none (the menu only, a new colony, no Archo Monitor) it is the
// Game Config's newest save, so the button stays; without any save there is none. The
// question before it says why that save and when it was saved, after a memory refresh too.
func TestLagSaveAfterRunWithoutLoad(t *testing.T) {
	t.Parallel()
	e := loadoutEnv(t)
	e.WriteFile(filepath.Join(e.Game, "Version.txt"), "1.7.5028 rev893\n")
	scanNow(t, e)
	pl, am := filepath.Join(e.UserData, "Player.log"), filepath.Join(e.UserData, "ArchoMonitor.log")
	n := 0
	want := func(what, save, from string, phases ...string) {
		t.Helper()
		n++
		id := strings.Repeat(string(rune('a'+n)), 12)
		comp, log := sessionLine(t, id), unityHead+marker(id, am)
		for _, p := range phases {
			name, sv, _ := strings.Cut(p, ":")
			comp += phaseLine(t, name, sv)
			log += "[Archo Monitor] phase " + name + "\n"
		}
		if len(phases) == 0 {
			log = unityHead
		}
		e.WriteFile(am, comp)
		e.WriteFile(pl, strings.ReplaceAll(log, "1.6.4633 rev1261", "1.7.5028 rev893"))
		ps, err := e.App.Problems(true, nil)
		if err != nil {
			t.Fatal(err)
		}
		v := view.BuildNeeds(e.App, ps.State, ps)
		if v.LagSave != save || (from == "") != (v.Lag.SaveFrom == "") || !strings.HasPrefix(v.Lag.SaveFrom, from) {
			t.Fatalf("%s: Analyse loads %q (%s), want %q (%s)", what, v.LagSave, v.Lag.SaveFrom, save, from)
		}
		if got := view.RefreshMemory(e.App, ps.State, v).Lag.SaveFrom; got != v.Lag.SaveFrom {
			t.Fatalf("%s: a memory refresh says %q, was %q", what, got, v.Lag.SaveFrom)
		}
	}
	want("no save at all", "", "", "menu")
	mods := []string{"ludeon.rimworld", "brrainz.harmony", "tester.a"}
	old, newest := e.WriteSave("Colony1.rws", testkit.SaveSpec{Mods: mods}), e.WriteSave("Colony2.rws", testkit.SaveSpec{Mods: mods})
	for p, age := range map[string]time.Duration{old: 2 * time.Hour, newest: time.Hour} {
		if err := os.Chtimes(p, e.Now().Add(-age), e.Now().Add(-age)); err != nil {
			t.Fatal(err)
		}
	}
	want("loaded the older save", "Colony1", "Loaded last · Saved ", "menu", "save:Colony1", "play")
	want("the menu only", "Colony2", "Newest save · Saved ", "menu")
	want("a new colony", "Colony2", "Newest save · Saved ", "menu", "new", "play")
	want("no Archo Monitor", "Colony2", "Newest save · Saved ")
	want("loaded a save since deleted", "Colony2", "Newest save · Saved ", "menu", "save:Deleted", "play")
}

// Can it load? has a row for errors and warnings the last load logged (12 §4.3), from
// the log's stored report only; a run that loaded two saves attributes nothing.
func TestCheckSaveLastLoad(t *testing.T) {
	t.Parallel()
	e := loadoutEnv(t)
	scanNow(t, e)
	e.WriteSave("Colony1.rws", testkit.SaveSpec{Mods: []string{"ludeon.rimworld", "brrainz.harmony", "tester.a"}})
	e.WriteSave("Other.rws", testkit.SaveSpec{Mods: []string{"ludeon.rimworld", "brrainz.harmony", "tester.a"}})
	pl, am := filepath.Join(e.UserData, "Player.log"), filepath.Join(e.UserData, "ArchoMonitor.log")
	msg := "Could not resolve cross-reference to Verse.ThingDef named Gone_Thing"
	entry := func(n, total int) string { return monitorLine(t, "", "ERROR", msg, "", n, total, "xref", nil) }
	// A texture warning begins while the game loads and repeats during the save's load:
	// it counts, but the load's first warning is the one that began there.
	tex := "Could not load Texture2D at 'Things/Example/Empty' for def 'a_Thing'"
	texEntry := func(n, total int) string {
		return monitorLine(t, "", "WARNING", tex, "", n, total, "texture", map[string]any{"relatedModIds": []string{"tester.a"}, "inferredType": "MissingTexture"})
	}
	startupError := "InvalidOperationException: synthetic startup failure"
	loadError := "NullReferenceException: synthetic save failure"
	laterError := "FormatException: synthetic later failure"
	errorEntry := func(msg string, n, total int) string {
		return monitorLine(t, "", "ERROR", msg, "", n, total, msg, nil)
	}
	// nil: only warnings; non-nil: a repeated startup error plus the given load errors.
	write := func(loadErrors []string, saves ...string) {
		comp := sessionLine(t, "bbbbbbbbbbbb") + texEntry(1, 1) + phaseLine(t, "menu", "")
		log := unityHead + marker("bbbbbbbbbbbb", am) + tex + "\n\n[Archo Monitor] phase menu\n"
		if loadErrors != nil {
			comp += errorEntry(startupError, 1, 1)
			log += startupError + "\n\n"
		}
		for i, s := range saves {
			comp += phaseLine(t, "save", s) + texEntry(1, i+2) + entry(1, i+1)
			log += "[Archo Monitor] phase save\n" + tex + "\n\n" + msg + "\n\n"
			if loadErrors != nil {
				comp += errorEntry(startupError, 1, i+2)
				log += startupError + "\n\n"
			}
			for _, msg := range loadErrors {
				comp += errorEntry(msg, 1, i+1)
				log += msg + "\n\n"
			}
			comp += phaseLine(t, "play", "")
			log += "[Archo Monitor] phase play\n"
		}
		e.WriteFile(am, comp)
		e.WriteFile(pl, log)
	}
	check := func(name string) *app.SaveCheck {
		t.Helper()
		s, _, err := e.App.FindSave(name)
		if err != nil {
			t.Fatal(err)
		}
		c, err := e.App.CheckSave(s)
		if err != nil {
			t.Fatal(err)
		}
		return c
	}
	lastLoad := func(c *app.SaveCheck) *app.SaveIssue {
		for i := range c.Issues {
			if c.Issues[i].Kind == app.IssueLastLoad {
				return &c.Issues[i]
			}
		}
		return nil
	}

	write(nil, "Colony1")
	// Not analysed yet: the stored report is all CheckSave reads, so nothing is said.
	if is := lastLoad(check("Colony1")); is != nil {
		t.Fatalf("before analysis: %+v", is)
	}
	if _, err := e.App.AnalyzeLog(pl); err != nil {
		t.Fatal(err)
	}
	is := lastLoad(check("Colony1"))
	if is == nil || is.Level != app.LevelWarning || is.Load.Errors != 0 || is.Load.Warnings != 2 || is.Load.Kinds != 2 || is.Load.Cluster != "E2" || is.Load.First != msg {
		t.Fatalf("last load: %+v", is)
	}
	if !strings.HasPrefix(is.Text, "2 warnings while loading it (2 kinds; Player.log") {
		t.Fatalf("warning text: %q", is.Text)
	}
	if len(is.Fixes) != 1 || is.Fixes[0].Action != app.FixOpenLog || is.Fixes[0].Target != pl {
		t.Fatalf("fix %+v", is.Fixes)
	}
	if c := check("Other"); lastLoad(c) != nil {
		t.Fatal("another save got the row")
	}
	// Can it run's last save: the one the run loaded, checked against the current list.
	ps, err := e.App.Problems(true, nil)
	if err != nil {
		t.Fatal(err)
	}
	c, run, err := e.App.LastLoadedSave(ps.State, ps.Logs)
	if err != nil || run == nil || c == nil || c.Save.Name != "Colony1" || c.Save.Plan == nil || c.Save.Plan.ID != ps.State.Plan.ID || lastLoad(c) == nil {
		t.Fatalf("last loaded save: %+v run %+v err %v", c, run, err)
	}
	if v := view.BuildNeeds(e.App, ps.State, ps).LastSave; v == nil || v.Name != "Colony1" || v.Level != app.LevelWarning || len(v.Lines) == 0 || !strings.HasPrefix(v.Lines[0], "Last load · 2 warnings") {
		t.Fatalf("needs last save: %+v", v)
	}

	// Errors outrank warnings even when only the warning began while loading.
	write([]string{}, "Colony1")
	if _, err := e.App.AnalyzeLog(pl); err != nil {
		t.Fatal(err)
	}
	is = lastLoad(check("Colony1"))
	if is == nil || is.Level != app.LevelError || is.Load.Errors != 1 || is.Load.Warnings != 2 || is.Load.Kinds != 3 || is.Load.First != startupError {
		t.Fatalf("repeated error: %+v", is)
	}

	// Among errors prefer one that began during the load, keeping first-occurrence order.
	write([]string{loadError, laterError}, "Colony1")
	if _, err := e.App.AnalyzeLog(pl); err != nil {
		t.Fatal(err)
	}
	is = lastLoad(check("Colony1"))
	if is == nil || is.Level != app.LevelError || is.Load.Errors != 3 || is.Load.Warnings != 2 || is.Load.Kinds != 5 || is.Load.Cluster != "E4" || is.Load.First != loadError {
		t.Fatalf("mixed last load: %+v", is)
	}
	if out := e.MustRun("saves", "show", "Colony1"); !strings.Contains(out, "3 errors and 2 warnings while loading it (5 kinds; Player.log") || !strings.Contains(out, "first: log:E4 "+loadError) {
		t.Fatalf("mixed CLI text: %s", out)
	}
	ps, err = e.App.Problems(true, nil)
	if err != nil {
		t.Fatal(err)
	}
	if v := view.BuildNeeds(e.App, ps.State, ps).LastSave; v == nil || v.Level != app.LevelError || len(v.Lines) == 0 || !strings.HasPrefix(v.Lines[0], "Last load · 3 errors · 2 warnings") {
		t.Fatalf("mixed needs last save: %+v", v)
	}

	// Two saves loaded in one run: the save phase's counts are not attributed.
	write([]string{loadError}, "Colony1.rws", "Other.rws")
	if _, err := e.App.AnalyzeLog(pl); err != nil {
		t.Fatal(err)
	}
	if is := lastLoad(check("Colony1")); is != nil {
		t.Fatalf("ambiguous run: %+v", is)
	}

	// A load made with another list says nothing about this one; with this list it does.
	st := ps.State
	for _, fp := range []string{"another list", app.ListFingerprint(st.List)} {
		if err := e.App.Store.AddLaunchRecord(&store.LaunchRecord{EnvID: st.Ix.Env.ID, PlanID: st.Plan.ID, Fingerprint: fp,
			Started: e.Now().Add(-10 * time.Minute).UTC(), Method: "direct", Command: "x"}); err != nil {
			t.Fatal(err)
		}
		write([]string{loadError}, "Colony1")
		if _, err := e.App.AnalyzeLog(pl); err != nil {
			t.Fatal(err)
		}
		is := lastLoad(check("Colony1"))
		if other := fp == "another list"; other != (is == nil) {
			t.Fatalf("launched with %q: %+v", fp, is)
		}
	}

	// A load with no errors or warnings has no row.
	e.WriteFile(am, sessionLine(t, "bbbbbbbbbbbb")+phaseLine(t, "save", "Colony1")+phaseLine(t, "play", ""))
	e.WriteFile(pl, unityHead+marker("bbbbbbbbbbbb", am)+"[Archo Monitor] phase save\n[Archo Monitor] phase play\n")
	if _, err := e.App.AnalyzeLog(pl); err != nil {
		t.Fatal(err)
	}
	if is := lastLoad(check("Colony1")); is != nil {
		t.Fatalf("clean load: %+v", is)
	}
}
