package app

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/ToumanLin/RimArcho/internal/env"
	"github.com/ToumanLin/RimArcho/internal/loadout"
	"github.com/ToumanLin/RimArcho/internal/order"
	"github.com/ToumanLin/RimArcho/internal/source"
	"github.com/ToumanLin/RimArcho/internal/store"
)

// A game list left with official content only never replaces the list RimArcho keeps (07
// §4.3 "Reset"). The game does it when mods fail to load, and a player who turns every mod
// off in its menu leaves the same file, so it stays a question: keep the list, or use the
// game's. Until it is answered nothing of that plan is written to the game, and whatever
// else happens to the file is recorded but never loaded.

// resetRecord is one user data folder's outside list that did not replace a plan's. A
// plan's records are the JSON array in the meta value store.ResetKey, the newest last.
type resetRecord struct {
	Root    string `json:"root"`    // store.UserDataKey
	Version int    `json:"version"` // the newest outside list
	// Base is the version the file held before (0 unknown). A file that holds it again, or
	// holds the plan's list, ends the question.
	Base int `json:"base,omitempty"`
	// Conflict is the unloaded outside version the reset took the place of; it comes back
	// when the file does.
	Conflict int `json:"conflict,omitempty"`
	// Kept: answered with "keep my list", and the file still holds Version.
	Kept bool `json:"kept,omitempty"`
}

// resetRecords reads a plan's records without the ones something else settled: the plan's
// record of the file names another version (a save, or an outside change an older RimArcho
// recorded), or it was answered and another plan has written the file since.
func (a *App) resetRecords(plan int64) ([]resetRecord, error) {
	raw := a.Store.Meta(store.ResetKey(plan))
	if raw == "" {
		return nil, nil
	}
	var all, out []resetRecord
	if err := json.Unmarshal([]byte(raw), &all); err != nil {
		return nil, fmt.Errorf("meta %s: %w", store.ResetKey(plan), err)
	}
	for _, r := range all {
		mcs, err := a.Store.ModsConfigStateAt(r.Root)
		if err != nil {
			return nil, err
		}
		if mcs.WriterPlan == plan && mcs.WriterVersion != r.Version || mcs.WriterPlan != plan && r.Kept {
			continue
		}
		out = append(out, r)
	}
	return out, nil
}

func (a *App) setResetRecords(plan int64, rs []resetRecord) error {
	value := ""
	if len(rs) > 0 {
		b, err := json.Marshal(rs)
		if err != nil {
			return err
		}
		value = string(b)
	}
	if a.Store.Meta(store.ResetKey(plan)) == value {
		return nil
	}
	return a.Store.SetMeta(store.ResetKey(plan), value)
}

// ListContent counts a list's entries by what they are.
type ListContent struct {
	Core, DLC int
	Own       int // Archo Monitor and the generated preference Mods
	Mods      int // everything else, installed or not
}

// officialOnly: at most Core and DLC.
func (c ListContent) officialOnly() bool { return c.Own+c.Mods == 0 }

// contentOf counts l as the game of ix has it. An entry that is not installed is told by
// its packageId.
func (a *App) contentOf(ix *Index, l loadout.List) (ListContent, error) {
	var c ListContent
	for _, en := range l {
		pkg := packageBase(strings.ToLower(en.Missing))
		official := order.IsOfficial(pkg)
		if en.Instance != "" {
			m := ix.ByID[en.Instance]
			if m == nil { // another game's copy
				var err error
				if m, err = a.Store.Mod(en.Instance); err != nil {
					return c, err
				}
			}
			if m != nil {
				pkg, official = packageBase(strings.ToLower(m.PackageID)), m.Kind == source.Official
			}
		}
		switch {
		case official && pkg == order.Official[0]:
			c.Core++
		case official:
			c.DLC++
		case pkg == MonitorPackage || pkg == LooksPackage || pkg == StylesPackage:
			c.Own++
		default:
			c.Mods++
		}
	}
	return c, nil
}

