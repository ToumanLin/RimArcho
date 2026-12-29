package cmds

import (
	"fmt"
	"os"
	"strings"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/render"
)

// Packs (10).
func init() {
	dry := Flag{Name: "dry-run", Help: "show what would happen"}
	register(&Command{Name: "pack build", Args: "<name>", Summary: "compile the workspace into a pack: checked, sorted, each mod copied without the version folders this game does not load", MinArgs: 1, MaxArgs: 1, Run: packBuildCmd,
		Flags: []Flag{{Name: "textures", Help: "convert the copies' PNG textures to DDS and delete the PNGs (pre-convert; with --texture-scale: slim)"},
			{Name: "texture-scale", Value: "<percent>", Help: "with --textures: scale textures down (20 25 40 50 60 75 80; never below 128 px or off a multiple of 4)"},
			{Name: "no-settings", Help: "leave the list's Mod options out (by default the pack carries them)"},
			{Name: "keep-versions", Help: "copy every mod whole, with its folders for other game versions (by default those this game does not load are left out)"},
			{Name: "update", Help: "build the next revision of the existing pack <name>: its Mods are replaced, its saves and settings stay"}, dry}})
	register(&Command{Name: "pack list", Summary: "the packs: mods, size, game version, last played", MaxArgs: 0, Run: packListCmd})
	register(&Command{Name: "pack launch", Args: "<name>", Summary: "play a pack: link its mods into Mods/, its own list and saves, start the game", MinArgs: 1, MaxArgs: 1, Run: packLaunchCmd,
		Flags: []Flag{dry, {Name: "move-duplicates", Help: "first move plain Mods/ folders holding another version of a pack's mod into the lock library"}}})
	register(&Command{Name: "pack ignore", Args: "<name>", Summary: "stop the pack's warnings (its check, a version in the way, a copy the game would not load) until the pack or the game changes; problems ignored lists them", MinArgs: 1, MaxArgs: 1, Run: packIgnoreCmd})
	register(&Command{Name: "pack export", Args: "<name> <file>", Summary: "write a pack to a file (.archopack tar + zstd, or with --list its list as a RimArcho list .archolist.json)", MinArgs: 2, MaxArgs: 2, Run: packExportCmd,
		Flags: []Flag{{Name: "list", Help: "only the list, each mod with its version, no files"}}})
	register(&Command{Name: "pack import", Args: "<file>", Summary: "unpack a .archopack, or compare a RimArcho list (.archolist.json) with the installed mods", MinArgs: 1, MaxArgs: 1, Run: packImportCmd,
		Flags: []Flag{{Name: "as-plan", Help: "a list: also load it into the workspace (undoable)"},
			{Name: "update", Help: "a newer revision of a pack you have: replace its Mods in place, keeping its saves and settings"}}})
	register(&Command{Name: "pack check", Args: "<name|file>", Summary: "verify a pack's copies or check an archive without extracting it", MinArgs: 1, MaxArgs: 1, Run: packCheckCmd})
	register(&Command{Name: "pack remove", Args: "<name>", Summary: "move a pack to the recycle bin; --unfinished deletes what a build cut short copied", MinArgs: 1, MaxArgs: 1, Run: packRemoveCmd,
		Flags: []Flag{dry, {Name: "unfinished", Help: "the unfinished build of <name> (its folder in the packs folder)"}}})
	register(&Command{Name: "pack unlink", Summary: "remove the packs' links from Mods/ (only the links, never the packs)", MaxArgs: 0, Run: packUnlinkCmd, Flags: []Flag{dry}})
	register(&Command{Name: "pack stop", Args: "<name>", Summary: "stop a running pack build (what it copied is removed)", MinArgs: 1, MaxArgs: 1, Run: packStopCmd})
}

