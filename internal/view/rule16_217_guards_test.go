package view_test

import (
	"strings"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/view"
)

// 16 §2.17: All lists has no game groups: the current list comes first, then the others in
// creation order; a list whose allowed versions leave out the game stays in the column; each
// row's bottom line holds the allowed versions, its Mod count and the last play (or "never
// played"); the right card's head says the Mod count, the last play, the creation and, only
// for the list written in the game, "in the game now: vN".
func TestRule16217AllListsRowsAndHead(t *testing.T) {
	t.Parallel()
	e, _, _ := shellEnv(t)
	a := e.App
	e.MustRun("save") // the default list is written in the game
	for _, name := range []string{"Second", "Third"} {
		if _, _, err := view.NewPlan(a, name, ""); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := a.UsePlan("Third"); err != nil {
		t.Fatal(err)
	}
	// Second allows only 1.0: the game (1.6) is left out, the list still shows
	if _, err := a.SetPlanVersions("Second", []string{"1.0"}); err != nil {
		t.Fatal(err)
	}
	pg, err := view.BuildPlanManage(a, 0)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, r := range pg.Rows {
		names = append(names, r.Name)
	}
	if strings.Join(names, ",") != "Third,default,Second" || !pg.Rows[0].Current {
		t.Fatalf("rows %v: the current list first, then creation order", names)
	}
	for _, r := range pg.Rows {
		if !strings.Contains(r.Meta, " mods") || !strings.Contains(r.Meta, "never played") {
			t.Fatalf("row %s meta %q: versions, N mods, never played", r.Name, r.Meta)
		}
	}
	if !strings.HasPrefix(pg.Rows[2].Meta, "1.0") {
		t.Fatalf("Second's meta %q starts with its allowed versions", pg.Rows[2].Meta)
	}
	// the right card of the current list: not written in the game, so no green line
	if pg.Sel == nil || pg.Sel.Name != "Third" || pg.Sel.InGame != "" {
		t.Fatalf("sel %+v", pg.Sel)
	}
	for _, want := range []string{" mods", "never played", "created "} {
		if !strings.Contains(pg.Sel.Facts, want) {
			t.Fatalf("facts %q lack %q", pg.Sel.Facts, want)
		}
	}
	written := pg.Rows[1]
	pg, err = view.BuildPlanManage(a, written.ID)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(pg.Sel.InGame, "in the game now: v") {
		t.Fatalf("the list in the game says so: %+v", pg.Sel)
	}
}

// 16 §2.17 and §2.18: the Lists entry opens the current list (the editor page) and its first
// sub-entry is all lists, so the breadcrumb of All lists is "library / lists / all lists"; Import
// is the Library group's last entry (since 2026-11-18) with no shift key, its breadcrumb is
// "library / import" and the "library" crumb opens Lists.
func TestRule16217NavAndCrumbsOfListsAndImport(t *testing.T) {
	t.Parallel()
	view.SetLang("en")
	groups := view.Nav(0, []view.PlanRow{{Page: "plan:1", Name: "Main", Current: true}}, nil)
	lib := groups[1].Items
	if lib[0].ID != view.PagePlan || lib[0].Kids[0].ID != view.PagePlans {
		t.Fatalf("library %+v", lib[0])
	}
	last := lib[len(lib)-1]
	if last.ID != view.PageImport || last.Key != "" {
		t.Fatalf("import must be Library's last entry with no key: %+v", last)
	}
	label := func(cs []view.Crumb) string {
		var out []string
		for _, c := range cs {
			out = append(out, c.Label)
		}
		return strings.Join(out, " / ")
	}
	if got := label(view.NavPath(groups, view.PagePlans)); got != "library / lists / all lists" {
		t.Fatalf("all lists crumbs %q", got)
	}
	imp := view.NavPath(groups, view.PageImport)
	if label(imp) != "library / import" || imp[0].ID != view.PagePlan {
		t.Fatalf("import crumbs %+v: the library crumb opens Lists", imp)
	}
}
