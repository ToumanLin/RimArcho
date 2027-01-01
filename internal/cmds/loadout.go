package cmds

import (
	"encoding/json"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/env"
	"github.com/ToumanLin/RimArcho/internal/finding"
	"github.com/ToumanLin/RimArcho/internal/loadout"
	"github.com/ToumanLin/RimArcho/internal/order"
	"github.com/ToumanLin/RimArcho/internal/render"
	"github.com/ToumanLin/RimArcho/internal/source"
	"github.com/ToumanLin/RimArcho/internal/store"
)

var placeFlags = []Flag{
	{Name: "at", Value: "<n>", Help: "1-based position"},
	{Name: "before", Value: "<ref>", Help: "just before this mod"},
	{Name: "after", Value: "<ref>", Help: "just after this mod"},
}

func init() {
	register(&Command{Name: "enable", Args: "<ref…>", Summary: "add mods to the workspace Loadout", MinArgs: 1, MaxArgs: -1, Flags: placeFlags, Run: enableCmd})
	register(&Command{Name: "disable", Args: "<ref…>", Summary: "remove mods from the workspace Loadout", MinArgs: 1, MaxArgs: -1, Run: disableCmd})
	register(&Command{Name: "move", Args: "<ref>", Summary: "move an enabled mod", MinArgs: 1, MaxArgs: 1,
		Flags: []Flag{{Name: "to", Value: "<n>", Help: "1-based position"}, {Name: "before", Value: "<ref>", Help: "just before this mod"}, {Name: "after", Value: "<ref>", Help: "just after this mod"}, {Name: "up", Value: "", Help: "one up"}, {Name: "down", Help: "one down"}}, Run: moveCmd})
	register(&Command{Name: "swap", Args: "<ref> [<ref>]", Summary: "replace an enabled mod by another instance of its lineage", MinArgs: 1, MaxArgs: 2, Run: swapCmd})
	register(&Command{Name: "sort", Summary: "sort the workspace by load-order constraints", MaxArgs: 0,
		Flags: []Flag{{Name: "dry-run", Help: "show the result without changing the workspace"}, {Name: "json", Help: "print changes and sort notices as JSON"}}, Run: sortCmd})
	register(&Command{Name: "loadout complete-dependencies", Summary: "enable installed dependencies and sort in one undo step; report downloads separately", MaxArgs: 0, Flags: []Flag{{Name: "dry-run", Help: "show what the step would change without changing the workspace"}}, Run: completeDependenciesCmd})
	register(&Command{Name: "loadout replace-recommended", Args: "<ref…>", Summary: "replace enabled mods with installed recommendations in one undo step", MinArgs: 1, MaxArgs: -1, Flags: []Flag{{Name: "dry-run", Help: "show what the step would change without changing the workspace"}}, Run: replaceRecommendedCmd})
	register(&Command{Name: "loadout use-installed", Args: "<packageId…>", Summary: "restore missing entries using installed copies in one undo step", MinArgs: 1, MaxArgs: -1, Flags: []Flag{{Name: "dry-run", Help: "show what the step would change without changing the workspace"}}, Run: useInstalledCmd})

	register(&Command{Name: "undo", Args: "[<n>]", Summary: "undo the last workspace edit (or the last n: archo history)", MaxArgs: 1, Run: func(c *Ctx, a *Args) (*render.Doc, error) { return undoRedo(c, a, false) }})
	register(&Command{Name: "redo", Args: "[<n>]", Summary: "redo an undone workspace edit (or n of them)", MaxArgs: 1, Run: func(c *Ctx, a *Args) (*render.Doc, error) { return undoRedo(c, a, true) }})
	register(&Command{Name: "save", Summary: "save the list without starting the game: Mods/ links, ModsConfig.xml (backup + atomic replace)", MaxArgs: 0,
		Flags: []Flag{{Name: "dry-run", Help: "show what would be written"}, {Name: "move-duplicates", Help: "first move plain Mods/ folders holding another version of a mod to link into the lock library"}}, Run: saveCmd})
	register(&Command{Name: "loadout log", Summary: "saved and imported Loadout versions", MaxArgs: 0, Flags: []Flag{{Name: "all", Help: "no truncation"}}, Run: readsStored(loadoutLog)})
	register(&Command{Name: "loadout diff", Args: "[<v>] [<v>]", Summary: "differences between versions (default: newest version → workspace)", MaxArgs: 2,
		Flags: []Flag{{Name: "all", Help: "no truncation"}}, Run: readsStored(loadoutDiff)})
	register(&Command{Name: "loadout checkout", Args: "<v>", Summary: "load a version into the workspace (save to apply)", MinArgs: 1, MaxArgs: 1, Run: loadoutCheckout})
	register(&Command{Name: "loadout ignore-external", Summary: "keep the plan's list: ignore the external ModsConfig.xml version that was not loaded, or answer the question about a game list without mods (the version stays in the history)", MaxArgs: 0, Run: loadoutIgnoreExternal})
	register(&Command{Name: "rule add", Args: "after|before|incompatible|attach <A> <B> | replaces <A> <B|pkg:id> | top|bottom <A> | ignore <constraint>", Summary: "add a user rule",
		MinArgs: 2, MaxArgs: 3, Flags: []Flag{{Name: "note", Value: "<text>", Help: "a note kept with the rule"}}, Run: ruleAdd})
	register(&Command{Name: "rule list", Summary: "list user rules", MaxArgs: 0, Run: readsStored(ruleList)})
	register(&Command{Name: "rule edit", Args: "<r:n> after|before|incompatible|attach <A> <B> | replaces <A> <B|pkg:id> | top|bottom <A> | ignore <constraint>", Summary: "replace a user rule; r:<n> stays",
		MinArgs: 3, MaxArgs: 4, Flags: []Flag{{Name: "note", Value: "<text>", Help: "a note kept with the rule"}}, Run: ruleEdit})
	register(&Command{Name: "rule remove", Args: "<r:n>", Summary: "delete a user rule", MinArgs: 1, MaxArgs: 1, Run: ruleRemove})
	register(&Command{Name: "launch", Summary: "save the list and start the game (one game at a time)", MaxArgs: 0,
		Flags: []Flag{{Name: "dry-run", Help: "show what would be written and the command; write nothing"}, {Name: "move-duplicates", Help: "first move plain Mods/ folders holding another version of a mod to link into the lock library"}}, Run: launchCmd})
}