// BuildProgressLine is a build's progress as one line ("copy 12/300 mods · 1.2 GB of 5.4 GB · Name").
func BuildProgressLine(p app.BuildProgress) string {
	switch p.Step {
	case app.StepCheck:
		return "check: the list, then sort it for the pack"
	case app.StepMeasure:
		return fmt.Sprintf("measure: %d mods to copy", p.ModsTotal)
	case app.StepCopy:
		l := fmt.Sprintf("copy %d/%d mods · %s of %s", p.Mods, p.ModsTotal, render.Size(p.Bytes), render.Size(p.BytesTotal))
		if p.Mod != "" {
			l += " · " + p.Mod
		}
		return l
	case app.StepLooks:
		return fmt.Sprintf("looks: %d/%d textures the game would not show removed from the copies", p.Files, p.FilesTotal)
	case app.StepTextures:
		l := fmt.Sprintf("textures %d/%d", p.Files, p.FilesTotal)
		if p.Mod != "" {
			l += " · " + p.Mod
		}
		return l
	case app.StepWrite:
		return "write: pack.json"
	case app.StepDone:
		return "done"
	}
	return p.Step
}

func packBuildCmd(c *Ctx, a *Args) (*render.Doc, error) {
	o := app.BuildOptions{DryRun: a.Bool("dry-run"), NoSettings: a.Bool("no-settings"), Update: a.Bool("update"), KeepVersions: a.Bool("keep-versions")}
	if a.Bool("textures") || a.Str("texture-scale") != "" {
		to, err := textureOptions(a)
		if err != nil {
			return nil, err
		}
		o.Textures = &to
	}
	if Progress != nil {
		o.Progress = func(p app.BuildProgress) { Progress("progress: " + BuildProgressLine(p)) }
	}
	r, err := c.App.BuildPackWith(a.Pos[0], o)
	if err != nil {
		return nil, err
	}
	if len(r.Blockers) > 0 {
		d, root := render.New(fmt.Sprintf("cannot build pack %s: %d things to fix first", a.Pos[0], len(r.Blockers)))
		for _, b := range r.Blockers {
			root.Add(b)
		}
		root.Truncate(render.DefaultLimit, "")
		d.AddNext("archo problems")
		return nil, &UsageError{Msg: d.String()}
	}
	if Progress != nil && app.IsChild() && !r.DryRun {
		Progress(r.ReportLine())
	}
	return packBuildSummary(r), nil
}

