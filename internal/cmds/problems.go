package cmds

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/finding"
	"github.com/ToumanLin/RimArcho/internal/l10ndata"
	"github.com/ToumanLin/RimArcho/internal/render"
	"github.com/ToumanLin/RimArcho/internal/store"
)

// Progress receives progress lines of long commands (analysis); the CLI points it at stderr.
var Progress func(string)

// PaceInput is where a check's process hears that the player looks at it (`analyze --look`,
// app.FollowPace); the CLI points it at its standard input, which in `archo mcp` is the
// client's.
var PaceInput io.Reader

func init() {
	register(&Command{Name: "analyze", Summary: "rebuild the Def and Patch facts (normally run on demand as a child process)", MaxArgs: 0, Run: analyzeCmd,
		Flags: []Flag{gameVersionFlag, {Name: "background", Help: "an automatic check: below normal priority, a few threads"},
			{Name: "look", Value: "<yes|no>", Help: "whether the player looks at the check (RimArcho's window runs it so); changes come on standard input"},
			{Name: "index", Help: "build only the index of Def references the game log is read with, if it is missing (after a check, RimArcho's window does this in the background)"}}})
	register(&Command{Name: "problems", Summary: "problems: declarations, Defs, Patches, Harmony and the newest log", MaxArgs: 0, Run: readsStored(problemsCmd),
		Flags: []Flag{{Name: "ref", Value: "<p:ref>", Help: "one problem: meaning, fixes and evidence"}, {Name: "subject", Value: "<ref>", Help: "only problems involving this mod"}, {Name: "code", Value: "<code>", Help: "code or prefix, e.g. dep or patch.no-match"},
			{Name: "severity", Value: "<error|warning|info>", Help: "only this severity"},
			{Name: "all", Help: "no truncation or collapsing; also the categories hidden by default"}, {Name: "detail", Help: "expand the original evidence (XML, log snippets)"},
			{Name: "ignored", Help: "list the ignored problems"}, {Name: "include-muted", Help: "also list ignored version warnings and those community data confirms, marked"}, {Name: "no-analyze", Help: "do not rebuild a stale analysis"}, {Name: "min-severity", Value: "<error|warning|info>", Help: "this severity and higher"}, gameVersionFlag}})
	register(&Command{Name: "problems show", Args: "<p:ref>", Summary: "one problem with its evidence", MinArgs: 1, MaxArgs: 1, Run: readsStored(problemShowCmd)})
	register(&Command{Name: "problems ignore", Args: "<p:ref>", Summary: "ignore a problem until its mod changes", MinArgs: 1, MaxArgs: 1, Run: problemIgnoreCmd})
	register(&Command{Name: "problems unignore", Args: "<p:ref|id>…", Summary: "stop ignoring: a problem, or anything archo problems ignored lists (--all: all of it)", MinArgs: 0, MaxArgs: -1, Run: problemUnignoreCmd,
		Flags: []Flag{{Name: "all", Help: "restore everything ignored, hidden or muted"}}})
	register(&Command{Name: "problems ignored", Summary: "everything ignored, hidden or muted, in every Game Config, newest first; restore with archo problems unignore <id>", MinArgs: 0, MaxArgs: 0, Run: problemsIgnoredCmd})
	register(&Command{Name: "problems mute-version", Args: "<mod>…", Summary: "ignore version warnings for these packages in every list and game; survives updates", MinArgs: 1, MaxArgs: -1, Run: problemMuteVersionCmd, Flags: []Flag{gameVersionFlag}})
	register(&Command{Name: "problems unmute-version", Args: "<mod>…", Summary: "restore version warnings for these packages", MinArgs: 1, MaxArgs: -1, Run: problemUnmuteVersionCmd, Flags: []Flag{gameVersionFlag}})
}

func progress() func(string) { return Progress }

type progressKey struct{}

// WithProgress returns a context whose commands also send their progress lines to f.
// The MCP server uses it to put the current step into its progress notifications (14 §1).
func WithProgress(ctx context.Context, f func(string)) context.Context {
	return context.WithValue(ctx, progressKey{}, f)
}

// ProgressOf is the receiver WithProgress attached to ctx, or nil.
func ProgressOf(ctx context.Context) func(string) {
	f, _ := ctx.Value(progressKey{}).(func(string))
	return f
}

