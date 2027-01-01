package app

import (
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/ToumanLin/RimArcho/internal/env"
	"github.com/ToumanLin/RimArcho/internal/loadout"
	"github.com/ToumanLin/RimArcho/internal/store"
)

// attributeExternal handles a ModsConfig.xml whose hash is neither the one RimArcho last
// saw nor the one it last wrote (07 §4.3). The change belongs to the plan that last wrote
// the file — possibly another plan of this environment, or a plan of another environment
// sharing the user data folder — with entries resolved by the game that wrote it (07 §4.2).
// Without a usable record it belongs to the current plan. A file that only differs in
// format from the version the file is known to hold is no change.
//
// The record then names that plan and the new version as what the file holds, so the next
// check compares against it. mcs is updated in place; the caller stores it.
func (a *App) attributeExternal(st *LoadoutState, mcs *store.ModsConfigState, h []byte, now time.Time) error {
	fc, err := a.readFileChange(st, mcs)
	if err != nil {
		return err
	}
	mcs.Seen = h
	if fc.ref != nil && fc.ref.GameVersion == st.File.Version && fc.read(fc.ref.Entries).Equal(fc.list) {
		// Rewritten by the game or another tool without a real change (formatting).
		return nil
	}
	target, tenv, list, cur, ref := fc.plan, fc.ix.Env, fc.list, fc.cur, fc.ref
	clean := ref == nil || cur.Equal(fc.read(ref.Entries))
	// A list left without mods is never loaded by itself (resetquestion.go).
	reset, err := a.resetChange(fc)
	if err != nil {
		return err
	}
	n, err := a.Store.AddVersion(target.ID, &store.Version{Created: now, Source: "external", Entries: list.Encode(), Groups: fc.ws.Groups,
		GameVersion: st.File.Version, Note: "ModsConfig.xml changed outside RimArcho" + fc.leftOut})
	if err != nil {
		return err
	}
	c := &ExternalConflict{Plan: target, Env: tenv, Version: n, Current: target.ID == st.Plan.ID}
	switch {
	case reset.held:
		err = a.holdReset(st, mcs, c, fc.ws, reset, now)
	case clean:
		err = a.loadOutside(st, c, fc.ws, list, cur, ref, fc.leftOut, now)
	default:
		fc.ws.Conflict, fc.ws.Updated = n, now
		st.Notices = append(st.Notices, fmt.Sprintf("ModsConfig.xml changed outside RimArcho: kept as %s, not loaded because the plan changed since it was saved (%s)",
			c.Name(st.Ix.Env), strings.Join(c.Commands(st.Ix.Env), "; "))+fc.leftOut)
		err = a.Store.SetWorkspace(fc.ws)
	}
	if err != nil {
		return err
	}
	if !reset.held {
		if err := a.setResetRecords(target.ID, reset.records); err != nil {
			return err
		}
	}
	mcs.WriterPlan, mcs.WriterVersion, mcs.WriterEnv = target.ID, n, tenv.ID
	return nil
}

// fileChange is what ModsConfig.xml holds beside the plan its outside changes belong to.
type fileChange struct {
	plan *store.Plan
	ix   *Index // the game that wrote the file
	root string // store.UserDataKey of the file's folder
	ws   *store.Workspace
	read func(entries string) loadout.List
	cur  loadout.List   // the plan's list
	list loadout.List   // the file's
	ref  *store.Version // what the file was known to hold; nil unknown
	// leftOut says which copies the file names and the game does not load (leftOutCopies).
	leftOut string
}

func (a *App) readFileChange(st *LoadoutState, mcs *store.ModsConfigState) (*fileChange, error) {
	w, err := a.writerPlan(st, mcs)
	if err != nil {
		return nil, err
	}
	c := &fileChange{plan: w.plan, ix: w.ix, root: store.UserDataKey(st.Ix.Env.UserDataRoot)}
	var res []loadout.Resolution
	c.list, res = w.reg.FromTokens(st.File.Active)
	c.leftOut = leftOutCopies(w.ix, w.reg, res)
	c.read = func(entries string) loadout.List {
		l, _ := w.reg.OneCopy(w.reg.Heal(a.localizer(w.ix.Env.GameID, w.reg, nil)(followGone(w.ix, loadout.Decode(entries)))))
		return l
	}
	// The version the file was known to hold: the writer's, else (no record) the newest.
	if c.plan.ID == mcs.WriterPlan && mcs.WriterVersion > 0 {
		if c.ref, err = a.Store.Version(c.plan.ID, mcs.WriterVersion); err != nil {
			return nil, err
		}
	}
	if c.ref == nil {
		if c.ref, err = a.Store.LatestVersion(c.plan.ID); err != nil {
			return nil, err
		}
	}
	if c.ws, err = a.planWorkspace(c.plan); err != nil {
		return nil, err
	}
	c.cur = c.read(c.ws.Entries)
	return c, nil
}