// changeRows renders Loadout changes as aligned rows.
func changeRows(c *Ctx, st *app.LoadoutState, chs []loadout.Change) [][]string {
	var rows [][]string
	name := func(e loadout.Entry) (string, string) {
		if e.Instance == "" {
			return "pkg:" + e.Missing, "(missing)"
		}
		ref := st.Ix.Ref(e.Instance)
		if m := st.Ix.ByID[e.Instance]; m != nil {
			return ref, m.DisplayName()
		}
		return ref, ""
	}
	for _, ch := range chs {
		ref, n := name(ch.Entry)
		var where string
		switch ch.Kind {
		case loadout.Added:
			where = fmt.Sprintf("at %d", ch.To)
		case loadout.Removed:
			where = fmt.Sprintf("was %d", ch.From)
		case loadout.Moved:
			where = fmt.Sprintf("%d → %d", ch.From, ch.To)
		case loadout.Replaced:
			old, _ := name(ch.Old)
			where = fmt.Sprintf("replaces %s at %d", old, ch.To)
		}
		rows = append(rows, []string{ch.Kind, ref, n, where})
	}
	return rows
}

func addChanges(c *Ctx, n *render.Node, st *app.LoadoutState, chs []loadout.Change, limit int, expand string) {
	rows := changeRows(c, st, chs)
	shown := rows
	if limit > 0 && len(rows) > limit {
		shown = rows[:limit]
	}
	n.AddColumns(shown)
	if len(shown) < len(rows) {
		n.Addf("… %d more (%s)", len(rows)-len(shown), expand)
	}
}

func activeCount(st *app.LoadoutState) int { return len(st.List) }

// workspaceLine summarises the workspace: size and unsaved changes.
func workspaceLine(st *app.LoadoutState) string {
	s := fmt.Sprintf("workspace: %d active", activeCount(st))
	if n := len(st.Changes()); n > 0 {
		s += fmt.Sprintf(", %s unsaved", render.Plural(n, "change"))
	} else {
		s += ", saved"
	}
	return s + " (" + app.PlanRef(st.Plan) + ", " + envRef(st.Ix.Env) + ")"
}

func editDoc(c *Ctx, r *app.EditResult) *render.Doc {
	d, root := render.New(workspaceLine(r.State))
	if len(r.Changes) == 0 {
		root.Add("no change")
	}
	addChanges(c, root, r.State, r.Changes, render.DefaultLimit, "archo loadout diff --all")
	for _, n := range r.Notes {
		root.KV("note", n)
	}
	if len(r.State.Changes()) > 0 {
		d.AddNext("archo save")
	}
	return d
}

func placement(a *Args, toFlag string) (app.Placement, error) {
	var p app.Placement
	if v := a.Str(toFlag); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 1 {
			return p, &UsageError{Msg: "--" + toFlag + " needs a position ≥ 1"}
		}
		p.At = n
	}
	p.Before, p.After = a.Str("before"), a.Str("after")
	if a.Bool("up") {
		p.Delta = -1
	}
	if a.Bool("down") {
		p.Delta = 1
	}
	return p, nil
}

func enableCmd(c *Ctx, a *Args) (*render.Doc, error) {
	p, err := placement(a, "at")
	if err != nil {
		return nil, err
	}
	r, err := c.App.Enable(a.Pos, p)
	if err != nil {
		return nil, err
	}
	return editDoc(c, r), nil
}

func disableCmd(c *Ctx, a *Args) (*render.Doc, error) {
	r, err := c.App.Disable(a.Pos)
	if err != nil {
		return nil, err
	}
	return editDoc(c, r), nil
}

func moveCmd(c *Ctx, a *Args) (*render.Doc, error) {
	p, err := placement(a, "to")
	if err != nil {
		return nil, err
	}
	r, err := c.App.Move(a.Pos[0], p)
	if err != nil {
		return nil, err
	}
	return editDoc(c, r), nil
}