// progressCtx is progress() plus the receiver WithProgress attached to the command's context.
func (c *Ctx) progressCtx() func(string) {
	var f func(string)
	if c.Context != nil {
		f, _ = c.Context.Value(progressKey{}).(func(string))
	}
	g := Progress
	switch {
	case f == nil:
		return g
	case g == nil:
		return f
	}
	return func(line string) { g(line); f(line) }
}

func analyzeCmd(c *Ctx, a *Args) (*render.Doc, error) {
	app.SetAnalyzeLimits()
	if look := a.Str("look"); look != "" && PaceInput != nil {
		c.App.FollowPace(a.Bool("background"), look == "yes", PaceInput)
	} else if a.Bool("background") {
		c.App.SetAnalyzeBackground()
	}
	if a.Bool("index") {
		n, err := c.App.BuildRefIndex()
		if err != nil {
			return nil, err
		}
		d, _ := render.New(fmt.Sprintf("reference index: %d Def and patch files", n))
		return d, nil
	}
	r, err := c.App.AnalyzeContext(c.Context, func(s string) {
		if Progress != nil {
			Progress("progress: " + s)
		}
	})
	if err != nil {
		return nil, err
	}
	s := r.Stats
	d, root := render.New(fmt.Sprintf("analysis a:%d for %s: %d active mods, %s", r.ID, r.MM, s.ActiveMods, app.Elapsed(s.TotalMs)))
	root.KV("defs", fmt.Sprintf("%d from %d files (%d installed mods indexed, %d from cache)", s.Defs, s.DefFiles, s.InstalledMods, s.CachedMods))
	root.KV("patches", fmt.Sprintf("%d operations in %d files: %d failed, %d of mod-defined classes", s.TopOps, s.PatchFiles, s.Failed, s.UnknownOps))
	root.KV("harmony", fmt.Sprintf("%d patches in %d assemblies (%d types indexed)", s.HarmonyPatches, s.Assemblies, s.Types))
	if s.ParseErrors > 0 {
		root.KV("xml-errors", fmt.Sprint(s.ParseErrors))
	}
	// a check spends up to SecurityCheckWait on the Mods with no security report, and leaves
	// the rest: say so, and what reads them all
	if st, err := c.App.Loadout(); err == nil {
		if read, mods := c.App.SecurityCoverage(st); read < mods {
			root.KV("security", fmt.Sprintf("%d of %d active mods not read yet: each check reads more for up to %.0f s, archo scan reads them all", mods-read, mods, app.SecurityCheckWait.Seconds()))
		}
	}
	d.AddNext("archo problems")
	return d, nil
}

// problemsExpandCmd is the "… N more (…)" command of a truncated list. It keeps the filters:
// `--code X` must not point at a bare --all, which folds X back into one row (VM round
// 2026-11-05).
func problemsExpandCmd(code, subject, sev string) string {
	cmd := "archo problems"
	if code != "" {
		cmd += " --code " + code
	}
	if subject != "" {
		cmd += " --subject " + subject
	}
	if sev != "" {
		cmd += " --severity " + sev
	}
	return cmd + " --all"
}

// expand renders "@{id}" tokens as refs; the first mention of the subject gets its name. A
// claim that begins with a count of 1 is written in the singular.
func expand(ix *app.Index, s, subject string) string {
	named := false
	return finding.Expand(l10ndata.EnglishOneLine(s), func(id string) string {
		m := ix.ByID[id]
		if m == nil {
			return "#?"
		}
		if id == subject && !named {
			named = true
			return ix.Ref(id) + " " + m.DisplayName()
		}
		return ix.Ref(id)
	})
}

func problemLine(ix *app.Index, p *app.Problem) string {
	l := fmt.Sprintf("%s %s  %s  (%s)", p.Severity, p.Code, expand(ix, p.Claim, p.SubjectInstance()), p.Ref)
	if p.IgnoreExpired {
		l += "  [ignore expired: the mod changed]"
	}
	if p.VersionConfirmed {
		l += "  [confirmed working by " + app.NoVersionWarningName + "]"
	} else if p.VersionMuted {
		l += "  [version warning ignored]"
	}
	return l
}

func addProblemDetail(ix *app.Index, n *render.Node, p *app.Problem) {
	for _, e := range p.Evidence {
		ref := ""
		if e.Ref != "" {
			ref = expand(ix, e.Ref, "") + " "
		}
		n.Add("evidence: " + e.Source + " " + ref + expand(ix, e.Text, ""))
	}
	n.Truncate(12, "archo problems show "+p.Ref)
	for _, s := range p.Suggestions {
		n.Add("fix: " + expand(ix, s, ""))
	}
}