// leftOutCopies names the Mods of which the file names two copies, and the copy of each that
// is left out because the game does not load it, as the end of a note. "" for none.
func leftOutCopies(ix *Index, reg *loadout.Registry, res []loadout.Resolution) string {
	out := ""
	for _, r := range res {
		m := ix.ByID[r.Instance]
		if r.Via != "other-copy" || m == nil {
			continue
		}
		at := "Mods/" + reg.Folder(m.ID)
		if ws := m.WorkshopID(); ws != "" {
			at = "Workshop " + ws
		}
		out += fmt.Sprintf("; %s is there twice: left out the copy the game does not load (%s)", analysisName(m), at)
	}
	return out
}

// loadOutside loads an outside change (c) into the unedited plan ws, from its list cur, in
// one undoable step.
func (a *App) loadOutside(st *LoadoutState, c *ExternalConflict, ws *store.Workspace, list, cur loadout.List, ref *store.Version, leftOut string, now time.Time) error {
	// Undo puts back the list as stored, like any edit's undo: cur is how the writer's game
	// reads it (localized, healed), which would rebind entries other games resolve.
	stored := ws.Entries
	if !cur.Equal(list) { // the same list read through another copy of a Mod is no step
		ws.Entries = list.Encode()
	}
	ws.OriginVersion, ws.OriginKind, ws.Conflict = c.Version, "external", 0
	note := fmt.Sprintf("ModsConfig.xml changed outside RimArcho: loaded as %s", c.Name(st.Ix.Env)) + leftOut
	// Mods the change left out are said, here and on the can it run page, until the
	// player keeps the change or puts the list back (VM run B8).
	if dropped := removedEntries(cur, list, st.LineageOf); ref != nil && dropped > 0 {
		if err := a.Store.SetMeta(droppedKey(c.Plan.ID), fmt.Sprintf("%d %d", ref.N, c.Version)); err != nil {
			return err
		}
		note += fmt.Sprintf("; %d mods left the list (v%d has them)", dropped, ref.N)
	}
	st.Notices = append(st.Notices, note)
	ws.Updated = now
	return a.editWorkspace(ws, stored, "external", nil)
}

// holdReset records an outside change (c) that opened, renewed or ended the plan's
// question; its list stays as it is. The caller names c as what the file holds.
func (a *App) holdReset(st *LoadoutState, mcs *store.ModsConfigState, c *ExternalConflict, ws *store.Workspace, r *resetResult, now time.Time) error {
	records, conflict := r.records, 0
	switch {
	case r.rec != nil:
		r.rec.Version = c.Version
		records = append(records, *r.rec)
		if r.rec.Kept {
			break
		}
		q := &ResetQuestion{ExternalConflict: *c, Kept: r.kept.Mods, Outside: r.outside}
		st.Notices = append(st.Notices, fmt.Sprintf("%s (%s)", q.Lead(st.Ix.Env), q.Choices(st.Ix.Env)))
	case r.conflict:
		conflict = c.Version
		st.Notices = append(st.Notices, fmt.Sprintf("ModsConfig.xml has the earlier outside change again: kept as %s, not loaded (%s)",
			c.Name(st.Ix.Env), strings.Join(c.Commands(st.Ix.Env), "; ")))
	default:
		st.Notices = append(st.Notices, fmt.Sprintf("ModsConfig.xml has the kept list again (%s)", c.Name(st.Ix.Env)))
	}
	// The file no longer holds what RimArcho wrote. The same bytes coming back are a change
	// too: otherwise the question would stay, and the next reset would not be noticed.
	mcs.Written = nil
	if err := a.setResetRecords(c.Plan.ID, records); err != nil {
		return err
	}
	if ws.Conflict == conflict {
		return nil
	}
	ws.Conflict, ws.Updated = conflict, now
	return a.Store.SetWorkspace(ws)
}

// fileWriter is the plan an outside change belongs to, and the game that wrote the file.
type fileWriter struct {
	plan *store.Plan
	ix   *Index
	reg  *loadout.Registry
}

