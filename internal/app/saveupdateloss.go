package app

import (
	"encoding/json"
	"fmt"
	"slices"
	"sort"
	"time"

	"github.com/ToumanLin/RimArcho/internal/store"
)

// A Mod update that removed what a save uses (12 §4.9). The store keeps what each update
// took out of a Mod (store.UpdateLosses); a save that still names one of those Defs or types,
// with nothing else the list loads providing it, loses it: the game skips the object, and the
// save file keeps it only until it is written over. A Mod may move its old data over by its
// own code, which RimArcho cannot tell, so the row says "may".

// loadLosses indexes by name what updates removed from the Mods the save loads from.
func (s *saveAttr) loadLosses() error {
	cover := s.q.cover
	if cover == nil {
		cover = s.q.loaded
	}
	var todo []string
	for inst := range cover {
		if _, ok := s.m.losses[inst]; !ok {
			todo = append(todo, inst)
		}
	}
	if len(todo) > 0 {
		got, err := s.a.Store.UpdateLosses(todo)
		if err != nil {
			return err
		}
		for _, inst := range todo {
			s.m.losses[inst] = nil
		}
		for _, l := range got {
			s.m.losses[l.Instance] = append(s.m.losses[l.Instance], l)
		}
	}
	s.lostDefs, s.lostClasses = map[string][]store.Loss{}, map[string][]store.Loss{}
	for inst := range cover {
		for _, l := range s.m.losses[inst] {
			by := s.lostDefs
			if l.Kind == store.LossClass {
				by = s.lostClasses
			}
			by[l.Name] = append(by[l.Name], l)
		}
	}
	return nil
}

// lossesOf are the losses of name, or of the Def it is implied from (a corpse of a removed
// race). Several Mods may have lost one name: the first by instance ID stands for them.
func lossesOf(by map[string][]store.Loss, name string) []store.Loss {
	ls := by[name]
	if len(ls) == 0 {
		if b := impliedBase(name); b != "" {
			ls = by[b]
		}
	}
	return ls
}

// updateOf is the record of the Mod whose update removed name; nil: no update did.
func (s *saveAttr) updateOf(by map[string][]store.Loss, name string) *updateLost {
	ls := lossesOf(by, name)
	if len(ls) == 0 {
		return nil
	}
	l := ls[0]
	for _, x := range ls {
		if x.Instance < l.Instance || x.Instance == l.Instance && x.Seen > l.Seen {
			l = x
		}
	}
	u := s.out.updated[l.Instance]
	if u == nil {
		u = &updateLost{races: map[string]*OwnedRace{}, defs: map[string]*OwnedDefs{}}
		s.out.updated[l.Instance] = u
	}
	u.updated, u.seen = max(u.updated, l.Updated), max(u.seen, l.Seen)
	return u
}

// updateOfClass is updateOf for a Class value: any part of a generic one.
func (s *saveAttr) updateOfClass(c string) *updateLost {
	for _, p := range classParts(c) {
		if len(s.lostClasses[p]) > 0 {
			return s.updateOf(s.lostClasses, p)
		}
	}
	return nil
}

func (u *updateLost) addDef(by map[string][]store.Loss, name string, uses int) {
	var types []string
	for _, l := range lossesOf(by, name) {
		types = append(types, l.Type)
	}
	sort.Strings(types)
	t := types[0]
	d := u.defs[t]
	if d == nil {
		d = &OwnedDefs{Type: t}
		u.defs[t] = d
	}
	d.Defs++
	d.Uses += uses
	d.note(name, uses)
}

func (s *saveAttr) finishLosses() {
	for _, u := range s.out.updated {
		u.owned.Colonists = sortedRaces(u.races)
		u.owned.Defs = sortedDefs(u.defs)
		sort.Strings(u.owned.Classes)
		u.owned.Classes = dedupe(u.owned.Classes)
	}
}

