package cmds

import (
	"errors"
	"fmt"
	"strings"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/autotag"
	"github.com/ToumanLin/RimArcho/internal/loadout"
	"github.com/ToumanLin/RimArcho/internal/render"
)

// The list's groups (07 §2.6, §2.7, GitHub #98).

func init() {
	const group = "a group is its name, Parent/Name or number"
	register(&Command{Name: "group list", Summary: "the current list's groups with their mods, in load order", MaxArgs: 0, Run: readsStored(groupList)})
	register(&Command{Name: "group new", Args: "<name> [<ref…>]", Summary: "make a group in the current list from enabled mods", MinArgs: 1, MaxArgs: -1,
		Flags: []Flag{{Name: "in", Value: "<group>", Help: "a sub-group of this top-level group (" + group + ")"}}, Run: groupNew})
	register(&Command{Name: "group put", Args: "<group> <ref…>", Summary: "move enabled mods into a group (" + group + ")", MinArgs: 2, MaxArgs: -1, Run: groupPut})
	register(&Command{Name: "group out", Args: "<ref…>", Summary: "take mods out of their group; they stay enabled", MinArgs: 1, MaxArgs: -1, Run: groupOut})
	register(&Command{Name: "group rename", Args: "<group> <new>", Summary: "rename a group", MinArgs: 2, MaxArgs: 2, Run: groupRename})
	register(&Command{Name: "group lock", Args: "<group>", Summary: "sort leaves a locked group's place and inner order alone", MinArgs: 1, MaxArgs: 1,
		Run: func(c *Ctx, a *Args) (*render.Doc, error) { return groupLock(c, a, true) }})
	register(&Command{Name: "group unlock", Args: "<group>", Summary: "let sort order the group again", MinArgs: 1, MaxArgs: 1,
		Run: func(c *Ctx, a *Args) (*render.Doc, error) { return groupLock(c, a, false) }})
	register(&Command{Name: "group sort", Args: "<group>", Summary: "sort one group's mods and nothing else", MinArgs: 1, MaxArgs: 1, Run: groupSort})
	register(&Command{Name: "group remove", Args: "<group>", Summary: "remove a group; its mods stay enabled where they are", MinArgs: 1, MaxArgs: 1, Run: groupRemove})
	register(&Command{Name: "group topics", Summary: "group the mods in no group, or in one it made, by your tags, then by suggested tags (3 or more share one), then sort; one undo step", MaxArgs: 0,
		Flags: []Flag{{Name: "dry-run", Help: "show the groups and each mod's reason without changing the list"}}, Run: groupTopics})
}

// theGroup is the group a command names.
func theGroup(c *Ctx, ref string) (int, error) {
	st, err := c.App.Loadout()
	if err != nil {
		return 0, err
	}
	g, err := st.GroupBy(ref)
	if err != nil {
		return 0, fmt.Errorf("%w (archo group list)", err)
	}
	return g.ID, nil
}

// groupNameIn is the name group id has after the edit: the name asked for, or that with a
// number when it was taken.
func groupNameIn(r *app.EditResult, id int, asked string) string {
	if r != nil && r.State != nil {
		if g := r.State.Groups.ByID(id); g != nil {
			return g.Name
		}
	}
	return strings.TrimSpace(asked)
}

// groupPathIn is group id with its parent's name; ref as the player typed it when it is gone.
func groupPathIn(r *app.EditResult, id int, ref string) string {
	if r != nil && r.State != nil {
		if p := r.State.Groups.Path(id); p != "" {
			return p
		}
	}
	return ref
}

// groupDoc is an edit's outcome: what it did to the groups, then the list's changes.
func groupDoc(c *Ctx, r *app.EditResult, err error, what string) (*render.Doc, error) {
	if errors.Is(err, app.ErrGroupName) {
		return nil, &UsageError{Msg: err.Error()}
	}
	if err != nil {
		return nil, err
	}
	d, root := render.New(workspaceLine(r.State))
	root.Add(what)
	addChanges(c, root, r.State, r.Changes, render.DefaultLimit, "archo loadout diff --all")
	d.AddNext("archo group list")
	return d, nil
}