// packBuildSummary includes both carried Mod options and any settings the build skipped.
func packBuildSummary(r *app.PackBuild) *render.Doc {
	head := "built pack " + r.Pack.Name
	if r.DryRun {
		head = "pack build: dry run, nothing written"
	}
	d, root := render.New(head)
	carried, official := 0, 0
	var bytes int64
	for _, e := range r.Pack.Entries {
		if e.Official {
			official++
		} else {
			carried++
			bytes += e.Bytes
		}
	}
	root.KV("folder", r.Dir)
	if r.Unchecked {
		root.KV("note", "this list has not been analysed, so Def and patch errors were not checked (archo analyze)")
	}
	root.KV("mods", fmt.Sprintf("%d carried, %d from the game (Core and DLCs)", carried, official))
	root.KV("size", fmt.Sprintf("%s; %s of other game versions left out", mb(bytes), mb(r.Pack.Trimmed)))
	if r.DryRun && r.Free >= 0 {
		free := fmt.Sprintf("%s free on the packs drive", mb(r.Free))
		if r.Free < max(r.Need, r.Peak)+app.SpaceMargin {
			free += " — NOT ENOUGH: the build is refused"
		}
		root.KV("space", free)
	}
	if len(r.CannotCopy) > 0 {
		n := root.KV("cannot copy", fmt.Sprintf("%d mods (their folders cannot be read; the build is refused)", len(r.CannotCopy)))
		for _, x := range r.CannotCopy {
			n.Add(x)
		}
		n.Truncate(10, "")
	}
	if r.Skipped > 0 {
		root.KV("skipped", fmt.Sprintf("%d links that leave their mod's folder", r.Skipped))
	}
	if pk := r.Pack.Looks; pk != nil {
		did := "removed"
		if r.DryRun {
			did = "would remove"
		}
		line := fmt.Sprintf("%s %s the game would not show (%s) from the copies", did, render.Plural(pk.Removed, "texture"), mb(pk.Bytes))
		if pk.Choices > 0 {
			line += fmt.Sprintf("; the pack carries the choice of %s", render.Plural(pk.Choices, "look"))
		}
		root.KV("looks", line)
	}
	for _, w := range r.Warnings {
		root.KV("warning", w)
	}
	if r.TexOptions != nil {
		n := root.KV("textures", app.TextureLabel(*r.TexOptions))
		if pt := r.Pack.Textures; pt != nil && !r.DryRun {
			n.Addf("%d PNGs converted to DDS and deleted: %s of PNG → %s of DDS", pt.Converted, mb(pt.PNGBytes), mb(pt.DDSBytes))
			if pt.Kept > 0 {
				n.Addf("%d keep their PNG (%d failed to convert; the rest share a name with a DDS or another format)", pt.Kept, pt.Failed)
			}
		} else {
			est := r.TexEst
			n.Addf("%d PNGs: %s of PNG → about %s of DDS; video memory about %s → %s", est.Files, mb(est.PNGBytes), mb(est.DDSBytes), mb(est.VRAMBefore), mb(est.VRAMAfter))
			n.Addf("pack size about %s after; up to %s while converting", mb(r.Final), mb(r.Peak))
			if r.TexSkipped > 0 {
				n.Addf("%d keep their PNG (a DDS or another format of the same name)", r.TexSkipped)
			}
			if r.Tool != nil && r.Tool.Err != "" {
				n.Add("encoder: " + r.Tool.Err + " — the build is refused")
			}
		}
	}
	n := root.Add("trimmed:")
	for _, e := range r.Pack.Entries {
		if len(e.TrimmedDir) > 0 {
			n.Addf("%s: %s (%s)", e.Name, strings.Join(e.TrimmedDir, ", "), mb(e.Trimmed))
		}
	}
	n.Truncate(10, "")
	switch {
	case r.KeepVersions:
		n.Line = "trimmed: nothing (every game version's folders are kept)"
	case len(n.Children) == 0:
		n.Line = "trimmed: nothing (no folders for other game versions)"
	default:
		n.Line = "trimmed (each mod stays; --keep-versions keeps these folders):"
	}
	if r.Moved > 0 {
		root.KV("order", fmt.Sprintf("sorted for the pack: %d moved (the workspace is unchanged)", r.Moved))
	}
	root.KV("game", r.Pack.Game)
	if n := r.Pack.Settings.Mods(); n > 0 {
		root.KV("Mod options", fmt.Sprintf("carries the settings of %s (--no-settings leaves them out)", render.Plural(n, "Mod")))
	} else {
		root.KV("Mod options", "none carried")
	}
	if r.Pack.Settings != nil {
		settingsLeftKV(root, r.Pack.Settings.Left, r.Pack.Settings.Cleared)
	}
	if r.Diff != nil {
		root.KV("revision", fmt.Sprintf("%d: replaces the pack's Mods; its saves and settings stay", r.Pack.Revision))
		packDiffKV(root, r.Diff)
	}
	if len(r.Mismatch) > 0 {
		n := root.KV("versions", fmt.Sprintf("%d mods do not list the game's version: still in the pack, and may still work", len(r.Mismatch)))
		for _, x := range r.Mismatch {
			n.Add(x)
		}
		n.Truncate(10, "")
	}
	if r.DryRun {
		d.AddNext("archo pack build " + quoteArg(r.Pack.Name))
	} else {
		d.AddNext("archo pack launch " + quoteArg(r.Pack.Name))
	}
	return d
}

