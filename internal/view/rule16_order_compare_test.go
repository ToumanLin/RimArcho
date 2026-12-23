package view_test

import (
	"fmt"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/loadout"
	"github.com/ToumanLin/RimArcho/internal/store"
	"github.com/ToumanLin/RimArcho/internal/testkit"
	"github.com/ToumanLin/RimArcho/internal/view"
)

// orderHome: Core, then B and D each before the Mod they load after (A, C): a sort moves
// two Mods.
func orderHome(t *testing.T) *testkit.Env {
	t.Helper()
	view.SetLang("en")
	e := testkit.New(t)
	after := func(pkg, name, other string) testkit.Mod {
		m := testkit.Sample(pkg, name)
		m.Files = map[string]string{"About/About.xml": strings.Replace(m.AboutXML(), "</ModMetaData>",
			"  <loadAfter><li>"+other+"</li></loadAfter>\n</ModMetaData>", 1)}
		return m
	}
	e.AddWorkshop("2001", testkit.Sample("tester.a", "Alpha"))
	e.AddWorkshop("2002", after("tester.b", "Bravo", "tester.a"))
	e.AddWorkshop("2003", testkit.Sample("tester.c", "Charlie"))
	e.AddWorkshop("2004", after("tester.d", "Delta", "tester.c"))
	e.WriteModsConfig("1.6.4633 rev1261", "ludeon.rimworld", "tester.b", "tester.a", "tester.d", "tester.c")
	e.AddEnv(false)
	e.MustRun("scan")
	return e
}

func rowKeys(rows []view.OrderRow) string {
	var ks []string
	for _, r := range rows {
		ks = append(ks, strings.TrimPrefix(r.Key, "tester."))
	}
	return strings.Join(ks, " ")
}

func listKeys(t *testing.T, a *app.App) string {
	t.Helper()
	st, err := a.Loadout()
	if err != nil {
		t.Fatal(err)
	}
	var ks []string
	for _, e := range st.List {
		ks = append(ks, strings.TrimPrefix(st.OrderKey(e), "tester."))
	}
	return strings.Join(ks, " ")
}

// TestRule16SortChangesSnapshot (GitHub #82, 16 §2.18 "Order comparison"): a sort that
// moves Mods keeps the list before it; its outcome says how many moved, and View changes
// sets the list before the sort (left) beside the list after it (right), with Undo while
// the list is still as the sort left it.
func TestRule16SortChangesSnapshot(t *testing.T) {
	t.Parallel()
	e := orderHome(t)
	before := listKeys(t, e.App)
	o := view.Run(e.App, view.ListSort)
	if o.Refused != nil || !o.Undo || o.Moved != 2 || o.Sorted == nil || !strings.Contains(o.Text, "2 moved") {
		t.Fatalf("sort outcome: %+v", o)
	}
	c, err := view.SortChanges(e.App, o.Sorted)
	if err != nil {
		t.Fatal(err)
	}
	if rowKeys(c.Left) != before || rowKeys(c.Right) != listKeys(t, e.App) || rowKeys(c.Left) == rowKeys(c.Right) {
		t.Fatalf("before | after: %q | %q (list %q)", rowKeys(c.Left), rowKeys(c.Right), listKeys(t, e.App))
	}
	if c.Kind != "sort" || c.LeftName != "Before sort" || c.RightName != "After sort" || !c.Undo {
		t.Fatalf("comparison: %+v", c)
	}
	// an edit after the sort: the comparison stays, Undo does not
	e.MustRun("move", "pkg:tester.c", "--to", "2")
	if c, _ = view.SortChanges(e.App, o.Sorted); c == nil || c.Undo {
		t.Fatalf("after an edit: %+v", c)
	}
}

// TestRule16SortNothingMoved (GitHub #82, 16 §2.18): a sort that changes nothing says so, offers no
// undo and keeps no snapshot: there is nothing to view. Also when a note follows the line
// (Archo Monitor could not be added): undo would take back an earlier edit.
func TestRule16SortNothingMoved(t *testing.T) {
	t.Parallel()
	e := orderHome(t)
	view.Run(e.App, view.ListSort)
	o := view.Run(e.App, view.ListSort)
	if o.Text != "Order already correct" || o.Undo || o.Moved != 0 || o.Sorted != nil {
		t.Fatalf("second sort: %+v", o)
	}
	e.AddWorkshop("9999", testkit.Mod{PackageID: app.MonitorPackage, Name: "Archo Monitor"})
	e.MustRun("scan")
	e.MustRun("config", "set", "monitor.default", "on")
	view.Run(e.App, view.ListSort)
	if o = view.Run(e.App, view.ListSort); !strings.HasPrefix(o.Text, "Order already correct  Archo Monitor not added") || o.Undo || o.Sorted != nil {
		t.Fatalf("with a note: %+v", o)
	}
	if _, err := view.SortChanges(e.App, nil); err == nil {
		t.Fatal("no sort, nothing to show")
	}
}

