package cmds

import (
	"fmt"
	"path"
	"regexp"
	"slices"
	"sort"
	"strings"

	"github.com/ToumanLin/RimArcho/internal/analyze"
	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/finding"
	"github.com/ToumanLin/RimArcho/internal/order"
	"github.com/ToumanLin/RimArcho/internal/render"
	"github.com/ToumanLin/RimArcho/internal/scan"
	"github.com/ToumanLin/RimArcho/internal/store"
)

func init() {
	register(&Command{Name: "def", Args: "[<Type/defName>]", Summary: "who defines and patches a Def; or the Defs of a mod", MaxArgs: 1, Run: readsStored(defCmd),
		Flags: []Flag{{Name: "mod", Value: "<ref>", Help: "list every Def this mod defines"}, {Name: "all", Help: "no truncation"}, gameVersionFlag}})
	register(&Command{Name: "patches", Summary: "Patch operations and their simulated outcome", MaxArgs: 0, Run: readsStored(patchesCmd),
		Flags: []Flag{{Name: "mod", Value: "<ref>", Help: "only this mod's patch operations"},
			{Name: "target", Value: "<xpath part | Type/defName>", Help: "Type/defName: the top-level operations that touched that Def, nested ones included; a bare defName also finds operations inside FindMod or Sequence; any other part matches top-level XPaths"},
			{Name: "failed", Help: "only operations that matched nothing, with the reason"}, {Name: "all", Help: "no truncation"}, gameVersionFlag}})
	register(&Command{Name: "why", Args: "<A> <B>", Summary: "how two mods relate: order, dependencies, conflicts, overrides, shared patches", MinArgs: 2, MaxArgs: 2, Run: readsStored(whyCmd), Flags: []Flag{gameVersionFlag}})
	register(&Command{Name: "files search", Args: "<pattern>", Summary: "search the effective content of enabled mods", MinArgs: 1, MaxArgs: 1, Run: readsStored(filesSearchCmd),
		Flags: filesSearchFlags})
}

// analysed brings the analysis up to date and returns the run (an error if none exists).
func analysed(c *Ctx) (*app.LoadoutState, *app.AnalysisState, error) {
	s, err := c.App.EnsureAnalysis(progress())
	if err != nil && (s == nil || s.Run == nil) {
		return nil, nil, err
	}
	st, err2 := c.App.Loadout()
	if err2 != nil {
		return nil, nil, err2
	}
	if s == nil || s.Run == nil {
		return nil, nil, fmt.Errorf("no analysis available (archo analyze)")
	}
	return st, s, nil
}

// notAnalysed answers --mod for a mod outside the current list. Patches and Harmony are
// analysed only for the list (05 §5), so a count of 0 would say the mod has none.
func notAnalysed(what string) *render.Doc {
	d, root := render.New(what + ": not analysed (not in the current list)")
	root.Add("patches and Harmony are analysed only for the mods in the current list; add it to see them")
	return d
}

func modLabel(ix *app.Index, id string) string {
	m := ix.ByID[id]
	if m == nil {
		return "#?"
	}
	return ix.Ref(id) + " " + m.DisplayName()
}

// parseDefRef accepts "def:ThingDef/Gun_A", "ThingDef/Gun_A", "ThingDef@BaseGun" or "Gun_A".
// defNameRe matches a bare def name, as opposed to an XPath fragment.
var defNameRe = regexp.MustCompile(`^[A-Za-z0-9_.-]+$`)

func parseDefRef(s string) (typ, name string, byName bool) {
	s = strings.TrimPrefix(s, "def:")
	if i := strings.IndexByte(s, '@'); i >= 0 {
		return s[:i], s[i+1:], true
	}
	if i := strings.IndexByte(s, '/'); i >= 0 {
		return s[:i], s[i+1:], false
	}
	return "", s, false
}

