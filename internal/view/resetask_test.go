package view_test

import (
	"strings"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/testkit"
	"github.com/ToumanLin/RimArcho/internal/view"
)

// The question is the same on the editor's board, on Can it run (counted, to handle before
// launch) and in the refusal of a save or launch; it marks the list in the sidebar.
func TestResetQuestionIsAskedEverywhere(t *testing.T) {
	t.Parallel()
	e := b8Env(t)
	e.WriteModsConfig("1.6.4633 rev1261", "ludeon.rimworld")
	b, err := view.BuildBoard(e.App)
	if err != nil {
		t.Fatal(err)
	}
	r := b.Reset
	if r == nil || r.Title != "Your list kept · 2 mods" || r.Text != "The game's list changed · only Core" ||
		r.Keep.Kind != view.ActDismissConflict || r.Keep.Undo || r.Use.Kind != view.ActLoadExternal || !r.Use.Undo || r.Use.Version != 2 {
		t.Fatalf("board %+v", r)
	}
	card := func() *view.Need {
		t.Helper()
		st, err := e.App.Loadout()
		if err != nil {
			t.Fatal(err)
		}
		ps, err := e.App.Problems(false, nil)
		if err != nil {
			t.Fatal(err)
		}
		for _, it := range checkedNeeds(t, e.App, st, ps).Items {
			if strings.Contains(it.Title, "left the list") {
				t.Fatalf("the left the list card is shown too: %+v", it)
			}
			if strings.Contains(it.Title, "Your list kept") {
				return &it
			}
		}
		return nil
	}
	c := card()
	if c == nil || !c.Counted || c.Section != view.SectionBefore || len(c.Actions) != 3 ||
		c.Actions[0].Label != r.Keep.Label || c.Actions[1].Label != r.Use.Label {
		t.Fatalf("card %+v", c)
	}
	// the game may not be what emptied the list
	if strings.Contains(c.Why, "reset") || !strings.Contains(c.Why, "the game's mod menu") {
		t.Fatalf("why: %s", c.Why)
	}
	rows, err := view.PlanRows(e.App)
	if err != nil || !rows[0].Reset || rows[0].ConflictText == "" {
		t.Fatalf("rows %+v, %v", rows, err)
	}
	file := e.ReadModsConfig()
	for _, what := range []string{view.ListSave, view.ListLaunch} {
		for _, run := range []func() *view.Outcome{
			func() *view.Outcome { return view.Run(e.App, what) },
			func() *view.Outcome { return view.RunAsking(e.App, what) },
			func() *view.Outcome { return view.RunMoving(e.App, what) },
		} {
			if o := run(); o.Reset == nil || o.Reset.Use.Version != 2 || len(o.Refused) == 0 || o.Confirm != nil {
				t.Fatalf("%s: %+v", what, o)
			}
		}
	}
	if e.ReadModsConfig() != file || len(e.Launched) != 0 {
		t.Fatal("asking wrote or launched")
	}
	if p, err := view.DryRun(e.App, view.ListLaunch); err != nil || p.Apply || !strings.Contains(strings.Join(p.Lines, " "), "nothing was written") {
		t.Fatalf("preview %+v, %v", p, err)
	}
	// a list with mods again: the words fit, and nothing says what emptied it
	e.WriteModsConfig("1.6.4633 rev1261", "ludeon.rimworld", "brrainz.harmony")
	if c = card(); c == nil || !strings.Contains(c.Why, "The game's list changed · 1 mod") || strings.Contains(c.Why, "mod menu") {
		t.Fatalf("card for a list with mods %+v", c)
	}
	// keep, then launch: the kept list is in the game
	if _, err := view.Do(e.App, c.Actions[0], 0); err != nil || card() != nil {
		t.Fatalf("keep: %v, card %+v", err, card())
	}
	if b, err = view.BuildBoard(e.App); err != nil || b.Reset != nil || b.Unsaved == 0 {
		t.Fatalf("after keeping: %+v, %v", b, err)
	}
	if o := view.RunAsking(e.App, view.ListLaunch); o.Refused != nil || len(e.Launched) != 1 || !strings.Contains(e.ReadModsConfig(), "tester.needs") {
		t.Fatalf("launch %+v", o)
	}
}