func swapCmd(c *Ctx, a *Args) (*render.Doc, error) {
	with := ""
	if len(a.Pos) == 2 {
		with = a.Pos[1]
	}
	r, err := c.App.Swap(a.Pos[0], with)
	if err != nil {
		return nil, err
	}
	return editDoc(c, r), nil
}

// MadeElsewhere follows the answer of undo and redo when another process made the change
// (07 §3.1).
const MadeElsewhere = " (made by another RimArcho process)"

func undoRedo(c *Ctx, a *Args, redo bool) (*render.Doc, error) {
	if len(a.Pos) == 1 {
		n, err := strconv.Atoi(a.Pos[0])
		if err != nil || n < 1 {
			return nil, fmt.Errorf("%q: give the number of steps (archo history numbers them)", a.Pos[0])
		}
		if redo {
			n = -n
		}
		r, err := c.App.StepTo(n)
		if err != nil {
			return nil, err
		}
		d := editDoc(c, r)
		verb := "undid"
		if redo {
			verb = "redid"
		}
		d.Nodes[0].Children = append([]*render.Node{{Line: fmt.Sprintf("%s %s", verb, a.Pos[0]+" steps")}}, d.Nodes[0].Children...)
		return d, nil
	}
	r, op, err := c.App.UndoRedo(redo)
	if err != nil {
		return nil, err
	}
	d := editDoc(c, r)
	verb := "undid"
	if redo {
		verb = "redid"
	}
	if r.Elsewhere {
		op += MadeElsewhere
	}
	d.Nodes[0].Children = append([]*render.Node{{Line: verb + ": " + op}}, d.Nodes[0].Children...)
	return d, nil
}

// constraintText describes one sort edge for evidence lines.
func constraintText(st *app.LoadoutState, in order.Input, e order.Edge) (evidence, ignore string) {
	ref := func(i int) string {
		if i < 0 || i >= len(in.Nodes) {
			return "?"
		}
		nd := in.Nodes[i]
		if nd.Instance == "" {
			return "pkg:" + nd.PackageID
		}
		return st.Ix.Ref(nd.Instance)
	}
	owner := ref(e.C.Owner)
	switch e.C.Kind {
	case order.KindOfficial:
		return fmt.Sprintf("builtin %s official content first (pkg:%s)", owner, e.C.Target), "official:" + owner
	case order.KindCommunity:
		return fmt.Sprintf("community pkg:%s %s pkg:%s", in.Nodes[e.C.Owner].PackageID, e.C.Field, e.C.Target), e.C.Ref
	case order.KindUser:
		return fmt.Sprintf("rule r:%d %s %s pkg:%s", e.C.RuleID, owner, e.C.Field, e.C.Target), fmt.Sprintf("archo rule remove r:%d", e.C.RuleID)
	case order.KindTranslation:
		return fmt.Sprintf("translation %s translates or links pkg:%s", owner, e.C.Target), "translation:" + owner
	default:
		// The stored reference is keyed by lineage; print it with the declaring instance,
		// which `rule add ignore` resolves back to the same lineage.
		ig := e.C.Ref
		if parts := strings.Split(e.C.Ref, ":"); len(parts) == 4 {
			ig = "decl:" + owner + ":" + parts[2] + ":" + parts[3]
		}
		return fmt.Sprintf("decl %s About.xml %s pkg:%s", owner, e.C.Field, e.C.Target), ig
	}
}

