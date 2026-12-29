package view_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/testkit"
	"github.com/ToumanLin/RimArcho/internal/view"
)

// The guide's last step makes a second Game Config with one click (16 §2.15): the same game
// folder and Mod list, and a user data folder of its own, so its Mod options, game settings
// and saves start empty. The config in use stays in use and its files stay as they were.
func TestRule16SecondConfigKeepsItsOwnOptions(t *testing.T) {
	t.Parallel()
	e := testkit.New(t)
	e.WriteModsConfig("1.6.4633", "ludeon.rimworld")
	e.AddEnv(false)
	e.MustRun("scan")
	was, err := e.App.Env()
	if err != nil {
		t.Fatal(err)
	}
	files := map[string]string{"Config/Mod_1_Foo.xml": "mine", "Config/Prefs.xml": "prefs", "Saves/Colony.rws": "save", "HugsLib/ModSettings.xml": "hugs"}
	for f, body := range files {
		e.WriteFile(filepath.Join(was.UserDataRoot, filepath.FromSlash(f)), body)
	}
	g, err := view.SecondOf(e.App)
	if err != nil || g.Config != "main" || g.List == "" || g.NewConfig != "1.6" {
		t.Fatalf("%+v %v", g, err)
	}
	plan := e.App.Store.CurrentPlanID(was.ID)
	if err := view.AddSecondConfig(e.App, g.Config); err == nil || err.Error() != view.Tf("Game Config %q already exists", g.Config) {
		t.Fatalf("taken config name: %v", err)
	}
	if err := view.AddSecondConfig(e.App, g.NewConfig); err != nil {
		t.Fatal(err)
	}
	added, err := e.App.Store.EnvByName("1.6")
	if err != nil || added == nil {
		t.Fatal(added, err)
	}
	if added.GameID != was.GameID || added.GameRoot != was.GameRoot || added.Launch != was.Launch || e.App.Store.CurrentPlanID(added.ID) != plan {
		t.Fatalf("not the same game and list: %+v, was %+v", added, was)
	}
	if added.UserDataRoot == was.UserDataRoot || e.App.Saves(added) != "own" {
		t.Fatalf("no folder of its own: %s", added.UserDataRoot)
	}
	for f, body := range files {
		if _, err := os.Stat(filepath.Join(added.UserDataRoot, filepath.FromSlash(f))); !os.IsNotExist(err) {
			t.Errorf("%s came along: %v", f, err)
		}
		if b, err := os.ReadFile(filepath.Join(was.UserDataRoot, filepath.FromSlash(f))); err != nil || string(b) != body {
			t.Errorf("%s of the config in use changed: %q %v", f, b, err)
		}
	}
	if cur, err := e.App.Store.CurrentEnv(); err != nil || cur.Name != "main" {
		t.Fatalf("config in use: %+v %v", cur, err)
	}
	// the name is taken now: another is proposed, and the same one is refused
	if g, err = view.SecondOf(e.App); err != nil || g.Config != "main" || g.NewConfig != "1.6-2" {
		t.Fatalf("again: %+v %v", g, err)
	}
	if err := view.AddSecondConfig(e.App, "1.6"); err == nil {
		t.Fatal("a taken name was accepted")
	}
}

// The guide's second list is a copy of the list in use (16 §2.15); the list in use and the
// one open in the editor stay, also when another list is open.
func TestRule16SecondListKeepsTheListInUse(t *testing.T) {
	t.Parallel()
	e := testkit.New(t)
	e.WriteModsConfig("1.6.4633", "ludeon.rimworld")
	e.AddEnv(false)
	e.MustRun("scan")
	cur, err := e.App.CurrentPlan()
	if err != nil {
		t.Fatal(err)
	}
	was, _ := e.App.Env()
	check := func(open int64) {
		t.Helper()
		if id := e.App.Store.CurrentPlanID(was.ID); id != cur.ID {
			t.Fatalf("list in use %d, want %d", id, cur.ID)
		}
		if p, err := e.App.CurrentPlan(); err != nil || p.ID != open {
			t.Fatalf("open list %+v %v, want %d", p, err, open)
		}
	}
	if err := view.AddSecondList(e.App, "Winter"); err != nil {
		t.Fatal(err)
	}
	check(cur.ID)
	empty, _, err := view.NewPlan(e.App, "Empty", "")
	if err != nil {
		t.Fatal(err)
	}
	if err := view.AddSecondList(e.App, "Summer"); err != nil {
		t.Fatal(err)
	}
	check(empty.ID)
	a, _ := e.App.Store.Workspace(cur.ID)
	for _, name := range []string{"Winter", "Summer"} {
		p, err := e.App.Store.PlanByName(name)
		if err != nil || p == nil {
			t.Fatal(name, p, err)
		}
		if b, err := e.App.Store.Workspace(p.ID); err != nil || a == nil || string(b.Entries) != string(a.Entries) {
			t.Errorf("%s is not a copy of the list in use: %v", name, err)
		}
	}
	if err := view.AddSecondList(e.App, "winter"); err == nil {
		t.Fatal("a taken name was accepted")
	}
	check(empty.ID)
}