func packListCmd(c *Ctx, a *Args) (*render.Doc, error) {
	ps, err := c.App.Packs()
	if err != nil {
		return nil, err
	}
	d, root := render.New(fmt.Sprintf("packs: %d (%s)", len(ps), c.App.PacksDir()))
	for _, p := range ps {
		played := "never played"
		if !p.LastPlayed.IsZero() {
			played = "played " + c.App.FormatDate(p.LastPlayed)
		}
		where := ""
		if p.Env != "" {
			where = "  env " + p.Env
		}
		root.Addf("%s  %d mods  %s  %s%s  built %s  %s", p.Name, len(p.Entries), mb(p.Bytes), p.Game, where, c.App.FormatDate(p.Created), played)
	}
	if us, err := c.App.UnfinishedPacks(); err != nil {
		root.KV("warning", err.Error())
	} else {
		for _, u := range us {
			if u.Running {
				root.Addf("%s  building: %s", u.Name, BuildProgressLine(*u.Progress))
				d.AddNext("archo pack stop " + quoteArg(u.Name))
			} else {
				root.Addf("%s  unfinished build (%s)", u.Name, u.Dir)
				d.AddNext("archo pack build " + quoteArg(u.Name))
				d.AddNext("archo pack remove " + quoteArg(u.Name) + " --unfinished")
			}
		}
	}
	if len(ps) == 0 {
		d.AddNext("archo pack build <name>")
	}
	return d, nil
}

func packStopCmd(c *Ctx, a *Args) (*render.Doc, error) {
	if err := c.App.StopBuild(a.Pos[0]); err != nil {
		return nil, err
	}
	d, _ := render.New("asked the build of " + a.Pos[0] + " to stop; what it copied is removed")
	return d, nil
}

func packLaunchCmd(c *Ctx, a *Args) (*render.Doc, error) {
	r, err := c.App.LaunchPackWith(a.Pos[0], a.Bool("dry-run"), a.Bool("move-duplicates"))
	if err != nil {
		return nil, err
	}
	head := "pack " + r.Pack.Name + ": the game is starting"
	if r.DryRun {
		head = "pack launch: dry run, nothing written"
	}
	d, root := render.New(head)
	for _, l := range r.StoppedSessions {
		root.KV("first", l)
	}
	addPackCheck(root, r.Check)
	warningsKV(root, r.Warnings)
	movedKV(root, r.Moved, r.DryRun)
	ln := root.KV("links", fmt.Sprintf("%d changes in Mods/", len(r.Links)))
	for _, l := range r.Links {
		if l.Op == "remove" {
			ln.Add("- " + l.Name)
		} else {
			ln.Add("+ " + l.Name)
		}
	}
	ln.Truncate(10, "")
	if len(r.InMods) > 0 {
		n := root.KV("from Mods/", fmt.Sprintf("%d mods: Mods/ already has them, so the pack's copy is not linked next to it", len(r.InMods)))
		for _, m := range r.InMods {
			n.Add(m)
		}
		n.Truncate(10, "")
	}
	root.KV("list", fmt.Sprintf("%s (%d entries; the Game Config's ModsConfig.xml is not touched)", r.ModsConfig, len(r.Tokens)))
	root.KV("saves", r.UserData)
	if r.FirstBake {
		root.KV("textures", "first launch on RimWorld 1.7: the game encodes every texture before the main menu (the pack has its own texture cache)")
	}
	if len(r.Copied) > 0 {
		root.KV("settings", "copied from the Game Config: "+strings.Join(r.Copied, ", "))
	}
	settingsKV(root, r.Settings, r.DryRun)
	if r.Plan.SteamNoExe != "" {
		root.KV("steam", steamNoExeText(r.Plan)+": the game starts directly")
	}
	root.KV("command", r.Plan.Command())
	return d, nil
}

func packExportCmd(c *Ctx, a *Args) (*render.Doc, error) {
	n, err := c.App.ExportPack(a.Pos[0], a.Pos[1], a.Bool("list"))
	if err != nil {
		return nil, err
	}
	if a.Bool("list") {
		d, _ := render.New(fmt.Sprintf("exported the list of pack %s to %s", a.Pos[0], a.Pos[1]))
		d.AddNext("archo loadout import " + quoteArg(a.Pos[1]))
		return d, nil
	}
	d, _ := render.New(fmt.Sprintf("exported pack %s to %s (%s)", a.Pos[0], a.Pos[1], mb(n)))
	return d, nil
}