func sortCmd(c *Ctx, a *Args) (*render.Doc, error) {
	dry := a.Bool("dry-run")
	r, err := c.App.Sort(dry)
	if err != nil {
		return nil, err
	}
	if a.Bool("json") {
		b, err := json.MarshalIndent(struct {
			app.SortNotices
			Changes []loadout.Change `json:"changes"`
			Sorted  loadout.List     `json:"sorted"`
			Applied bool             `json:"applied"`
		}{r.SortNotices, r.Changes, r.Sorted, r.Applied}, "", "  ")
		return &render.Doc{Raw: string(b) + "\n"}, err
	}
	st := r.State
	moved, added := 0, 0
	for _, ch := range r.Changes {
		if ch.Kind == loadout.Moved {
			moved++
		}
		if ch.Kind == loadout.Added {
			added++
		}
	}
	head := fmt.Sprintf("sort: %d moved", moved)
	if added > 0 {
		head = fmt.Sprintf("sort: %d added, %d moved", added, moved)
	}
	switch {
	case dry:
		head += " (dry run; the workspace is unchanged)"
	case len(r.Changes) > 0:
		head += " (applied to the workspace; not saved)"
	}
	d, root := render.New(head)
	if r.MonitorSkipped != "" {
		root.Addf("Archo Monitor not added: %s (monitor.default is on)", r.MonitorSkipped)
	}
	addSortNotices(root, r.SortNotices)
	addChanges(c, root, st, r.Changes, render.DefaultLimit, "archo loadout diff --all")
	if moved > 0 {
		// Why: what the order broke, strong constraints first (08 §1.3): breaking a strong one
		// came with more errors in shared logs, a weak or harmless one did not.
		why := root.Section("why (order constraints the list broke; strong ones go with more errors)")
		seen := map[string]bool{}
		for _, b := range order.Broken(r.Input, r.Result) {
			ev, _ := constraintText(st, r.Input, b.Edge)
			if seen[ev] {
				continue
			}
			seen[ev] = true
			why.Addf("%-8s %s", b.Strength, ev)
		}
		why.Truncate(12, "")
	}
	if len(r.Result.Anchors) > 0 {
		// loadTop / loadBottom (08 §1.5): preferences that only break ties.
		ends := root.Section("ends (loadTop / loadBottom: preferred, never over a constraint)")
		for _, an := range r.Result.Anchors {
			nd := r.Input.Nodes[an.Node]
			who := "pkg:" + nd.PackageID
			if nd.Instance != "" {
				who = st.Ix.Ref(nd.Instance)
			}
			line := fmt.Sprintf("%-6s %s", an.Tier, who)
			if an.Kind == order.KindUser {
				line += fmt.Sprintf("  rule r:%d  (archo rule remove r:%d)", an.RuleID, an.RuleID)
			} else {
				line += "  community  (ignore: " + strings.TrimSuffix(an.Ref, ":") + ")"
			}
			if len(an.Pulled) > 0 {
				what := "what it needs"
				if an.Tier == order.TierBottom {
					what = "what needs it"
				}
				line += fmt.Sprintf("  +%d mods: %s", len(an.Pulled), what)
			}
			if an.Conflict {
				line += "  [also pulled to the other end]"
			}
			ends.Add(line)
		}
		ends.Truncate(12, "")
	}
	if len(r.Result.Cycles) > 0 {
		pr := root.Section("problems")
		for _, cy := range r.Result.Cycles {
			var refs []string
			for _, m := range cy.Members {
				nd := r.Input.Nodes[m]
				if nd.Instance != "" {
					refs = append(refs, st.Ix.Ref(nd.Instance))
				}
			}
			p := pr.Addf("info order.cycle  %s  (gives up the weakest)", strings.Join(refs, " "))
			seen := map[string]bool{}
			for i, e := range cy.Edges {
				ev, ig := constraintText(st, r.Input, e)
				if seen[ev] {
					continue
				}
				seen[ev] = true
				line := "evidence: " + ev
				if strings.HasPrefix(ig, "archo ") {
					line += "  (" + ig + ")"
				} else {
					line += "  (ignore: " + ig + ")"
				}
				if slices.Contains(cy.Broken, i) {
					line += "  [broken]"
				}
				if i == cy.Suggest {
					line += "  [suggested]"
				}
				p.Add(line)
			}
			p.Truncate(12, "")
		}
		if cy := r.Result.Cycles[0]; cy.Suggest >= 0 {
			_, ig := constraintText(st, r.Input, cy.Edges[cy.Suggest])
			d.AddNext("archo rule add ignore " + ig)
		}
	}
	if len(r.Result.Dropped) > 0 {
		// Constraints that cannot be satisfied are left out with the reason (08 §1.1).
		nu := root.Section("not used")
		seen := map[string]bool{}
		for _, dr := range r.Result.Dropped {
			ev, _ := constraintText(st, r.Input, dr.Edge)
			if !seen[ev] {
				seen[ev] = true
				nu.Addf("%s  (%s)", ev, dr.Reason)
			}
		}
		nu.Truncate(12, "")
	}
	addSortContests(root, st, r)
	cs := fmt.Sprintf("%d edges, %d ignored by rules", len(r.Result.Edges), r.Result.Ignored)
	if n := len(r.Result.Dropped); n > 0 {
		cs += fmt.Sprintf(", %d not used", n)
	}
	root.KV("constraints", cs)
	if dry && len(r.Changes) > 0 {
		d.AddNext("archo sort")
	} else if !dry && len(st.Changes()) > 0 {
		d.AddNext("archo save")
	}
	return d, nil
}

// addSortContests lists the same-target patches (08 §1.6): information, not constraints.
// Those whose winner this sort changes come first, each with the rule that keeps the
// current winner; the others are counted.
func addSortContests(root *render.Node, st *app.LoadoutState, r *app.SortResult) {
	title := "same patch target (the Mod loaded later wins; sorting does not order for it)"
	if r.ContestNote != "" {
		root.KV("same patch target", r.ContestNote)
		return
	}
	if len(r.Contests) == 0 {
		return
	}
	sec := root.Section(title)
	same := 0
	for _, c := range r.Contests {
		before, after := c.Winner(r.Unsorted), c.Winner(r.Sorted)
		if before == after {
			same++
			continue
		}
		keep := app.ContestActions(st, c, r.Unsorted)
		line := fmt.Sprintf("%s: %s wins now, %s after this sort", app.ContestWhat(c.Node), st.Ix.Ref(before), st.Ix.Ref(after))
		if len(keep) > 0 {
			line += "  (keep " + st.Ix.Ref(before) + ": " + finding.Expand(keep[0], st.Ix.Ref) + ")"
		}
		sec.Add(line)
	}
	sec.Truncate(8, "archo problems --code patch.contested")
	if same > 0 {
		sec.Addf("%d more %s changed by several Mods; this sort keeps who wins (archo problems --code patch.contested)", same, plural(same, "node", "nodes"))
	}
}

