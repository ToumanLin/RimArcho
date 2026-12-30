package cmds

import (
	"fmt"
	"slices"
	"strings"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/render"
	"github.com/ToumanLin/RimArcho/internal/store"
)

// Player data on lineages (07 §6.1, 13 §4.2): every instance of a lineage shares it.

func init() {
	register(&Command{Name: "alias", Args: "<ref> [<name>]", Summary: "set the name RimArcho shows for a mod (all its copies)", MinArgs: 1, MaxArgs: 2, Run: aliasCmd,
		Flags: []Flag{{Name: "clear", Help: "remove the name; the mod's own shows again"}}})
	register(&Command{Name: "note", Args: "<ref> [<text>]", Summary: "attach a plain-text note to a mod (all its copies), or with --copy to this copy only", MinArgs: 1, MaxArgs: 2, Run: noteCmd,
		Flags: []Flag{{Name: "clear", Help: "remove the note"}, {Name: "copy", Help: "this copy's own note (Mod library), not the mod's"}}})
	register(&Command{Name: "functional", Args: "<ref>", Summary: "mark a mod functional (interface, performance, framework, library, translation: nothing a save can show), so Play review leaves it out of never seen; --not marks it not functional, --clear lets detection decide (12 §3.3)", MinArgs: 1, MaxArgs: 1, Run: functionalCmd,
		Flags: []Flag{{Name: "not", Help: "mark it not functional"}, {Name: "clear", Help: "remove the mark"}}})
	register(&Command{Name: "category", Args: "<ref> [<category>]", Summary: "show a mod's category (worked out from its files: game, library, content, code, patches, translation, textures) and why; with a category, set it for all its copies; --clear gives it back to the automatic one (16 §2.5)", MinArgs: 1, MaxArgs: 2, Run: categoryCmd,
		Flags: []Flag{{Name: "clear", Help: "use the automatic category again"}}})
	register(&Command{Name: "tag", Args: "add|remove <ref> <tag…> | list | rename <tag> <new> | merge <tag…> --into <tag> | delete <tag…> | note <tag> [<text>] | color <tag> <colour> | parent <tag…> --under <tag> | order <ref> <tag…> | suggested [<ref>] | adopt|hide|unhide <ref> <suggested> | off|on <suggested> | map <suggested> [<tag>]", Summary: "tags for filtering (list --filter tag:<tag>); suggested tags are worked out from what is inside a Mod, apart from yours (list --filter autotag:<tag>): adopt adds one as your tag, hide hides it for one Mod, off switches it off everywhere, map shows it under a tag of yours; rename, merge, delete, note and color apply to the tag on every mod; color marks its mods in the lists (blue, cyan, teal, grass, orange, pink, plum, violet, #rrggbb or none); order sets a mod's tag order (its first tag's colour marks it); parent puts tags under another, one level deep: a mod with the sub-tag counts as having the tag above it", MinArgs: 1, MaxArgs: -1, Run: tagCmd,
		Flags: []Flag{{Name: "mod", Value: "<ref>", Multi: true, Help: "more mods to tag (add/remove)"},
			{Name: "into", Value: "<tag>", Help: "merge: the tag the others become (new or existing)"},
			{Name: "dry-run", Help: "rename, merge, delete: show what would change"},
			{Name: "clear", Help: "note, color, parent: clear the tag's note or colour, or put it on its own again"},
			{Name: "under", Value: "<tag>", Help: "parent: the tag they go under (new or existing)"},
			{Name: "no-parent", Help: "adopt: not under the suggestion's top-level tag"}}})
}

func playerTarget(c *Ctx, ref string) (*store.Mod, string, error) {
	ix, err := c.App.Index()
	if err != nil {
		return nil, "", err
	}
	m, err := ix.ResolveOne(ref)
	if err != nil {
		return nil, "", err
	}
	return m, ix.Env.ID, nil
}

func aliasCmd(c *Ctx, a *Args) (*render.Doc, error) {
	return setText(c, a, "alias", c.App.Store.SetAlias)
}