func defCmd(c *Ctx, a *Args) (*render.Doc, error) {
	if a.Str("mod") != "" {
		return defsOfModCmd(c, a)
	}
	if len(a.Pos) == 0 {
		return nil, &UsageError{Msg: "give a def (Type/defName) or --mod <ref>"}
	}
	st, s, err := analysed(c)
	if err != nil {
		return nil, err
	}
	ix := st.Ix
	typ, name, byName := parseDefRef(a.Pos[0])
	facts, err := c.App.Store.DefsNamed(name, byName)
	if err != nil {
		return nil, err
	}
	type loc struct {
		f   analyze.DefFact
		pos int
	}
	var active, inactive []loc
	types := map[string]bool{}
	for _, f := range facts {
		if typ != "" && f.Type != typ {
			continue
		}
		if ix.ByID[f.Instance] == nil {
			continue
		}
		types[f.Type] = true
		if p := st.Position(f.Instance); p > 0 {
			active = append(active, loc{f, p})
		} else {
			inactive = append(inactive, loc{f, 0})
		}
	}
	sort.SliceStable(active, func(i, j int) bool { return active[i].pos < active[j].pos })
	sep := "/"
	if byName {
		sep = "@"
	}
	if typ == "" && len(types) == 1 {
		for t := range types {
			typ = t
		}
	}
	subject := "def:" + typ + sep + name
	if typ == "" {
		subject = "def:*" + sep + name
	}
	d, root := render.New(subject)
	if len(active)+len(inactive) == 0 {
		root.Add("not defined by any installed mod")
	}
	if len(active) > 0 {
		sec := root.Section("defined-by (load order)")
		for i, l := range active {
			line := fmt.Sprintf("%d. %s  %s:%d", i+1, modLabel(ix, l.f.Instance), l.f.File, l.f.Line)
			if typ == "" {
				line += "  " + l.f.Type
			}
			if l.f.Parent != "" {
				line += "  parent " + l.f.Parent
			}
			if l.f.Abstract {
				line += "  abstract"
			}
			if i == len(active)-1 && !byName {
				line += "  ← effective"
			}
			sec.Add(line)
		}
		// The definition exists, but the game may not have loaded its file (06 §3).
		if eff := active[len(active)-1].f; !byName {
			if id := c.App.DefFileFailed(st, path.Base(eff.File)); id != "" {
				root.KV("log", fmt.Sprintf("not loaded: the newest log says %s failed to load (%s); archo log --cluster %s", path.Base(eff.File), id, strings.TrimPrefix(id, "log:")))
			}
		}
	}
	if len(inactive) > 0 {
		sec := root.Section("also-in (not enabled)")
		for _, l := range inactive {
			sec.Addf("%s  %s:%d", modLabel(ix, l.f.Instance), l.f.File, l.f.Line)
		}
		sec.Truncate(10, "")
	}
	target := typ + sep + name
	pf := store.PatchFilter{Target: target}
	if typ == "" {
		pf = store.PatchFilter{XPathPart: `"` + name + `"`, DefName: name}
	}
	pfs, err := c.App.Store.PatchFacts(s.Run.ID, pf)
	if err != nil {
		return nil, err
	}
	if len(pfs) > 0 {
		sec := root.Section("patched-by")
		for _, p := range pfs {
			sec.Add(patchLine(ix, p, true))
		}
		sec.Truncate(boolLimit(a, 20), "archo patches --target "+target+" --all")
	}
	if !s.Fresh {
		root.KV("analysis", "stale (archo analyze)")
	}
	return d, nil
}

func boolLimit(a *Args, n int) int {
	if a.Bool("all") {
		return 0
	}
	return n
}

func patchLine(ix *app.Index, p *analyze.PatchFact, withMod bool) string {
	l := fmt.Sprintf("%s:%d  %s", p.File, p.Line, p.Desc)
	if withMod {
		l = modLabel(ix, p.Instance) + "  " + l
	}
	switch p.Result {
	case analyze.ResultFailed:
		l += fmt.Sprintf("  hit %d  (patch.no-match: %s)", p.Hits, strings.Join(p.Reasons, ", "))
	case analyze.ResultUnknown:
		// unknown is also an operation past the XPath step budget (its Detail, 05 §5.2),
		// whatever its class (VM round 2026-12-02: a PatchOperationAdd)
		if strings.Contains(p.Detail, "step budget") {
			l += "  (too slow to simulate: patch.too-slow)"
		} else {
			l += "  (mod-defined class: not simulated)"
		}
	default:
		l += fmt.Sprintf("  hit %d", p.Hits)
	}
	return l
}

