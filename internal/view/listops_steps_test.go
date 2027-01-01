package view_test

import (
	"fmt"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/loadout"
	"github.com/ToumanLin/RimArcho/internal/store"
	"github.com/ToumanLin/RimArcho/internal/testkit"
	"github.com/ToumanLin/RimArcho/internal/view"
)

// opsWorld is a run under way: a home, its list in this session and in another, and the states
// undo and redo have to give back.
type opsWorld struct {
	opsList
	e *testkit.Env
	// other and third are other processes on the same home, the command line and an AI client's
	// server beside the window. third reads nothing until it is its turn.
	other, third *app.App
	opened       map[*app.App]int // the step number each was opened at
	stepNo       int
	st           *app.LoadoutState
	trace        []string
	kind         string // the step under way

	copies   []*opsCopy
	away     opsList  // the list that is not open
	wrote    bool     // the open list last wrote ModsConfig.xml
	file     []string // the packages in ModsConfig.xml
	outN     int
	edits    int
	exported []opsExport
}

// opsList is one of the home's two lists.
type opsList struct {
	name  string
	now   *opsState
	undo  []*opsState
	redo  []*opsState
	saved map[int]*opsState // by version number
}

type opsExport struct {
	data []byte
	was  *opsState
}

// opsCopy is a copy of a Mod on disk, or taken away from it.
type opsCopy struct {
	pkg, dir string
	workshop string // the item's id, for one Steam lists
	gone     bool
}

func newOpsWorld(tb *opsTB, mods []opsMod) *opsWorld {
	e := testkit.New(tb)
	w := &opsWorld{e: e, kind: "start", opened: map[*app.App]int{e.App: 0}, wrote: true, opsList: opsList{name: store.DefaultPlanName, saved: map[int]*opsState{}}}
	active := []string{"ludeon.rimworld"}
	var home []string
	for i, m := range mods {
		n := string(rune('a' + i))
		pkg := "t." + n
		about := testkit.Mod{PackageID: pkg, Name: n, Author: "Tester"}
		if m.After > 0 && m.After <= i {
			about.LoadAfter = []string{"t." + string(rune('a'+i-m.After))}
			about.Deps = about.LoadAfter
		}
		add := func(bit int, dir, ws string) {
			if m.Copies&bit == 0 {
				return
			}
			e.WriteMod(dir, about)
			w.copies = append(w.copies, &opsCopy{pkg: pkg, dir: dir, workshop: ws})
			if ws != "" {
				e.Subscribe(ws)
			}
		}
		first, second := fmt.Sprint(3000000000+i), fmt.Sprint(3100000000+i)
		add(2, filepath.Join(e.Workshop, first), first)
		add(4, filepath.Join(e.Workshop, second), second)
		about.Workshop = first
		add(1, filepath.Join(e.Game, "Mods", n), "")
		add(8, filepath.Join(e.SteamCMD, first), "")
		if m.On == 4 {
			active = append(active, pkg+"_steam", pkg)
		} else if m.On == 3 {
			active = slices.Insert(active, 1, pkg)
		} else if m.On > 0 {
			active = append(active, pkg+map[bool]string{true: "_steam"}[m.On == 2])
		}
		home = append(home, fmt.Sprintf("%s%s", n, opsCopies(m.Copies))+map[bool]string{true: ">" + strings.Join(about.LoadAfter, "")}[len(about.LoadAfter) > 0])
	}
	e.WriteModsConfig("1.6.4633 rev1261", active...)
	for i, m := range mods {
		if m.Copies&16 != 0 {
			for _, c := range w.copies {
				if c.pkg == "t."+string(rune('a'+i)) {
					w.park(c)
				}
			}
		}
	}
	e.AddEnv(true)
	_, err := e.App.Scan(false)
	w.must(err)
	w.other, w.third = w.session(), w.session()
	w.trace = append(w.trace, "installed: "+strings.Join(home, " ")+"; enabled: "+strings.Join(active, " "))
	w.now = w.read()
	w.file, w.saved[1] = w.now.Pkgs, w.now
	w.say("\n      %s", w.shown())
	return w
}

// session is another process on the home, closed when the run ends.
func (w *opsWorld) session() *app.App {
	a, err := w.e.ChildApp()
	w.must(err)
	w.e.T.Cleanup(func() { a.Close() })
	w.opened[a] = w.stepNo
	return a
}

// mark is s as a step of the history: who made it, and when.
func (w *opsWorld) mark(s *opsState) *opsState {
	x := *s
	w.stepNo++
	x.by, x.step = w.e.App, w.stepNo
	return &x
}

// elsewhere: another process made step s since this one opened.
func (w *opsWorld) elsewhere(s *opsState) bool {
	return s.by != w.e.App && s.step > w.opened[w.e.App]
}

func opsCopies(n int) string {
	var s []string
	for i, x := range []string{"Mods", "Workshop", "Workshop2", "SteamCMD", "not there yet"} {
		if n&(1<<i) != 0 {
			s = append(s, x)
		}
	}
	return "(" + strings.Join(s, "+") + ")"
}

// world names the copies that are on disk.
func (w *opsWorld) world() string {
	var s []string
	for _, c := range w.copies {
		if !c.gone {
			s = append(s, c.dir)
		}
	}
	return strings.Join(s, "|")
}

func (w *opsWorld) say(format string, args ...any) {
	w.trace[len(w.trace)-1] += fmt.Sprintf(format, args...)
}

// shown writes the list as the window shows it: groups in brackets, a Mod outside its group
// with the group's name.
func (w *opsWorld) shown() string {
	var b strings.Builder
	st, pl, depth := w.st, w.st.Place(), 0
	for _, r := range st.Groups.Rows(pl) {
		for ; depth > r.Depth; depth-- {
			b.WriteString(" ]")
		}
		if r.Group != 0 {
			fmt.Fprintf(&b, " [%s:", st.Groups.ByID(r.Group).Name)
			depth++
			continue
		}
		b.WriteString(" " + strings.TrimPrefix(w.now.List[r.Entry], "ludeon."))
		if pl.Outside(r.Entry) {
			b.WriteString("(" + st.Groups.ByID(pl.Of[r.Entry]).Name + ")")
		}
	}
	return strings.TrimSpace(b.String() + strings.Repeat(" ]", depth))
}

