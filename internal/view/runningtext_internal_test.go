package view

import (
	"fmt"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/env"
	"github.com/ToumanLin/RimArcho/internal/testkit"
)

// A refusal that names a running game is said in the interface language, the game it names
// too, with the folder kept in its quotes (VM round 119-rest: the Chinese uninstall and pack
// launch refusals read "a game is running: installation … running, Game Config unknown (pid
// 4080); close it first"). Every refusal of the kind is covered, not only that one.
func TestRunningGameRefusalsTranslated(t *testing.T) {
	defer SetLang("en")
	root := `C:\Games\RimWorld-1.6`
	unknown := &app.RunningGame{Env: &env.Environment{Name: "1.6", GameRoot: root}, Run: &app.GameRun{PID: 4080}, UnknownEnv: true}
	started := time.Date(2026, 12, 8, 14, 5, 0, 0, time.UTC)
	known := []*app.RunningGame{
		{Env: &env.Environment{Name: "vanilla"}, Run: &app.GameRun{PID: 7}, What: app.RunWhat{Plan: "default"}},
		{Env: &env.Environment{Name: "vanilla"}, Run: &app.GameRun{PID: 7, Started: started}, What: app.RunWhat{Plan: "default", PlanWritten: true}},
		{Env: &env.Environment{Name: "vanilla"}, Run: &app.GameRun{PID: 7}, What: app.RunWhat{Pack: "big", Guess: true}},
		{Env: &env.Environment{Name: "vanilla"}, Run: &app.GameRun{PID: 7}, What: app.RunWhat{Pack: "big"}},
		{Env: &env.Environment{Name: "vanilla"}, Run: &app.GameRun{PID: 7}, What: app.RunWhat{Test: true}},
		{Env: &env.Environment{Name: "vanilla"}, Run: &app.GameRun{PID: 7}},
		{Env: &env.Environment{Name: "vanilla", UserDataRoot: `C:\a`}, Run: &app.GameRun{PID: 7}, What: app.RunWhat{UserData: `D:\other data`}},
	}
	refusals := func(g *app.RunningGame) []string {
		d := g.Describe(time.UTC)
		return []string{
			(&app.GameRunningError{Game: g, Loc: time.UTC}).Error(),
			fmt.Sprintf("%v: a game is running: %s; close it first", app.ErrUninstallBlocked, d),
			fmt.Sprintf("%v: %s; close it first (it may be reading the textures)", app.ErrGameRuns, d),
			fmt.Sprintf("%v: %s; close it first", app.ErrGameRuns, d),
			"the game is running (" + d + "): close it first; a running game keeps its settings and writes them back",
			fmt.Sprintf("%v: %s", app.ErrGameRunning, d),
		}
	}
	pidOnly := []string{
		"a game is running (pid 7); close it before changing directories",
		"the game at the new location is running (pid 7); close it before changing directories",
		"a game is running (pid 7); close it before moving directories",
		"env:vanilla's game is running (pid 7); close it before adding Mods/ links",
		"env:vanilla's game is running (pid 7); close it before removing the Game Config",
		"the game is running (pid 7): Steam would delete folders it has loaded; close it first",
	}
	for _, lang := range []string{"en", "zh", "ja", "ko", "ru"} {
		SetLang(lang)
		var all []string
		for _, g := range append([]*app.RunningGame{unknown}, known...) {
			all = append(all, refusals(g)...)
		}
		all = append(all, pidOnly...)
		for _, s := range all {
			// as the window says them: the error kind goes (refused, UninstallView)
			msg := strings.TrimPrefix(strings.TrimPrefix(s, app.ErrLaunchBlocked.Error()+": "), app.ErrUninstallBlocked.Error()+": ")
			got := Humanize(nil, msg)
			if lang == "en" {
				if got != msg {
					t.Errorf("en changed %q to %q", msg, got)
				}
				continue
			}
			for _, word := range []string{"running", "close it", "Game Config", "pid", "installation", "plan:", "pack ", "its list", "test run", "data folder", "last saved", "launch records"} {
				if strings.Contains(got, word) {
					t.Errorf("%s: %q keeps %q: %q", lang, msg, word, got)
				}
			}
			if strings.Contains(msg, root) && !strings.Contains(got, `"`+root+`"`) {
				t.Errorf("%s: the folder lost its quotes: %q", lang, got)
			}
		}
	}
	// the uninstall page itself, with a game from a folder no Game Config's data folder owns
	e := testkit.New(t)
	e.AddEnv(false)
	e.App.GameProbe = func(string) *app.GameRun {
		return &app.GameRun{PID: 4080, ArgsKnown: true, SaveData: filepath.Join(e.Root, "elsewhere")}
	}
	plan, err := e.App.PlanUninstall(UninstallChoice{}.Options())
	if err != nil {
		t.Fatal(err)
	}
	SetLang("zh")
	pg := UninstallView(plan, false)
	if want := Tf(`installation "%s" running, Game Config unknown (pid %s)`, e.Game, "4080"); !strings.Contains(pg.Blocked, want) || strings.Contains(pg.Blocked, "close it") {
		t.Fatalf("uninstall refusal %q, want it to hold %q", pg.Blocked, want)
	}
}

// The log page's refusal of another Game Config's log is said in the interface language, the
// config or folder it names kept (pre-release VM round 2026-12-23: English in the Chinese
// window).
func TestForeignLogRefusalTranslated(t *testing.T) {
	defer SetLang("en")
	for _, lang := range []string{"zh", "zh-TW", "ja", "ko", "ru"} {
		SetLang(lang)
		for _, c := range []struct{ msg, data string }{
			{"log belongs to Game Config sib or main", "sib or main"},
			{`log belongs to the game in C:\Games\RimWorld 1.7, on a data folder no Game Config uses`, `C:\Games\RimWorld 1.7`},
			{"log belongs to another Game Config", ""},
		} {
			if got := Humanize(nil, "error: "+c.msg); strings.Contains(got, "belongs") || !strings.Contains(got, c.data) {
				t.Errorf("%s: %q", lang, got)
			}
		}
	}
}

// While a test run in another process holds the list, the window says so in the interface
// language, without the lock's name or the process number (VM round 13: the Chinese status line
// read "busy: a test run of plan:bad16 …").
func TestBusyTextTranslated(t *testing.T) {
	defer SetLang("en")
	SetLang("ru")
	run := &app.LockHolder{Task: "a test run of plan:my list (Game Config 1.6 (old))", PID: 7, Started: time.Date(2026, 12, 23, 18, 5, 0, 0, time.Local)}
	open := (&app.ErrBusy{Holder: run}).Error()
	limited := *run
	limited.Until = run.Started.Add(11 * time.Minute)
	for _, s := range []string{(&app.ErrBusy{}).Error(), open, (&app.ErrBusy{Holder: &limited}).Error()} {
		got, ok := BusyText(s)
		if !ok || strings.Contains(got, "busy") || strings.Contains(got, "lock") || got == s || Text(s) != got {
			t.Errorf("%q: %q", s, got)
		}
	}
	if got, _ := BusyText((&app.ErrBusy{Holder: &limited}).Error()); !strings.Contains(got, "my list (") || !strings.Contains(got, "1.6 (old))") || !strings.Contains(got, "18:16.") {
		t.Errorf("list, Game Config or end lost: %q", got)
	}
}