func defsOfModCmd(c *Ctx, a *Args) (*render.Doc, error) {
	st, _, err := analysed(c)
	if err != nil {
		return nil, err
	}
	m, err := st.Ix.ResolveOne(a.Str("mod"))
	if err != nil {
		return nil, err
	}
	facts, err := c.App.Store.DefsOf(m.ID)
	if err != nil {
		return nil, err
	}
	d, root := render.New(fmt.Sprintf("%s  defs: %d", modLabel(st.Ix, m.ID), len(facts)))
	byType := map[string][]analyze.DefFact{}
	var types []string
	for _, f := range facts {
		if byType[f.Type] == nil {
			types = append(types, f.Type)
		}
		byType[f.Type] = append(byType[f.Type], f)
	}
	sort.Strings(types)
	for _, t := range types {
		sec := root.Section(fmt.Sprintf("%s (%d)", t, len(byType[t])))
		for _, f := range byType[t] {
			id := f.DefName
			if id == "" {
				id = "@" + f.Name
			}
			sec.Addf("%s  %s:%d", id, f.File, f.Line)
		}
		sec.Truncate(boolLimit(a, 5), "archo def --mod "+a.Str("mod")+" --all")
	}
	root.Truncate(boolLimit(a, 25), "archo def --mod "+a.Str("mod")+" --all")
	return d, nil
}

func patchesCmd(c *Ctx, a *Args) (*render.Doc, error) {
	st, s, err := analysed(c)
	if err != nil {
		return nil, err
	}
	ix := st.Ix
	f := store.PatchFilter{FailedOnly: a.Bool("failed")}
	if r := a.Str("mod"); r != "" {
		m, err := ix.ResolveOne(r)
		if err != nil {
			return nil, err
		}
		f.Instance = m.ID
		if st.Position(m.ID) == 0 {
			return notAnalysed("patches"), nil
		}
	}
	if t := a.Str("target"); t != "" {
		if typ, name, byName := parseDefRef(t); typ != "" && !strings.ContainsAny(name, "/[") {
			sep := "/"
			if byName {
				sep = "@"
			}
			f.Target = typ + sep + name
		} else {
			f.XPathPart = strings.TrimPrefix(t, "def:")
			if defNameRe.MatchString(f.XPathPart) {
				// A bare name also finds operations nested in FindMod or Sequence, which
				// have no XPath of their own, by the defs they touched (P26).
				f.DefName = f.XPathPart
			}
		}
	}
	pfs, err := c.App.Store.PatchFacts(s.Run.ID, f)
	if err != nil {
		return nil, err
	}
	failed, unknown := 0, 0
	for _, p := range pfs {
		switch p.Result {
		case analyze.ResultFailed:
			failed++
		case analyze.ResultUnknown:
			unknown++
		}
	}
	head := fmt.Sprintf("patches: %d operations, %d failed, %d not simulated", len(pfs), failed, unknown)
	if f.FailedOnly {
		// The filtered list holds only failures: say how many operations were looked at, so
		// "0 failed" does not read as "this mod has no patches" (G6/G7 agent traces).
		all := f
		all.FailedOnly = false
		total, err := c.App.Store.PatchFacts(s.Run.ID, all)
		if err != nil {
			return nil, err
		}
		unknown = 0
		for _, p := range total {
			if p.Result == analyze.ResultUnknown {
				unknown++
			}
		}
		head = fmt.Sprintf("patches: %d failed of %d operations simulated, %d not simulated", failed, len(total), unknown)
		if len(total) == 0 {
			head = "patches: no operations (nothing to simulate)"
		}
	}
	d, root := render.New(head)
	if !s.Fresh {
		root.KV("analysis", "stale (archo analyze)")
	}
	if f.DefName != "" {
		root.KV("target", fmt.Sprintf("operations whose XPath contains %s or that touched a def named %s, nested ones included; <Type>/%s matches that def only", f.DefName, f.DefName, f.DefName))
	}
	lst := root.Section("list")
	if len(pfs) == 0 {
		lst.Add("(none)")
	}
	for _, p := range pfs {
		n := lst.Add(patchLine(ix, p, f.Instance == ""))
		if p.Result == analyze.ResultFailed && p.Detail != "" && (a.Bool("failed") || len(pfs) <= 10) {
			n.Add("detail: " + expand(ix, p.Detail, ""))
		}
	}
	lst.Truncate(boolLimit(a, render.DefaultLimit), "add --all")
	if failed > 0 && !a.Bool("failed") {
		d.AddNext("archo patches --failed")
	}
	return d, nil
}