func saveCmd(c *Ctx, a *Args) (*render.Doc, error) {
	r, err := c.App.SaveWith(a.Bool("dry-run"), a.Bool("move-duplicates"))
	if err != nil {
		return nil, err
	}
	var d *render.Doc
	var root *render.Node
	if r.DryRun {
		d, root = render.New("save: dry run, nothing written")
	} else {
		head := fmt.Sprintf("saved v%d to ModsConfig.xml", r.Version)
		if r.Unchanged {
			head = fmt.Sprintf("saved to ModsConfig.xml: same as v%d, no new version", r.State.Latest.N)
		}
		d, root = render.New(head)
	}
	writeBody(c, root, r)
	if r.Running != nil {
		root.KV("game", fmt.Sprintf("running (%s); it reads the new list on its next start", r.Running.Describe(c.App.Loc)))
	}
	if r.DryRun {
		d.AddNext("archo save")
	} else if r.Running == nil {
		d.AddNext("archo launch")
	}
	return d, nil
}

// settingsKV lists the Mod settings copied to the file names the Mods' folders now give
// them (09 §3). Nothing is shown when nothing moved.
func settingsKV(root *render.Node, cs []app.SettingsCarry, dryRun bool) {
	if len(cs) == 0 {
		return
	}
	failed := 0
	for _, c := range cs {
		if c.Err != "" {
			failed++
		}
	}
	head := fmt.Sprintf("copied %s to the names their folders now give them; the old files stay", render.Plural(len(cs)-failed, "settings file"))
	if dryRun {
		head = fmt.Sprintf("would copy %s to the names their folders now give them", render.Plural(len(cs), "settings file"))
	}
	if failed > 0 {
		head += fmt.Sprintf("; %d could not be copied", failed)
	}
	n := root.KV("Mod options", head)
	for _, c := range cs {
		line := c.Mod + ": " + c.From + " → " + c.To
		if c.Err != "" {
			line += " (not copied: " + c.Err + ")"
		}
		n.Add(line)
	}
	n.Truncate(10, "")
}

// writeBody is what save and launch write (09 §2, one preview for both dry runs): the file,
// its version rewrite, the entries, the Mods/ links and the changes since the newest version.
func writeBody(c *Ctx, root *render.Node, r *app.SaveResult) {
	warningsKV(root, r.Warnings)
	movedKV(root, r.Moved, r.DryRun)
	root.KV("path", r.Path)
	if r.Backup != "" {
		root.KV("backup", r.Backup)
	}
	switch {
	case r.OldVersion == "":
		root.KV("version", r.NewVersion)
	case env.MajorMinor(r.OldVersion) != env.MajorMinor(r.NewVersion):
		root.KV("version", fmt.Sprintf("%s → %s (rewritten from %s to %s; the game would otherwise reset the list)",
			r.OldVersion, r.NewVersion, env.MajorMinor(r.OldVersion), env.MajorMinor(r.NewVersion)))
	case r.OldVersion != r.NewVersion:
		root.KV("version", r.OldVersion+" → "+r.NewVersion)
	default:
		root.KV("version", r.NewVersion)
	}
	entries := fmt.Sprintf("%d", len(r.Tokens))
	if r.Missing > 0 {
		entries += fmt.Sprintf(" (%d missing entries kept)", r.Missing)
	}
	root.KV("entries", entries)
	if r.LooksError != "" {
		root.KV("looks", app.LooksName+" left out of this write, the choices stay: "+r.LooksError)
	}
	if r.StylesError != "" {
		root.KV("styles", app.StylesName+" left out of this write, the entries stay: "+r.StylesError)
	}
	if r.Source == "undo" {
		root.KV("source", fmt.Sprintf("undo (restores v%d)", r.Restores))
	}
	if len(r.Links) > 0 {
		ln := root.KV("links", fmt.Sprintf("%d in Mods/ (09 §3: SteamCMD and extra mods are linked, never copied)", len(r.Links)))
		for _, l := range r.Links {
			what := "+ " + l.Name + " → " + l.Target
			if l.Op == "remove" {
				what = "- " + l.Name
			}
			ln.Add(what)
		}
	}
	settingsKV(root, r.Settings, r.DryRun)
	base := "workspace"
	if r.State.Latest != nil {
		base = fmt.Sprintf("v%d", r.State.Latest.N)
	}
	ch := root.KV("changes", fmt.Sprintf("%d since %s", len(r.Changes), base))
	if ch != nil {
		addChanges(c, ch, r.State, r.Changes, render.DefaultLimit/2, "archo loadout diff --all")
	}
}

func loadoutLog(c *Ctx, a *Args) (*render.Doc, error) {
	st, err := c.App.Loadout()
	if err != nil {
		return nil, err
	}
	vs, err := c.App.Store.Versions(st.Plan.ID)
	if err != nil {
		return nil, err
	}
	d, root := render.New(fmt.Sprintf("versions: %d (%s, %s)", len(vs), app.PlanRef(st.Plan), envRef(st.Ix.Env)))
	root.Add(workspaceLine(st))
	addConflicts(c, root, st)
	var rows [][]string
	for i, v := range vs {
		note := v.Note
		gv := v.GameVersion
		if gv == "" {
			gv = "-"
		}
		// seconds when two versions share a minute
		created := v.Created.In(c.App.Loc).Format("2006-01-02 " + app.VersionClock(vs, i))
		rows = append(rows, []string{fmt.Sprintf("v%d", v.N), created, v.Source,
			render.Plural(len(loadout.Decode(v.Entries)), "entry"), gv, note})
	}
	limit := render.DefaultLimit
	if a.Bool("all") {
		limit = 0
	}
	shown := rows
	if limit > 0 && len(rows) > limit {
		shown = rows[:limit]
	}
	root.AddColumns(shown)
	if len(shown) < len(rows) {
		root.Addf("… %d more (archo loadout log --all)", len(rows)-len(shown))
	}
	return d, nil
}