func severityCounts(ps []*app.Problem) string {
	n := map[string]int{}
	for _, p := range ps {
		n[p.Severity]++
	}
	return fmt.Sprintf("%d error, %d warning, %d info", n[finding.Error], n[finding.Warning], n[finding.Info])
}

// analysisText describes the stored analysis.
func analysisText(c *Ctx, s *app.AnalysisState, err error) string {
	switch {
	case errors.Is(err, app.ErrStillComputing) && s != nil && s.Run != nil:
		return fmt.Sprintf("a:%d %s is stale; the new analysis is still computing in the background (call again in a few seconds)", s.Run.ID, c.App.FormatTime(s.Run.Finished))
	case errors.Is(err, app.ErrStillComputing):
		return "still computing in the background (declaration problems only; call again in a few seconds)"
	case err != nil:
		return "failed: " + err.Error() + " (declaration problems only)"
	case s == nil || s.Run == nil:
		return "not run (declaration problems only; archo analyze)"
	case !s.Fresh:
		return fmt.Sprintf("a:%d %s, stale: the Loadout or a mod changed (archo analyze)", s.Run.ID, c.App.FormatTime(s.Run.Finished))
	}
	return fmt.Sprintf("a:%d %s", s.Run.ID, c.App.FormatTime(s.Run.Finished))
}

// pendingLogs says which log is left out because its reference index is still being built.
func pendingLogs(c *Ctx, root *render.Node, ps *app.ProblemSet) {
	for _, r := range ps.Logs {
		if r.Pending && !c.App.LogCacheOnly {
			root.KV("log", r.Label+" is not counted yet: "+app.ErrRefIndexBuilding.Error())
		}
	}
}

func problemsCmd(c *Ctx, a *Args) (*render.Doc, error) {
	if ref := a.Str("ref"); ref != "" {
		detail := *a
		detail.Pos = []string{ref}
		return problemShowCmd(c, &detail)
	}
	if !a.Bool("no-analyze") {
		// The newest log is attributed against its own version (06 §3, §4).
		if st, err := c.App.Loadout(); err == nil {
			if p := c.App.ProblemLog(st); p != "" {
				c.App.EnsureLogFileAnalysis(st, p, progress())
			}
		}
	}
	ps, err := c.App.Problems(!a.Bool("no-analyze"), progress())
	if err != nil {
		return nil, err
	}
	ix := ps.State.Ix
	list := append(append([]*app.Problem{}, ps.List...), ps.Stale...)
	if a.Bool("ignored") {
		list = ps.Ignored
	} else if a.Bool("include-muted") {
		list = append(append(list, ps.Muted...), ps.Confirmed...)
	}
	f := problemsFilter{code: a.Str("code"), sev: a.Str("severity"), minSev: a.Str("min-severity")}
	if r := a.Str("subject"); r != "" {
		m, err := ix.ResolveOne(r)
		if err != nil {
			return nil, err
		}
		f.subj = finding.Inst(m.ID)
	}
	f.full = a.Bool("all") || a.Bool("include-muted") || f.code != "" || f.subj != "" || f.sev == finding.Info
	pk := f.pick(list)
	counted := append(append(append([]*app.Problem{}, pk.sel...), pk.versions...), pk.skips...)
	for _, r := range ps.Logs {
		if !r.Stale() {
			counted = append(counted, pk.byLog[r]...)
		}
	}
	head := "problems: " + severityCounts(counted)
	if a.Bool("ignored") {
		head = "ignored problems: " + severityCounts(counted)
	}
	d, root := render.New(head)
	if a.Bool("ignored") {
		alsoIgnored(c, root)
	}
	if len(ps.Muted) > 0 {
		root.KV("ignored-version-warnings", fmt.Sprintf("%d version warnings (archo problems --include-muted --code version.unsupported)", len(ps.Muted)))
	}
	if len(ps.Confirmed) > 0 {
		root.KV("confirmed-version-warnings", fmt.Sprintf("%d mods confirmed working by community data (%s; archo problems --include-muted --code version.unsupported)", len(ps.Confirmed), app.NoVersionWarningName))
	}
	root.KV("analysis", analysisText(c, ps.Analysis, ps.AnalysisErr))
	pendingLogs(c, root, ps)
	shown := len(pk.sel)
	for _, r := range ps.Logs {
		if !r.Stale() || f.full {
			shown += len(pk.byLog[r])
		}
	}
	detail := a.Bool("detail") || shown <= 3
	limit := render.DefaultLimit
	if detail {
		limit = 8
	}
	if a.Bool("all") {
		limit = 0
	}
	lst := root.Section("list")
	if len(pk.sel) == 0 && len(pk.versions)+len(pk.skips) == 0 {
		lst.Add("(none)")
	}
	folds := problemsFolds(a, ps, &pk, f)
	problemsListRows(ix, lst, pk.sel, folds, detail)
	lst.Truncate(limit, problemsExpandCmd(f.code, a.Str("subject"), f.sev))
	if len(pk.hidden) > 0 {
		var hs []string
		for _, k := range []string{"def.override", "patch.contested"} {
			if pk.hidden[k] > 0 {
				hs = append(hs, fmt.Sprintf("%d %s", pk.hidden[k], k))
			}
		}
		root.KV("hidden", strings.Join(hs, ", ")+" (archo problems --all)")
	}
	if !a.Bool("ignored") && len(ps.Ignored) > 0 {
		root.KV("ignored", fmt.Sprintf("%d (archo problems --ignored)", len(ps.Ignored)))
	}
	logFirst := problemsLogs(c, a, root, ps, pk.byLog, f.full, detail, limit)
	sel := pk.sel
	if len(sel) == 0 && logFirst != nil {
		sel = append(sel, logFirst)
	}
	if len(sel) > 0 {
		if !detail {
			d.AddNext("archo problems show " + sel[0].Ref)
		} else if len(sel[0].Suggestions) > 0 {
			d.AddNext(expand(ix, sel[0].Suggestions[0], ""))
		}
	}
	return d, nil
}