// ---- what a step picks ----

// enabled are the list's installed Mods; disabled the other copies, by name.
func (w *opsWorld) enabled() (out []string) {
	for _, e := range w.st.List {
		if e.Instance != "" {
			out = append(out, e.Instance)
		}
	}
	return out
}

func (w *opsWorld) disabled() (out []string) {
	for _, m := range w.st.Ix.Mods {
		if w.st.List.Index(m.ID) < 0 {
			out = append(out, m.ID)
		}
	}
	sort.Slice(out, func(i, j int) bool { return label(w.st, out[i]) < label(w.st, out[j]) })
	return out
}

// some picks one to three of ids.
func some(ids []string, a, b int) (out []string) {
	for i := range min(len(ids), 1+b%3) {
		out = append(out, ids[(a+i*(1+b/3))%len(ids)])
	}
	slices.Sort(out)
	return slices.Compact(out)
}

func (w *opsWorld) names(ids []string) string {
	var s []string
	for _, id := range ids {
		s = append(s, label(w.st, id))
	}
	return strings.Join(s, ", ")
}

func (w *opsWorld) pkgs(ids []string) (out []string) {
	for _, id := range ids {
		out = append(out, pkgOf(w.st, loadout.Entry{Instance: id}))
	}
	return out
}

func (w *opsWorld) group(n int) *loadout.Group {
	if len(w.st.Groups) == 0 {
		return nil
	}
	return &w.st.Groups[n%len(w.st.Groups)]
}

func resultErr(_ *view.Result, err error) error     { return err }
func editErr(_ *app.EditResult, err error) error    { return err }
func (w *opsWorld) object(ids []string) view.Object { return view.ObjectOf(w.st, ids) }

// ---- the steps ----

type opKind struct {
	name   string
	weight int
	do     func(w *opsWorld, s opsStep)
}

var opKinds []opKind

func init() { // the table names String and parseOpsRun's readers, which read it
	opKinds = []opKind{
		{"enable", 8, opEnable}, {"enable-at", 4, opEnableAt}, {"disable", 8, opDisable}, {"disable-missing", 1, opDisableMissing},
		{"move", 6, opMove}, {"move-into", 3, opMoveInto}, {"move-by", 2, opMoveBy}, {"move-beside", 2, opMoveBeside},
		{"swap", 4, opSwap}, {"rotate", 2, opRotate},
		{"stage", 4, opStage}, {"restore", 4, opRestore}, {"unstage", 2, opUnstage}, {"stage-and-back", 2, opStageAndBack},
		{"group", 8, opGroup}, {"group-in", 4, opGroupIn}, {"group-rename", 2, opGroupRename}, {"group-lock", 2, opGroupLock},
		{"group-put", 4, opGroupPut}, {"group-move", 4, opGroupMove}, {"group-sort", 2, opGroupSort}, {"ungroup", 2, opUngroup},
		{"group-off", 3, opGroupOff}, {"group-off-and-on", 4, opGroupOffAndOn},
		{"sort", 4, opSort}, {"lock-and-sort", 3, opLockAndSort}, {"preview", 4, opPreview}, {"complete", 2, opComplete},
		{"undo", 10, func(w *opsWorld, _ opsStep) { w.back(false) }}, {"redo", 6, func(w *opsWorld, _ opsStep) { w.back(true) }},
		{"save", 5, opSave}, {"reopen", 2, opReopen}, {"load-version", 3, opLoadVersion},
		{"gone", 4, opGone}, {"outside", 4, opOutside},
		{"other-process", 6, func(w *opsWorld, _ opsStep) {
			w.trace = append(w.trace, "go on in the other process")
			w.e.App, w.other, w.third = w.other, w.third, w.e.App
		}},
		{"jump", 3, opJump}, {"other-list", 3, opOtherList}, {"export", 2, opExport}, {"import", 3, opImport}, {"drop-into", 3, opDropInto},
	}
}

func (w *opsWorld) step(s opsStep) {
	w.e.Advance(time.Minute)
	opKinds[s.Op].do(w, s)
}

func opEnable(w *opsWorld, s opsStep) {
	ids := some(w.disabled(), s.A, s.B)
	if len(ids) == 0 {
		return
	}
	w.edit(opsEdit{say: "enable " + w.names(ids), named: w.pkgs(ids), call: func() error {
		if s.C%3 == 0 { // the command line's way
			return editErr(w.e.App.Enable(ids, app.Placement{}))
		}
		return resultErr(view.Toggle(w.e.App, view.Inactive, w.object(ids)))
	}, check: func(_, after *opsState) { w.isOn(ids, after, len(ids) == 1) }})
}

// isOn: after an enable that was not refused the Mods are in the list, all of them (one was
// named), or one copy at least (a batch leaves out what it cannot enable, 07 §2.1).
func (w *opsWorld) isOn(ids []string, after *opsState, all bool) {
	n := 0
	for _, id := range ids {
		if slices.Contains(after.List, label(w.st, id)) {
			n++
		}
	}
	if n == 0 || all && n < len(ids) {
		w.fail("enabled-is-on", "%s: not in %v", w.names(ids), after.List)
	}
}

func opEnableAt(w *opsWorld, s opsStep) {
	ids := some(w.disabled(), s.A, s.B%3)
	if len(ids) == 0 {
		return
	}
	at := 1 + s.C%(len(w.st.List)+1)
	w.edit(opsEdit{say: fmt.Sprintf("enable %s at place %d", w.names(ids), at), named: w.pkgs(ids), call: func() error {
		return resultErr(view.Place(w.e.App, view.Inactive, w.object(ids), at))
	}, check: func(_, after *opsState) { w.isOn(ids, after, len(ids) == 1) }})
}

func opDisable(w *opsWorld, s opsStep) {
	if ids := some(w.enabled(), s.A, s.B); len(ids) > 0 {
		w.disable(ids)
	}
}