func noteCmd(c *Ctx, a *Args) (*render.Doc, error) {
	if a.Bool("copy") {
		return copyNoteCmd(c, a)
	}
	return setText(c, a, "note", c.App.Store.SetNote)
}

// copyNoteCmd sets one copy's own note (16 §2.9); the mod's note stays as it is.
func copyNoteCmd(c *Ctx, a *Args) (*render.Doc, error) {
	v := ""
	switch {
	case a.Bool("clear"):
	case len(a.Pos) == 2:
		v = a.Pos[1]
	default:
		return nil, &UsageError{Msg: "give the note text, or --clear"}
	}
	m, err := c.App.SetCopyNote(a.Pos[0], v)
	if err != nil {
		return nil, err
	}
	ix, err := c.App.Index()
	if err != nil {
		return nil, err
	}
	if v == "" {
		d, _ := render.New("copy note cleared for " + modLabel(ix, m.ID))
		return d, nil
	}
	d, root := render.New("copy note set for " + modLabel(ix, m.ID))
	root.KV("note", v)
	root.KV("copy", "this instance only (src:"+m.SourceLabel+" "+m.Rel+"); the mod's note is archo note "+ix.Ref(m.ID))
	return d, nil
}

func setText(c *Ctx, a *Args, what string, set func(env, lin, v string) error) (*render.Doc, error) {
	m, envID, err := playerTarget(c, a.Pos[0])
	if err != nil {
		return nil, err
	}
	v := ""
	switch {
	case a.Bool("clear"):
	case len(a.Pos) == 2:
		v = a.Pos[1]
	default:
		return nil, &UsageError{Msg: fmt.Sprintf("give the %s text, or --clear", what)}
	}
	if err := set(envID, m.LineageID, v); err != nil {
		return nil, err
	}
	ix, err := c.App.Index()
	if err != nil {
		return nil, err
	}
	if v == "" {
		d, _ := render.New(fmt.Sprintf("%s cleared for %s", what, modLabel(ix, m.ID)))
		return d, nil
	}
	d, root := render.New(fmt.Sprintf("%s set for %s", what, modLabel(ix, m.ID)))
	root.KV(what, v)
	if n := len(ix.ByLineage[m.LineageID]); n > 1 {
		root.KV("lineage", fmt.Sprintf("%s: shared by its %d instances", ix.LRef(m.LineageID), n))
	}
	return d, nil
}

// categoryCmd shows, sets or clears a Mod's category (16 §2.5).
func categoryCmd(c *Ctx, a *Args) (*render.Doc, error) {
	set, key := a.Bool("clear"), ""
	if len(a.Pos) == 2 {
		if set {
			return nil, &UsageError{Msg: "give a category or --clear, not both"}
		}
		set, key = true, strings.ToLower(strings.TrimSpace(a.Pos[1]))
	}
	m, _, err := playerTarget(c, a.Pos[0])
	if err != nil {
		return nil, err
	}
	if set {
		if m, err = c.App.SetCategory(a.Pos[0], key); err != nil {
			return nil, err
		}
	}
	ix, err := c.App.Index()
	if err != nil {
		return nil, err
	}
	cat := ix.CategoryDetail(m.ID)
	head := "category of " + modLabel(ix, m.ID)
	switch {
	case set && key == "":
		head = "category cleared for " + modLabel(ix, m.ID)
	case set:
		head = "category set for " + modLabel(ix, m.ID)
	}
	d, root := render.New(head)
	categoryKV(root, cat)
	if set {
		if n := len(ix.ByLineage[m.LineageID]); n > 1 {
			root.KV("lineage", fmt.Sprintf("%s: shared by its %d instances", ix.LRef(m.LineageID), n))
		}
	}
	return d, nil
}