// resetResult is what a file change means for the plan's question.
type resetResult struct {
	records []resetRecord // the plan's other records
	// held: the change is only recorded; the list stays and no new conflict is set. rec is
	// then the question (its Version still to set), nil when the file is back to the kept
	// list and nothing is left to ask.
	held bool
	rec  *resetRecord
	// conflict: the file is back to the unloaded outside version from before the reset.
	conflict bool
	outside  ListContent
	kept     ListContent
}

// resetChange decides whether a file change opens, renews or ends the plan's question.
// When it does none of these (held is false) the ordinary rules of 07 §4.3 apply.
func (a *App) resetChange(c *fileChange) (*resetResult, error) {
	r := &resetResult{}
	all, err := a.resetRecords(c.plan.ID)
	if err != nil {
		return nil, err
	}
	var here *resetRecord
	asked := false
	for _, x := range all {
		if x.Root != c.root { // another game's file: its own question
			r.records = append(r.records, x)
			continue
		}
		if !x.Kept {
			v, err := a.Store.Version(c.plan.ID, x.Version)
			if err != nil {
				return nil, err
			}
			// A list the player made the same as the game's has nothing to ask about.
			if v == nil || c.read(v.Entries).Equal(c.cur) {
				continue
			}
			asked = true
		}
		here = &x
	}
	if back, err := a.backToKept(c, here); err != nil {
		return nil, err
	} else if back || asked && c.cur.Equal(c.list) {
		r.held = true
		r.conflict = here != nil && here.Conflict != 0 && !here.Kept && !c.cur.Equal(c.list)
		return r, nil
	}
	// Only its game version changed: an answered list does not ask again.
	if here != nil && here.Kept {
		v, err := a.Store.Version(c.plan.ID, here.Version)
		if err != nil {
			return nil, err
		}
		if v != nil && c.read(v.Entries).Equal(c.list) {
			r.held, r.rec = true, here
			return r, nil
		}
	}
	if r.outside, err = a.contentOf(c.ix, c.list); err != nil {
		return nil, err
	}
	if r.kept, err = a.contentOf(c.ix, c.cur); err != nil {
		return nil, err
	}
	if !asked && !(r.outside.officialOnly() && r.kept.Mods > 0) {
		return r, nil
	}
	rec := resetRecord{Root: c.root}
	if here != nil {
		rec.Base, rec.Conflict = here.Base, here.Conflict
	} else if c.ref != nil {
		rec.Base = c.ref.N
	}
	if c.ws.Conflict != 0 {
		rec.Conflict = c.ws.Conflict
	}
	r.held, r.rec = true, &rec
	return r, nil
}

// backToKept: the file holds the plan's list again, or what it held before the reset here
// recorded.
func (a *App) backToKept(c *fileChange, here *resetRecord) (bool, error) {
	if here == nil {
		return false, nil
	}
	if c.cur.Equal(c.list) || here.Base == 0 {
		return c.cur.Equal(c.list), nil
	}
	v, err := a.Store.Version(c.plan.ID, here.Base)
	if err != nil || v == nil {
		return false, err
	}
	return c.read(v.Entries).Equal(c.list), nil
}

// ResetQuestion asks whether a plan keeps its list or takes the game's, which was left
// without mods outside RimArcho (07 §4.3 "Reset"). Version is the game's list.
type ResetQuestion struct {
	ExternalConflict
	Kept    int // mods of the kept list: official content and RimArcho's own do not count
	Outside ListContent
}

// Lead is the question without its answers, in the CLI's words. It is true whether the game
// or the player emptied the list, and after another plan wrote the file.
func (q *ResetQuestion) Lead(from *env.Environment) string {
	return fmt.Sprintf("ModsConfig.xml changed outside RimArcho to %s (%s); the plan keeps its own list (%s)",
		outsideWords(q.Outside), q.Name(from), modCount(q.Kept))
}