// TestRule16UndoSortRestoresOrder (GitHub #82, 16 §2.18): View changes' Undo puts the list back as it
// was before the sort, nothing else; once the list was edited after the sort it refuses
// and changes nothing (undo then goes step by step in History).
func TestRule16UndoSortRestoresOrder(t *testing.T) {
	t.Parallel()
	e := orderHome(t)
	before := listKeys(t, e.App)
	o := view.Run(e.App, view.ListSort)
	sorted := listKeys(t, e.App)
	if txt, err := view.UndoSort(e.App, o.Sorted); err != nil || txt != "Sort undone" {
		t.Fatalf("undo: %q %v", txt, err)
	}
	if got := listKeys(t, e.App); got != before {
		t.Fatalf("after undo %q, want %q", got, before)
	}
	// sorted again, then edited: Undo refuses and the list stays
	o = view.Run(e.App, view.ListSort)
	if listKeys(t, e.App) != sorted {
		t.Fatalf("sorted again: %q", listKeys(t, e.App))
	}
	e.MustRun("move", "pkg:tester.c", "--to", "2")
	edited := listKeys(t, e.App)
	if _, err := view.UndoSort(e.App, o.Sorted); err == nil || !strings.Contains(err.Error(), "History") {
		t.Fatalf("undo after an edit: %v", err)
	}
	if listKeys(t, e.App) != edited {
		t.Fatalf("a refused undo changed the list: %q", listKeys(t, e.App))
	}
}

// TestRule16UseThisOrderUndoableNotSaved (GitHub #82, #94, 16 §2.18): Compare… sets the open
// list beside its saved version, an older version or another list; Use this order takes the
// other side into the open list as one undo step and writes nothing: no new version, the
// game's ModsConfig.xml untouched. A saved version comes back whole, its Mods with its order
// (#94: a Mod disabled since the save left the button at "Same order"). Another list gives
// only its order: a Mod only the open list has stays after the Mod it followed; one only the
// other list has is not added.
func TestRule16UseThisOrderUndoableNotSaved(t *testing.T) {
	t.Parallel()
	e := orderHome(t)
	view.Run(e.App, view.ListSort)
	e.MustRun("save")
	saved := listKeys(t, e.App)
	st, _ := e.App.Loadout()
	versions := e.App.Store.VersionCount(st.Plan.ID)
	config := e.ReadModsConfig()

	m, err := view.CompareChoices(e.App)
	if err != nil || m.Saved == nil || m.Saved.Kind != app.CompareSaved {
		t.Fatalf("choices: %+v %v", m, err)
	}
	e.MustRun("move", "pkg:tester.a", "--to", "5")
	edited := listKeys(t, e.App)
	c, err := view.CompareOrder(e.App, m.Saved.Kind, m.Saved.Ref)
	if err != nil || rowKeys(c.Left) != edited || rowKeys(c.Right) != saved || c.RightName != "Saved · v"+strconv.Itoa(versions) {
		t.Fatalf("compare vs saved: %+v %v", c, err)
	}
	r, err := view.UseOrder(e.App, c.Kind, c.Ref)
	if err != nil || !r.Undo || !strings.Contains(r.Text, "1 moved") {
		t.Fatalf("use: %+v %v", r, err)
	}
	if got := listKeys(t, e.App); got != saved {
		t.Fatalf("after use %q, want %q", got, saved)
	}
	if e.App.Store.VersionCount(st.Plan.ID) != versions || e.ReadModsConfig() != config {
		t.Fatal("Use this order saved")
	}
	if _, err := view.UndoRedo(e.App, false); err != nil {
		t.Fatal(err)
	}
	if got := listKeys(t, e.App); got != edited {
		t.Fatalf("after undo %q, want %q", got, edited)
	}

	// a Mod disabled since the save, and one moved: the saved version comes back whole
	e.MustRun("disable", "pkg:tester.c")
	changed := listKeys(t, e.App)
	c, err = view.CompareOrder(e.App, m.Saved.Kind, m.Saved.Ref)
	if err != nil || rowKeys(c.Left) != changed || rowKeys(c.Right) != saved {
		t.Fatalf("compare vs saved, a Mod disabled: %+v %v", c, err)
	}
	r, err = view.UseOrder(e.App, c.Kind, c.Ref)
	if err != nil || !r.Undo || r.Text != "List back to v"+strconv.Itoa(versions)+" · 2 Mods changed" {
		t.Fatalf("restore: %+v %v", r, err)
	}
	if got := listKeys(t, e.App); got != saved {
		t.Fatalf("after restore %q, want the saved %q", got, saved)
	}
	if e.App.Store.VersionCount(st.Plan.ID) != versions || e.ReadModsConfig() != config {
		t.Fatal("Use this order saved")
	}
	if _, err := view.UndoRedo(e.App, false); err != nil {
		t.Fatal(err)
	}
	if got := listKeys(t, e.App); got != changed {
		t.Fatalf("after undoing the restore %q, want %q", got, changed)
	}

	// another list, as it is now: its order is taken, the Mods only this list has stay
	e.MustRun("plan", "new", "other", "--from", "current")
	st2, _ := e.App.Loadout()
	if st2.Plan.ID != st.Plan.ID {
		t.Skip("plan new opened the new list") // the compare reads from the open list
	}
	m, _ = view.CompareChoices(e.App)
	if len(m.Lists) != 1 || m.Lists[0].Label != "other" {
		t.Fatalf("lists: %+v", m.Lists)
	}
	c, err = view.CompareOrder(e.App, app.CompareList, m.Lists[0].Ref)
	if err != nil || c.RightName != "other" || rowKeys(c.Right) != changed {
		t.Fatalf("compare vs list: %+v %v", c, err)
	}
}