// categoryKV writes a Mod's category and its reason (also mod details, 13 §4).
func categoryKV(n *render.Node, c app.Category) {
	switch {
	case c.Key == "":
		n.KV("category", "none ("+app.CategoryReason(c)+")")
	case c.Player:
		n.KV("category", c.Key+" (set by you; automatic: "+orNone(c.Auto)+")")
	default:
		n.KV("category", c.Key+" ("+app.CategoryReason(c)+")")
	}
}

func tagCmd(c *Ctx, a *Args) (*render.Doc, error) {
	ix, err := c.App.Index()
	if err != nil {
		return nil, err
	}
	switch a.Pos[0] {
	case "list":
		return tagListCmd(c, a)
	case "rename":
		if len(a.Pos) != 3 {
			return nil, &UsageError{Msg: "tag rename <tag> <new name> [--dry-run]"}
		}
		e, err := RenameTag(c.App, a.Pos[1], a.Pos[2], a.Bool("dry-run"))
		if err != nil {
			return nil, err
		}
		return tagEditDoc(e, a.Bool("dry-run"), "renamed", fmt.Sprintf("%s → %s", e.From[0], e.Into)), nil
	case "merge":
		if len(a.Pos) < 2 || a.Str("into") == "" {
			return nil, &UsageError{Msg: "tag merge <tag…> --into <tag> [--dry-run]"}
		}
		e, err := MergeTags(c.App, a.Pos[1:], a.Str("into"), a.Bool("dry-run"))
		if err != nil {
			return nil, err
		}
		return tagEditDoc(e, a.Bool("dry-run"), "merged", fmt.Sprintf("%s → %s", strings.Join(e.From, ", "), e.Into)), nil
	case "delete":
		if len(a.Pos) < 2 {
			return nil, &UsageError{Msg: "tag delete <tag…> [--dry-run]"}
		}
		e, err := DeleteTags(c.App, a.Pos[1:], a.Bool("dry-run"))
		if err != nil {
			return nil, err
		}
		return tagEditDoc(e, a.Bool("dry-run"), "deleted", strings.Join(e.From, ", ")), nil
	case "note":
		return tagNoteCmd(c, a)
	case "color":
		return tagColorCmd(c, a)
	case "parent":
		return tagParentCmd(c, a)
	case "order":
		if len(a.Pos) < 3 {
			return nil, &UsageError{Msg: "tag order <ref> <tag…> (the tags first, in this order)"}
		}
		m, err := ix.ResolveOne(a.Pos[1])
		if err != nil {
			return nil, err
		}
		tags, err := SetModTagOrder(c.App, a.Pos[1], a.Pos[2:])
		if err != nil {
			return nil, err
		}
		d, root := render.New("tag order set for " + modLabel(ix, m.ID))
		root.KV("tags", strings.Join(tags, ", "))
		return d, nil
	case "add", "remove":
		return tagAddRemoveCmd(c, a, ix)
	case "suggested", "adopt", "hide", "unhide", "off", "on", "map":
		return autoTagCmd(c, a)
	}
	return nil, &UsageError{Msg: "tag add|remove <ref> <tag…> | list | rename <tag> <new> | merge <tag…> --into <tag> | delete <tag…> | note <tag> [<text>] | parent <tag…> --under <tag>"}
}

// tagListCmd is tag list: the tags in use, with their pins, colours and notes.
func tagListCmd(c *Ctx, a *Args) (*render.Doc, error) {
	all, err := TagList(c.App)
	if err != nil {
		return nil, err
	}
	var ts []TagInfo
	for _, t := range all {
		if t.N > 0 {
			ts = append(ts, t)
		}
	}
	slices.SortStableFunc(ts, func(x, y TagInfo) int { return strings.Compare(strings.ToLower(x.Tag), strings.ToLower(y.Tag)) })
	d, root := render.New(fmt.Sprintf("tags: %d", len(ts)))
	var rows [][]string
	for _, t := range ts {
		r := []string{t.Tag, render.Plural(t.N, "mod")}
		var more []string
		if t.Parent != "" {
			more = append(more, "under: "+t.Parent)
		}
		if t.Pinned {
			more = append(more, "pinned")
		}
		if t.Color != "" {
			more = append(more, "colour: "+t.Color)
		}
		if t.Note != "" {
			more = append(more, "note: "+strings.ReplaceAll(t.Note, "\n", " / "))
		}
		rows = append(rows, append(r, strings.Join(more, "  ")))
	}
	root.AddColumns(rows)
	if len(ts) == 0 {
		root.Add("(none)")
	}
	root.Truncate(boolLimit(a, render.DefaultLimit), "")
	if len(ts) > 0 {
		d.AddNext("archo list --filter tag:" + quoteArg(ts[0].Tag))
	}
	return d, nil
}