// problemsFilter is the problems list's filters; full lifts the default folding and hiding.
type problemsFilter struct {
	subj, code, sev, minSev string
	full                    bool
}

// problemsPicked is the filtered problems: the plain rows, the rows folded into one
// version or skip-prefix row, the counts of hidden noisy codes, and the log rows by log.
type problemsPicked struct {
	sel, versions, skips []*app.Problem
	hidden               map[string]int
	byLog                map[*app.LogRun][]*app.Problem
}

// pick sorts list into the rows the filters keep.
func (f problemsFilter) pick(list []*app.Problem) problemsPicked {
	pk := problemsPicked{hidden: map[string]int{}, byLog: map[*app.LogRun][]*app.Problem{}} // log problems are grouped under their log (06 §3)
	for _, p := range list {
		if !f.keeps(p) {
			continue
		}
		if !f.full && app.NoisyCodes[p.Code] {
			pk.hidden[p.Code]++
			continue
		}
		if !f.full && p.Code == "version.unsupported" {
			pk.versions = append(pk.versions, p) // folded into one row below
			continue
		}
		if !f.full && p.Code == "harmony.skip-prefix" && p.Severity == finding.Info {
			pk.skips = append(pk.skips, p) // folded too (05 §4.5)
			continue
		}
		if p.Log != nil {
			pk.byLog[p.Log] = append(pk.byLog[p.Log], p)
			continue
		}
		pk.sel = append(pk.sel, p)
	}
	return pk
}

// keeps reports whether p passes the subject, code and severity filters.
func (f problemsFilter) keeps(p *app.Problem) bool {
	if f.subj != "" && !contains(p.Subjects, f.subj) {
		return false
	}
	if f.code != "" && p.Code != f.code && !strings.HasPrefix(p.Code, f.code+".") {
		return false
	}
	if f.sev != "" && p.Severity != f.sev {
		return false
	}
	if f.minSev != "" && sevRank(p.Severity) > sevRank(f.minSev) {
		return false
	}
	return true
}

// problemFold is a folded row of the problems list, placed first in its severity.
type problemFold struct {
	rank int
	line string
}