// Another list's question does not stop this one; it is answered from here without switching.
func TestAnotherListsResetQuestion(t *testing.T) {
	t.Parallel()
	e := b8Env(t)
	e.MustRun("save")
	e.MustRun("plan", "new", "other", "--from", "current")
	e.MustRun("plan", "use", "other")
	e.WriteModsConfig("1.6.4633 rev1261", "ludeon.rimworld")
	it := otherQuestion(t, e)
	if it == nil || !strings.HasPrefix(it.Title, "List default: your list kept") || len(it.Actions) != 2 || !strings.Contains(it.Why, "Launching this list is not stopped") {
		t.Fatalf("card %+v", it)
	}
	if b, err := view.BuildBoard(e.App); err != nil || b.Reset != nil {
		t.Fatalf("the open list asks %+v, %v", b.Reset, err)
	}
	if _, err := view.Do(e.App, it.Actions[0], 0); err != nil || otherQuestion(t, e) != nil {
		t.Fatalf("keep: %v", err)
	}
	if o := view.Run(e.App, view.ListSave); o.Refused != nil {
		t.Fatalf("save %+v", o)
	}
}

func otherQuestion(t *testing.T, e *testkit.Env) *view.Need {
	t.Helper()
	st, err := e.App.Loadout()
	if err != nil {
		t.Fatal(err)
	}
	ps, err := e.App.Problems(false, nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, it := range checkedNeeds(t, e.App, st, ps).Items {
		if strings.Contains(it.Title, ": your list kept") { // "List default: your list kept" (GitHub #78)
			return &it
		}
	}
	return nil
}

// Listing the plans marks an open question, the open plan's or another's, without a read of
// its own: with stored reads, which never synchronize, a new change to the file stays
// unseen, the marks are still right, and the next ordinary read still reports the change.
func TestPlanRowsMarkTheQuestionWithoutSyncing(t *testing.T) {
	t.Parallel()
	e := b8Env(t)
	e.MustRun("save")
	marks := func() map[string]bool {
		t.Helper()
		rows, err := view.PlanRows(e.App)
		if err != nil {
			t.Fatal(err)
		}
		out := map[string]bool{}
		for _, r := range rows {
			out[r.Name] = r.Reset
		}
		return out
	}
	db := e.App.Store
	st, err := e.App.Loadout()
	if err != nil {
		t.Fatal(err)
	}
	seen := func() string {
		t.Helper()
		mcs, err := db.ModsConfigStateAt(st.Ix.Env.UserDataRoot)
		if err != nil {
			t.Fatal(err)
		}
		return string(mcs.Seen)
	}
	stored := func(want bool) {
		t.Helper()
		defer e.App.UseStoredWorkspace()()
		before, versions := seen(), db.VersionCount(st.Plan.ID)
		if got := marks(); got["default"] != want {
			t.Fatalf("marks %v, want default %v", got, want)
		}
		if seen() != before || db.VersionCount(st.Plan.ID) != versions {
			t.Fatal("the rows synchronized ModsConfig.xml")
		}
	}
	e.WriteModsConfig("1.6.4633 rev1261", "ludeon.rimworld")
	stored(false) // no record yet
	if now, err := e.App.Loadout(); err != nil || len(now.Notices) == 0 {
		t.Fatalf("the ordinary read lost its notice: %v", err)
	}
	stored(true)
	e.WriteModsConfig("1.6.4633 rev1261", "ludeon.rimworld", "brrainz.harmony")
	stored(true) // the new change is not read, and the question stays
	if now, err := e.App.Loadout(); err != nil || len(now.Notices) == 0 {
		t.Fatalf("the second change lost its notice: %v", err)
	}
	e.MustRun("plan", "new", "other", "--from", "current")
	e.MustRun("plan", "use", "other")
	if got := marks(); !got["default"] || got["other"] {
		t.Fatalf("marks %v", got)
	}
}