func (w *opsWorld) disable(ids []string) bool {
	pkgs := w.pkgs(ids)
	return w.edit(opsEdit{say: "disable " + w.names(ids), named: pkgs, call: func() error {
		return resultErr(view.Toggle(w.e.App, view.Active, w.object(ids)))
	}, check: func(before, after *opsState) {
		if !slices.Equal(after.Pkgs, without(before.Pkgs, pkgs)) {
			w.fail("disabled-is-off", "%v of %v left %v", pkgs, before.List, after.List)
		}
		w.sameGroups(before, after)
	}})
}

// sameGroups: disabling, enabling or sorting keeps each Mod in its group (07 §2.6).
func (w *opsWorld) sameGroups(before, after *opsState) {
	if a, b := w.groupFacts(before.g, opsEdit{}), w.groupFacts(after.g, opsEdit{}); a != b {
		w.fail("group-kept", "groups were\n%s\nand are\n%s", a, b)
	}
}

func opDisableMissing(w *opsWorld, s opsStep) {
	var miss []string
	for _, e := range w.st.List {
		if e.Missing != "" {
			miss = append(miss, loadout.GroupKey(e.Missing))
		}
	}
	if len(miss) == 0 {
		return
	}
	p := miss[s.A%len(miss)]
	w.edit(opsEdit{say: "disable pkg:" + p, named: []string{p}, call: func() error { return editErr(w.e.App.Disable([]string{"pkg:" + p})) },
		check: func(_, after *opsState) {
			if slices.Contains(after.Pkgs, p) {
				w.fail("disabled-is-off", "%s is still in %v", p, after.List)
			}
		}})
}

func opMove(w *opsWorld, s opsStep) {
	ids := some(w.enabled(), s.A, s.B)
	if len(ids) == 0 {
		return
	}
	at := 1 + s.C%(len(w.st.List)-len(ids)+1)
	w.edit(opsEdit{say: fmt.Sprintf("move %s to place %d", w.names(ids), at), named: w.pkgs(ids), call: func() error {
		return resultErr(view.Place(w.e.App, view.Active, w.object(ids), at))
	}, check: func(before, after *opsState) { w.movedTo(ids, at, before, after) }})
}

// movedTo: the Mods stand at the place asked for, together and in their order (07 §2.1).
func (w *opsWorld) movedTo(ids []string, at int, before, after *opsState) {
	pkgs := w.pkgs(ids)
	block := slices.DeleteFunc(slices.Clone(before.Pkgs), func(p string) bool { return !slices.Contains(pkgs, p) })
	want := slices.Insert(without(before.Pkgs, pkgs), at-1, block...)
	if !slices.Equal(want, after.Pkgs) {
		w.fail("moved-there", "want %v\ngot  %v", want, after.Pkgs)
	}
}

func opMoveInto(w *opsWorld, s opsStep) {
	g, ids := w.group(s.B), some(w.enabled(), s.A, s.B%2)
	if g == nil || len(ids) == 0 {
		return
	}
	at, id, name := 1+s.C%(len(w.st.List)-len(ids)+1), g.ID, g.Name
	w.edit(opsEdit{say: fmt.Sprintf("drop %s at place %d in group %s", w.names(ids), at, name), named: w.pkgs(ids), call: func() error {
		return resultErr(view.PlaceIn(w.e.App, view.Active, w.object(ids), at, id))
	}, check: func(before, after *opsState) { w.movedTo(ids, at, before, after) }})
}

func opMoveBy(w *opsWorld, s opsStep) {
	ids := some(w.enabled(), s.A, 0)
	if len(ids) == 0 {
		return
	}
	d := s.C%5 - 2
	w.edit(opsEdit{say: fmt.Sprintf("move %s by %d", w.names(ids), d), named: w.pkgs(ids), call: func() error {
		return resultErr(view.MoveBy(w.e.App, w.object(ids), d))
	}})
}

func opMoveBeside(w *opsWorld, s opsStep) {
	on := w.enabled()
	if len(on) < 2 {
		return
	}
	id, o := on[s.A%len(on)], on[s.B%len(on)]
	p, word := app.Placement{After: o}, "after"
	if s.C%2 == 0 {
		p, word = app.Placement{Before: o}, "before"
	}
	w.edit(opsEdit{say: fmt.Sprintf("move %s %s %s", w.names([]string{id}), word, w.names([]string{o})), named: w.pkgs([]string{id}),
		call: func() error { return editErr(w.e.App.Move(id, p)) }})
}

func opSwap(w *opsWorld, s opsStep) {
	var pairs [][2]string
	for _, id := range w.enabled() {
		for _, o := range w.disabled() {
			if w.pkgs([]string{o})[0] == w.pkgs([]string{id})[0] {
				pairs = append(pairs, [2]string{id, o})
			}
		}
	}
	if len(pairs) == 0 {
		return
	}
	p := pairs[s.A%len(pairs)]
	w.edit(opsEdit{say: fmt.Sprintf("switch %s to %s", label(w.st, p[0]), label(w.st, p[1])),
		call: func() error { return editErr(w.e.App.Swap(p[0], p[1])) }, check: func(before, after *opsState) {
			w.samePlaces("swapped-in-place", before, after)
			if !slices.Contains(after.List, label(w.st, p[1])) {
				w.fail("swapped-in-place", "%s is not in %v", label(w.st, p[1]), after.List)
			}
		}})
}

func (w *opsWorld) samePlaces(rule string, before, after *opsState) {
	if !slices.Equal(before.Pkgs, after.Pkgs) {
		w.fail(rule, "the order was %v\nand is %v", before.Pkgs, after.Pkgs)
	}
	w.sameGroups(before, after)
}

func opRotate(w *opsWorld, s opsStep) {
	ids := some(w.enabled(), s.A, s.B)
	if len(ids) == 0 {
		return
	}
	w.edit(opsEdit{say: "next copy of " + w.names(ids), call: func() error {
		_, err := w.e.App.RotateCopies(ids, s.C%2 == 0)
		return err
	}, check: func(before, after *opsState) { w.samePlaces("swapped-in-place", before, after) }})
}

func opStage(w *opsWorld, s opsStep) {
	ids := some(w.enabled(), s.A, s.B)
	if s.C%4 == 0 {
		ids = some(w.disabled(), s.A, s.B)
	}
	if len(ids) > 0 {
		w.stage(ids)
	}
}