// tagParentCmd is tag parent: put tags under another one, or on their own again.
func tagParentCmd(c *Ctx, a *Args) (*render.Doc, error) {
	if len(a.Pos) < 2 || (a.Str("under") == "") != a.Bool("clear") {
		return nil, &UsageError{Msg: "tag parent <tag…> --under <tag> | tag parent <tag…> --clear"}
	}
	tags, parent, err := SetTagParent(c.App, a.Pos[1:], a.Str("under"))
	if err != nil {
		return nil, err
	}
	what := strings.Join(tags, ", ")
	if parent == "" {
		d, _ := render.New("on its own again: " + what)
		return d, nil
	}
	d, root := render.New(fmt.Sprintf("under %s: %s", parent, what))
	root.KV("mods", "their tags stay as they are; one with a sub-tag counts as "+parent+" in filters, groups and counts")
	d.AddNext("archo list --filter tag:" + quoteArg(parent))
	return d, nil
}

// tagNoteCmd is tag note: set or clear a tag's note.
func tagNoteCmd(c *Ctx, a *Args) (*render.Doc, error) {
	v := ""
	switch {
	case len(a.Pos) == 2 && a.Bool("clear"):
	case len(a.Pos) == 3:
		v = a.Pos[2]
	default:
		return nil, &UsageError{Msg: "tag note <tag> <text> | tag note <tag> --clear"}
	}
	t, err := SetTagNote(c.App, a.Pos[1], v)
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(v) == "" {
		d, _ := render.New("note cleared for tag " + t)
		return d, nil
	}
	d, root := render.New("note set for tag " + t)
	root.KV("note", strings.TrimSpace(v))
	return d, nil
}

// tagColorCmd is tag color: set or clear a tag's colour.
func tagColorCmd(c *Ctx, a *Args) (*render.Doc, error) {
	v := ""
	switch {
	case len(a.Pos) == 2 && a.Bool("clear"):
	case len(a.Pos) == 3:
		v = a.Pos[2]
	default:
		return nil, &UsageError{Msg: "tag color <tag> <colour> | tag color <tag> --clear (colours: " + strings.Join(TagColorNames, ", ") + ", #rrggbb, none)"}
	}
	t, col, err := SetTagColor(c.App, a.Pos[1], v)
	if err != nil {
		return nil, err
	}
	if col == "" {
		d, _ := render.New("colour cleared for tag " + t)
		return d, nil
	}
	d, root := render.New("colour set for tag " + t)
	root.KV("colour", col)
	shows := "a band at the left of its mods' rows, where it is the mod's first tag"
	switch Setting(c.App, "ui.tagrows") {
	case "background":
		shows = "a band at the left of its mods' rows and their background in the window, where it is the mod's first tag"
	case "title":
		shows = "a band at the left of its mods' rows and their names in the window, where it is the mod's first tag"
	}
	root.KV("shows", shows)
	return d, nil
}

