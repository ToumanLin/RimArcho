package view

import (
	"errors"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/loadout"
)

// A list's groups in the interface (07 §2.6, 16 §2.5, GitHub #98).

// BoardGroup is one group as the interface lists it.
type BoardGroup struct {
	ID   int    `json:"id"`
	Name string `json:"name"`
	In   int    `json:"in,omitempty"`
	Lock bool   `json:"lock,omitempty"`
}

// GroupWhy is the Mod because of which the last sort put a Mod outside its group: it has to
// load Before that one, or else after it.
type GroupWhy struct {
	Name   string `json:"name"`
	Before bool   `json:"before,omitempty"`
}

// BoardGroups are the open list's groups and what Enabled's rows have to do with them. The
// window works out the blocks from Of itself (listgroups.js, as loadout.Groups.Place), so a
// row it moves before Go answers is in its group at once.
type BoardGroups struct {
	Plan  int64            `json:"plan"` // the list, for its remembered folds
	List  []BoardGroup     `json:"list,omitempty"`
	Of    []int            `json:"of,omitempty"`    // per Enabled row: the group it belongs to; nil without groups
	Why   map[int]GroupWhy `json:"why,omitempty"`   // by Enabled row, for one outside its group
	Fixed []int            `json:"fixed,omitempty"` // Enabled rows no group can hold (LoadoutState.EntryKey)
}

// GroupsOf are st's groups as the board has them.
func GroupsOf(st *app.LoadoutState) *BoardGroups { return boardGroups(st) }

func boardGroups(st *app.LoadoutState) *BoardGroups {
	out := &BoardGroups{}
	if st.Plan != nil {
		out.Plan = st.Plan.ID
	}
	names := map[string]string{} // group key → display name
	for i, e := range st.List {
		k := st.EntryKey(e)
		if k == "" {
			out.Fixed = append(out.Fixed, i)
		}
		if len(st.Groups) == 0 {
			continue
		}
		if m := st.Ix.ByID[e.Instance]; m != nil {
			names[loadout.GroupKey(m.PackageID)] = m.DisplayName()
		}
	}
	if len(st.Groups) == 0 {
		return out
	}
	for _, g := range st.Groups {
		out.List = append(out.List, BoardGroup{ID: g.ID, Name: g.Name, In: g.In, Lock: g.Lock})
	}
	pl := st.Place()
	out.Of = pl.Of
	for i, e := range st.List {
		if !pl.Outside(i) {
			continue
		}
		if _, m := st.Groups.Of(st.EntryKey(e)); m != nil && m.Why != "" {
			n := names[m.Why]
			if n == "" {
				n = m.Why
			}
			if out.Why == nil {
				out.Why = map[int]GroupWhy{}
			}
			out.Why[i] = GroupWhy{Name: n, Before: m.Before}
		}
	}
	return out
}

// OutsideText says why a Mod sits outside the group named group (why.Name empty: the last
// sort said nothing about it).
func OutsideText(group string, why GroupWhy) string {
	switch {
	case why.Name == "":
		return Tf("In “%s”. Sort puts it back there when its load order allows.", group)
	case why.Before:
		return Tf("In “%s”. It has to load before %s, so it sits outside the group.", group, why.Name)
	}
	return Tf("In “%s”. It has to load after %s, so it sits outside the group.", group, why.Name)
}

func groupName(a *app.App, id int) string {
	if st, err := a.Loadout(); err == nil {
		if g := st.Groups.ByID(id); g != nil {
			return g.Name
		}
	}
	return ""
}

// NewGroup makes a group of enabled Mods, or an empty one inside parent.
func NewGroup(a *app.App, name string, o Object, parent int) (*Result, error) {
	_, id, err := a.NewGroup(name, o.Refs, parent)
	if errors.Is(err, app.ErrGroupName) {
		return nil, errors.New(T("A group needs a name"))
	}
	if err != nil {
		return nil, err
	}
	name = groupName(a, id)
	if len(o.Refs) == 0 {
		return &Result{Text: Tf("New group “%s”", name)}, nil
	}
	return &Result{Text: Tf("Put %s in “%s”", o.What, name)}, nil
}

// PutInGroup moves enabled Mods into a group (0: out of theirs).
func PutInGroup(a *app.App, o Object, id int) (*Result, error) {
	if _, err := a.PutInGroup(o.Refs, id); err != nil {
		return nil, err
	}
	if id == 0 {
		return &Result{Text: Tf("Took %s out of its group", o.What)}, nil
	}
	return &Result{Text: Tf("Put %s in “%s”", o.What, groupName(a, id))}, nil
}

// PlaceIn is Place for a drop or a step that knows the group the mods go into (0: none).
func PlaceIn(a *app.App, from Column, o Object, at, group int) (*Result, error) {
	st, err := a.Loadout()
	if err != nil {
		return nil, err
	}
	if from == Active {
		_, err = a.MoveBlock(o.IDs, at, group)
	} else {
		if r, err := takePlace(a, st, o.IDs); r != nil || err != nil {
			return r, err
		}
		if _, err = a.Enable(o.Refs, app.Placement{At: at, Group: &group}); err != nil {
			err = enableRefused(a, o.IDs, err)
		}
	}
	if err != nil {
		return nil, err
	}
	if st, err = a.Loadout(); err != nil {
		return nil, err
	}
	return &Result{Text: NowAt(st, o.What, o.IDs)}, nil
}

// RenameGroup names a group.
func RenameGroup(a *app.App, id int, name string) (*Result, error) {
	_, err := a.RenameGroup(id, name)
	if errors.Is(err, app.ErrGroupName) {
		return nil, errors.New(T("A group needs a name"))
	}
	if err != nil {
		return nil, err
	}
	return &Result{Text: Tf("Renamed to “%s”", groupName(a, id))}, nil
}

