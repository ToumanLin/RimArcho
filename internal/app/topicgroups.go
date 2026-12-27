package app

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"slices"
	"strings"

	"github.com/ToumanLin/RimArcho/internal/autotag"
	"github.com/ToumanLin/RimArcho/internal/loadout"
	"github.com/ToumanLin/RimArcho/internal/order"
)

// Group by topic (07 §2.7, GitHub #98): groups made from the suggested topic tags, for the
// Mods that are in no group. It is worked out and shown first (TopicGroups) and applied only
// as shown (ApplyTopicPlan).

const (
	topicLeast = 3  // a group is made for this many Mods or more
	topicLarge = 12 // and one of this many or more gets sub-groups
)

// TopicMod is a Mod and the group its topic puts it in.
type TopicMod struct {
	Instance, Name string
	Tag            string // the suggestion that decided ("" for none)
	Why            autotag.Why
	// Outside: its load order keeps it outside the group; Cause is the package it has to load
	// Before, or else after.
	Outside bool
	Cause   string
	Before  bool
}

// TopicGroup is one group of a preview, sub-groups after their parent.
type TopicGroup struct {
	ID    int // in the groups that would be stored
	In    int
	Name  string
	New   bool
	Total int // Mods in it once applied, its sub-groups' included
	Mods  []TopicMod
}

// TopicPlan is what Group by topic would do.
type TopicPlan struct {
	State  *LoadoutState
	Groups []TopicGroup
	// Few: Mods whose topic too few share, or whose group is locked; None: Mods with no topic. They stay ungrouped.
	Few, None []TopicMod
	Moved     int    // entries that change place
	Key       string // names this plan

	list   loadout.List
	groups loadout.Groups
	from   string // the list and groups it was made for (topicBase)
}

// topicBase names the list and the groups a plan starts from.
func topicBase(st *LoadoutState) string {
	return ListFingerprint(st.List) + "\n" + st.Groups.Encode()
}

// Adds is how many Mods it puts into groups.
func (p *TopicPlan) Adds() int {
	n := 0
	for _, g := range p.Groups {
		n += len(g.Mods)
	}
	return n
}

// ErrTopicChanged: the list is not the one the preview was made for.
var ErrTopicChanged = errors.New("The list changed since the preview. Look at it again.")

// TopicGroups works out Group by topic for the open list; name gives a tag's name in the
// player's language. Nothing is stored.
func (a *App) TopicGroups(name func(id string) string) (*TopicPlan, error) {
	st, err := a.Loadout()
	if err != nil {
		return nil, err
	}
	return a.topicPlan(st, name)
}

// ApplyTopicGroups works Group by topic out and carries it out, as one undo step.
func (a *App) ApplyTopicGroups(name func(id string) string) (*EditResult, *TopicPlan, error) {
	p, err := a.TopicGroups(name)
	if err != nil {
		return nil, nil, err
	}
	r, err := a.ApplyTopicPlan(p)
	return r, p, err
}

// ApplyTopicPlan carries out a preview exactly as shown, as one undo step, unless the list or
// its groups changed since. It works nothing out again: another session may hold older
// suggestions than the one that made the preview (a check writes new ones), and the window then
// refused every preview until it was restarted.
func (a *App) ApplyTopicPlan(p *TopicPlan) (*EditResult, error) {
	return a.edit("group topics", func(st *LoadoutState, l loadout.List) (loadout.List, []string, error) {
		if topicBase(st) != p.from {
			return nil, nil, ErrTopicChanged
		}
		st.Groups = p.groups.Clone()
		return p.list.Clone(), nil, nil
	})
}

// Shown is the plan without the state it was read from, to keep until the player answers.
func (p *TopicPlan) Shown() *TopicPlan {
	c := *p
	c.State = nil
	return &c
}

// topic is a top-level tag with the list's ungrouped Mods whose clearest tag is under it.
type topic struct {
	id   string
	subs []string // the vocabulary's, in its order
	mods []TopicMod
	sub  map[string]string // instance → its sub-tag
}

// topicsOf is every topic with its Mods, and those Mods' group keys by instance; a Mod with
// no clear topic goes to p.None.
func (a *App) topicsOf(st *LoadoutState, p *TopicPlan) (topics []*topic, key map[string]string) {
	by := map[string]*topic{}
	for _, id := range autotag.IDs {
		t := &topic{id: id, sub: map[string]string{}}
		for _, s := range autotag.SubsOf(id) {
			t.subs = append(t.subs, s.ID)
		}
		topics, by[id] = append(topics, t), t
	}
	ch := st.Ix.AutoTagChoices()
	key = map[string]string{}
	for _, e := range st.List {
		k := st.EntryKey(e)
		if k == "" || e.Instance == "" {
			continue
		}
		if g, _ := st.Groups.Of(k); g != nil {
			continue
		}
		m := st.Ix.ByID[e.Instance]
		key[e.Instance] = k
		x := TopicMod{Instance: e.Instance, Name: m.DisplayName()}
		var t *topic
		for _, s := range st.Ix.AutoTagsRaw(e.Instance) {
			top := autotag.Top(s.ID)
			// what the player hid or switched off is no topic; what they took as a tag is one
			if by[top] == nil || ch.Off[s.ID] || ch.Off[top] || ch.Hidden[m.LineageID][s.ID] || ch.Hidden[m.LineageID][top] {
				continue
			}
			if t == nil {
				t, x.Tag, x.Why = by[top], s.ID, s.Why
			}
			if top == t.id && s.ID != top {
				t.sub[e.Instance] = s.ID
				break
			}
		}
		if t == nil {
			p.None = append(p.None, x)
			continue
		}
		t.mods = append(t.mods, x)
	}
	return topics, key
}