// writerPlan is the plan an external change of the folder's ModsConfig.xml belongs to, with
// the index and registry of the game that wrote it: the record's writer when it still exists,
// else the current plan.
func (a *App) writerPlan(st *LoadoutState, mcs *store.ModsConfigState) (*fileWriter, error) {
	if mcs.WriterPlan == st.Plan.ID && mcs.WriterPlan != 0 && (mcs.WriterEnv == "" || mcs.WriterEnv == st.Ix.Env.ID) {
		return &fileWriter{st.Plan, st.Ix, st.Reg}, nil
	}
	var p *store.Plan
	if mcs.WriterPlan != 0 {
		var err error
		if p, err = a.Store.PlanByID(mcs.WriterPlan); err != nil {
			return nil, err
		}
	}
	if p == nil {
		// No usable record (none yet, or the writer was deleted): the game's current list,
		// not a list the session opened (07 §4.3; VM 2026-12-03).
		cur, err := a.Store.CurrentPlan(st.Ix.Env.ID)
		if err != nil {
			return nil, err
		}
		if cur == nil {
			cur = st.Plan
		}
		return &fileWriter{cur, st.Ix, st.Reg}, nil
	}
	// Lists are shared by every game: the entries are read as the game that wrote them.
	if mcs.WriterEnv == "" || mcs.WriterEnv == st.Ix.Env.ID {
		return &fileWriter{p, st.Ix, st.Reg}, nil
	}
	e, err := a.Store.EnvByID(mcs.WriterEnv)
	if err != nil {
		return nil, err
	}
	if e == nil {
		return &fileWriter{p, st.Ix, st.Reg}, nil
	}
	ix, err := a.loadIndex(e)
	if err != nil {
		return nil, err
	}
	reg, _, _, _, err := a.registry(ix)
	if err != nil {
		return nil, err
	}
	return &fileWriter{p, ix, reg}, nil
}

// ExternalConflict is a plan's external ModsConfig.xml version that was not loaded because
// the plan had changed since it was written (07 §4.3: "an outside version has not been loaded").
type ExternalConflict struct {
	Plan    *store.Plan
	Env     *env.Environment // the plan's environment
	Version int
	// Current: the plan is the current plan of the invocation's environment.
	Current bool
}

// Name is "plan:<name> v<n>", with the environment first when it is not from.
func (c *ExternalConflict) Name(from *env.Environment) string {
	s := fmt.Sprintf("%s v%d", PlanRef(c.Plan), c.Version)
	if from == nil || c.Env.ID != from.ID {
		s = "env:" + c.Env.Name + " " + s
	}
	return s
}

// Commands are the three ways out — see the difference, load it, ignore it — runnable from
// the environment from: a plan that is not the current one is selected first.
func (c *ExternalConflict) Commands(from *env.Environment) []string {
	pre := "archo "
	var out []string
	if from == nil || c.Env.ID != from.ID {
		pre = "archo --env " + quoteArg(c.Env.Name) + " "
	}
	if !c.Current || from == nil || c.Env.ID != from.ID {
		out = append(out, pre+"plan use "+quoteArg(c.Plan.Name))
	}
	return append(out,
		fmt.Sprintf("%sloadout diff v%d workspace", pre, c.Version),
		fmt.Sprintf("%sloadout checkout v%d", pre, c.Version),
		pre+"loadout ignore-external")
}

// Conflicts lists the plans with an unloaded external version, the current plan first.
func (a *App) Conflicts(st *LoadoutState) ([]*ExternalConflict, error) {
	var out []*ExternalConflict
	if st.WS.Conflict != 0 {
		out = append(out, &ExternalConflict{Plan: st.Plan, Env: st.Ix.Env, Version: st.WS.Conflict, Current: true})
	}
	ps, err := a.Store.Plans()
	if err != nil {
		return nil, err
	}
	for _, p := range ps {
		if p.ID == st.Plan.ID {
			continue
		}
		ws, err := a.Store.Workspace(p.ID)
		if err != nil {
			return nil, err
		}
		if ws != nil && ws.Conflict != 0 {
			out = append(out, &ExternalConflict{Plan: p, Env: st.Ix.Env, Version: ws.Conflict})
		}
	}
	return out, nil
}

// ErrExternalConflict is wrapped by writes refused over an unloaded external version.
var ErrExternalConflict = errors.New("unloaded external change")