func loadoutDiff(c *Ctx, a *Args) (*render.Doc, error) {
	st, err := c.App.Loadout()
	if err != nil {
		return nil, err
	}
	envID := st.Ix.Env.ID
	from, to := 0, 0
	if st.Latest != nil {
		from = st.Latest.N
	}
	name := func(n int) string {
		if n == 0 {
			return "workspace"
		}
		return fmt.Sprintf("v%d", n)
	}
	switch len(a.Pos) {
	case 1:
		if from, err = c.App.ParseVersionRef(envID, a.Pos[0]); err != nil {
			return nil, err
		}
	case 2:
		if from, err = c.App.ParseVersionRef(envID, a.Pos[0]); err != nil {
			return nil, err
		}
		if to, err = c.App.ParseVersionRef(envID, a.Pos[1]); err != nil {
			return nil, err
		}
	}
	la, err := c.App.ListAt(st, from)
	if err != nil {
		return nil, err
	}
	lb, err := c.App.ListAt(st, to)
	if err != nil {
		return nil, err
	}
	chs := loadout.Diff(la, lb, st.LineageOf)
	d, root := render.New(fmt.Sprintf("diff %s → %s: %s", name(from), name(to), render.Plural(len(chs), "change")))
	limit := render.DefaultLimit
	if a.Bool("all") {
		limit = 0
	}
	addChanges(c, root, st, chs, limit, "archo loadout diff "+strings.Join(a.Pos, " ")+" --all")
	return d, nil
}

func loadoutCheckout(c *Ctx, a *Args) (*render.Doc, error) {
	r, n, err := c.App.Checkout(a.Pos[0])
	if err != nil {
		return nil, err
	}
	d := editDoc(c, r)
	if r.Before.Equal(r.State.List) {
		d.Nodes[0].Children = append([]*render.Node{{Line: fmt.Sprintf("workspace already matches v%d; no changes", n)}}, d.Nodes[0].Children...)
		return d, nil
	}
	d.Nodes[0].Children = append([]*render.Node{{Line: fmt.Sprintf("checked out v%d into the workspace (archo save saves it to the game)", n)}}, d.Nodes[0].Children...)
	return d, nil
}

func loadoutIgnoreExternal(c *Ctx, a *Args) (*render.Doc, error) {
	n, st, err := c.App.IgnoreExternal()
	if err != nil {
		return nil, err
	}
	if n == 0 {
		d, root := render.New(fmt.Sprintf("nothing to ignore: %s has no external version that was not loaded, and no open question", app.PlanRef(st.Plan)))
		addConflicts(c, root, st) // other plans' marks
		return d, nil
	}
	d, root := render.New(fmt.Sprintf("ignored v%d of %s: the workspace stays as it is; v%d stays in the history (archo loadout log)", n, app.PlanRef(st.Plan), n))
	root.Add(workspaceLine(st))
	return d, nil
}

// addConflicts lists the plans with an unloaded external ModsConfig.xml version and the
// three ways out, then the open reset questions and their answers (07 §4.3).
func addConflicts(c *Ctx, root *render.Node, st *app.LoadoutState) {
	cs, err := c.App.Conflicts(st)
	if err != nil {
		return
	}
	for _, x := range cs {
		root.KV("pending", fmt.Sprintf("ModsConfig.xml changed outside RimArcho; %s was not loaded because the plan changed since it was saved: %s",
			x.Name(st.Ix.Env), strings.Join(x.Commands(st.Ix.Env), ", ")))
	}
	qs, err := c.App.ResetQuestions(st)
	if err != nil {
		return
	}
	for _, q := range qs {
		root.KV("question", q.Lead(st.Ix.Env)+". "+q.Choices(st.Ix.Env))
	}
}

func ruleLine(c *Ctx, ix *app.Index, r *store.UserRule) []string {
	lin := func(id string) string {
		l := ix.LRef(id)
		if ms := ix.ByLineage[id]; len(ms) > 0 {
			if p := ix.Lineages[id]; p != nil && ix.ByID[p.PrimaryID] != nil {
				return l + " " + ix.ByID[p.PrimaryID].DisplayName()
			}
			return l + " " + ms[0].DisplayName()
		}
		return l + " (gone)"
	}
	if r.Kind == order.RuleIgnore {
		return []string{fmt.Sprintf("r:%d", r.ID), r.Kind, ix.DisplayConstraintRef(r.Target, primaryRef(ix)), "", r.Note}
	}
	if r.Kind == order.RuleReplaces {
		return []string{fmt.Sprintf("r:%d", r.ID), r.Kind, lin(r.A), "pkg:" + r.Target, r.Note}
	}
	if r.B == "" {
		return []string{fmt.Sprintf("r:%d", r.ID), r.Kind, lin(r.A), "", r.Note}
	}
	return []string{fmt.Sprintf("r:%d", r.ID), r.Kind, lin(r.A), lin(r.B), r.Note}
}