func (w *opsWorld) stage(ids []string) bool {
	return w.edit(opsEdit{say: "stage " + w.names(ids), named: w.pkgs(ids), call: func() error {
		return resultErr(view.Stage(w.e.App, view.Active, w.object(ids)))
	}, check: func(before, after *opsState) { w.sameGroups(before, after) }})
}

func (w *opsWorld) staged() (out []string) {
	items, _, err := w.e.App.Staged()
	w.must(err)
	for _, x := range items {
		out = append(out, x.Instance)
	}
	return out
}

func opRestore(w *opsWorld, s opsStep) {
	ids := w.staged()
	if s.C%2 == 0 {
		ids = some(ids, s.A, s.B)
	}
	if len(ids) > 0 {
		w.restore(ids)
	}
}

func (w *opsWorld) restore(ids []string) bool {
	return w.edit(opsEdit{say: "put back from staging " + w.names(ids), named: w.pkgs(ids), call: func() error {
		return resultErr(view.Stage(w.e.App, view.Staging, w.object(ids)))
	}, check: func(before, after *opsState) { w.isOn(ids, after, len(ids) == 1); w.sameGroups(before, after) }})
}

func opUnstage(w *opsWorld, s opsStep) {
	if ids := some(w.staged(), s.A, s.B); len(ids) > 0 {
		w.edit(opsEdit{say: "take out of staging " + w.names(ids), call: func() error {
			return resultErr(view.Unstage(w.e.App, w.object(ids)))
		}})
	}
}

// opStageAndBack: staged and put back at once, every Mod is at its place again (16 §11 T9).
func opStageAndBack(w *opsWorld, s opsStep) {
	ids := some(w.enabled(), s.A, s.B)
	if len(ids) == 0 || len(w.staged()) > 0 || w.anyOutside() {
		return
	}
	was := w.now
	if w.stage(ids) && w.restore(ids) && !slices.Equal(was.List, w.now.List) {
		w.fail("stage-and-back", "the list was\n%v\nand is\n%v", was.List, w.now.List)
	}
}

func (w *opsWorld) anyOutside() bool {
	pl := w.st.Place()
	for i := range w.st.List {
		if pl.Outside(i) {
			return true
		}
	}
	return false
}

var opNames = []string{"One", "Two", "one", "Hair"}

func opGroup(w *opsWorld, s opsStep) {
	w.newGroup(some(w.enabled(), s.A, s.B), opNames[s.C%len(opNames)], nil)
}

func opGroupIn(w *opsWorld, s opsStep) {
	if g := w.group(s.C); g != nil {
		w.newGroup(some(w.enabled(), s.A, s.B), opNames[s.C%len(opNames)], g)
	}
}

func (w *opsWorld) newGroup(ids []string, name string, in *loadout.Group) {
	parent, where := 0, ""
	if in != nil {
		parent, where = in.ID, " inside "+in.Name
	}
	w.edit(opsEdit{say: fmt.Sprintf("new group %s%s of %s", name, where, w.names(ids)), named: w.pkgs(ids), group: w.st.Groups.NewID(), call: func() error {
		return resultErr(view.NewGroup(w.e.App, name, w.object(ids), parent))
	}, check: func(_, after *opsState) { w.together(ids, after) }})
}

// together: Mods put into a group are in its block (07 §2.6).
func (w *opsWorld) together(ids []string, _ *opsState) {
	pl := w.st.Place()
	for _, id := range ids {
		if i := w.st.List.Index(id); i < 0 || pl.Of[i] == 0 || pl.Outside(i) {
			w.fail("put-is-in", "%s is not inside its group: %s", label(w.st, id), w.shown())
		}
	}
}

func opGroupRename(w *opsWorld, s opsStep) {
	g := w.group(s.A)
	if g == nil {
		return
	}
	id, name := g.ID, opNames[s.B%len(opNames)]
	w.edit(opsEdit{say: fmt.Sprintf("rename group %s to %s", g.Name, name), group: id, call: func() error {
		return resultErr(view.RenameGroup(w.e.App, id, name))
	}, check: func(before, after *opsState) {
		was := *before // an export or an undo step can hold before
		was.g = was.g.Clone()
		was.g.ByID(id).Name = after.g.ByID(id).Name
		w.samePlaces("only-the-name", &was, after)
	}})
}

func opGroupLock(w *opsWorld, s opsStep) {
	g := w.group(s.A)
	if g == nil {
		return
	}
	id, on := g.ID, s.B%3 != 0
	w.edit(opsEdit{say: fmt.Sprintf("lock group %s: %v", g.Name, on), group: id, call: func() error {
		return resultErr(view.LockGroup(w.e.App, id, on))
	}, check: func(before, after *opsState) {
		if !slices.Equal(before.List, after.List) || after.g.ByID(id).Lock != on {
			w.fail("locked", "%s", after.visible())
		}
	}})
}

func opGroupPut(w *opsWorld, s opsStep) {
	g, ids := w.group(s.C), some(w.enabled(), s.A, s.B)
	if g == nil || len(ids) == 0 {
		return
	}
	id, say := g.ID, "put "+w.names(ids)+" into group "+g.Name
	if s.C%4 == 0 {
		id, say = 0, "take "+w.names(ids)+" out of their groups"
	}
	w.edit(opsEdit{say: say, named: w.pkgs(ids), call: func() error { return resultErr(view.PutInGroup(w.e.App, w.object(ids), id)) },
		check: func(_, after *opsState) {
			if id != 0 {
				w.together(ids, after)
			} else if pl := w.st.Place(); slices.ContainsFunc(ids, func(m string) bool { return pl.Of[w.st.List.Index(m)] != 0 }) {
				w.fail("put-is-in", "still in a group: %s", w.shown())
			}
		}})
}

