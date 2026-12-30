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

// Group by topic (07 §2.7, GitHub #98): groups made from the player's own tags, then from the
// suggested ones, for the Mods that are in no group or in one it made before. It is worked out and shown first (TopicGroups) and applied only
// as shown (ApplyTopicPlan).

const (
	topicLeast = 3  // a group is made for this many Mods or more
	topicLarge = 12 // and one of a suggested tag, this many or more, gets sub-groups
	// topicRounds bounds the tries at a grouping with no Mod outside its group
	topicRounds = 12
)

// TopicMod is a Mod and the group its topic puts it in.
type TopicMod struct {
	Instance, Name string
	Tag            string // the suggestion that decided ("" for the player's own tag, or none)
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
	Own   bool // named after a tag of the player's; else a suggested one
	Total int  // Mods in it once applied, its sub-groups' included
	Mods  []TopicMod
}

// TopicPlan is what Group by topic would do.
type TopicPlan struct {
	State  *LoadoutState
	Groups []TopicGroup
	// Few: Mods whose tags too few share, or whose group is locked; Loose: Mods the load order
	// keeps out of every group they could be in; None: Mods with no tag. They stay ungrouped.
	Few, Loose, None []TopicMod
	Moved            int    // entries that change place
	Key              string // names this plan

	adds   int
	list   loadout.List
	groups loadout.Groups
	from   string // the list and groups it was made for (topicBase)
}

// topicBase names the list and the groups a plan starts from.
func topicBase(st *LoadoutState) string {
	return ListFingerprint(st.List) + "\n" + st.Groups.Encode()
}

// Adds is how many Mods it puts into a group they are not in now.
func (p *TopicPlan) Adds() int { return p.adds }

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

// topicOption is a group a Mod could go into: one of the player's tags, or else a suggestion.
type topicOption struct {
	name string // the group's
	tag  string // the suggestion's id; "" for the player's own tag
	top  string // its top-level tag
	sub  string // the sub-tag that decides the sub-group, "" for none; ownSub+name: the player's
	why  autotag.Why
}

// ownSub marks a sub-group named after a sub-tag of the player's (07 §6.1).
const ownSub = "tag:"

// ownTopic is the group of the player's tag t: itself, or for a sub-tag its parent and the
// sub-group; a Mod with the parent and a sub-tag of it among tags goes under the sub-tag.
func ownTopic(ix *Index, t string, tags []string) topicOption {
	if up := ix.TagParents[strings.ToLower(t)]; up != "" {
		return topicOption{name: up, sub: ownSub + t}
	}
	for _, s := range tags {
		if strings.EqualFold(ix.TagParents[strings.ToLower(s)], t) {
			return topicOption{name: t, sub: ownSub + s}
		}
	}
	return topicOption{name: t}
}

// topicPick is a Mod to be grouped, with its options in the order they are tried.
type topicPick struct {
	mod     TopicMod
	key     string // group key
	was     string // the path of the group it is in now
	options []topicOption
	barred  map[string]bool // folded group names its load order keeps it out of
	noSub   bool            // the same for its suggestion's sub-group
	at      int             // the option taken, -1 none
}

// reopen takes the groups Group by topic made, and nobody changed since, out of the plan, so
// that running it again groups their Mods anew; it returns their ids by folded path. A group is
// the player's own once it is locked, renamed, or holds a Mod they put there.
func (p *TopicPlan) reopen(known func(name string) bool) map[string]int {
	ids := map[string]int{}
	made := map[int]bool{}
	for _, g := range p.groups {
		if g.In != 0 {
			continue
		}
		ok, n := true, 0
		for _, x := range p.groups {
			if x.ID == g.ID || x.In == g.ID {
				ok = ok && !x.Lock && known(x.Name) && !slices.ContainsFunc(x.Mods, func(m loadout.Member) bool { return !m.Auto })
				n += len(x.Mods)
			}
		}
		made[g.ID] = ok && n > 0
	}
	for _, g := range p.groups {
		if made[g.ID] || made[g.In] {
			ids[strings.ToLower(p.groups.Path(g.ID))] = g.ID
		}
	}
	p.groups = slices.DeleteFunc(p.groups, func(g loadout.Group) bool { return made[g.ID] || made[g.In] })
	return ids
}