// updateIssues adds a row for each Mod whose update removed what the save uses.
func (a *App) updateIssues(c *SaveCheck, owns *saveOwnership) {
	if owns == nil || len(owns.updated) == 0 {
		return
	}
	ignored := a.saveLossIgnores()
	for _, m := range c.Mods {
		u := owns.updated[m.Instance]
		if m.Instance == "" || u == nil || u.owned.Empty() || saveLossIgnored(ignored, m.Instance) >= u.seen {
			continue
		}
		is := SaveIssue{Kind: IssueUpdateRemoved, Level: LevelWarning, Mods: []SaveMod{m}, Owns: &u.owned, Updated: time.Unix(u.updated, 0),
			Fixes: []SaveFix{
				{Action: FixBackup, Label: "Back up", Command: "saves backup " + c.Save.Ref, Target: c.Save.Ref},
				{Action: FixIgnore, Label: "Ignore", Command: "saves ignore " + m.PackageID, Target: m.Instance},
			}}
		if u.owned.Severe() {
			is.Level = LevelError
		}
		c.add(is)
	}
}

// saveLossIgnoredKey holds the Mods whose removed content the player ignored (every warning
// offers ignore), a JSON list oldest first. An ignore holds until an update of the Mod
// removes more.
const saveLossIgnoredKey = "saves.loss.ignored"

// SaveLossIgnore is one ignored row.
type SaveLossIgnore struct {
	ID   string    `json:"id"`    // the Mod (Instance ID)
	UpTo int64     `json:"up_to"` // the newest loss it covers (store.Loss.Seen)
	Mod  string    `json:"mod,omitempty"`
	At   time.Time `json:"at"`
}

// IgnoredSaveLoss is a kind of IgnoredEntry: an update's removed content that saves use. Its
// ID is s:<Instance ID>.
const IgnoredSaveLoss = "save-loss"

func (a *App) saveLossIgnores() []SaveLossIgnore {
	var out []SaveLossIgnore
	json.Unmarshal([]byte(a.Store.Meta(saveLossIgnoredKey)), &out)
	return out
}

func saveLossIgnored(list []SaveLossIgnore, id string) int64 {
	for _, g := range list {
		if g.ID == id {
			return g.UpTo
		}
	}
	return -1
}

// IgnoreSaveLoss stops the warnings that updates of the Mod id removed content saves use,
// until another update removes more (undo: shows them again).
func (a *App) IgnoreSaveLoss(id string, undo bool) error {
	list := slices.DeleteFunc(a.saveLossIgnores(), func(g SaveLossIgnore) bool { return g.ID == id })
	if !undo {
		ix, err := a.Index()
		if err != nil {
			return err
		}
		m := ix.ByID[id]
		if m == nil {
			return fmt.Errorf("no such mod: %s", id)
		}
		upTo, err := a.Store.LastUpdateLoss(id)
		if err != nil {
			return err
		}
		if upTo == 0 {
			return fmt.Errorf("%s: no update removed anything from it", ix.Ref(id))
		}
		list = append(list, SaveLossIgnore{ID: id, UpTo: upTo, Mod: m.DisplayName(), At: a.Now().UTC()})
	}
	if len(list) > maxDismissed {
		list = list[len(list)-maxDismissed:]
	}
	if len(list) == 0 {
		return a.Store.SetMeta(saveLossIgnoredKey, "")
	}
	b, err := json.Marshal(list)
	if err != nil {
		return err
	}
	return a.Store.SetMeta(saveLossIgnoredKey, string(b))
}

// ignoredSaveLossEntries are the ignores still holding, for Ignored.
func (a *App) ignoredSaveLossEntries() []IgnoredEntry {
	var out []IgnoredEntry
	for _, g := range a.saveLossIgnores() {
		if last, err := a.Store.LastUpdateLoss(g.ID); err == nil && last > g.UpTo {
			continue // over: a newer update removed more
		}
		out = append(out, IgnoredEntry{ID: "s:" + g.ID, Kind: IgnoredSaveLoss, Mod: g.Mod, Key: "update removed content",
			What: "An update removed content your saves use", At: g.At})
	}
	return out
}