func primaryRef(ix *app.Index) func(string) string {
	return func(lin string) string {
		if l := ix.Lineages[lin]; l != nil && l.PrimaryID != "" {
			return ix.Ref(l.PrimaryID)
		}
		return ix.LRef(lin)
	}
}

// ruleSpec reads <kind> <A> [<B>] | ignore <constraint> and --note (rule add, rule edit).
func ruleSpec(pos []string, note string) (app.RuleSpec, error) {
	spec := app.RuleSpec{Kind: strings.ToLower(pos[0]), Note: note}
	switch {
	case spec.Kind == order.RuleIgnore && len(pos) == 2:
		spec.Target = pos[1]
	case (spec.Kind == order.RuleTop || spec.Kind == order.RuleBottom) && len(pos) == 2:
		spec.A = pos[1]
	case spec.Kind != order.RuleIgnore && spec.Kind != order.RuleTop && spec.Kind != order.RuleBottom && len(pos) == 3:
		spec.A, spec.B = pos[1], pos[2]
	default:
		return spec, &UsageError{Msg: "after|before|incompatible|attach|replaces take two references (replaces: the mod standing in, then the mod or pkg:<id> it replaces); top|bottom take one; ignore takes one constraint reference"}
	}
	return spec, nil
}

func ruleAdd(c *Ctx, a *Args) (*render.Doc, error) {
	spec, err := ruleSpec(a.Pos, a.Str("note"))
	if err != nil {
		return nil, err
	}
	r, err := c.App.AddRule(spec)
	if err != nil {
		return nil, err
	}
	return ruleDone(c, r, "added")
}

func ruleEdit(c *Ctx, a *Args) (*render.Doc, error) {
	id, err := ruleID(a.Pos[0])
	if err != nil {
		return nil, err
	}
	spec, err := ruleSpec(a.Pos[1:], a.Str("note"))
	if err != nil {
		return nil, err
	}
	r, err := c.App.UpdateRule(id, spec)
	if err != nil {
		return nil, err
	}
	return ruleDone(c, r, "changed")
}

func ruleDone(c *Ctx, r *store.UserRule, did string) (*render.Doc, error) {
	ix, err := c.App.Index()
	if err != nil {
		return nil, err
	}
	d, root := render.New(fmt.Sprintf("r:%d %s", r.ID, did))
	root.AddColumns([][]string{ruleLine(c, ix, r)})
	switch r.Kind {
	case order.RuleIncompatible:
		root.KV("note", "incompatible rules are reported by the problem analysis (M3); sorting ignores them")
	case order.RuleReplaces:
		root.KV("note", "mods that require the replaced package count it as met while the replacement is enabled, and load after it")
		d.AddNext("archo sort --dry-run")
	default:
		d.AddNext("archo sort --dry-run")
	}
	return d, nil
}

func ruleList(c *Ctx, a *Args) (*render.Doc, error) {
	ix, err := c.App.Index()
	if err != nil {
		return nil, err
	}
	rs, err := c.App.Store.Rules(ix.Env.ID)
	if err != nil {
		return nil, err
	}
	d, root := render.New(fmt.Sprintf("rules: %d (%s)", len(rs), envRef(ix.Env)))
	var rows [][]string
	for _, r := range rs {
		rows = append(rows, ruleLine(c, ix, r))
	}
	root.AddColumns(rows)
	return d, nil
}

func ruleID(ref string) (int64, error) {
	id, err := strconv.ParseInt(strings.TrimPrefix(strings.ToLower(ref), "r:"), 10, 64)
	if err != nil {
		return 0, &UsageError{Msg: "rule references look like r:<n> (archo rule list)"}
	}
	return id, nil
}

func ruleRemove(c *Ctx, a *Args) (*render.Doc, error) {
	e, err := c.App.Env()
	if err != nil {
		return nil, err
	}
	id, err := ruleID(a.Pos[0])
	if err != nil {
		return nil, err
	}
	ok, err := c.App.Store.RemoveRule(e.ID, id)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, fmt.Errorf("no rule r:%d (archo rule list)", id)
	}
	d, _ := render.New(fmt.Sprintf("r:%d removed", id))
	return d, nil
}

// steamNoExeText says why a Steam Game Config starts the game directly (09 §2 "Steam's
// launch entry"): Steam's launch would fail on this game version (GitHub #55).
func steamNoExeText(p *app.LaunchPlan) string {
	return "Steam would look for " + p.SteamNoExe + ", which this game version does not have"
}