func whyCmd(c *Ctx, a *Args) (*render.Doc, error) {
	st, err := c.App.Loadout()
	if err != nil {
		return nil, err
	}
	ix := st.Ix
	ma, err := ix.ResolveOne(a.Pos[0])
	if err != nil {
		return nil, err
	}
	mb, err := ix.ResolveOne(a.Pos[1])
	if err != nil {
		return nil, err
	}
	d, root := render.New(fmt.Sprintf("%s ↔ %s", modLabel(ix, ma.ID), modLabel(ix, mb.ID)))
	pa, pb := st.Position(ma.ID), st.Position(mb.ID)
	root.KV("positions", whyPosText(pa)+" / "+whyPosText(pb))
	if ma.LineageID == mb.LineageID {
		root.KV("lineage", "same lineage "+ix.LRef(ma.LineageID)+" (copies of one mod)")
	}
	if err := c.App.Store.LoadDecls([]*store.Mod{ma, mb}); err != nil {
		return nil, err
	}
	mm := st.GameMM()
	rel := root.Section("declared")
	whyDeclared(rel, ix, mm, ma, mb)
	whyDeclared(rel, ix, mm, mb, ma)
	if len(rel.Children) == 0 {
		rel.Add("(nothing between them)")
	}
	// A declared incompatibility another enabled Mod makes work together (05 §4.3).
	if pa > 0 && pb > 0 && declaresIncompat(mm, ma, mb) {
		bs, err := c.App.IncompatBridges(st, ma, mb)
		if err != nil {
			return nil, err
		}
		for _, b := range bs {
			rel.Addf("%s makes them work together: About.xml %s %s, %s %s", ix.Ref(b.Mod.ID), b.Fields[0], ix.Ref(ma.ID), b.Fields[1], ix.Ref(mb.ID))
		}
	}
	// Sort constraints between the two, as the sorter sees them (community and user rules too).
	if pa > 0 && pb > 0 {
		if err := whyConstraints(c, st, root, pa, pb); err != nil {
			return nil, err
		}
	}
	// Content: shared defs and patches of one onto the other's defs.
	s, err := c.App.Analysis(st)
	if err != nil {
		return nil, err
	}
	if s.Run != nil {
		if err := whyContent(c, s, root, ix, ma, mb); err != nil {
			return nil, err
		}
		if !s.Fresh {
			root.KV("analysis", "stale (archo analyze)")
		}
	} else {
		root.KV("content", "not analysed (archo analyze)")
	}
	return d, nil
}

// whyPosText is a load-order position as why prints it.
func whyPosText(p int) string {
	if p == 0 {
		return "not enabled"
	}
	return fmt.Sprintf("enabled at %d", p)
}