// problemsFolds builds the folded rows, sorted by severity. With --all and many info
// rows it also folds those, one row per code, out of pk.sel.
func problemsFolds(a *Args, ps *app.ProblemSet, pk *problemsPicked, f problemsFilter) []problemFold {
	// Folded rows go first in their severity, so a truncated list still shows them.
	var folds []problemFold
	if len(pk.versions) > 0 {
		line := versionSummary(pk.versions, ps.State.GameMM())
		folds = append(folds, problemFold{sevRank(strings.Fields(line)[0]), line})
	}
	if len(pk.skips) > 0 {
		folds = append(folds, problemFold{sevRank(pk.skips[0].Severity), skipSummary(pk.skips)})
	}
	// --all with many info rows: one row per code (MCP review round 2 P12: 20–25 KB results
	// of 137 info rows that no agent used). --code or --severity info lists them.
	if a.Bool("all") && f.code == "" && f.sev == "" {
		folds = append(folds, foldInfoRows(pk)...)
	}
	sort.SliceStable(folds, func(i, j int) bool { return folds[i].rank < folds[j].rank })
	return folds
}

// foldInfoRows takes the info rows out of pk.sel when there are more than infoFoldLimit,
// and returns one folded row per code.
func foldInfoRows(pk *problemsPicked) []problemFold {
	var info []*app.Problem
	for _, p := range pk.sel {
		if p.Severity == finding.Info {
			info = append(info, p)
		}
	}
	if len(info) <= infoFoldLimit {
		return nil
	}
	byCode := map[string]int{}
	var codes []string
	keep := pk.sel[:0:0]
	for _, p := range pk.sel {
		if p.Severity != finding.Info {
			keep = append(keep, p)
			continue
		}
		if byCode[p.Code] == 0 {
			codes = append(codes, p.Code)
		}
		byCode[p.Code]++
	}
	pk.sel = keep
	sort.Strings(codes)
	var folds []problemFold
	for _, k := range codes {
		folds = append(folds, problemFold{sevRank(finding.Info), fmt.Sprintf("info %s  %d problems  (archo problems --code %s --all; MCP: list_problems code=%s all=true)", k, byCode[k], k, k)})
	}
	return folds
}

// problemsListRows adds the rows to lst, each fold before the first row of a lower
// severity.
func problemsListRows(ix *app.Index, lst *render.Node, sel []*app.Problem, folds []problemFold, detail bool) {
	flush := func(rank int) {
		for len(folds) > 0 && folds[0].rank <= rank {
			lst.Add(folds[0].line)
			folds = folds[1:]
		}
	}
	for _, p := range sel {
		flush(sevRank(p.Severity))
		n := lst.Add(problemLine(ix, p))
		if detail {
			addProblemDetail(ix, n, p)
		}
	}
	flush(99)
}

// problemsLogs adds the logs section: one row per log with its clusters under it. A
// current log lists them (the first few unless --all); a stale log is folded unless the
// filters ask for its rows. It returns the first row of a current log.
func problemsLogs(c *Ctx, a *Args, root *render.Node, ps *app.ProblemSet, byLog map[*app.LogRun][]*app.Problem, full, detail bool, limit int) *app.Problem {
	ix := ps.State.Ix
	var logFirst *app.Problem
	if len(byLog) == 0 {
		return nil
	}
	lg := root.Section("logs")
	for _, r := range ps.Logs {
		lp := byLog[r]
		if len(lp) == 0 {
			continue
		}
		folded := r.Stale() && !full
		n := lg.Add(logRunLine(c, r, lp, folded))
		if folded {
			continue
		}
		if !r.Stale() && logFirst == nil {
			logFirst = lp[0]
		}
		for _, p := range lp {
			pn := n.Add(problemLine(ix, p))
			if detail {
				addProblemDetail(ix, pn, p)
			}
		}
		lim := 5
		if a.Bool("all") {
			lim = 0
		} else if full {
			lim = limit
		}
		n.Truncate(lim, logExpandCmd(r))
	}
	return logFirst
}

func findProblem(c *Ctx, ref string) (*app.ProblemSet, *app.Problem, error) {
	ps, err := c.App.Problems(false, nil)
	if err != nil {
		return nil, nil, err
	}
	for _, p := range ps.All() {
		if p.Ref == ref {
			return ps, p, nil
		}
	}
	return ps, nil, &app.RefError{Ref: ref, Hint: "the current problems and their p: refs: archo problems"}
}