// writeBlocker is the unloaded external version a write of st would overwrite unseen
// (07 §4.1 item 1): the plan's own only. Another plan's unloaded version does not block
// this plan: it is kept in that plan's history and stays marked there, and writing the
// plan the player chose is what they asked for (player feedback 2026-11-18: an edit by
// another tool blocked every other list until the player switched to the one it belonged to).
func (a *App) writeBlocker(st *LoadoutState) (*ExternalConflict, error) {
	if st.WS.Conflict != 0 {
		return &ExternalConflict{Plan: st.Plan, Env: st.Ix.Env, Version: st.WS.Conflict, Current: true}, nil
	}
	return nil, nil
}

// conflictError is the refusal of a write over an unloaded external version.
func conflictError(st *LoadoutState, c *ExternalConflict) error {
	cmds := c.Commands(st.Ix.Env)
	n := len(cmds)
	how := fmt.Sprintf("see the difference: %s; load it: %s; ignore it: %s", cmds[n-3], cmds[n-2], cmds[n-1])
	if n == 4 {
		how = "first " + cmds[0] + ", then " + how
	}
	return fmt.Errorf("%w: ModsConfig.xml changed outside RimArcho and %s was not loaded; nothing was written (%s)",
		ErrExternalConflict, c.Name(st.Ix.Env), how)
}

// IgnoreExternal clears the current plan's "unloaded external version" mark (07 §4.3,
// `loadout ignore-external`) or answers its reset question with "keep my list"; the
// version stays in the history. It returns the version
// that was ignored, 0 when there was none.
func (a *App) IgnoreExternal() (int, *LoadoutState, error) {
	unlock, err := a.lockLaunch()
	if err != nil {
		return 0, nil, err
	}
	defer unlock()

	st, err := a.Loadout()
	if err != nil {
		return 0, nil, err
	}
	n, err := a.keepList(st.Plan.ID, st.Ix.Env.UserDataRoot)
	if err != nil {
		return 0, nil, err
	}
	if st.WS.Conflict == 0 {
		return n, st, nil
	}
	n, st.WS.Conflict = st.WS.Conflict, 0
	return n, st, a.Store.SetWorkspace(st.WS)
}

// DismissConflict is IgnoreExternal for the UI's "ignore it" (16 §2.5). With a plan name
// it clears that plan's mark instead, without making it current: the card on another
// list's Can it run is settled where it is shown.
func (a *App) DismissConflict(plan ...string) error {
	if len(plan) == 0 || plan[0] == "" {
		_, _, err := a.IgnoreExternal()
		return err
	}
	unlock, err := a.lockLaunch()
	if err != nil {
		return err
	}
	defer unlock()
	p, err := a.Store.PlanByName(plan[0])
	if err != nil {
		return err
	}
	if p == nil {
		return fmt.Errorf("no list %q", plan[0])
	}
	e, err := a.Env()
	if err != nil {
		return err
	}
	if _, err := a.keepList(p.ID, e.UserDataRoot); err != nil {
		return err
	}
	ws, err := a.Store.Workspace(p.ID)
	if err != nil || ws == nil || ws.Conflict == 0 {
		return err
	}
	ws.Conflict = 0
	return a.Store.SetWorkspace(ws)
}

// removedEntries counts the entries of before that after does not have.
func removedEntries(before, after loadout.List, lineage func(string) string) int {
	n := 0
	for _, c := range loadout.Diff(before, after, lineage) {
		if c.Kind == loadout.Removed {
			n++
		}
	}
	return n
}

func droppedKey(plan int64) string { return fmt.Sprintf("external-dropped:%d", plan) }

// DroppedByOutsideChange: the list was loaded from an outside change (to) that left out mods
// of the version before it (from), and the player has not answered yet. 0, 0 otherwise: no
// such change, or the list was edited, checked out or loaded again since.
func (a *App) DroppedByOutsideChange(st *LoadoutState) (from, to int) {
	if st.WS == nil || st.WS.OriginKind != "external" || st.WS.Conflict != 0 {
		return 0, 0
	}
	if _, err := fmt.Sscanf(a.Store.Meta(droppedKey(st.Plan.ID)), "%d %d", &from, &to); err != nil || to != st.WS.OriginVersion {
		return 0, 0
	}
	if v, err := a.Store.Version(st.Plan.ID, to); err != nil || v == nil || v.Entries != st.WS.Entries {
		return 0, 0
	}
	return from, to
}

// KeepOutsideChange: the player keeps the list an outside change left mods out of; the
// question is not asked again.
func (a *App) KeepOutsideChange() error {
	st, err := a.Loadout()
	if err != nil {
		return err
	}
	return a.Store.SetMeta(droppedKey(st.Plan.ID), "")
}