// topicPicks are the list's Mods in no group of the plan, with what each could go under.
func topicPicks(st *LoadoutState, p *TopicPlan, label func(id string) string, tagFor func(id string) string) []*topicPick {
	ch := st.Ix.AutoTagChoices()
	var out []*topicPick
	for _, e := range st.List {
		k := st.EntryKey(e)
		if k == "" || e.Instance == "" {
			continue
		}
		if g, _ := p.groups.Of(k); g != nil {
			continue
		}
		m := st.Ix.ByID[e.Instance]
		x := &topicPick{mod: TopicMod{Instance: e.Instance, Name: m.DisplayName()}, key: k, barred: map[string]bool{}, at: -1}
		if g, _ := st.Groups.Of(k); g != nil {
			x.was = st.Groups.Path(g.ID)
		}
		for _, t := range m.Tags {
			x.options = append(x.options, ownTopic(st.Ix, t, m.Tags))
		}
		var s *topicOption
		for _, y := range st.Ix.AutoTagsRaw(e.Instance) {
			top := autotag.Top(y.ID)
			// what the player hid or switched off is no topic; what they took as a tag is one
			if ch.Off[y.ID] || ch.Off[top] || ch.Hidden[m.LineageID][y.ID] || ch.Hidden[m.LineageID][top] {
				continue
			}
			if s == nil {
				s = &topicOption{tag: y.ID, top: top, why: y.Why}
			}
			if top == s.top && y.ID != top {
				s.sub = y.ID
				break
			}
		}
		if s != nil {
			// a suggestion that means a tag the player has goes under that tag
			if t := tagFor(s.top); t != "" {
				o := ownTopic(st.Ix, t, nil)
				s.name, s.sub = o.name, o.sub
			} else {
				s.name = label(s.top)
			}
			x.options = append(x.options, *s)
		}
		out = append(out, x)
	}
	return out
}

// chooseTopics gives every Mod the first of its options that enough Mods share, counting only the
// Mods that go there; the smallest group too few share is given up first, and its Mods try
// their next. free: an existing group of that name takes any number; shut: it takes none.
func chooseTopics(picks []*topicPick, free, shut func(name string) bool) {
	dead := map[string]bool{}
	for {
		count := map[string]int{}
		for _, x := range picks {
			x.at = slices.IndexFunc(x.options, func(o topicOption) bool {
				n := strings.ToLower(o.name)
				return !dead[n] && !x.barred[n] && !shut(n)
			})
			if x.at >= 0 {
				count[strings.ToLower(x.options[x.at].name)]++
			}
		}
		least := ""
		for n, c := range count {
			if c < topicLeast && !free(n) && (least == "" || c < count[least] || c == count[least] && n < least) {
				least = n
			}
		}
		if least == "" {
			return
		}
		dead[least] = true
	}
}