// whyDeclared adds what x's About.xml declares about y.
func whyDeclared(rel *render.Node, ix *app.Index, mm string, x, y *store.Mod) {
	dx := x.Decl()
	pkgY := strings.TrimSuffix(strings.ToLower(y.PackageID), "_steam")
	for _, dep := range depPkgs(dx.DependenciesFor(mm)) {
		if dep == pkgY {
			rel.Addf("%s depends on %s (About.xml modDependencies)", ix.Ref(x.ID), ix.Ref(y.ID))
		}
	}
	for _, f := range []struct {
		name string
		l    []string
	}{
		{"loadAfter", dx.LoadAfterFor(mm)}, {"loadBefore", dx.LoadBeforeFor(mm)},
		{"forceLoadAfter", dx.ForceLoadAfter}, {"forceLoadBefore", dx.ForceLoadBefore},
		{"incompatibleWith", dx.IncompatibleFor(mm)},
	} {
		for _, p := range f.l {
			if strings.EqualFold(strings.TrimSpace(p), pkgY) {
				rel.Addf("%s %s %s (About.xml)", ix.Ref(x.ID), f.name, ix.Ref(y.ID))
			}
		}
	}
}

// declaresIncompat: x or y declares the other incompatible on game version mm.
func declaresIncompat(mm string, x, y *store.Mod) bool {
	names := func(a, b *store.Mod) bool {
		da := a.Decl()
		pb := strings.TrimSuffix(strings.ToLower(b.PackageID), "_steam")
		for _, p := range da.IncompatibleFor(mm) {
			if strings.TrimSuffix(strings.ToLower(strings.TrimSpace(p)), "_steam") == pb {
				return true
			}
		}
		return false
	}
	return names(x, y) || names(y, x)
}

// whyConstraints adds the sorter's edges between the enabled positions pa and pb.
func whyConstraints(c *Ctx, st *app.LoadoutState, root *render.Node, pa, pb int) error {
	ix := st.Ix
	in, err := c.App.SortInput(st, st.List)
	if err != nil {
		return err
	}
	r := order.Sort(in)
	cs := root.Section("order-constraints")
	for _, e := range r.Edges {
		if (e.From == pa-1 && e.To == pb-1) || (e.From == pb-1 && e.To == pa-1) {
			ev, _ := constraintText(st, in, e)
			state := "satisfied"
			if e.From > e.To {
				state = "VIOLATED"
			}
			cs.Addf("%s before %s: %s  (%s)", ix.Ref(in.Nodes[e.From].Instance), ix.Ref(in.Nodes[e.To].Instance), ev, state)
		}
	}
	if len(cs.Children) == 0 {
		cs.Add("(none)")
	}
	return nil
}

// whyContent adds the analysed overlap of ma and mb: shared defs, patches onto each
// other's defs, shared Harmony targets and shared problems.
func whyContent(c *Ctx, s *app.AnalysisState, root *render.Node, ix *app.Index, ma, mb *store.Mod) error {
	da, err := c.App.Store.DefsOf(ma.ID)
	if err != nil {
		return err
	}
	db, err := c.App.Store.DefsOf(mb.ID)
	if err != nil {
		return err
	}
	whySharedDefs(root, da, db)
	if err := whyPatchesOnto(c, s, root, ix, ma, mb, db); err != nil {
		return err
	}
	if err := whyPatchesOnto(c, s, root, ix, mb, ma, da); err != nil {
		return err
	}
	// Methods both mods patch with Harmony (13 §4.2: shared patches).
	if err := whySharedHarmony(c, root, ix, ma, mb); err != nil {
		return err
	}
	return whySharedProblems(c, s, root, ix, ma, mb)
}

// whySharedDefs adds the defs both mods define.
func whySharedDefs(root *render.Node, da, db []analyze.DefFact) {
	inB := map[string]bool{}
	for _, f := range db {
		if f.DefName != "" {
			inB[f.Type+"/"+f.DefName] = true
		}
	}
	var shared []string
	for _, f := range da {
		if k := f.Type + "/" + f.DefName; f.DefName != "" && inB[k] {
			shared = append(shared, k)
		}
	}
	if len(shared) > 0 {
		sec := root.Section(fmt.Sprintf("both-define (%d defs; the later one wins)", len(shared)))
		for _, k := range shared {
			sec.Add("def:" + k)
		}
		sec.Truncate(8, "")
	}
}