// tagAddRemoveCmd is tag add and tag remove: tag or untag one or more mods.
func tagAddRemoveCmd(c *Ctx, a *Args, ix *app.Index) (*render.Doc, error) {
	if len(a.Pos) < 3 {
		return nil, &UsageError{Msg: "tag " + a.Pos[0] + " <ref> <tag…> [--mod <ref>]…"}
	}
	var mods []*store.Mod
	for _, r := range append([]string{a.Pos[1]}, a.List("mod")...) {
		m, err := ix.ResolveOne(r)
		if err != nil {
			return nil, err
		}
		mods = append(mods, m)
	}
	var tags []string
	for _, t := range a.Pos[2:] {
		if t = strings.TrimSpace(t); t != "" {
			tags = append(tags, t)
		}
	}
	verb := map[string]string{"add": "tagged", "remove": "untagged"}[a.Pos[0]]
	var d *render.Doc
	var root *render.Node
	if len(mods) == 1 {
		d, root = render.New(fmt.Sprintf("%s %s: %s", verb, modLabel(ix, mods[0].ID), strings.Join(tags, ", ")))
	} else {
		d, root = render.New(fmt.Sprintf("%s %s: %s", verb, render.Plural(len(mods), "mod"), strings.Join(tags, ", ")))
	}
	seen := map[string]bool{} // copies of one lineage share tags
	for _, m := range mods {
		if seen[m.LineageID] {
			continue
		}
		seen[m.LineageID] = true
		same, err := tagApply(c, ix, a.Pos[0] == "add", m, tags)
		if err != nil {
			return nil, err
		}
		if len(same) > 0 {
			k := "unchanged"
			if len(mods) > 1 {
				k = "unchanged for " + modLabel(ix, m.ID)
			}
			root.KV(k, strings.Join(same, ", "))
		}
	}
	return d, nil
}

// tagApply adds (or removes) tags on m's lineage and returns the tags that were already
// so.
func tagApply(c *Ctx, ix *app.Index, add bool, m *store.Mod, tags []string) ([]string, error) {
	var same []string
	for _, t := range tags {
		var ok bool
		var err error
		if add {
			ok, err = c.App.Store.AddTag(ix.Env.ID, m.LineageID, t)
		} else {
			ok, err = c.App.Store.RemoveTag(ix.Env.ID, m.LineageID, t)
		}
		if err != nil {
			return nil, err
		}
		if !ok {
			same = append(same, t)
		}
	}
	return same, nil
}

// tagEditDoc reports a rename, merge or delete (or with dryRun what it would do).
func tagEditDoc(e TagEdit, dryRun bool, verb, what string) *render.Doc {
	head := fmt.Sprintf("tag %s: %s", verb, what)
	if dryRun {
		head = fmt.Sprintf("dry run, tag %s: %s", verb, what)
	}
	d, root := render.New(head)
	mods, change, lose := render.Plural(e.Lineages, "mod"), "change", "lose the tag; their"
	if e.Lineages == 1 {
		change, lose = "changes", "loses the tag; its"
	}
	switch {
	case e.Into == "":
		root.KV("mods", fmt.Sprintf("%s %s files and lists are not touched", mods, lose))
	case e.Both > 0:
		root.KV("mods", fmt.Sprintf("%s %s to %s (%d already had it)", mods, change, e.Into, e.Both))
	default:
		root.KV("mods", fmt.Sprintf("%s %s to %s", mods, change, e.Into))
	}
	if len(e.Subs) > 0 {
		where := "on their own"
		if e.Under != "" {
			where = "under " + e.Under
		}
		root.KV("sub-tags", strings.Join(e.Subs, ", ")+": "+where)
	}
	if dryRun {
		root.KV("undo", "tag changes are not in the undo history")
	}
	return d
}

func functionalCmd(c *Ctx, a *Args) (*render.Doc, error) {
	mark, what := app.MarkFunctional, "marked functional"
	switch {
	case a.Bool("clear"):
		mark, what = "", "mark cleared: detection decides"
	case a.Bool("not"):
		mark, what = app.MarkNotFunctional, "marked not functional"
	}
	m, err := c.App.SetFunctional(a.Pos[0], mark)
	if err != nil {
		return nil, err
	}
	d, root := render.New(m.Name + ": " + what)
	root.Add("all copies of this mod share the mark; Play review uses it on its next run")
	return d, nil
}