func opGroupMove(w *opsWorld, s opsStep) {
	g := w.group(s.A)
	if g == nil {
		return
	}
	id, at, parent, where := g.ID, 1+s.B, 0, ""
	if p := w.group(s.C); p.ID != id && s.C%3 == 0 {
		parent, where = p.ID, " into "+p.Name
	}
	var block []string
	if b, ok := w.st.Place().Block[id]; ok {
		block = slices.Clone(w.now.Pkgs[b[0]:b[1]])
	}
	w.edit(opsEdit{say: fmt.Sprintf("move group %s to place %d%s", g.Name, at, where), named: block, group: id, call: func() error {
		return resultErr(view.MoveGroup(w.e.App, id, at, parent))
	}, check: func(before, after *opsState) {
		if len(block) == 0 {
			return
		}
		if i := slices.Index(after.Pkgs, block[0]); i+len(block) > len(after.Pkgs) || !slices.Equal(after.Pkgs[i:i+len(block)], block) {
			w.fail("group-moves-whole", "%v was\n%v\nand is\n%v", block, before.Pkgs, after.Pkgs)
		}
		if a, b := w.groupFacts(before.g, opsEdit{group: id}), w.groupFacts(after.g, opsEdit{group: id}); a != b {
			w.fail("groups-are-the-player's", "groups were\n%s\nand are\n%s", a, b)
		}
	}})
}

func opGroupSort(w *opsWorld, s opsStep) {
	g := w.group(s.A)
	if g == nil {
		return
	}
	id := g.ID
	b := w.st.Place().Block[id]
	w.edit(opsEdit{say: "sort group " + g.Name, named: slices.Clone(w.now.Pkgs[b[0]:b[1]]), call: func() error {
		return resultErr(view.SortGroup(w.e.App, id))
	}, check: func(before, after *opsState) {
		w.sameMods(before, after)
		if !slices.Equal(before.Pkgs[:b[0]], after.Pkgs[:b[0]]) || !slices.Equal(before.Pkgs[b[1]:], after.Pkgs[b[1]:]) {
			w.fail("sort-group-only", "outside the group the order changed:\n%v\n%v", before.Pkgs, after.Pkgs)
		}
		w.sameGroups(before, after)
	}})
}

// sameMods: the same copies, in whatever order.
func (w *opsWorld) sameMods(before, after *opsState, added ...string) {
	a, b := append(slices.Clone(before.List), added...), slices.Clone(after.List)
	slices.Sort(a)
	slices.Sort(b)
	if !slices.Equal(a, b) {
		w.fail("no-Mod-lost", "the list had\n%v\nand has\n%v", before.List, after.List)
	}
}

func opUngroup(w *opsWorld, s opsStep) {
	g := w.group(s.A)
	if g == nil {
		return
	}
	x := *g
	w.edit(opsEdit{say: "ungroup " + x.Name, free: true, call: func() error { return resultErr(view.Ungroup(w.e.App, x.ID)) },
		check: func(before, after *opsState) {
			if !slices.Equal(before.List, after.List) {
				w.fail("ungroup-keeps-places", "the list was\n%v\nand is\n%v", before.List, after.List)
			}
			for _, y := range before.g {
				for _, m := range y.Mods {
					want := y.ID
					if want == x.ID {
						want = x.In
					}
					got := 0
					if z, _ := after.g.Of(m.Pkg); z != nil {
						got = z.ID
					}
					if got != want {
						w.fail("groups-are-the-player's", "%s is in group %d, want %d", m.Pkg, got, want)
					}
				}
			}
		}})
}

func opGroupOff(w *opsWorld, s opsStep) {
	if g := w.group(s.A); g != nil {
		w.groupOff(g.ID)
	}
}

func (w *opsWorld) groupOff(id int) bool {
	return w.edit(opsEdit{say: "disable group " + w.st.Groups.ByID(id).Name, named: w.pkgs(w.st.GroupMods(id)), call: func() error {
		return resultErr(view.DisableGroup(w.e.App, id))
	}, check: func(before, after *opsState) { w.sameGroups(before, after) }})
}

// opGroupOffAndOn: a group disabled whole and enabled again, together or one by one, is back
// where it was, in its order (07 §2.6, TestRule07GroupsReturnInPlace), when that order is one
// the load order allows.
func opGroupOffAndOn(w *opsWorld, s opsStep) {
	g := w.group(s.A)
	if g == nil || w.anyOutside() || w.orderBroken() {
		return
	}
	id := g.ID
	was, ids := w.now, w.st.GroupMods(id)
	if len(ids) == 0 || slices.ContainsFunc(ids, func(m string) bool { c, _ := app.UnloadableCause(w.st, w.st.Ix.ByID[m]); return c != "" }) || !w.groupOff(id) {
		return
	}
	slices.SortFunc(ids, func(a, b string) int { return strings.Compare(label(w.st, a), label(w.st, b)) })
	on := [][]string{ids}
	if s.B%2 == 1 {
		on = nil
		for _, m := range ids {
			on = append(on, []string{m})
		}
	}
	for _, x := range on {
		if !w.edit(opsEdit{say: "enable " + w.names(x), named: w.pkgs(x), call: func() error {
			return resultErr(view.Toggle(w.e.App, view.Inactive, w.object(x)))
		}}) {
			w.fail("group-off-and-on", "refused")
		}
	}
	if !slices.Equal(was.List, w.now.List) {
		w.fail("group-off-and-on", "the list was\n%v\nand is\n%v", was.List, w.now.List)
	}
}

// orderBroken: a Mod stands before one it loads after.
func (w *opsWorld) orderBroken() bool {
	r, err := w.e.App.Sort(true)
	w.must(err)
	for _, e := range r.Result.Edges {
		if e.From < len(w.st.List) && e.To < len(w.st.List) && e.From > e.To {
			return true
		}
	}
	return !slices.Contains(w.now.Pkgs, "ludeon.rimworld")
}

