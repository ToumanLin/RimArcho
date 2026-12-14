package cmds

import (
	"fmt"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/render"
)

// Locked versions (07 §5.2, §5.4): pin copies a mod into Mods/ and uses the copy in the
// current plan; copy-local is the old name, kept as an alias.
func init() {
	flags := []Flag{{Name: "name", Value: "<folder>", Help: "default <folder>_local"}, {Name: "git", Help: "make the copy a git repository with a baseline commit"},
		{Name: "update", Help: "remake the locked version from the upstream's current content, in a new folder"}, {Name: "move-to-library", Help: "move a locked copy made in Mods/ before the lock library existed into the library"},
		{Name: "into-mods", Help: "copy into the game's Mods folder as a real folder named <Mod name>-<Workshop ID>, to edit by hand, instead of the lock library"},
		{Name: "game", Value: "<Game Config>", Help: "with --into-mods: the Game Config whose game's Mods folder gets the copy (default: the current one); another game's lists are not changed"},
		{Name: "reason", Value: "<text>", Help: "why it is locked: kept in the copy's note"},
		{Name: "swap", Help: "use the copy in the current plan even with backup.swap off"},
		{Name: "no-swap", Help: "keep the original in the current plan (default: setting backup.swap, on)"},
		{Name: "dry-run", Help: "show what would be copied"}}
	register(&Command{Name: "pin", Args: "<ref>", Summary: "lock a mod: copy it into the lock library (origin marker) and use the copy in the current plan", MinArgs: 1, MaxArgs: 1, Run: pinCmd, Flags: flags})
	register(&Command{Name: "copy-local", Args: "<ref>", Summary: "alias of pin", MinArgs: 1, MaxArgs: 1, Run: pinCmd, Flags: flags})
}

func pinCmd(c *Ctx, a *Args) (*render.Doc, error) {
	if a.Bool("move-to-library") {
		r, err := c.App.MoveToLibrary(a.Pos[0], a.Bool("dry-run"))
		if err != nil {
			return nil, err
		}
		ix, err := c.App.Index()
		if err != nil {
			return nil, err
		}
		head := "moved to the lock library"
		if r.DryRun {
			head = "dry run, nothing changed: would move to the lock library"
		}
		d, root := render.New(fmt.Sprintf("%s %s", modLabel(ix, r.Mod.ID), head))
		moveKVs(ix, root, r)
		if r.DryRun {
			d.AddNext("archo pin " + a.Pos[0] + " --move-to-library")
		}
		return d, nil
	}
	var res *app.PinResult
	var err error
	switch {
	case a.Bool("update") && a.Bool("into-mods"):
		return nil, fmt.Errorf("--update makes its new copy in the lock library; --into-mods is for a first copy")
	case a.Str("game") != "" && !a.Bool("into-mods"):
		return nil, fmt.Errorf("--game names the game whose Mods folder gets the copy; use it with --into-mods")
	case a.Bool("swap") && a.Bool("no-swap"):
		return nil, fmt.Errorf("--swap and --no-swap contradict each other; give one")
	case a.Bool("update"):
		res, err = c.App.PinUpdateFor(a.Pos[0], a.Str("name"), a.Bool("git"), a.Bool("dry-run"), a.Str("reason"))
	default:
		res, err = c.App.PinWith(a.Pos[0], app.PinOpts{Name: a.Str("name"), Git: a.Bool("git"), DryRun: a.Bool("dry-run"), Reason: a.Str("reason"), IntoMods: a.Bool("into-mods"), Game: a.Str("game"), Swap: swapFlag(a)})
	}
	if err != nil {
		return nil, err
	}
	ix, err := c.App.Index()
	if err != nil {
		return nil, err
	}
	d, root := pinDoc(ix, res, a.Bool("git"))
	root.KV("plan", pinPlanText(ix, res))
	switch {
	case res.DryRun:
		next := "archo pin " + a.Pos[0]
		switch {
		case a.Bool("update"):
			next = "archo pin --update " + a.Pos[0]
		case res.IntoMods:
			next += " --into-mods"
			if g := a.Str("game"); g != "" {
				next += " --game " + quoteArg(g)
			}
		}
		d.AddNext(next)
	case res.Swap != nil && len(res.Swap.Changes) > 0:
		d.AddNext("archo save")
	}
	return d, nil
}

// swapFlag is pin's --swap or --no-swap (nil: neither, the setting backup.swap decides).
func swapFlag(a *Args) *bool {
	switch {
	case a.Bool("swap"):
		return new(true)
	case a.Bool("no-swap"):
		return new(false)
	}
	return nil
}

// PinFiles is pin's text about the files, without its plan line: the interfaces say what
// happens to the list themselves (16 §2.9).
func PinFiles(ix *app.Index, res *app.PinResult) string {
	d, _ := pinDoc(ix, res, false)
	return d.String()
}