// groupCount counts as the window does, by top group, and names the sub-groups apart.
func groupCount(g loadout.Groups) string {
	top := 0
	for _, x := range g {
		if x.In == 0 {
			top++
		}
	}
	return groupCounts(top, len(g))
}

func groupCounts(top, total int) string {
	return fmt.Sprintf("top-level groups: %d, sub-groups: %d", top, total-top)
}

func groupList(c *Ctx, a *Args) (*render.Doc, error) {
	st, err := c.App.Loadout()
	if err != nil {
		return nil, err
	}
	c.st, c.stDone = st, true
	if len(st.Groups) == 0 {
		d, _ := render.New("groups: none (" + app.PlanRef(st.Plan) + ")")
		d.AddNext("archo group new <name> <ref…>", "archo group topics --dry-run")
		return d, nil
	}
	d, root := render.New(fmt.Sprintf("%s (%s, %d active)", groupCount(st.Groups), app.PlanRef(st.Plan), len(st.List)))
	pl := st.Place()
	nodes := map[int]*render.Node{0: root}
	for _, row := range st.Groups.Rows(pl) {
		if row.Group == 0 {
			if i := row.Entry; pl.In[i] != 0 {
				nodes[pl.In[i]].Add(entryLine(st, i))
			}
			continue
		}
		g := st.Groups.ByID(row.Group)
		line := fmt.Sprintf("%s  [group %d", g.Name, g.ID)
		if g.Lock {
			line += ", order locked"
		}
		nodes[g.ID] = nodes[g.In].Section(line + "]")
	}
	var out [][]string
	for i := range st.List {
		if pl.Outside(i) {
			out = append(out, []string{entryLine(st, i), outsideWhy(st, i)})
		}
	}
	if len(out) > 0 {
		root.Section("outside their group (load order)").AddColumns(out)
	}
	return d, nil
}

// outsideWhy names an entry's group and what keeps the entry out of it, as the last sort found.
func outsideWhy(st *app.LoadoutState, i int) string {
	g, m := st.Groups.Of(st.EntryKey(st.List[i]))
	s := "in " + st.Groups.Path(g.ID)
	switch {
	case m.Why == "":
		return s + "; archo sort puts it back when its load order allows"
	case m.Before:
		return s + "; it has to load before pkg:" + m.Why
	}
	return s + "; it has to load after pkg:" + m.Why
}

func entryLine(st *app.LoadoutState, i int) string {
	e := st.List[i]
	m := st.Ix.ByID[e.Instance]
	if m == nil {
		return fmt.Sprintf("%d  pkg:%s", i+1, e.Missing)
	}
	return fmt.Sprintf("%d  %s  %s", i+1, st.Ix.Ref(m.ID), m.DisplayName())
}

// groupMark is what `list --active` says about an entry's group ("" without one).
func groupMark(st *app.LoadoutState) func(i int) string {
	if len(st.Groups) == 0 {
		return func(int) string { return "" }
	}
	pl := st.Place()
	return func(i int) string {
		switch {
		case pl.Of[i] == 0:
			return ""
		case pl.Outside(i):
			return "  (outside its group " + st.Groups.Path(pl.Of[i]) + ")"
		}
		return "  (group " + st.Groups.Path(pl.Of[i]) + ")"
	}
}

func groupNew(c *Ctx, a *Args) (*render.Doc, error) {
	in := 0
	if ref := a.Str("in"); ref != "" {
		var err error
		if in, err = theGroup(c, ref); err != nil {
			return nil, err
		}
	}
	r, id, err := c.App.NewGroup(a.Pos[0], a.Pos[1:], in)
	return groupDoc(c, r, err, fmt.Sprintf("new group %d: %s, %s", id, groupNameIn(r, id, a.Pos[0]), render.Plural(len(a.Pos)-1, "mod")))
}

func groupPut(c *Ctx, a *Args) (*render.Doc, error) {
	id, err := theGroup(c, a.Pos[0])
	if err != nil {
		return nil, err
	}
	r, err := c.App.PutInGroup(a.Pos[1:], id)
	return groupDoc(c, r, err, fmt.Sprintf("put %s in %s", render.Plural(len(a.Pos)-1, "mod"), groupPathIn(r, id, a.Pos[0])))
}