func (a *App) topicPlan(st *LoadoutState, name func(id string) string) (*TopicPlan, error) {
	base := st.Groups.Clone()
	ch := st.Ix.AutoTagChoices()
	label := func(id string) string {
		if n := ch.Mapped[id]; n != "" {
			return n
		}
		return name(id)
	}
	tags := map[string]string{} // the player's, by folded name
	for _, m := range st.Ix.Mods {
		for _, t := range m.InTags() {
			tags[strings.ToLower(t)] = t
		}
	}
	means := map[string]string{}
	for _, id := range autotag.IDs {
		for _, t := range tags {
			if AutoTagMatches(id, t, ch) && (means[id] == "" || t < means[id]) {
				means[id] = t
			}
		}
	}
	names := map[string]bool{}
	for _, id := range autotag.IDs {
		all := []string{id}
		for _, s := range autotag.SubsOf(id) {
			all = append(all, s.ID)
		}
		for _, x := range all {
			names[strings.ToLower(label(x))], names[strings.ToLower(autotag.Names[x])] = true, true
			if AutoTagLocalName != nil {
				for _, n := range AutoTagLocalName(autotag.Names[x]) {
					names[strings.ToLower(n)] = true
				}
			}
		}
	}
	known := func(n string) bool { n = strings.ToLower(n); return names[n] || tags[n] != "" }

	start := &TopicPlan{State: st, groups: base, from: topicBase(st)}
	ids := start.reopen(known)
	kept := start.groups
	picks := topicPicks(st, start, label, func(id string) string { return means[id] })
	find := func(n string) *loadout.Group {
		for i, g := range kept {
			if g.In == 0 && strings.EqualFold(g.Name, n) {
				return &kept[i]
			}
		}
		return nil
	}
	free := func(n string) bool { return find(n) != nil }
	shut := func(n string) bool { g := find(n); return g != nil && g.Lock }

	l, last := takeGenerated(st, st.List)
	in, err := a.SortInput(st, l)
	if err != nil {
		return nil, err
	}
	// A Mod whose load order keeps it outside the group tries its next option, then stays in
	// none: a group shows only Mods that stand in it. Every round bars something, so it ends.
	var p *TopicPlan
	for round := 0; ; round++ {
		chooseTopics(picks, free, shut)
		p = &TopicPlan{State: st, groups: kept.Clone(), from: start.from}
		p.fill(picks, ids, label)
		p.list = st.List
		if len(p.Groups) == 0 {
			break
		}
		out := p.arrange(st, l, last, in)
		if round >= topicRounds {
			break
		}
		again := false
		for _, x := range picks {
			up, is := out[x.mod.Instance]
			if x.at < 0 || !is {
				continue
			}
			again = true
			if up { // in the group, but not in its sub-group
				x.noSub = true
				continue
			}
			x.barred[strings.ToLower(x.options[x.at].name)] = true
			if round >= topicRounds/2 { // no more second choices: they could go on moving others
				for _, o := range x.options {
					x.barred[strings.ToLower(o.name)] = true
				}
			}
		}
		if !again {
			break
		}
	}
	for _, x := range picks {
		switch {
		case x.at >= 0:
			g, _ := p.groups.Of(x.key)
			if p.groups.Path(g.ID) != x.was {
				p.adds++
			}
		case len(x.options) == 0:
			p.None = append(p.None, x.mod)
		case len(x.barred) > 0:
			p.Loose = append(p.Loose, x.mod)
		default:
			p.Few = append(p.Few, x.mod)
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

// fill puts the Mods into the groups chosen for them, in the order the names first come up; ids
// are the reopened groups'. A large group of a suggestion gets sub-groups.
func (p *TopicPlan) fill(picks []*topicPick, ids map[string]int, label func(id string) string) {
	var order []string
	by := map[string][]*topicPick{}
	for _, x := range picks {
		if x.at < 0 {
			continue
		}
		n := strings.ToLower(x.options[x.at].name)
		if by[n] == nil {
			order = append(order, n)
		}
		by[n] = append(by[n], x)
	}
	find := func(n string, up int) int {
		for _, g := range p.groups {
			if g.In == up && strings.EqualFold(g.Name, n) {
				return g.ID
			}
		}
		return 0
	}
	next := p.groups.NewID()
	for _, id := range ids {
		next = max(next, id+1)
	}
	add := func(n string, up int, own bool, xs []*topicPick, sub bool) int {
		g, made := find(n, up), false
		if g == 0 {
			path := n
			if up != 0 {
				path = p.groups.Path(up) + "/" + n
			}
			g = ids[strings.ToLower(path)]
			if made = g == 0; made {
				g, next = next, next+1
			}
			p.groups = append(p.groups, loadout.Group{ID: g, Name: n, In: up})
		}
		v := TopicGroup{ID: g, In: up, Name: n, New: made, Own: own}
		for _, x := range xs {
			p.groups.Put(x.key, g, true)
			o, m := x.options[x.at], x.mod
			m.Tag, m.Why = o.tag, o.why
			if sub && !strings.HasPrefix(o.sub, ownSub) {
				m.Tag = o.sub
			}
			v.Mods = append(v.Mods, m)
		}
		p.Groups = append(p.Groups, v)
		return g
	}
	for _, n := range order {
		xs := by[n]
		name, own, id := xs[0].options[xs[0].at].name, false, ""
		count := map[string]int{}
		for _, x := range xs {
			o := x.options[x.at]
			if o.tag == "" {
				own, name = true, o.name
			}
			id = o.top
			if !x.noSub {
				count[o.sub]++
			}
		}
		g := find(name, 0)
		into := map[string]bool{}
		var subs []string
		if own {
			// the player's own sub-tags: made on purpose, so in a small group too
			for _, x := range xs {
				if s := x.options[x.at].sub; strings.HasPrefix(s, ownSub) && !slices.Contains(subs, s) {
					subs = append(subs, s)
				}
			}
		} else {
			for _, s := range autotag.SubsOf(id) {
				subs = append(subs, s.ID)
			}
		}
		subName := func(s string) string {
			if n, ok := strings.CutPrefix(s, ownSub); ok {
				return n
			}
			return label(s)
		}
		for _, s := range subs {
			c := count[s]
			into[s] = c > 0 && ((own || len(xs) >= topicLarge) && c >= topicLeast && c < len(xs) || g != 0 && find(subName(s), g) != 0)
		}
		of := func(sub string) (out []*topicPick) {
			for _, x := range xs {
				s := x.options[x.at].sub
				if x.noSub || !into[s] {
					s = ""
				}
				if s == sub {
					out = append(out, x)
				}
			}
			return out
		}
		g = add(name, 0, own, of(""), false)
		for _, s := range subs {
			if into[s] {
				add(subName(s), g, own, of(s), true)
			}
		}
	}
}

// arrange brings the groups together, by the sort with groups; the generated Mods stay last. It
// returns the Mods it had to leave outside theirs; true: they are in its parent's block.
func (p *TopicPlan) arrange(st *LoadoutState, l, last loadout.List, in order.Input) map[string]bool {
	r := order.SortGroups(in, p.groups)
	p.groups = outsideOf(p.groups, in, r.Outside)
	p.list = make(loadout.List, 0, len(st.List))
	for _, i := range r.Order {
		p.list = append(p.list, l[i])
	}
	p.list = append(p.list, last...)
	p.Moved = 0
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
		if pl.Outside(i) {
			out[e.Instance] = pl.In[i] != 0 && p.groups.Top(pl.Of[i]) == pl.In[i]
		}
	}
	for i := range p.Groups {
		for j := range p.Groups[i].Mods {
			m := &p.Groups[i].Mods[j]
			if _, is := out[m.Instance]; is {
				_, x := p.groups.Of(st.EntryKey(loadout.Entry{Instance: m.Instance}))
				m.Outside, m.Cause, m.Before = true, x.Why, x.Before
			}
		}
	}
	// shown in the order they will have
	slices.SortStableFunc(p.Groups, func(x, y TopicGroup) int { return p.rank(x.ID) - p.rank(y.ID) })
	return out
}

func (p *TopicPlan) rank(id int) int {
	return slices.IndexFunc(p.groups, func(g loadout.Group) bool { return g.ID == id })
}