func pinDoc(ix *app.Index, res *app.PinResult, wantGit bool) (*render.Doc, *render.Node) {
	from := modLabel(ix, res.From.ID)
	head := fmt.Sprintf("%s locked: copied to %s", from, res.Copy.Dir)
	if res.Old != nil {
		head = fmt.Sprintf("%s: new locked version copied to %s", from, res.Copy.Dir)
	}
	if res.IntoMods {
		head = fmt.Sprintf("%s copied into the game's Mods folder: %s", from, res.Copy.Dir)
	}
	if res.Game != "" {
		head = fmt.Sprintf("%s copied into the Mods folder of Game Config %s: %s", from, res.Game, res.Copy.Dir)
	}
	if res.DryRun {
		head = fmt.Sprintf("dry run, nothing changed: would copy %s to %s", from, res.Copy.Dir)
	}
	d, root := render.New(head)
	if res.Moved != nil {
		moveKVs(ix, root.KV("old copy", "in Mods/, made before the lock library"), res.Moved)
	}
	if res.Old != nil {
		n := root.KV("upstream changes", "compared with "+ix.Ref(res.Old.ID)+": "+render.Plural(len(res.Diff), "semantic file"))
		for _, s := range res.Diff {
			n.Add(s)
		}
		n.Truncate(10, "archo mod "+ix.Ref(res.Old.ID)+" --diff "+ix.Ref(res.From.ID))
	}
	switch {
	case res.CopyMod != nil && res.Game != "":
		root.KV("copy", "in Game Config "+res.Game+"  (same lineage, origin marker .rimarcho/origin.json)")
	case res.CopyMod != nil:
		root.KV("copy", ix.Ref(res.CopyMod.ID)+"  (same lineage, origin marker .rimarcho/origin.json)")
	}
	root.KV("files", fmt.Sprintf("%d (%.1f MB)", res.Copy.Files, float64(res.Copy.Bytes)/(1<<20)))
	switch {
	case res.Copy.Git:
		root.KV("git", "repository with a baseline commit of every file")
	case res.Copy.GitError != "":
		root.KV("git", "not created: "+res.Copy.GitError)
	case res.DryRun && wantGit:
		root.KV("git", "would make a repository with a baseline commit")
	}
	if len(res.Copy.Skipped) > 0 {
		n := root.KV("skipped", fmt.Sprintf("%d links that point outside the mod folder", len(res.Copy.Skipped)))
		for _, s := range res.Copy.Skipped {
			n.Add(s)
		}
		n.Truncate(5, "")
	}
	if res.Old != nil {
		root.KV("old copy", ix.Ref(res.Old.ID)+" stays in the lock library")
	}
	return d, root
}

func pinPlanText(ix *app.Index, res *app.PinResult) string {
	switch {
	case res.Game != "":
		return fmt.Sprintf("unchanged: the copy is in another game's Mods folder; enable it in a list of Game Config %s", res.Game)
	case res.Kept != nil:
		return fmt.Sprintf("unchanged: the current plan keeps %s (setting backup.swap off, or --no-swap; --swap uses the copy)", ix.Ref(res.Kept.ID))
	case res.Replaced == nil && res.Old != nil:
		return fmt.Sprintf("unchanged: neither %s nor %s is enabled", ix.Ref(res.Old.ID), ix.Ref(res.From.ID))
	case res.Replaced == nil:
		return fmt.Sprintf("unchanged: %s is not enabled", ix.Ref(res.From.ID))
	case res.DryRun:
		return fmt.Sprintf("the copy would replace %s in the current plan", ix.Ref(res.Replaced.ID))
	case res.CopyMod == nil:
		return "unchanged: the copy was not found after the rescan"
	case res.Blocked != "":
		return fmt.Sprintf("unchanged: the game would not load %s (%s)", ix.Ref(res.CopyMod.ID), res.Blocked)
	}
	if res.IntoMods {
		return fmt.Sprintf("%s replaces %s in the current plan (archo undo reverts it); the game reads it from Mods/ on save or launch", ix.Ref(res.CopyMod.ID), ix.Ref(res.Replaced.ID))
	}
	return fmt.Sprintf("%s replaces %s in the current plan (archo undo reverts it); the game gets it through an _Archo_ link on save or launch", ix.Ref(res.CopyMod.ID), ix.Ref(res.Replaced.ID))
}

// moveKVs describes moving a copy out of Mods/ into the lock library.
func moveKVs(ix *app.Index, n *render.Node, r *app.MoveResult) {
	for _, line := range r.Links.Lines() {
		n.KV("affected link", line)
	}
	n.KV("from", r.From)
	n.KV("to", r.To)
	how := "renamed (same volume)"
	if r.Copied {
		how = "copied to the other volume and checked, then the original goes to the recycle bin"
	}
	n.KV("how", how)
	if r.After != nil {
		n.KV("now", ix.Ref(r.After.ID))
	}
	if r.Swap != nil && len(r.Swap.Changes) > 0 {
		n.KV("plan", "the current plan follows the moved copy")
	}
}