// opSort: Sort keeps every copy, adds only Core, keeps locks and the order in a locked group,
// and has nothing to do a second time (08 §1.1, §1.8).
func opSort(w *opsWorld, _ opsStep) {
	pl, split := w.st.Place(), false
	for i := range pl.Of {
		x := w.st.Groups.ByID(pl.Of[i])
		split = split || pl.Outside(i) && x != nil && (x.Lock || x.In != 0 && w.st.Groups.ByID(x.In).Lock)
	}
	w.edit(opsEdit{say: "sort", free: true, call: func() error { _, err := w.e.App.Sort(false); return err }, check: func(before, after *opsState) {
		var added []string
		if !slices.Contains(before.Pkgs, "ludeon.rimworld") {
			added = []string{after.List[slices.Index(after.Pkgs, "ludeon.rimworld")]}
		}
		w.sameMods(before, after, added...)
		w.sameGroups(before, after)
		for _, g := range before.g {
			b, ok := pl.Block[g.ID]
			if !g.Lock || !ok {
				continue
			}
			block := before.Pkgs[b[0]:b[1]]
			if i := slices.Index(after.Pkgs, block[0]); i+len(block) > len(after.Pkgs) || !slices.Equal(after.Pkgs[i:i+len(block)], block) {
				w.fail("sort-keeps-locks", "%s was\n%v\nand the list is\n%v", g.Name, block, after.Pkgs)
			}
		}
		if split {
			return // open: Sort can make another part of a split locked group its block, and then needs a second run
		}
		r, err := w.e.App.Sort(true)
		w.must(err)
		if !r.Sorted.Equal(w.st.List) || r.Groups.Encode() != w.st.Groups.Encode() {
			w.fail("sort-settles", "a second sort changes\n%s\nto %v\n%s", after.visible(), r.Changes, r.Groups.Encode())
		}
	}})
}

// opLockAndSort groups two Mods in the order their rules do not want, locks the group and sorts.
func opLockAndSort(w *opsWorld, s opsStep) {
	r, err := w.e.App.Sort(true)
	w.must(err)
	var pairs [][]string
	for _, e := range r.Result.Edges {
		if e.From >= len(w.st.List) || e.To >= len(w.st.List) {
			continue
		}
		a, b := w.st.List[e.From], w.st.List[e.To]
		if a.Instance != "" && b.Instance != "" && w.st.EntryKey(a) != "" && w.st.EntryKey(b) != "" {
			pairs = append(pairs, []string{a.Instance, b.Instance})
		}
	}
	if len(pairs) == 0 {
		return
	}
	p := pairs[s.A%len(pairs)]
	at := w.st.Position(p[0])
	if at > w.st.Position(p[1]) {
		at-- // it counts in the list without the Mod that moves
	}
	w.edit(opsEdit{say: fmt.Sprintf("move %s before %s", w.names(p[1:]), w.names(p[:1])), named: w.pkgs(p[1:]), call: func() error {
		return resultErr(view.Place(w.e.App, view.Active, w.object(p[1:]), at))
	}})
	w.newGroup(p, "Locked", nil)
	if x, _ := w.st.Groups.Of(w.pkgs(p)[0]); x != nil {
		opGroupLock(w, opsStep{A: slices.IndexFunc(w.st.Groups, func(y loadout.Group) bool { return y.ID == x.ID }), B: 1})
		opSort(w, s)
	}
}

// opPreview: dry runs and previews change nothing.
func opPreview(w *opsWorld, s opsStep) {
	var pkgs []string
	for _, e := range w.st.List {
		if e.Missing != "" {
			pkgs = append(pkgs, e.Missing)
		}
	}
	x := []struct {
		say  string
		call func() error
	}{
		{"sort --dry-run", func() error { _, err := w.e.App.Sort(true); return err }},
		{"save --dry-run", func() error { _, err := w.e.App.Save(true); return err }},
		{"preview the installed copies of " + fmt.Sprint(pkgs), func() error { return editErr(w.e.App.PreviewUseInstalled(pkgs)) }},
		{"preview complete dependencies", func() error { _, err := w.e.App.PreviewCompleteDependencies(); return err }},
	}[s.A%4]
	w.edit(opsEdit{say: x.say, quiet: true, call: x.call})
}

// opComplete: completing dependencies takes no Mod out of the list or its group (08 §1.5).
func opComplete(w *opsWorld, _ opsStep) {
	w.edit(opsEdit{say: "complete dependencies and sort", free: true, call: func() error { _, err := w.e.App.CompleteDependencies(); return err },
		check: func(before, after *opsState) {
			if left := without(before.List, after.List); slices.ContainsFunc(left, func(x string) bool { return !strings.HasSuffix(x, "?") }) {
				w.fail("no-Mod-lost", "%v left\n%v\nnow\n%v", left, before.List, after.List)
			}
			w.sameGroups(before, after)
		}})
}

// opSave: see save-round-trip.
func opSave(w *opsWorld, _ opsStep) {
	before := w.now
	w.trace = append(w.trace, "save")
	r, err := w.e.App.Save(false)
	if err != nil {
		w.say(" → refused: %v", err)
	}
	after := w.read()
	w.now = after
	if before.visible() != after.visible() || before.Undo != after.Undo || before.Redo != after.Redo {
		w.fail("save-round-trip", "before\n%s\nafter\n%s", before.stored(), after.stored())
	}
	if err != nil {
		if before.stored() != after.stored() {
			w.fail("refused-changes-nothing", "before\n%s\nafter\n%s", before.stored(), after.stored())
		}
		return
	}
	var file []string
	for _, x := range r.Tokens {
		file = append(file, loadout.GroupKey(x))
	}
	if !slices.Equal(file, after.Pkgs) || len(w.st.Changes()) != 0 || w.st.Latest.Groups != w.st.WS.Groups {
		w.fail("save-round-trip", "the file has\n%v\nthe list\n%v\nunsaved: %v", file, after.Pkgs, w.st.Changes())
	}
	for _, x := range r.Tokens {
		if !strings.Contains(after.File, "<li>"+x+"</li>") {
			w.fail("save-round-trip", "%s is not in\n%s", x, after.File)
		}
	}
	if (r.Version != 0) != (after.Versions == before.Versions+1) {
		w.fail("save-round-trip", "version %d, %d → %d versions", r.Version, before.Versions, after.Versions)
	}
	w.saved[w.st.Latest.N], w.file, w.wrote = after, after.Pkgs, true
}

// opReopen: closed and started again, RimArcho has the same list, groups, staging and history.
func opReopen(w *opsWorld, _ opsStep) {
	w.trace = append(w.trace, "restart")
	before := w.now
	w.e.App.Close()
	w.e.App = w.session()
	w.now = w.read()
	if before.stored() != w.now.stored() {
		w.fail("restart", "before\n%s\nafter\n%s", before.stored(), w.now.stored())
	}
}

// lastPlace is the note of where a disabled Mod was. An outside change that brings the Mod back
// leaves it in the groups until the next edit; nothing shows it.
var lastPlace = regexp.MustCompile(`,"prev":"[^"]*"`)

