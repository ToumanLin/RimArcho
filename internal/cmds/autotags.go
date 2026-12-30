package cmds

import (
	"fmt"
	"slices"
	"strings"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/autotag"
	"github.com/ToumanLin/RimArcho/internal/render"
)

// Suggested tags on the command line (07 §6.1, 13): tag suggested [<ref>] lists them with
// their reason; adopt, hide, unhide, off, on and map are the player's answers.
func autoTagCmd(c *Ctx, a *Args) (*render.Doc, error) {
	switch a.Pos[0] {
	case "suggested":
		if len(a.Pos) > 2 {
			return nil, &UsageError{Msg: "tag suggested [<ref>]"}
		}
		if len(a.Pos) == 2 {
			return autoTagModDoc(c, a.Pos[1])
		}
		return autoTagListDoc(c)
	case "adopt":
		if len(a.Pos) != 3 {
			return nil, &UsageError{Msg: "tag adopt <ref> <suggested tag>"}
		}
		ix, err := c.App.Index()
		if err != nil {
			return nil, err
		}
		top := ""
		if id := strings.ToLower(strings.TrimSpace(a.Pos[2])); !a.Bool("no-parent") {
			top = autotag.Names[autotag.Parent(id)]
		}
		m, tag, err := c.App.AdoptAutoTag(a.Pos[1], a.Pos[2], "", top)
		if err != nil {
			return nil, err
		}
		d, root := render.New("tag added to " + modLabel(ix, m.ID))
		root.KV("tag", tag+" (your tag now; the suggestion no longer shows for this Mod)")
		if parents, err := c.App.Store.TagParents(); err == nil && parents[strings.ToLower(tag)] != "" {
			root.KV("under", parents[strings.ToLower(tag)])
		}
		return d, nil
	case "hide", "unhide":
		if len(a.Pos) != 3 {
			return nil, &UsageError{Msg: "tag " + a.Pos[0] + " <ref> <suggested tag>"}
		}
		m, err := c.App.HideAutoTag(a.Pos[1], a.Pos[2], a.Pos[0] == "hide")
		if err != nil {
			return nil, err
		}
		ix, err := c.App.Index()
		if err != nil {
			return nil, err
		}
		verb := "hidden for "
		if a.Pos[0] == "unhide" {
			verb = "shown again for "
		}
		d, _ := render.New("suggestion " + a.Pos[2] + " " + verb + modLabel(ix, m.ID))
		return d, nil
	case "off", "on":
		if len(a.Pos) != 2 {
			return nil, &UsageError{Msg: "tag " + a.Pos[0] + " <suggested tag>"}
		}
		id, err := c.App.SetAutoTagOff(a.Pos[1], a.Pos[0] == "off")
		if err != nil {
			return nil, err
		}
		state := "switched off: never suggested"
		if a.Pos[0] == "on" {
			state = "switched on: suggested again"
		}
		d, _ := render.New("suggestion " + id + " " + state)
		return d, nil
	case "map":
		if len(a.Pos) < 2 || len(a.Pos) > 3 {
			return nil, &UsageError{Msg: "tag map <suggested tag> [<your tag>] (no tag: its own name again)"}
		}
		tag := ""
		if len(a.Pos) == 3 {
			tag = a.Pos[2]
		}
		id, err := c.App.MapAutoTag(a.Pos[1], tag)
		if err != nil {
			return nil, err
		}
		if tag == "" {
			d, _ := render.New("suggestion " + id + " shown under its own name again")
			return d, nil
		}
		d, _ := render.New("suggestion " + id + " shown as your tag " + tag + "; Mods with that tag no longer show it")
		return d, nil
	}
	return nil, nil
}

// autoTagModDoc is one Mod's suggestions, with the hidden and switched-off ones named.
func autoTagModDoc(c *Ctx, ref string) (*render.Doc, error) {
	ix, err := c.App.Index()
	if err != nil {
		return nil, err
	}
	m, err := ix.ResolveOne(ref)
	if err != nil {
		return nil, err
	}
	shown := ix.AutoTagsFor(m.ID)
	d, root := render.New("suggested tags of " + modLabel(ix, m.ID))
	autoTagsKV(root, shown)
	ch := ix.AutoTagChoices()
	for _, s := range ix.AutoTagsRaw(m.ID) {
		if slices.ContainsFunc(shown, func(t app.AutoTag) bool { return t.ID == s.ID }) {
			continue
		}
		why := "already your tag"
		switch {
		case ch.Off[s.ID]:
			why = "switched off (tag on " + s.ID + ")"
		case ch.Hidden[m.LineageID][s.ID]:
			why = "hidden for this Mod (tag unhide " + ref + " " + s.ID + ")"
		}
		root.KV("not shown", s.ID+": "+why)
	}
	return d, nil
}

// autoTagsKV writes a Mod's shown suggestions (also mod details).
func autoTagsKV(n *render.Node, ts []app.AutoTag) {
	if len(ts) == 0 {
		n.KV("suggested tags", "none")
		return
	}
	var parts []string
	for _, t := range ts {
		name := t.ID
		if t.Mapped {
			name += " → " + t.Name
		}
		parts = append(parts, name+" ("+app.AutoTagWhy(t.Why, fmt.Sprintf)+")")
	}
	n.KV("suggested tags", strings.Join(parts, "; "))
}

// autoTagListDoc is the vocabulary with how many Mods each suggestion shows for.
func autoTagListDoc(c *Ctx) (*render.Doc, error) {
	ix, err := c.App.Index()
	if err != nil {
		return nil, err
	}
	n := ix.AutoTagCount()
	ch := ix.AutoTagChoices()
	d, root := render.New("suggested tags (filter: autotag:<tag>; answers: tag adopt|hide|off|on|map)")
	var rows [][]string
	for _, id := range autotag.Listed() {
		var more []string
		if ch.Off[id] {
			more = append(more, "switched off")
		}
		if mt := ch.Mapped[id]; mt != "" {
			more = append(more, "shown as "+mt)
		}
		name := autotag.Names[id]
		if autotag.Parent(id) != "" {
			name = "  " + name // a sub-tag, under its top-level id
		}
		rows = append(rows, []string{id, name, render.Plural(n[id], "mod"), strings.Join(more, ", ")})
	}
	root.AddColumns(append([][]string{{"tag", "name", "mods", ""}}, rows...))
	return d, nil
}

// hasAutoTag: the Mod shows suggestion v (its id or a sub-tag of it, or the player's tag it is
// shown under).
func hasAutoTag(ix *app.Index, id, v string) bool {
	return slices.ContainsFunc(ix.AutoTagsFor(id), func(t app.AutoTag) bool {
		return autotag.Under(t.ID, v) || strings.EqualFold(t.Name, v)
	})
}