// whyPatchesOnto adds x's patches that target the defs of other (ydefs).
func whyPatchesOnto(c *Ctx, s *app.AnalysisState, root *render.Node, ix *app.Index, x, other *store.Mod, ydefs []analyze.DefFact) error {
	own := map[string]bool{}
	for _, f := range ydefs {
		if f.DefName != "" {
			own[f.Type+"/"+f.DefName] = true
		}
		if f.Name != "" {
			own[f.Type+"@"+f.Name] = true
		}
	}
	pfs, err := c.App.Store.PatchFacts(s.Run.ID, store.PatchFilter{Instance: x.ID})
	if err != nil {
		return err
	}
	var lines []string
	for _, p := range pfs {
		for _, t := range p.Targets {
			if own[t] {
				lines = append(lines, patchLine(ix, p, false))
				break
			}
		}
	}
	if len(lines) > 0 {
		sec := root.Section(fmt.Sprintf("%s patches defs of %s", ix.Ref(x.ID), ix.Ref(other.ID)))
		for _, l := range lines {
			sec.Add(l)
		}
		sec.Truncate(8, "archo patches --mod "+ix.Ref(x.ID))
	}
	return nil
}

// whySharedHarmony adds the methods both mods patch with Harmony.
func whySharedHarmony(c *Ctx, root *render.Node, ix *app.Index, ma, mb *store.Mod) error {
	ha, err := c.App.Store.HarmonyPatches(store.HarmonyFilter{Instance: ma.ID})
	if err != nil {
		return err
	}
	hb, err := c.App.Store.HarmonyPatches(store.HarmonyFilter{Instance: mb.ID})
	if err != nil {
		return err
	}
	kinds := map[string][2][]string{}
	for i, rows := range [][]*store.HarmonyRow{ha, hb} {
		for _, r := range rows {
			k := kinds[r.Target]
			if !slices.Contains(k[i], r.Kind) {
				k[i] = append(k[i], r.Kind)
			}
			kinds[r.Target] = k
		}
	}
	var hshared []string
	for t, k := range kinds {
		if len(k[0]) > 0 && len(k[1]) > 0 {
			hshared = append(hshared, fmt.Sprintf("%s  %s / %s", t, strings.Join(k[0], "+"), strings.Join(k[1], "+")))
		}
	}
	if len(hshared) > 0 {
		sort.Strings(hshared)
		sec := root.Section("shared-harmony-targets")
		for _, l := range hshared {
			sec.Add(l)
		}
		sec.Truncate(8, "archo harmony --mod "+ix.Ref(ma.ID)+" --shared")
	}
	return nil
}

// whySharedProblems adds the findings whose subjects include both mods.
func whySharedProblems(c *Ctx, s *app.AnalysisState, root *render.Node, ix *app.Index, ma, mb *store.Mod) error {
	fs, err := c.App.Store.Findings(s.Run.ID)
	if err != nil {
		return err
	}
	ta, tb := finding.Inst(ma.ID), finding.Inst(mb.ID)
	var both []*finding.Finding
	for _, f := range fs {
		if contains(f.Subjects, ta) && contains(f.Subjects, tb) {
			both = append(both, f)
		}
	}
	if len(both) > 0 {
		sec := root.Section("shared-problems")
		for _, f := range both {
			sec.Addf("%s %s  %s", f.Severity, f.Code, expand(ix, f.Claim, ""))
		}
		sec.Truncate(8, fmt.Sprintf("archo problems --subject %s", ix.Ref(ma.ID)))
	}
	return nil
}

func depPkgs(l []scan.Dependency) []string {
	out := make([]string, 0, len(l))
	for _, d := range l {
		out = append(out, strings.TrimSuffix(strings.ToLower(strings.TrimSpace(d.PackageID)), "_steam"))
	}
	return out
}