// opLoadVersion: a version comes back with its Mods, order and groups, as one step (07 §3.3).
func opLoadVersion(w *opsWorld, s opsStep) {
	var ns []int
	for n := range w.saved {
		ns = append(ns, n)
	}
	slices.Sort(ns)
	n := ns[s.A%len(ns)]
	want := w.saved[n]
	w.edit(opsEdit{say: fmt.Sprintf("load v%d", n), free: true, call: func() error { _, _, err := w.e.App.Checkout(fmt.Sprint("v", n)); return err },
		check: func(_, after *opsState) {
			if !slices.Equal(want.Pkgs, after.Pkgs) || lastPlace.ReplaceAllString(want.Groups, "") != lastPlace.ReplaceAllString(after.Groups, "") || want.world == after.world && !sameCopies(want.List, after.List) {
				w.fail("version-comes-back", "v%d was\n%s\nand is\n%s", n, want.visible(), after.visible())
			}
		}})
}

// sameCopies: the lists name the same copies, but for an entry that had none then. An entry
// that names a package finds a copy in SteamCMD's folder only while a save has it linked into
// Mods/, so that one may be without its copy again.
func sameCopies(was, is []string) bool {
	return slices.EqualFunc(was, is, func(a, b string) bool {
		return a == b || strings.HasSuffix(a, "?") || strings.Contains(a, "@steamcmd/") && strings.HasSuffix(b, "?")
	})
}

// park takes a copy from the disk, or brings it back.
func (w *opsWorld) park(c *opsCopy) {
	from, to := c.dir, filepath.Join(w.e.Root, "parked", strings.ReplaceAll(strings.TrimPrefix(c.dir, w.e.Root), string(filepath.Separator), "_"))
	if c.gone {
		from, to = to, from
	}
	c.gone = !c.gone
	w.e.Move(from, to)
	if c.workshop != "" && c.gone {
		w.e.Unsubscribe(c.workshop)
	} else if c.workshop != "" {
		w.e.Subscribe(c.workshop)
	}
}

// opJump goes several steps through the history at once (07 §3.3).
func opJump(w *opsWorld, s opsStep) {
	n, from, to := 1+s.A%4, &w.undo, &w.redo
	if s.B%2 == 1 {
		from, to = to, from
	}
	if len(*from) < n {
		return
	}
	w.trace = append(w.trace, fmt.Sprintf("history: %d steps %s", n, map[bool]string{true: "forward", false: "back"}[s.B%2 == 1]))
	steps := n
	if s.B%2 == 1 {
		steps = -n
	}
	_, err := w.e.App.StepTo(steps)
	w.must(err)
	cur := w.now
	for range n {
		*to = append(*to, w.mark(cur))
		cur = (*from)[len(*from)-1]
		*from = (*from)[:len(*from)-1]
	}
	w.now = w.read()
	w.say("\n      %s", w.shown())
	w.same("undo", cur, w.now)
	if w.now.Undo != len(w.undo) || w.now.Redo != len(w.redo) {
		w.fail("undo", "stacks %d and %d, want %d and %d", w.now.Undo, w.now.Redo, len(w.undo), len(w.redo))
	}
}

// opOtherList opens the home's second list, made as a copy of the first: each has its own
// Mods, groups, staging and history, as it was left (07 §1.2).
func opOtherList(w *opsWorld, _ opsStep) {
	w.trace = append(w.trace, "open the other list")
	if w.away.name == "" {
		_, err := w.e.App.NewPlan("other", "current")
		w.must(err)
		if s := w.read(); s.stored() != w.now.stored() {
			w.fail("lists-apart", "copying a list changed it:\n%s\n%s", w.now.stored(), s.stored())
		}
		first := *w.now
		first.Staged, first.Undo, first.Redo, first.Versions = nil, 0, 0, 1
		w.away = opsList{name: "other", now: &first, saved: map[int]*opsState{1: &first}}
	}
	_, err := w.e.App.UsePlan(w.away.name)
	w.must(err)
	w.opsList, w.away, w.wrote = w.away, w.opsList, false
	want := w.now
	w.now = w.read()
	w.say("\n      %s", w.shown())
	w.same("lists-apart", want, w.now)
	if want.Undo != w.now.Undo || want.Redo != w.now.Redo || want.Versions != w.now.Versions {
		w.fail("lists-apart", "left\n%s\nfound\n%s", want.stored(), w.now.stored())
	}
}

// opExport keeps the list as a RimArcho list file.
func opExport(w *opsWorld, _ opsStep) {
	if len(w.now.Pkgs) == 0 {
		return
	}
	w.trace = append(w.trace, "export the list")
	b, err := w.e.App.ExportLoadout(app.FormatArcho)
	w.must(err)
	w.exported = append(w.exported, opsExport{b, w.now})
}

// opImport: an exported list comes back with its Mods, order and groups; added to the list, it
// takes nothing away (07 §7.1, §7.3).
func opImport(w *opsWorld, s opsStep) {
	if len(w.exported) == 0 {
		return
	}
	x := w.exported[s.A%len(w.exported)]
	il, err := app.ParseList(x.data)
	w.must(err)
	merge := s.B%2 == 0
	if !merge {
		w.edit(opsEdit{say: "import the exported list", free: true, call: func() error { return editErr(w.e.App.ApplyImport(il, "file", false)) },
			check: func(_, after *opsState) {
				core := []string{"ludeon.rimworld"} // added when the list had none
				if !slices.Equal(x.was.Pkgs, after.Pkgs) && !slices.Equal(without(x.was.Pkgs, core), without(after.Pkgs, core)) {
					w.fail("import-comes-back", "exported\n%s\nimported\n%s", x.was.visible(), after.visible())
				}
				for _, p := range after.Pkgs {
					if a, b := groupPath(x.was.g, p), groupPath(after.g, p); a != b {
						w.fail("import-comes-back", "%s was in group %q and is in %q", p, a, b)
					}
				}
			}})
		return
	}
	add := without(x.was.Pkgs, w.now.Pkgs)
	w.edit(opsEdit{say: "add the exported list's Mods", named: add, free: true, call: func() error { return editErr(w.e.App.ApplyImport(il, "file", true)) },
		check: func(before, after *opsState) {
			if !slices.Equal(before.Pkgs, without(after.Pkgs, add)) {
				w.fail("no-Mod-lost", "the list was\n%v\nand is\n%v", before.Pkgs, after.Pkgs)
			}
		}})
}