func packImportCmd(c *Ctx, a *Args) (*render.Doc, error) {
	r, err := c.App.ImportPackWith(a.Pos[0], app.PackImport{AsPlan: a.Bool("as-plan"), Update: a.Bool("update")})
	if err != nil {
		return nil, err
	}
	if u := r.Update; u != nil && !u.Applied {
		d, root := render.New(fmt.Sprintf("pack %s: this file is revision %d, you have revision %d; nothing changed yet", u.Name, u.To, u.From))
		packDiffKV(root, u.Diff)
		root.KV("keeps", "the pack's saves and settings (userdata/)")
		d.AddNext("archo pack import " + quoteArg(a.Pos[0]) + " --update")
		return d, nil
	}
	if r.Dir != "" {
		head := "unpacked pack " + r.Pack.Name
		if r.Update != nil {
			head = fmt.Sprintf("updated pack %s to revision %d (was %d); its saves and settings stay", r.Update.Name, r.Update.To, r.Update.From)
		}
		d, root := render.New(head)
		if r.Update != nil {
			packDiffKV(root, r.Update.Diff)
		}
		if n := r.Pack.Settings.Mods(); n > 0 {
			root.KV("Mod options", fmt.Sprintf("carries settings of %s; written on its next launch where the pack has none", render.Plural(n, "Mod")))
		}
		root.KV("folder", r.Dir)
		if r.Verified {
			root.KV("content", "verified")
		} else {
			root.KV("content", "not verified (old format)")
		}
		addPackCheck(root, r.Check)
		d.AddNext("archo pack launch " + quoteArg(r.Pack.Name))
		return d, nil
	}
	d, root := render.New(fmt.Sprintf("list %s: %d mods", r.Pack.Name, len(r.Pack.Entries)))
	addPackCheck(root, r.Check)
	for _, g := range []struct {
		k  string
		es []app.PackEntry
	}{{"same version installed", r.Same}, {"another version installed", r.Different}, {"not installed", r.Missing}} {
		n := root.KV(g.k, fmt.Sprint(len(g.es)))
		for _, e := range g.es {
			line := e.Name + "  pkg:" + e.PackageID
			if e.WorkshopID != "" {
				line += "  https://steamcommunity.com/sharedfiles/filedetails/?id=" + e.WorkshopID
			}
			n.Add(line)
		}
		n.Truncate(10, "")
	}
	if r.Imported != nil {
		root.KV("workspace", fmt.Sprintf("now holds the list (%d changes, unsaved; archo undo)", len(r.Imported.Changes)))
	} else {
		d.AddNext("archo pack import " + quoteArg(a.Pos[0]) + " --as-plan")
	}
	return d, nil
}

func packCheckCmd(c *Ctx, a *Args) (*render.Doc, error) {
	var problems []app.PackProblem
	var p *app.Pack
	var err error
	fileInfo, statErr := os.Stat(a.Pos[0])
	if app.IsPackZip(a.Pos[0]) || (statErr == nil && !fileInfo.IsDir()) {
		p, problems, err = c.App.VerifyPackFile(a.Pos[0])
	} else {
		p, err = c.App.ReadPack(a.Pos[0])
		if err == nil {
			problems, err = c.App.VerifyPack(a.Pos[0])
		}
	}
	if err != nil {
		return nil, err
	}
	e, _ := c.App.Env() // a file can be checked before any game is set up
	check := c.App.CheckPack(p, e, problems)
	head := "pack " + p.Name + ": checked"
	if check.Blocked() {
		head = "pack " + p.Name + ": blocked"
	}
	d, root := render.New(head)
	if p.Format < 2 {
		root.KV("content", "not verified (old format)")
	} else if len(problems) == 0 {
		root.KV("content", "verified")
	}
	addPackCheck(root, check)
	if check.Blocked() {
		return nil, fmt.Errorf("%s", d.String())
	}
	return d, nil
}

