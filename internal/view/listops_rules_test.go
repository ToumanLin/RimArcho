package view_test

import (
	"fmt"
	"slices"
	"strings"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/loadout"
	"github.com/ToumanLin/RimArcho/internal/store"
)

// The rules TestRandomListOps checks. Each is named in the failure it reports.
//
// After every step:
//   - one-view: another session on the same home reads the same list, groups and staging
//     (07 §1.1: an edit is stored at once; what a session keeps in memory is what is stored).
//   - no-duplicates: no package is in the list twice, whichever copies it has (07 §2.1, §2.3).
//   - the-game's-copy: of two copies a file names, the list has the one the game loads, the one
//     in Mods/, where the file has it (07 §4.1). Checked after an outside change.
//   - groups-sound: ids differ, two levels, no name twice beside another, no Mod in two groups,
//     Core in none (07 §2.6).
//
// After an edit:
//   - refused-changes-nothing: a step that fails leaves the list, groups, staging, history,
//     versions and ModsConfig.xml as they were.
//   - one-step: an action that changed something is one undo step and empties redo; one that
//     changed nothing is none (07 §1.1, §3.1, TestRule07GroupsStep).
//   - no-Mod-lost: what the player did not name stays in the list, in its order (07 §2.1).
//   - groups-are-the-player's: no other Mod changes its group, no other group its name or lock
//     (07 §2.6).
//
// undo, redo: each gives back exactly the state before or after its step (07 §3.1), and undoing
// everything gives the first state. another's-step-is-said: an undo that takes back what another
// RimArcho made while this one was open says so. save-round-trip: a save changes nothing but the version and
// the file, and reading the file again finds no change (07 §4.1, §4.3). scan: a Mod that goes or
// comes back changes no order, no group and no history (07 §4.2). The rules of single steps are
// with the steps.

// opsState is the list as a player has it, and what is stored about it.
type opsState struct {
	List   []string // "a@Mods/a"; "a?" for an entry without an installed copy
	Pkgs   []string // the packages, in order
	Groups string   // loadout.Groups encoded
	Staged []string

	Undo, Redo, Versions int
	File                 string // ModsConfig.xml
	g                    loadout.Groups
	world                string // the copies on disk then
	// by and step say who added the step that keeps this state, and when (mark).
	by   *app.App
	step int
}

// visible is what undo has to bring back.
func (s *opsState) visible() string {
	return strings.Join(s.List, " ") + "\ngroups: " + s.Groups + "\nstaged: " + strings.Join(s.Staged, " ")
}

// stored is visible and everything a refused step must leave alone.
func (s *opsState) stored() string {
	return s.visible() + fmt.Sprintf("\nundo %d, redo %d, versions %d\n%s", s.Undo, s.Redo, s.Versions, s.File)
}

func (w *opsWorld) fail(rule, format string, args ...any) {
	panic(opsFailure{rule: rule, what: fmt.Sprintf(format, args...)})
}

func (w *opsWorld) must(err error) {
	if err != nil {
		w.fail("unexpected-error", "%v", err)
	}
}

// label names a copy by its package and folder, the same in every session and after a scan.
func label(st *app.LoadoutState, id string) string {
	m := st.Ix.ByID[id]
	if m == nil {
		return "unknown:" + id
	}
	return strings.TrimPrefix(m.PackageID, "t.") + "@" + m.SourceLabel + "/" + m.Rel
}

func pkgOf(st *app.LoadoutState, e loadout.Entry) string {
	if m := st.Ix.ByID[e.Instance]; m != nil {
		return loadout.GroupKey(m.PackageID)
	}
	return loadout.GroupKey(e.Missing)
}