// TestRule16CompareChoicesManyListsLongHistory: Compare…'s menu stays short however many
// lists and saved versions there are (16 §2.18 "Order comparison beyond import"): the
// other lists most recently changed first, 6 in the menu and the rest in MoreLists; the
// 5 newest older versions in the menu and the rest in MoreVersions, newest first. Every
// one of them can still be compared with.
func TestRule16CompareChoicesManyListsLongHistory(t *testing.T) {
	t.Parallel()
	e := orderHome(t)
	st, _ := e.App.Loadout()
	latest, err := e.App.Store.LatestVersion(st.Plan.ID)
	if err != nil || latest == nil {
		t.Fatalf("latest: %v %v", latest, err)
	}
	base := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	for i := 0; i < 30; i++ {
		if _, err := e.App.Store.AddVersion(st.Plan.ID, &store.Version{Created: base.Add(time.Duration(i) * time.Hour), Source: "user", Entries: latest.Entries, GameVersion: latest.GameVersion}); err != nil {
			t.Fatal(err)
		}
	}
	for i := 0; i < 12; i++ {
		if _, err := e.App.Store.CreatePlan(st.Plan.EnvID, fmt.Sprintf("list %d", i), base.Add(time.Duration(i)*time.Hour)); err != nil {
			t.Fatal(err)
		}
	}
	total := e.App.Store.VersionCount(st.Plan.ID)
	m, err := view.CompareChoices(e.App)
	if err != nil || m.Saved == nil || m.Saved.Ref != int64(total) {
		t.Fatalf("choices: %+v %v", m, err)
	}
	if len(m.Lists) != 6 || len(m.MoreLists) != 6 || m.Lists[0].Label != "list 11" || m.MoreLists[5].Label != "list 0" {
		t.Fatalf("lists: %+v | %+v", m.Lists, m.MoreLists)
	}
	if len(m.Versions) != 5 || len(m.MoreVersions) != total-6 || m.Versions[0].Ref != int64(total-1) || m.MoreVersions[0].Ref != int64(total-6) {
		t.Fatalf("versions: %d + %d of %d", len(m.Versions), len(m.MoreVersions), total)
	}
	old := m.MoreVersions[len(m.MoreVersions)-1]
	if c, err := view.CompareOrder(e.App, old.Kind, old.Ref); err != nil || c.RightName != "v"+strconv.Itoa(int(old.Ref)) {
		t.Fatalf("compare the oldest: %+v %v", c, err)
	}
}

