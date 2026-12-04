package view

import (
	"slices"
	"strings"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/app"
)

// 16 §2.4: an item's section says what happens if the player launches anyway. The game does
// not start with the list (it resets the list, or refuses) for no Core, official content out
// of place, entries and required Mods it cannot load, and an unfinished link operation (the
// launch refuses it); broken links it goes past (09 §2); with two copies in
// Mods/ it starts and uses the first (GitHub #50), so that is handled before launch;
// Mods that do not list the game's version and Mods with a replacement may cause errors;
// everything else of the list's own groups, and what the player must answer, is handled
// before launch. The run's errors and hidden Mods follow their group.
func TestSectionFor(t *testing.T) {
	for _, c := range []struct {
		group int
		code  string
		want  int
	}{
		{GroupList, app.CodeCoreMissing, SectionStart},
		{GroupList, "official.order", SectionStart},
		{GroupList, "entry.missing", SectionStart},
		{GroupDeps, "dep.missing", SectionStart},
		{GroupDeps, "dep.inactive", SectionStart},
		{GroupList, app.CodeModsDuplicate, SectionBefore},
		{GroupList, "mods.link-health", SectionBefore},
		{GroupList, app.CodeLinkRecovery, SectionStart},
		{GroupConflict, "incompat.active", SectionBefore},
		{GroupList, "pkg.duplicate-active", SectionBefore},
		{GroupList, "mod.unloadable", SectionBefore},
		{GroupList, "order.violated", SectionBefore},
		{GroupDeps, "def.parent-missing", SectionBefore},
		{GroupDeps, "patch.no-match", SectionBefore},
		{GroupList, "security.download-run", SectionBefore},
		{GroupConfirm, "", SectionBefore},
		{GroupList, "", SectionBefore},
		{GroupList, "version.unsupported", SectionErrors},
		{GroupList, "mod.replaced", SectionErrors},
		{GroupLastRun, "log.exception", SectionRun},
		{GroupThisRun, "", SectionRun},
		{GroupHidden, "mod.hidden", SectionElsewhere},
		// a code of the first groups does not move a run's error or a hidden Mod
		{GroupLastRun, "dep.missing", SectionRun},
		{GroupHidden, "version.unsupported", SectionElsewhere},
	} {
		if got := sectionFor(&Need{Group: c.group, code: c.code}); got != c.want {
			t.Errorf("%d %q: section %d, want %d", c.group, c.code, got, c.want)
		}
	}
}

// 16 §2.4: a may-cause-errors item is uncounted until the last run logs errors for its
// Mods; then it is handled before launch and counted, so counted items are never among the
// uncounted ones. When only some of an item's Mods logged errors the item stays, and those
// Mods get a counted item of their own. Warnings alone, a stale log's row and other Mods'
// errors move nothing.
func TestPromoteLogged(t *testing.T) {
	run := func(mod string, errs int, dim bool) Need {
		return Need{Group: GroupLastRun, Section: SectionRun, Counted: !dim, Dim: dim, Mods: []string{mod}, Errors: errs}
	}
	items := func(runs ...Need) []Need {
		return append([]Need{
			{ID: "versions", Section: SectionErrors, code: "version.unsupported", Mods: []string{"a", "b"}},
			{ID: "replaced", Section: SectionErrors, code: "mod.replaced", Mods: []string{"c"}},
			{ID: "hint", Section: SectionHint, Mods: []string{"b"}},
		}, runs...)
	}
	for _, c := range []struct {
		name string
		runs []Need
		want map[string]bool // promoted
		part []string        // the Mods of the added item
	}{
		{"no run", nil, map[string]bool{}, nil},
		{"errors of one of its Mods", []Need{run("b", 3, false)}, map[string]bool{}, []string{"b"}},
		{"errors of all its Mods", []Need{run("a", 1, false), run("b", 1, false), run("c", 2, false)}, map[string]bool{"versions": true, "replaced": true}, nil},
		{"warnings only", []Need{run("b", 0, false)}, map[string]bool{}, nil},
		{"a stale log's row", []Need{run("b", 3, true)}, map[string]bool{}, nil},
		{"another Mod", []Need{run("z", 9, false)}, map[string]bool{}, nil},
	} {
		in := items(c.runs...)
		its := promoteLogged(in, func(id string) string { return "Mod " + id })
		for _, it := range its[:3] {
			moved := it.Section == SectionBefore
			if moved != c.want[it.ID] || it.Counted != moved || it.Logged != moved {
				t.Errorf("%s: %s section %d counted %v logged %v, want promoted %v", c.name, it.ID, it.Section, it.Counted, it.Logged, c.want[it.ID])
			}
		}
		added := its[len(in):]
		if c.part == nil {
			if len(added) != 0 {
				t.Errorf("%s: added %+v", c.name, added)
			}
			continue
		}
		if len(added) != 1 {
			t.Fatalf("%s: %d items added, want 1", c.name, len(added))
		}
		a := added[0]
		if !slices.Equal(a.Mods, c.part) || a.Section != SectionBefore || !a.Counted || !a.Logged || a.ID == "" || a.Kind != "version.unsupported" {
			t.Errorf("%s: added %+v", c.name, a)
		}
		if !strings.Contains(a.Text, "Mod b") {
			t.Errorf("%s: the one Mod is named: %q", c.name, a.Text)
		}
	}
}