// stateOf reads a session's list.
func (w *opsWorld) stateOf(a *app.App) (*opsState, *app.LoadoutState) {
	staged, _, err := a.Staged()
	w.must(err)
	st, err := a.Loadout()
	w.must(err)
	s := &opsState{Groups: st.Groups.Encode(), g: st.Groups, File: w.e.ReadModsConfig(),
		Undo: a.Store.StepCount(st.Plan.ID, "undo"), Redo: a.Store.StepCount(st.Plan.ID, "redo")}
	for _, e := range st.List {
		n := e.Missing + "?"
		if e.Instance != "" {
			n = label(st, e.Instance)
		}
		s.List, s.Pkgs = append(s.List, n), append(s.Pkgs, pkgOf(st, e))
	}
	for _, x := range staged {
		after := ""
		if x.After != "" {
			after = label(st, x.After)
		}
		s.Staged = append(s.Staged, fmt.Sprintf("%s(%d after %s)", label(st, x.Instance), x.Pos, after))
	}
	vs, err := a.Store.Versions(st.Plan.ID)
	w.must(err)
	s.Versions = len(vs)
	return s, st
}

// read is the state now, checked against the rules that always hold.
func (w *opsWorld) read() *opsState {
	s, st := w.stateOf(w.e.App)
	o, _ := w.stateOf(w.other)
	if s.stored() != o.stored() {
		w.fail("one-view", "this session has\n%s\nanother session reads\n%s", s.stored(), o.stored())
	}
	if g := loadout.DecodeGroups(st.WS.Groups).Encode(); g != s.Groups {
		w.fail("one-view", "groups in memory\n%s\nstored\n%s", s.Groups, g)
	}
	seen := map[string]bool{}
	for _, p := range s.Pkgs {
		if seen[p] {
			w.fail("no-duplicates", "%s is in the list twice: %s", p, strings.Join(s.List, " "))
		}
		seen[p] = true
	}
	w.groupsSound(s.g)
	w.st, s.world = st, w.world()
	return s
}

func (w *opsWorld) groupsSound(g loadout.Groups) {
	if r := g.Repaired().Encode(); r != g.Encode() {
		w.fail("groups-sound", "groups need repair:\n%s\n%s", g.Encode(), r)
	}
	names := map[string]bool{}
	for _, x := range g {
		k := fmt.Sprint(x.In, "/", strings.ToLower(x.Name))
		if x.Name == "" || names[k] {
			w.fail("groups-sound", "a group without a name of its own: %s", g.Encode())
		}
		names[k] = true
		for _, m := range x.Mods {
			if m.Pkg == "ludeon.rimworld" {
				w.fail("groups-sound", "Core is in a group: %s", g.Encode())
			}
		}
	}
}

// opsEdit is one action of the player's.
type opsEdit struct {
	say   string
	call  func() error
	named []string // the packages the action names: only these may leave, move or change group
	// group: the action changes this group itself (its name, lock, place or existence).
	group int
	// free: the action replaces the whole list, or sorts it: only the rules in check hold.
	free bool
	// quiet: a preview or dry run, which changes nothing.
	quiet bool
	check func(before, after *opsState)
}

// edit carries out an action and checks the rules for an edit. ok: it was not refused.
func (w *opsWorld) edit(x opsEdit) (ok bool) {
	before := w.now
	w.trace = append(w.trace, x.say)
	if w.edits++; x.quiet || w.edits%2 == 0 { // another process wrote: the action reads the list again itself
		w.must(w.other.Store.SetMeta("listops", fmt.Sprint(w.edits)))
	}
	err := w.asProcess(x.call)
	after := w.read()
	w.now = after
	if err != nil {
		w.say(" → refused: %v", err)
	}
	w.say("\n      %s", w.shown())
	if err != nil || x.quiet {
		if before.stored() != after.stored() {
			w.fail(map[bool]string{true: "preview-changes-nothing", false: "refused-changes-nothing"}[x.quiet], "before\n%s\nafter\n%s", before.stored(), after.stored())
		}
		return err == nil
	}
	if before.File != after.File {
		w.fail("edit-writes-no-file", "ModsConfig.xml changed:\n%s", after.File)
	}
	changed := before.visible() != after.visible()
	want := before.Undo
	if changed {
		want = min(want+1, store.UndoLimit)
		w.undo, w.redo = append(w.undo, w.mark(before)), nil
	}
	if after.Undo != want || after.Redo != len(w.redo) {
		w.fail("one-step", "changed: %v; undo %d → %d, redo %d → %d", changed, before.Undo, after.Undo, before.Redo, after.Redo)
	}
	if !x.free {
		w.othersStay(x, before, after)
	}
	if x.check != nil {
		x.check(before, after)
	}
	return true
}