func groupOut(c *Ctx, a *Args) (*render.Doc, error) {
	r, err := c.App.PutInGroup(a.Pos, 0)
	return groupDoc(c, r, err, fmt.Sprintf("took %s out of any group", render.Plural(len(a.Pos), "mod")))
}

func groupRename(c *Ctx, a *Args) (*render.Doc, error) {
	id, err := theGroup(c, a.Pos[0])
	if err != nil {
		return nil, err
	}
	r, err := c.App.RenameGroup(id, a.Pos[1])
	return groupDoc(c, r, err, "renamed "+a.Pos[0]+" to "+groupNameIn(r, id, a.Pos[1]))
}

func groupLock(c *Ctx, a *Args, on bool) (*render.Doc, error) {
	id, err := theGroup(c, a.Pos[0])
	if err != nil {
		return nil, err
	}
	what := ": order unlocked"
	if on {
		what = ": order locked"
	}
	r, err := c.App.LockGroup(id, on)
	return groupDoc(c, r, err, groupPathIn(r, id, a.Pos[0])+what)
}

func groupSort(c *Ctx, a *Args) (*render.Doc, error) {
	id, err := theGroup(c, a.Pos[0])
	if err != nil {
		return nil, err
	}
	r, err := c.App.SortGroup(id)
	return groupDoc(c, r, err, "sorted "+groupPathIn(r, id, a.Pos[0]))
}

func groupRemove(c *Ctx, a *Args) (*render.Doc, error) {
	id, err := theGroup(c, a.Pos[0])
	if err != nil {
		return nil, err
	}
	r, err := c.App.Ungroup(id)
	return groupDoc(c, r, err, "removed the group "+a.Pos[0]+"; its mods stay enabled")
}

func groupTopics(c *Ctx, a *Args) (*render.Doc, error) {
	name := func(id string) string { return autotag.Names[id] }
	if !a.Bool("dry-run") {
		r, p, err := c.App.ApplyTopicGroups(name)
		if err != nil {
			return nil, err
		}
		return groupDoc(c, r, nil, fmt.Sprintf("grouped %s by topic", render.Plural(p.Adds(), "mod")))
	}
	defer c.App.SnapshotReads()()
	v, err := c.App.TopicGroups(name)
	if err != nil {
		return nil, err
	}
	top := 0
	for _, g := range v.Groups {
		if g.In == 0 {
			top++
		}
	}
	d, root := render.New(fmt.Sprintf("group by topic: %s, %s, %d change place (dry run; the list is unchanged)",
		render.Plural(v.Adds(), "mod"), groupCounts(top, len(v.Groups)), v.Moved))
	rows := func(n *render.Node, ms []app.TopicMod) {
		var out [][]string
		for _, m := range ms {
			why := ""
			if m.Tag != "" {
				why = name(m.Tag) + " · " + app.AutoTagWhy(m.Why, fmt.Sprintf)
			}
			if m.Outside {
				why += "  outside the group: has to load after pkg:" + m.Cause
				if m.Before {
					why = strings.Replace(why, "load after pkg:", "load before pkg:", 1)
				}
				if m.Cause == "" {
					why = strings.TrimSuffix(why, ": has to load after pkg:") + " (load order)"
				}
			}
			out = append(out, []string{m.Name, strings.TrimSpace(why)})
		}
		n.AddColumns(out)
	}
	in := root
	for _, g := range v.Groups {
		if g.In == 0 {
			head := fmt.Sprintf("%s  %d", g.Name, g.Total)
			if !g.Own {
				head += "  suggested tag"
			}
			in = root.Section(head)
			rows(in, g.Mods)
			continue
		}
		rows(in.Section(fmt.Sprintf("%s  %d", g.Name, g.Total)), g.Mods)
	}
	if len(v.Few) > 0 {
		rows(root.Section(fmt.Sprintf("too few with the same tag  %d", len(v.Few))), v.Few)
	}
	if len(v.Loose) > 0 {
		rows(root.Section(fmt.Sprintf("kept out of a group by the load order  %d", len(v.Loose))), v.Loose)
	}
	if len(v.None) > 0 {
		rows(root.Section(fmt.Sprintf("no tag and no clear topic  %d", len(v.None))), v.None)
	}
	if v.Adds() > 0 {
		d.AddNext("archo group topics")
	}
	return d, nil
}