// TestRule16CompareSteps (16 §2.5, §2.18): History and compare lists the steps around now
// (redo, now, undo); a step is set beside the list as it was before it (undo) or after it
// (redo), named by what it did; looking changes nothing. Going there moves through the stacks
// (no step of its own, nothing saved), and a step that is gone refuses.
func TestRule16CompareSteps(t *testing.T) {
	t.Parallel()
	e := orderHome(t)
	m, err := view.CompareChoices(e.App)
	if err != nil || len(m.Steps) != 0 {
		t.Fatalf("no edit yet: %+v %v", m, err)
	}
	st, _ := e.App.Loadout()
	versions := e.App.Store.VersionCount(st.Plan.ID)
	start := listKeys(t, e.App)
	e.MustRun("disable", "pkg:tester.c")
	middle := listKeys(t, e.App)
	e.MustRun("move", "pkg:tester.a", "--to", "2")
	last := listKeys(t, e.App)
	kinds := func() string {
		if m, err = view.CompareChoices(e.App); err != nil {
			t.Fatal(err)
		}
		var out []string
		for _, s := range m.Steps {
			out = append(out, s.Kind+":"+s.Label)
		}
		return strings.Join(out, " | ")
	}
	if got := kinds(); got != "now:Now  2 unsaved | undo:Moved Bravo to 3 | undo:Disabled Charlie" || len(m.AllSteps) != 0 {
		t.Fatalf("steps: %s", got)
	}
	first := m.Steps[2]
	c, err := view.CompareOrder(e.App, first.Kind, first.Ref)
	if err != nil || rowKeys(c.Left) != last || rowKeys(c.Right) != start || c.RightName != "Before this step" || c.Title != "Disabled Charlie" {
		t.Fatalf("beside the first step: %+v %v", c, err)
	}
	if listKeys(t, e.App) != last {
		t.Fatal("looking moved the list")
	}
	if r, err := view.UseOrder(e.App, first.Kind, first.Ref); err != nil || r.Undo {
		t.Fatalf("go: %+v %v", r, err)
	}
	if got := listKeys(t, e.App); got != start {
		t.Fatalf("went to %q, want %q", got, start)
	}
	if got := kinds(); got != "redo:Moved Bravo to 3 | redo:Disabled Charlie | now:Now  same as the game" {
		t.Fatalf("after going back: %s", got)
	}
	if _, err := view.CompareOrder(e.App, first.Kind, first.Ref); err == nil {
		t.Fatal("a step that is gone was compared")
	}
	if _, err := view.UseOrder(e.App, first.Kind, first.Ref); err == nil || listKeys(t, e.App) != start {
		t.Fatalf("a step that is gone was gone to: %v", err)
	}
	next := m.Steps[1]
	if c, err = view.CompareOrder(e.App, next.Kind, next.Ref); err != nil || rowKeys(c.Right) != middle || c.RightName != "After this step" {
		t.Fatalf("beside the redo step: %+v %v", c, err)
	}
	if _, err := view.UseOrder(e.App, next.Kind, next.Ref); err != nil || listKeys(t, e.App) != middle {
		t.Fatalf("forward: %q %v", listKeys(t, e.App), err)
	}
	if e.App.Store.VersionCount(st.Plan.ID) != versions {
		t.Fatal("going to a step saved")
	}
	// many steps: the nearest in the menu, every one behind All steps
	for i := 0; i < 5; i++ {
		e.MustRun("move", "pkg:tester.a", "--to", "2")
		e.MustRun("move", "pkg:tester.a", "--to", "3")
	}
	kinds()
	if len(m.Steps) != 1+8 || len(m.AllSteps) != e.App.Store.StepCount(st.Plan.ID, "undo") {
		t.Fatalf("many: %d shown, %d in all", len(m.Steps), len(m.AllSteps))
	}
	// at the far end of the undo steps, the redo steps take the room
	oldest := m.AllSteps[len(m.AllSteps)-1]
	if _, err := view.UseOrder(e.App, oldest.Kind, oldest.Ref); err != nil {
		t.Fatal(err)
	}
	if kinds(); len(m.Steps) != 8+1 || m.Steps[8].Kind != "now" {
		t.Fatalf("all undone: %+v", m.Steps)
	}
}

// ReorderLike keeps l's Mods and copies: shared ones in target's order, l's own after the
// Mod they followed, target's own not added.
func TestReorderLike(t *testing.T) {
	t.Parallel()
	l := loadout.List{{Instance: "x"}, {Instance: "a"}, {Instance: "own"}, {Instance: "b"}, {Instance: "c"}}
	target := loadout.List{{Instance: "c"}, {Instance: "new"}, {Instance: "a"}, {Instance: "b"}}
	got := app.ReorderLike(l, target, func(e loadout.Entry) string { return e.Instance })
	var ks []string
	for _, e := range got {
		ks = append(ks, e.Instance)
	}
	if strings.Join(ks, " ") != "x c a own b" {
		t.Fatalf("got %v", ks)
	}
}