func outsideWords(c ListContent) string {
	switch {
	case !c.officialOnly():
		return "a list with " + modCount(c.Mods+c.Own)
	case c.DLC > 0:
		return "only Core and DLC"
	case c.Core > 0:
		return "only Core"
	}
	return "an empty list"
}

func modCount(n int) string {
	if n == 1 {
		return "1 mod"
	}
	return fmt.Sprintf("%d mods", n)
}

// Choices are the two answers and the difference, as commands runnable from the
// environment from (Commands).
func (q *ResetQuestion) Choices(from *env.Environment) string {
	cmds := q.Commands(from)
	n := len(cmds)
	how := fmt.Sprintf("keep my list: %s; use the game's list: %s; see the difference: %s", cmds[n-1], cmds[n-2], cmds[n-3])
	if n == 4 {
		how = "first: " + cmds[0] + "; " + how
	}
	return how
}

// ResetQuestion is the open question of st's plan in st's game, nil when there is none.
func (a *App) ResetQuestion(st *LoadoutState) (*ResetQuestion, error) {
	return a.resetQuestion(st, st.Plan, st.List)
}

// ResetQuestions lists the open questions of every plan in st's game, st's first. It never loads or
// synchronizes a list, and reads nothing from st while no plan has a record.
func (a *App) ResetQuestions(st *LoadoutState) ([]*ResetQuestion, error) {
	if has, err := a.Store.HasResets(); err != nil || !has {
		return nil, err
	}
	var out []*ResetQuestion
	if q, err := a.ResetQuestion(st); err != nil {
		return nil, err
	} else if q != nil {
		out = append(out, q)
	}
	ps, err := a.Store.Plans()
	if err != nil {
		return nil, err
	}
	for _, p := range ps {
		if p.ID == st.Plan.ID || a.Store.Meta(store.ResetKey(p.ID)) == "" {
			continue
		}
		ws, err := a.Store.Workspace(p.ID)
		if err != nil {
			return nil, err
		}
		if ws == nil {
			continue
		}
		if q, err := a.resetQuestion(st, p, st.readList(ws.Entries)); err != nil {
			return nil, err
		} else if q != nil {
			out = append(out, q)
		}
	}
	return out, nil
}

// resetQuestion is p's question about st's file. A record of another game's file is asked
// there: this game's file still holds what the plan wrote.
func (a *App) resetQuestion(st *LoadoutState, p *store.Plan, cur loadout.List) (*ResetQuestion, error) {
	rs, err := a.resetRecords(p.ID)
	if err != nil {
		return nil, err
	}
	root := store.UserDataKey(st.Ix.Env.UserDataRoot)
	for _, r := range slices.Backward(rs) {
		if r.Kept || r.Root != root {
			continue
		}
		v, err := a.Store.Version(p.ID, r.Version)
		if err != nil {
			return nil, err
		}
		if v == nil {
			continue
		}
		list := st.readList(v.Entries)
		if list.Equal(cur) { // the player made it the same as the game's
			continue
		}
		q := &ResetQuestion{ExternalConflict: ExternalConflict{Plan: p, Env: st.Ix.Env, Version: r.Version, Current: p.ID == st.Plan.ID}}
		kept, err := a.contentOf(st.Ix, cur)
		if err != nil {
			return nil, err
		}
		q.Kept = kept.Mods
		q.Outside, err = a.contentOf(st.Ix, list)
		return q, err
	}
	return nil, nil
}

// Unwritten is what a save would change in the game: the changes since the newest version
// or, when there are none but this game still has the list the player did not keep, the
// changes from that one.
func (a *App) Unwritten(st *LoadoutState) []loadout.Change {
	if cs := st.Changes(); len(cs) > 0 {
		return cs
	}
	rs, err := a.resetRecords(st.Plan.ID)
	if err != nil {
		return nil
	}
	for _, r := range rs {
		if r.Kept && r.Root == store.UserDataKey(st.Ix.Env.UserDataRoot) {
			if v, err := a.Store.Version(st.Plan.ID, r.Version); err == nil && v != nil {
				return loadout.Diff(st.readList(v.Entries), st.List, st.LineageOf)
			}
		}
	}
	return nil
}