func problemShowCmd(c *Ctx, a *Args) (*render.Doc, error) {
	ps, p, err := findProblem(c, a.Pos[0])
	if err != nil {
		return nil, err
	}
	if p.Code == "def.parent-missing" {
		return parentProblemDoc(c, ps, p, a.Bool("all"))
	}
	if doc := problemDecisionDoc(c, ps, p); doc != nil {
		return doc, nil
	}
	ix := ps.State.Ix
	d, root := render.New(problemLine(ix, p))
	root.KV("confidence", p.Confidence)
	root.KV("layer", p.Layer)
	var subs []string
	for _, s := range p.Subjects {
		subs = append(subs, expand(ix, s, ""))
	}
	root.KV("subjects", strings.Join(subs, " "))
	if p.Ignored {
		root.KV("ignored", "yes (archo problems unignore "+p.Ref+")")
	}
	if p.VersionConfirmed {
		root.KV("confirmed-version-warnings", "yes (community data: "+app.NoVersionWarningName+")")
	} else if p.VersionMuted {
		root.KV("ignored-version-warnings", "yes (archo problems unmute-version "+ix.Ref(p.SubjectInstance())+" --game-version "+p.Key+")")
	}
	if p.Log != nil {
		root.KV("log", logRunText(c, p.Log))
	}
	addProblemDetail(ix, root, p)
	if len(p.Suggestions) > 0 {
		d.AddNext(expand(ix, p.Suggestions[0], ""))
	}
	return d, nil
}

func problemIgnoreCmd(c *Ctx, a *Args) (*render.Doc, error) {
	p, err := c.App.IgnoreProblem(a.Pos[0], false)
	if err != nil {
		return nil, err
	}
	ix, err := c.App.Index()
	if err != nil {
		return nil, err
	}
	d, root := render.New("ignored " + p.Ref + " " + p.Code)
	root.Add(expand(ix, p.Claim, p.SubjectInstance()))
	root.KV("until", "the mod changes (ignores are kept per lineage and expire when its files change)")
	d.AddNext("archo problems unignore " + p.Ref)
	return d, nil
}

func problemUnignoreCmd(c *Ctx, a *Args) (*render.Doc, error) {
	all := a.Bool("all")
	if all == (len(a.Pos) > 0) {
		return nil, &UsageError{Msg: "give p:<ref> or ids from archo problems ignored, or --all"}
	}
	// each argument a p:<ref> of the current Game Config or an id of the list; every one is
	// checked before any is restored
	var refs, ids []string
	for _, x := range a.Pos {
		if strings.HasPrefix(x, "p:") {
			refs = append(refs, x)
		} else {
			ids = append(ids, x)
		}
	}
	apply, err := c.App.PrepareUnignore(refs)
	if err != nil {
		return nil, err
	}
	n := 0
	if len(ids) > 0 || all {
		if n, err = c.App.RestoreIgnored(ids, all); err != nil {
			return nil, err
		}
	}
	ps, err := apply()
	if err != nil {
		return nil, err
	}
	if len(refs) == 1 && len(ids) == 0 && !all {
		if len(ps) == 0 {
			d, _ := render.New("not ignored: " + refs[0])
			return d, nil
		}
		d, _ := render.New("no longer ignored: " + ps[0].Ref + " " + ps[0].Code)
		return d, nil
	}
	d, _ := render.New(fmt.Sprintf("restored %d", n+len(ps)))
	return d, nil
}

// problemsIgnoredCmd lists Settings › ignored warnings (16 §2.14): every ignore, hidden item,
// version mute and ignore rule, with the id that restores it.
func problemsIgnoredCmd(c *Ctx, a *Args) (*render.Doc, error) {
	es, err := c.App.Ignored()
	if err != nil {
		return nil, err
	}
	d, root := render.New(fmt.Sprintf("ignored: %d", len(es)))
	for _, e := range es {
		when := "-"
		if !e.At.IsZero() {
			when = e.At.In(c.App.Loc).Format("2006-01-02 15:04")
		}
		line := e.ID + "  " + e.Kind
		if e.Code != "" {
			line += " " + e.Code
		}
		n := root.Add(line + "  " + when)
		n.KV("game config", e.Env)
		n.KV("mod", e.Mod)
		n.KV("was", e.What)
		if e.Key != "" && e.Key != e.What { // what it is stored by: a rule's target, a finding's code and key
			n.KV("key", e.Key)
		}
		if e.Gone {
			n.KV("note", "no longer reported; the ignore waits in case it comes back")
		}
	}
	if len(es) > 0 {
		d.AddNext("archo problems unignore " + es[0].ID)
		d.AddNext("archo problems unignore --all")
	}
	return d, nil
}

func contains(l []string, s string) bool {
	for _, x := range l {
		if x == s {
			return true
		}
	}
	return false
}

// infoFoldLimit: above this many info rows, --all lists info by code (P12).
var infoFoldLimit = 30