// LockGroup locks a group's order, or unlocks it.
func LockGroup(a *app.App, id int, on bool) (*Result, error) {
	if _, err := a.LockGroup(id, on); err != nil {
		return nil, err
	}
	if on {
		return &Result{Text: Tf("“%s”: order locked", groupName(a, id))}, nil
	}
	return &Result{Text: Tf("“%s”: order unlocked", groupName(a, id))}, nil
}

// SortGroup sorts one group and nothing else.
func SortGroup(a *app.App, id int) (*Result, error) {
	r, err := a.SortGroup(id)
	if err != nil {
		return nil, err
	}
	if len(r.Changes) == 0 {
		return &Result{Text: Tf("“%s” is in order already", groupName(a, id))}, nil
	}
	return &Result{Text: Tf("Sorted “%s”", groupName(a, id))}, nil
}

// MoveGroup moves a group whole.
func MoveGroup(a *app.App, id, at, parent int) (*Result, error) {
	if _, err := a.MoveGroup(id, at, parent); err != nil {
		return nil, err
	}
	return &Result{Text: Tf("%s moved", groupName(a, id))}, nil
}

// Ungroup removes a group and keeps its Mods.
func Ungroup(a *app.App, id int) (*Result, error) {
	name := groupName(a, id)
	if _, err := a.Ungroup(id); err != nil {
		return nil, err
	}
	return &Result{Text: Tf("Ungrouped “%s”. Its Mods stay in the list.", name)}, nil
}

// DisableGroup disables every Mod of a group; enabled again, each is back in it.
func DisableGroup(a *app.App, id int) (*Result, error) {
	st, err := a.Loadout()
	if err != nil {
		return nil, err
	}
	ids := st.GroupMods(id)
	if len(ids) == 0 {
		return nil, errors.New(T("The group has no enabled Mods"))
	}
	if _, err := a.Disable(ObjectOf(st, ids).Refs); err != nil {
		return nil, err
	}
	return &Result{Text: Tf("Disabled “%s”: %s", st.Groups.ByID(id).Name, Plural(len(ids), "mod"))}, nil
}

// TopicModView is a Mod of a Group by topic preview: why its topic is that, and for one that
// will sit outside the group, why.
type TopicModView struct {
	Name    string `json:"name"`
	Why     string `json:"why,omitempty"`
	Outside string `json:"outside,omitempty"`
}

// TopicGroupView is a group of the preview, sub-groups after their parent.
type TopicGroupView struct {
	Name  string         `json:"name"`
	Sub   bool           `json:"sub,omitempty"`
	New   bool           `json:"new,omitempty"`
	Own   bool           `json:"own,omitempty"` // named after a tag of the player's
	Total int            `json:"total"`
	Mods  []TopicModView `json:"mods"`
}

// TopicView is what Group by topic would do (07 §2.7).
type TopicView struct {
	Key    string           `json:"key"`
	Adds   int              `json:"adds"`
	Moved  int              `json:"moved"`
	Groups []TopicGroupView `json:"groups"`
	Few    []TopicModView   `json:"few"`
	Loose  []TopicModView   `json:"loose"`
	None   []TopicModView   `json:"none"`

	Plan *app.TopicPlan `json:"-"` // what ApplyTopicGroups carries out
}

// TopicGroups previews Group by topic; nothing changes.
func TopicGroups(a *app.App) (*TopicView, error) {
	p, err := a.TopicGroups(AutoTagText)
	if err != nil {
		return nil, err
	}
	names := map[string]string{}
	for _, m := range p.State.Ix.Mods {
		if k := loadout.GroupKey(m.PackageID); names[k] == "" || p.State.Position(m.ID) > 0 {
			names[k] = m.DisplayName()
		}
	}
	mods := func(in []app.TopicMod, group string) []TopicModView {
		out := make([]TopicModView, 0, len(in))
		for _, m := range in {
			v := TopicModView{Name: m.Name}
			if m.Tag != "" {
				v.Why = app.AutoTagWhy(m.Why, Tf)
				if n := AutoTagText(m.Tag); n != group {
					v.Why = n + " · " + v.Why
				}
			}
			if m.Outside {
				why := GroupWhy{Name: names[m.Cause], Before: m.Before}
				if why.Name == "" {
					why.Name = m.Cause
				}
				v.Outside = OutsideText(group, why)
			}
			out = append(out, v)
		}
		return out
	}
	v := &TopicView{Plan: p.Shown(), Key: p.Key, Adds: p.Adds(), Moved: p.Moved, Groups: []TopicGroupView{}, Few: mods(p.Few, ""), Loose: mods(p.Loose, ""), None: mods(p.None, "")}
	for _, g := range p.Groups {
		v.Groups = append(v.Groups, TopicGroupView{Name: g.Name, Sub: g.In != 0, New: g.New, Own: g.Own, Total: g.Total, Mods: mods(g.Mods, g.Name)})
	}
	return v, nil
}

// ApplyTopicGroups carries out the preview p as shown.
func ApplyTopicGroups(a *app.App, p *app.TopicPlan) (*Result, error) {
	_, err := a.ApplyTopicPlan(p)
	if errors.Is(err, app.ErrTopicChanged) {
		return nil, errors.New(T(app.ErrTopicChanged.Error()))
	}
	if err != nil {
		return nil, err
	}
	return &Result{Text: Tf("Grouped %s by topic", Plural(p.Adds(), "mod"))}, nil
}