// ErrResetQuestion is wrapped by writes refused over an open question (ResetError).
var ErrResetQuestion = errors.New("open question")

// ResetError refuses to write a plan whose question is open. The window and the TUI ask it,
// then go on; the CLI and MCP print it with the answers as commands.
type ResetError struct {
	Question *ResetQuestion
	from     *env.Environment
}

func (e *ResetError) Unwrap() error { return ErrResetQuestion }

func (e *ResetError) Error() string {
	return fmt.Sprintf("%v: %s; nothing was written (%s)", ErrResetQuestion, e.Question.Lead(e.from), e.Question.Choices(e.from))
}

// refuseOpenReset refuses a write of st's plan while its question is open: it would put one
// of the two lists in the game without the player's choice.
func (a *App) refuseOpenReset(st *LoadoutState) error {
	q, err := a.ResetQuestion(st)
	if err != nil || q == nil {
		return err
	}
	return &ResetError{Question: q, from: st.Ix.Env}
}

// settleReset drops a plan's record of this folder: RimArcho has just written the file.
func (a *App) settleReset(plan int64, root string) error {
	rs, err := a.resetRecords(plan)
	if err != nil {
		return err
	}
	return a.setResetRecords(plan, slices.DeleteFunc(rs, func(r resetRecord) bool { return r.Root == store.UserDataKey(root) }))
}

// creditResetOpen says why a credit handoff must wait: the file it would rewrite holds a
// list its plan is asked about, or one not read yet that is. st and rec are the folder's,
// read without the sync other writes start with, so a change made in the game or another
// tool since RimArcho last saw the file is recorded here first, as any read records it
// (07 §4.3): the handoff's write would otherwise record that list as RimArcho's own, and
// the change — or the reset question — would never reach its list.
func (a *App) creditResetOpen(st *LoadoutState, rec *store.ModsConfigState) (*ResetError, error) {
	h := loadout.Hash(st.File.Raw)
	if err := a.finishGameWrite(st.Ix.Env.UserDataRoot, rec, h, a.Now().UTC()); err != nil {
		return nil, err
	}
	if !bytes.Equal(h, rec.Seen) {
		if bytes.Equal(h, rec.Written) {
			rec.Seen = h
		} else if err := a.attributeExternal(st, rec, h, a.Now().UTC()); err != nil {
			return nil, err
		}
		if err := a.Store.SetModsConfigStateAt(st.Ix.Env.UserDataRoot, rec); err != nil {
			return nil, err
		}
	}
	qs, err := a.ResetQuestions(st)
	if err != nil {
		return nil, err
	}
	for _, q := range qs {
		if q.Plan.ID == rec.WriterPlan || q.Plan.ID == st.Plan.ID {
			return &ResetError{Question: q, from: st.Ix.Env}, nil
		}
	}
	return nil, nil
}

// keepList answers a plan's question about the file in root with "keep my list". The
// record stays, marked, while the file holds that list, so the same file does not ask
// again; other games' questions stay open. It returns the version it answered, 0 when no
// question was open.
func (a *App) keepList(plan int64, root string) (int, error) {
	rs, err := a.resetRecords(plan)
	if err != nil {
		return 0, err
	}
	n, key := 0, store.UserDataKey(root)
	for i := range rs {
		if !rs[i].Kept && rs[i].Root == key {
			n, rs[i].Kept = rs[i].Version, true
		}
	}
	return n, a.setResetRecords(plan, rs)
}

// useOutside settles a plan's question when its list becomes version n, the game's list.
// Only the question about the file that held n ends; another game's file still differs.
func (a *App) useOutside(plan int64, n int) error {
	rs, err := a.resetRecords(plan)
	if err != nil || !slices.ContainsFunc(rs, func(r resetRecord) bool { return r.Version == n }) {
		return err
	}
	return a.setResetRecords(plan, slices.DeleteFunc(rs, func(r resetRecord) bool { return r.Version == n }))
}