func launchCmd(c *Ctx, a *Args) (*render.Doc, error) {
	dry := a.Bool("dry-run")
	r, err := c.App.LaunchWith(dry, a.Bool("move-duplicates"))
	if err != nil {
		return nil, err
	}
	p := r.Launch
	head := "launched RimWorld via " + p.Method
	if p.SteamOff {
		head = "launched RimWorld directly: Steam is not running"
	}
	if p.SteamNoExe != "" {
		head = "launched RimWorld directly: " + steamNoExeText(p)
	}
	if dry {
		head = "launch: dry run (" + p.Method + "), nothing written"
	}
	d, root := render.New(head)
	for _, l := range r.StoppedSessions {
		root.KV("first", l)
	}
	writeBody(c, root, r)
	switch {
	case r.Unchanged && r.State.Latest != nil:
		root.KV("history", fmt.Sprintf("same as v%d, no new version", r.State.Latest.N))
	case dry:
		root.KV("history", "a new version (source launch)")
	default:
		root.KV("history", fmt.Sprintf("v%d (launch)", r.Version))
	}
	root.KV("command", p.Command())
	if p.SteamOff && dry {
		root.KV("steam", "not running: the game would start directly")
	}
	if p.SteamNoExe != "" && dry {
		root.KV("steam", steamNoExeText(p)+": the game would start directly")
	}
	if p.Workshop {
		n := 0
		for _, l := range r.Links {
			if m := r.State.Ix.ByID[l.Mod]; l.Op == "add" && m != nil && m.Kind == source.Workshop {
				n++
			}
		}
		if n > 0 {
			root.KV("workshop", fmt.Sprintf("%d Workshop Mod(s) linked into Mods/ (no Steam client to load them)", n))
		}
	}
	if p.SteamEnv != "" && dry {
		root.KV("environment", p.SteamEnv+" (the game's own steam_appid.txt names another app)")
	}
	if p.AppID != "" {
		root.KV("writes", p.AppID+" (so the game does not restart through Steam)")
	}
	if dry {
		d.AddNext("archo launch")
	}
	addLaunchChecks(c, root, r.State.Ix)
	return d, nil
}

// warningsKV lists what a save or a launch went past (09 §2 "Warnings, not refusals"): it
// went on anyway; each line says what may go wrong and, when there is one, the fix. No
// --force exists or is needed; `archo problems ignore` on Can it run's item stops one.
func warningsKV(root *render.Node, ws []app.Warning) {
	for _, w := range ws {
		n := root.KV("warning", w.Text)
		if w.Fix != "" {
			n.Add("fix: " + w.Fix)
		}
	}
}

// movedKV lists the Mods/ folders moved into the lock library first (--move-duplicates).
func movedKV(root *render.Node, moved []app.DuplicateMove, dry bool) {
	if len(moved) == 0 {
		return
	}
	head := fmt.Sprintf("%d folders moved into the lock library first (their plans keep them)", len(moved))
	if dry {
		head = fmt.Sprintf("%d folders would move into the lock library first (their plans keep them)", len(moved))
	}
	n := root.KV("moved", head)
	for _, l := range (&app.DuplicatesError{Moves: moved}).Lines() {
		n.Add(l)
	}
	n.Truncate(10, "")
}

// stepDoc is editDoc for one of the steps after a sort (16 §6.1); --dry-run previews it.
func stepDoc(c *Ctx, r *app.EditResult, dry bool) *render.Doc {
	d := editDoc(c, r)
	if dry {
		d.Nodes[0].Line += " (dry run; the workspace is unchanged)"
		d.Next = nil
	}
	return d
}

func completeDependenciesCmd(c *Ctx, a *Args) (*render.Doc, error) {
	complete := c.App.CompleteDependencies
	if a.Bool("dry-run") {
		complete = c.App.PreviewCompleteDependencies
	}
	r, err := complete()
	if err != nil {
		return nil, err
	}
	d := stepDoc(c, r.Edit, a.Bool("dry-run"))
	addSortNotices(d.Nodes[0], app.SortNotices{MissingDependencies: r.MissingDependencies})
	return d, nil
}
func replaceRecommendedCmd(c *Ctx, a *Args) (*render.Doc, error) {
	replace := c.App.ReplaceRecommended
	if a.Bool("dry-run") {
		replace = c.App.PreviewReplaceRecommended
	}
	r, err := replace(a.Pos)
	if err != nil {
		return nil, err
	}
	return stepDoc(c, r, a.Bool("dry-run")), nil
}
func useInstalledCmd(c *Ctx, a *Args) (*render.Doc, error) {
	use := c.App.UseInstalled
	if a.Bool("dry-run") {
		use = c.App.PreviewUseInstalled
	}
	r, err := use(a.Pos)
	if err != nil {
		return nil, err
	}
	return stepDoc(c, r, a.Bool("dry-run")), nil
}
func addSortNotices(root *render.Node, n app.SortNotices) {
	for _, d := range n.MissingDependencies {
		root.Addf("dependency %s: pkg:%s %s (workshop: %s; required by: %s)", d.Kind, d.PackageID, d.Name, d.WorkshopID, strings.Join(d.RequiredBy, ", "))
	}
	for _, m := range n.MissingMods {
		root.Addf("missing mod: pkg:%s %s (installed: %t; can enable: %t; workshop: %s)", m.PackageID, m.Name, m.Installed, m.CanEnable, m.WorkshopID)
	}
	for _, r := range n.Replacements {
		root.Addf("recommended replacement: %s → pkg:%s %s (installed: %t; can replace: %t; workshop: %s) %s", r.Original.Ref, r.Replacement.PackageID, r.Replacement.Name, r.Installed, r.CanReplace, r.Replacement.WorkshopID, r.BlockedReason)
	}
}