// asProcess makes every third call as the window does: it takes the home's lock before the
// session that edits, and lends it that lock.
func (w *opsWorld) asProcess(call func() error) error {
	if w.edits%3 != 0 {
		return call()
	}
	l, err := app.LockWorkspace(w.e.App.Home, nil)
	w.must(err)
	defer l.Bind(w.e.App)()
	return call()
}

func without(l, drop []string) []string {
	return slices.DeleteFunc(slices.Clone(l), func(s string) bool { return slices.Contains(drop, s) })
}

// othersStay: what the action did not name is where it was.
func (w *opsWorld) othersStay(x opsEdit, before, after *opsState) {
	was, is := without(before.Pkgs, x.named), without(after.Pkgs, x.named)
	if !slices.Equal(was, is) {
		w.fail("no-Mod-lost", "the Mods the action did not name were\n%v\nand are\n%v", was, is)
	}
	if a, b := w.groupFacts(before.g, x), w.groupFacts(after.g, x); a != b {
		w.fail("groups-are-the-player's", "the groups the action did not name were\n%s\nand are\n%s", a, b)
	}
}

// groupFacts are the groups' names, locks, parents and members, less what x names.
func (w *opsWorld) groupFacts(g loadout.Groups, x opsEdit) string {
	var out []string
	for _, y := range g {
		if y.ID == x.group {
			continue
		}
		var in []string
		for _, m := range y.Mods {
			if !slices.Contains(x.named, m.Pkg) {
				in = append(in, m.Pkg)
			}
		}
		slices.Sort(in)
		out = append(out, fmt.Sprintf("%d %q in %d lock %v: %v", y.ID, y.Name, y.In, y.Lock, in))
	}
	slices.Sort(out)
	return strings.Join(out, "\n")
}

// back undoes or redoes one step and compares with the state that was there.
func (w *opsWorld) back(redo bool) {
	name, from, to := "undo", &w.undo, &w.redo
	if redo {
		name, from, to = "redo", to, from
	}
	w.trace = append(w.trace, name)
	before := w.now
	r, _, err := w.e.App.UndoRedo(redo)
	after := w.read()
	w.now = after
	w.say("\n      %s", w.shown())
	if len(*from) == 0 {
		if err == nil || before.stored() != after.stored() {
			w.fail(name, "with nothing to %s: %v\nbefore\n%s\nafter\n%s", name, err, before.stored(), after.stored())
		}
		return
	}
	if err != nil {
		w.fail(name, "%v", err)
	}
	want := (*from)[len(*from)-1]
	*from = (*from)[:len(*from)-1]
	*to = append(*to, w.mark(before))
	w.same(name, want, after)
	if r.Elsewhere != w.elsewhere(want) {
		w.fail("another's-step-is-said", "%s took back a step of another process: %v, and said %v", name, w.elsewhere(want), r.Elsewhere)
	}
	if after.Undo != len(w.undo) || after.Redo != len(w.redo) || before.File != after.File || before.Versions != after.Versions {
		w.fail(name, "stacks %d and %d, want %d and %d; or a file or version changed", after.Undo, after.Redo, len(w.undo), len(w.redo))
	}
}

// same compares a state with the one undo or redo has to give back. Mods that went or came
// since change which copy an entry shows, never the packages, their order or the groups.
func (w *opsWorld) same(rule string, want, got *opsState) {
	if want.world == got.world && (!sameCopies(want.List, got.List) || slices.Equal(want.List, got.List) && !slices.Equal(want.Staged, got.Staged)) ||
		!slices.Equal(want.Pkgs, got.Pkgs) || want.Groups != got.Groups {
		w.fail(rule, "want\n%s\ngot\n%s", want.visible(), got.visible())
	}
}

// finish undoes everything: the first state is back; and redoes it.
func (w *opsWorld) finish() {
	last, n := w.now, len(w.undo)
	for len(w.undo) > 0 {
		w.back(false)
	}
	for range n {
		w.back(true)
	}
	w.same("redo", last, w.now)
}