func addPackCheck(root *render.Node, check *app.PackCheck) {
	if check == nil {
		return
	}
	for _, part := range []string{"game", "dlc", "mods"} {
		var items []app.PackCheckItem
		for _, item := range check.Items {
			if item.Part == part {
				items = append(items, item)
			}
		}
		label := part
		if part == "dlc" {
			label = "DLC"
		}
		if len(items) == 0 {
			root.KV(label, "no differences reported")
			continue
		}
		n := root.Add(label)
		for _, item := range items {
			n.Add(item.Level + ": " + item.Text)
		}
	}
}

func packIgnoreCmd(c *Ctx, a *Args) (*render.Doc, error) {
	n, err := c.App.IgnorePackCheck(a.Pos[0])
	if err != nil {
		return nil, err
	}
	d, _ := render.New(fmt.Sprintf("pack %s: %d warnings ignored", a.Pos[0], n))
	return d, nil
}

func packRemoveCmd(c *Ctx, a *Args) (*render.Doc, error) {
	if a.Bool("unfinished") {
		if a.Bool("dry-run") {
			d, _ := render.New("dry run: would delete the unfinished build of " + a.Pos[0])
			return d, nil
		}
		if err := c.App.RemoveUnfinished(a.Pos[0]); err != nil {
			return nil, err
		}
		d, _ := render.New("deleted the unfinished build of " + a.Pos[0])
		return d, nil
	}
	dir, err := c.App.RemovePack(a.Pos[0], a.Bool("dry-run"))
	if err != nil {
		return nil, err
	}
	if a.Bool("dry-run") {
		d, root := render.New("dry run: would move " + dir + " to the recycle bin")
		links, err := c.App.PlanIncomingLinks(dir, "")
		if err != nil {
			return nil, err
		}
		for _, line := range links.Lines() {
			root.KV("affected link", line)
		}
		return d, nil
	}
	d, _ := render.New("moved " + dir + " to the recycle bin")
	return d, nil
}

func packUnlinkCmd(c *Ctx, a *Args) (*render.Doc, error) {
	r, err := c.App.UnlinkPacks(a.Bool("dry-run"))
	if err != nil {
		return nil, err
	}
	if len(r.Links) == 0 {
		d, _ := render.New("no pack links in Mods/")
		return d, nil
	}
	head := fmt.Sprintf("removed %d links of pack %s from Mods/ (the pack is unchanged)", len(r.Links), r.PackNames())
	if a.Bool("dry-run") {
		head = fmt.Sprintf("pack unlink: dry run, would remove %d links of pack %s", len(r.Links), r.PackNames())
	}
	d, root := render.New(head)
	ln := root.KV("links", r.Mods)
	for _, l := range r.Links {
		ln.Add("- " + l.Name)
	}
	ln.Truncate(10, "")
	if a.Bool("dry-run") {
		d.AddNext("archo pack unlink")
	}
	return d, nil
}

// packDiffKV lists what a pack revision changes.
func packDiffKV(root *render.Node, d *app.PackDiff) {
	if d == nil {
		return
	}
	if d.Empty() {
		root.KV("Mods", "the same Mods")
	}
	for _, g := range []struct {
		k  string
		xs []string
	}{{"added", d.Added}, {"removed", d.Removed}, {"changed", d.Changed}} {
		if len(g.xs) == 0 {
			continue
		}
		n := root.KV(g.k, fmt.Sprint(len(g.xs)))
		for _, x := range g.xs {
			n.Add(x)
		}
		n.Truncate(10, "")
	}
	if d.Settings > 0 {
		root.KV("Mod options", fmt.Sprintf("carries settings of %s (missing files only)", render.Plural(d.Settings, "Mod")))
	}
}