func (a *App) topicPlan(st *LoadoutState, name func(id string) string) (*TopicPlan, error) {
	p := &TopicPlan{State: st, groups: st.Groups.Clone(), from: topicBase(st)}
	topics, key := a.topicsOf(st, p)
	ch := st.Ix.AutoTagChoices()
	label := func(id string) string {
		if n := ch.Mapped[id]; n != "" {
			return n
		}
		return name(id)
	}
	// find is the group of that name inside up, or 0
	find := func(n string, up int) int {
		for _, g := range p.groups {
			if g.In == up && strings.EqualFold(g.Name, n) {
				return g.ID
			}
		}
		return 0
	}
	add := func(id string, up int, mods []TopicMod) int {
		n := label(id)
		g, made := find(n, up), false
		if g == 0 {
			g, made = p.groups.NewID(), true
			p.groups = append(p.groups, loadout.Group{ID: g, Name: n, In: up})
		}
		for _, m := range mods {
			p.groups.Put(key[m.Instance], g, true)
		}
		p.Groups = append(p.Groups, TopicGroup{ID: g, In: up, Name: n, New: made, Mods: mods})
		return g
	}
	for _, t := range topics {
		if len(t.mods) == 0 {
			continue
		}
		g := find(label(t.id), 0)
		if g == 0 && len(t.mods) < topicLeast || g != 0 && p.groups.ByID(g).Lock {
			p.Few = append(p.Few, t.mods...)
			continue
		}
		// a large group's sub-topics; Mods of none, or of one with too few, are the group's own
		count := map[string]int{}
		for _, m := range t.mods {
			count[t.sub[m.Instance]]++
		}
		into := map[string]bool{}
		for _, s := range t.subs {
			large := len(t.mods) >= topicLarge && count[s] >= topicLeast && count[s] < len(t.mods)
			into[s] = count[s] > 0 && (large || g != 0 && find(label(s), g) != 0)
		}
		pick := func(sub string) []TopicMod {
			var out []TopicMod
			for _, m := range t.mods {
				if s := t.sub[m.Instance]; s == sub && into[s] || sub == "" && !into[s] {
					if sub != "" {
						m.Tag = sub
					}
					out = append(out, m)
				}
			}
			return out
		}
		g = add(t.id, 0, pick(""))
		for _, s := range t.subs {
			if into[s] {
				add(s, g, pick(s))
			}
		}
	}
	p.list = st.List
	if p.Adds() > 0 {
		if err := a.arrangeTopics(st, p); err != nil {
			return nil, err
		}
	}
	for i := range p.Groups {
		for _, g := range p.groups {
			if g.ID == p.Groups[i].ID || g.In == p.Groups[i].ID {
				p.Groups[i].Total += len(g.Mods)
			}
		}
	}
	h := sha256.Sum256([]byte(p.from + "\n" + p.groups.Encode() + "\n" + ListFingerprint(p.list)))
	p.Key = hex.EncodeToString(h[:8])
	return p, nil
}

// arrangeTopics brings the new groups together, by the sort with groups; the generated Mods
// stay last.
func (a *App) arrangeTopics(st *LoadoutState, p *TopicPlan) error {
	l, last := takeGenerated(st, st.List)
	in, err := a.SortInput(st, l)
	if err != nil {
		return err
	}
	r := order.SortGroups(in, p.groups)
	p.groups = outsideOf(p.groups, in, r.Outside)
	p.list = make(loadout.List, 0, len(st.List))
	for _, i := range r.Order {
		p.list = append(p.list, l[i])
	}
	p.list = append(p.list, last...)
	for _, c := range loadout.Diff(st.List, p.list, st.LineageOf) {
		if c.Kind == loadout.Moved {
			p.Moved++
		}
	}
	after := *st
	after.List, after.Groups = p.list, p.groups
	pl := after.Place()
	p.groups = p.groups.Settled(pl)
	out := map[string]bool{}
	for i, e := range p.list {
		out[e.Instance] = pl.Outside(i)
	}
	for i := range p.Groups {
		for j := range p.Groups[i].Mods {
			m := &p.Groups[i].Mods[j]
			if out[m.Instance] {
				_, x := p.groups.Of(st.EntryKey(loadout.Entry{Instance: m.Instance}))
				m.Outside, m.Cause, m.Before = true, x.Why, x.Before
			}
		}
	}
	// shown in the order they will have
	slices.SortStableFunc(p.Groups, func(x, y TopicGroup) int { return p.rank(x.ID) - p.rank(y.ID) })
	return nil
}

func (p *TopicPlan) rank(id int) int {
	return slices.IndexFunc(p.groups, func(g loadout.Group) bool { return g.ID == id })
}