// addModProblems adds the "content:" and "problems:" lines of `archo mod` (13 §3.4). It
// uses the stored analysis as is (no rebuild).
func addModProblems(c *Ctx, ix *app.Index, m *store.Mod, root *render.Node) error {
	st, err := c.App.Loadout()
	if err != nil {
		return nil // no workspace: nothing to report
	}
	s, err := c.App.Analysis(st)
	if err != nil {
		return err
	}
	var asmList *render.Node
	var asms []*store.AssemblyRow
	if s.Run != nil {
		defs := c.App.Store.DefCount(m.ID)
		ops, failed := c.App.Store.PatchCount(s.Run.ID, m.ID)
		line := fmt.Sprintf("defs %d, patches %d", defs, ops)
		if failed > 0 {
			line += fmt.Sprintf(" (%d failed)", failed)
		}
		if asms, _ = c.App.Store.Assemblies(m.ID); len(asms) > 0 {
			hp, manual := 0, false
			for _, a := range asms {
				hp += a.Patches
				manual = manual || a.Manual
			}
			line += fmt.Sprintf(", assemblies %d, harmony patches %d", len(asms), hp)
			if manual {
				line += " (+ manual Harmony.Patch)"
			}
		}
		if !s.Fresh {
			line += "  [analysis stale]"
		}
		root.KV("content", line)
		if len(asms) > 0 {
			asmList = root.Section("assemblies")
		}
	}
	c.App.LogCacheOnly = true // a mod page does not parse the log (stored report only)
	ps, err := c.App.Problems(false, nil)
	c.App.LogCacheOnly = false
	if err != nil {
		return err
	}
	tok := finding.Inst(m.ID)
	var mine []*app.Problem
	sameName := map[string][]string{} // DLL file name (lower) → the other mods shipping one (asm.duplicate-name)
	for _, p := range ps.List {
		if contains(p.Subjects, tok) {
			mine = append(mine, p)
			if p.Code == "asm.duplicate-name" {
				for _, s := range p.Subjects {
					if s != tok {
						sameName[p.Key] = append(sameName[p.Key], ix.Ref(finding.InstID(s)))
					}
				}
			}
		}
	}
	// Each assembly with its size and types; the game keeps the first copy of a name in load
	// order, so a name another enabled mod also ships is marked (05 §4.3).
	for _, a := range asms {
		line := a.File
		if fi, err := os.Stat(filepath.Join(ix.ModDir(m), filepath.FromSlash(a.File))); err == nil {
			line += fmt.Sprintf("  %d B", fi.Size())
		}
		line += ", " + render.Plural(a.Types, "type")
		if a.Skipped {
			line += ", library"
		}
		if others := sameName[strings.ToLower(path.Base(a.File))]; len(others) > 0 {
			line += "  same name as " + strings.Join(others, ", ")
		}
		asmList.Add(line)
	}
	if len(mine) == 0 {
		return nil
	}
	n := root.KV("problems", severityCounts(mine))
	for _, p := range mine {
		n.Add(problemLine(ix, p))
	}
	n.Truncate(3, "archo problems --subject "+ix.Ref(m.ID))
	return nil
}

func sevRank(s string) int {
	switch s {
	case finding.Error:
		return 0
	case finding.Warning:
		return 1
	}
	return 2
}

// skipSummary folds harmony.skip-prefix into one row: a bool prefix is common and usually
// deliberate, so the rows matter only when a stack trace or another problem points there.
func skipSummary(ps []*app.Problem) string {
	mods := map[string]bool{}
	for _, p := range ps {
		if len(p.Subjects) > 0 {
			mods[p.Subjects[0]] = true
		}
	}
	return fmt.Sprintf("%s harmony.skip-prefix  %d bool prefixes from %d mods can skip methods other mods also patch; none is in a log stack  (archo problems --code harmony.skip-prefix)", ps[0].Severity, len(ps), len(mods))
}

// versionSummary folds version.unsupported into one row per game version (05 §4.5).
func versionSummary(ps []*app.Problem, mm string) string {
	sev := finding.Info
	warn := 0
	for _, p := range ps {
		if p.Severity == finding.Warning {
			sev = finding.Warning
			warn++
		}
	}
	line := fmt.Sprintf("%s version.unsupported  %d enabled mods do not list %s", sev, len(ps), mm)
	if prev := app.PrevMinor(mm); prev != "" {
		// Stopping at the previous version is the warning; older ones are info (05 §4.3).
		line += fmt.Sprintf(" (%d list %s, %d older only)", warn, prev, len(ps)-warn)
	}
	return line + "  (archo problems --code version.unsupported)"
}