func groupPath(g loadout.Groups, pkg string) string {
	if x, _ := g.Of(pkg); x != nil {
		return g.Path(x.ID)
	}
	return ""
}

// opDropInto drops Mods from Disabled at a place of a group.
func opDropInto(w *opsWorld, s opsStep) {
	g, ids := w.group(s.B), some(w.disabled(), s.A, s.B%2)
	if g == nil || len(ids) == 0 {
		return
	}
	at, id := 1+s.C%(len(w.st.List)+1), g.ID
	w.edit(opsEdit{say: fmt.Sprintf("enable %s at place %d in group %s", w.names(ids), at, g.Name), named: w.pkgs(ids), call: func() error {
		return resultErr(view.PlaceIn(w.e.App, view.Inactive, w.object(ids), at, id))
	}, check: func(_, after *opsState) { w.isOn(ids, after, len(ids) == 1) }})
}

// opGone takes a copy from the disk, or brings one back, and scans.
func opGone(w *opsWorld, s opsStep) {
	if len(w.copies) == 0 {
		return
	}
	c := w.copies[s.A%len(w.copies)]
	word := "gone from the disk: "
	if c.gone {
		word = "back on the disk: "
	}
	rel, _ := filepath.Rel(w.e.Root, c.dir)
	w.trace = append(w.trace, word+strings.TrimPrefix(c.pkg, "t.")+" ("+filepath.ToSlash(rel)+"), scan")
	w.park(c)
	_, err := w.e.App.Scan(false)
	w.must(err)
	before := w.now
	w.now = w.read()
	w.say("\n      %s", w.shown())
	if !slices.Equal(before.Pkgs, w.now.Pkgs) || before.Groups != w.now.Groups || before.Undo != w.now.Undo || before.Redo != w.now.Redo || before.Versions != w.now.Versions {
		w.fail("scan", "before\n%s\nafter\n%s", before.stored(), w.now.stored())
	}
}

// twoCopies: pkg is both in Mods/ and in the Workshop.
func (w *opsWorld) twoCopies(pkg string) bool {
	mods, workshop := false, false
	for _, c := range w.copies {
		if c.pkg == pkg && !c.gone {
			mods = mods || filepath.Base(filepath.Dir(c.dir)) == "Mods"
			workshop = workshop || c.workshop != ""
		}
	}
	return mods && workshop
}

// notTheGames names an entry that is not the copy the game loads: the one in Mods/ when there
// is one. Only for a list just read from a file that names the package (07 §4.1).
func (w *opsWorld) notTheGames() string {
	for _, x := range w.st.List {
		m := w.st.Ix.ByID[x.Instance]
		if m == nil {
			continue
		}
		for _, c := range w.copies {
			if c.pkg == m.PackageID && !c.gone && filepath.Base(filepath.Dir(c.dir)) == "Mods" && filepath.Base(m.RealPath) != filepath.Base(c.dir) {
				return m.PackageID + " is " + m.RealPath
			}
		}
	}
	return ""
}

// opOutside writes ModsConfig.xml as the game's own Mod list does. An unchanged list takes it
// in as one step; a changed one is left alone and the file kept as a version (07 §4.3).
func opOutside(w *opsWorld, s opsStep) {
	if !w.wrote {
		return // the change is the other list's (07 §4.3)
	}
	var list []string // of packages, each once
	for i, p := range w.now.Pkgs {
		if i == 0 || (i+s.A)%4 != 0 {
			list = append(list, p)
		}
	}
	for i, c := range w.copies {
		if (i+s.B)%5 == 0 && !c.gone && !slices.Contains(list, c.pkg) && !strings.Contains(c.dir, "steamcmd") {
			list = append(list, c.pkg)
		}
	}
	if n := len(list); n > 2 {
		i := 1 + s.C%(n-1)
		p := list[i]
		list = slices.Insert(slices.Delete(list, i, i+1), 1+(s.C/2)%(n-1), p)
	}
	// The file can name both copies of a Mod: the game loads the plain one (07 §4.1).
	file := slices.Clone(list)
	if n := len(list); n > 1 && s.C%3 == 0 {
		if p := list[1+s.B%(n-1)]; w.twoCopies(p) {
			file = slices.Insert(file, 1+s.A%n, p+"_steam")
		}
	}
	w.trace = append(w.trace, "ModsConfig.xml changed outside: "+strings.Join(file, " "))
	same := slices.Equal(w.file, w.now.Pkgs) // nothing the file did not have
	clean := same && len(w.st.Changes()) == 0
	w.file = list
	before := w.now
	w.outN++
	w.e.WriteModsConfig(fmt.Sprintf("1.6.4633 rev%d", 1262+w.outN), file...)
	after := w.read()
	w.now = after
	w.say("\n      %s", w.shown())
	mods := slices.ContainsFunc(list, func(p string) bool { return p != "ludeon.rimworld" })
	loaded := before.visible() != after.visible()
	switch {
	case loaded && !same:
		w.fail("outside-change", "loaded over unsaved changes: before\n%s\nafter\n%s", before.stored(), after.stored())
	case clean && mods && !slices.Equal(after.Pkgs, list):
		w.fail("outside-change", "the file has\n%v\nthe list\n%v", list, after.Pkgs)
	case clean && mods && w.notTheGames() != "":
		w.fail("the-game's-copy", "the file has\n%v\nand the list %s", file, w.notTheGames())
	case after.Undo != before.Undo+map[bool]int{true: 1}[loaded]:
		w.fail("one-step", "outside change, loaded %v: undo %d → %d", loaded, before.Undo, after.Undo)
	}
	w.sameGroups(before, after)
	if loaded {
		w.undo, w.redo = append(w.undo, w.mark(before)), nil
	}
	if after.Versions > before.Versions {
		vs, err := w.e.App.Store.Versions(w.st.Plan.ID)
		w.must(err)
		if loaded {
			w.saved[vs[0].N] = after
		}
	}
}