// logRunText describes a log: file, game version, time, the run it belongs to and whether
// it is stale, with the reasons (06 §4).
func logRunText(c *Ctx, r *app.LogRun) string {
	s := r.Label
	if v := strings.Fields(r.Version); len(v) > 0 {
		s += " " + v[0]
	}
	s += " " + c.App.FormatTime(r.ModTime)
	src := r.Source
	plan := func() string {
		if src.Plan == "" {
			return "a plan that no longer exists"
		}
		return "plan:" + src.Plan
	}
	run := func() string { // the run the log maps to
		if src.ByWrite {
			return fmt.Sprintf("%s as saved at %s", plan(), c.App.FormatTime(src.At))
		}
		if src.Pack != "" {
			return fmt.Sprintf("the launch of pack %s at %s", src.Pack, c.App.FormatTime(src.At))
		}
		return fmt.Sprintf("the launch of %s at %s", plan(), c.App.FormatTime(src.At))
	}
	var why []string
	if r.OtherGame {
		why = append(why, fmt.Sprintf("written by %s, the game is %s", r.MM, r.EnvMM))
	}
	switch {
	case src == nil:
	case r.Unknown && r.UnknownGame != "":
		why = append(why, "source unknown: its game path "+r.UnknownGame+" is not this Game Config's game")
	case r.Unknown:
		if !r.Stale() {
			return s + ", source unknown (no launch and no ModsConfig.xml write by RimArcho before it; counted as the last run)"
		}
		why = append(why, "source unknown: no launch and no ModsConfig.xml write by RimArcho before it")
	case r.OtherRun && r.OtherEnv != "":
		why = append(why, fmt.Sprintf("from %s in Game Config %s", run(), r.OtherEnv))
	case r.OtherRun && src.Pack != "":
		why = append(why, "from "+run())
	case r.OtherRun:
		why = append(why, "from another plan: "+run())
	case r.Changed:
		why = append(why, "the plan changed since "+run())
	}
	if len(why) > 0 {
		return s + ", stale log (" + strings.Join(why, "; ") + ")"
	}
	if src == nil {
		return s + ", current"
	}
	return s + ", current (from " + run() + ")"
}

// shortCounts is severityCounts without the zero severities.
func shortCounts(ps []*app.Problem) string {
	n := map[string]int{}
	for _, p := range ps {
		n[p.Severity]++
	}
	var out []string
	for _, s := range []string{finding.Error, finding.Warning, finding.Info} {
		if n[s] > 0 {
			out = append(out, fmt.Sprintf("%d %s", n[s], s))
		}
	}
	if len(out) == 0 {
		return "no problems"
	}
	return strings.Join(out, ", ")
}

// logRunLine is the header row of a log's problems; a folded row names its expand command.
func logRunLine(c *Ctx, r *app.LogRun, ps []*app.Problem, folded bool) string {
	line := "log " + logRunText(c, r) + ": " + shortCounts(ps)
	if r.Stale() {
		line += ", not counted"
	}
	if folded {
		line += "  (" + logFoldedHint(c, r) + ")"
	}
	return line
}

// logFoldedHint names how to list a folded log's problems from the CLI and from MCP:
// agents that run the CLI otherwise guessed the MCP form (eval 2026-11-04).
func logFoldedHint(c *Ctx, r *app.LogRun) string {
	if c.Context != nil && IsMCP(c.Context) {
		return logExpandCmd(r) // MCPHints writes it as the call
	}
	return logExpandCmd(r) + "; MCP: list_problems code=log"
}

func logExpandCmd(r *app.LogRun) string {
	if r.Stale() {
		return "archo problems --code log --all"
	}
	return "archo problems --code log"
}

// alsoIgnored points problems --ignored at what it does not list: hidden items, version mutes
// and ignore rules are not problems, and archo problems ignored has them all (16 §2.14).
func alsoIgnored(c *Ctx, root *render.Node) {
	es, err := c.App.IgnoredOthers()
	if err != nil {
		return
	}
	if other := len(es); other > 0 {
		root.KV("also-ignored", fmt.Sprintf("%d hidden items, version mutes and ignore rules (archo problems ignored; restore: archo problems unignore <id>|--all)", other))
	}
}
