package cmds

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/bbcode"
	"github.com/ToumanLin/RimArcho/internal/env"
	"github.com/ToumanLin/RimArcho/internal/identity"
	"github.com/ToumanLin/RimArcho/internal/modchanges"
	"github.com/ToumanLin/RimArcho/internal/perftrace"
	"github.com/ToumanLin/RimArcho/internal/render"
	"github.com/ToumanLin/RimArcho/internal/scan"
	"github.com/ToumanLin/RimArcho/internal/source"
	"github.com/ToumanLin/RimArcho/internal/store"
)

func init() {
	register(&Command{Name: "scan", Summary: "scan sources and reconcile identities", MaxArgs: 0,
		Flags: []Flag{{Name: "full", Help: "re-hash every semantic file"},
			{Name: "game-only", Help: "only the game's own Data/ and Mods/, not the shared mod folders"},
			{Name: "progress", Help: "progress lines on stderr: mod folders read, then saving"},
			{Name: "background", Help: "a rescan the player did not start: below normal priority, a few threads, only the Mod folders that changed"},
			{Name: "why", Value: "<trigger>", Help: "why it runs, for the operation log (default: by hand)"},
			{Name: "no-security", Help: "leave reading new mods for what they can do to archo security --scan --library (the window does it as its own task)"}}, Run: scanCmd})
	register(&Command{Name: "status", Summary: "overview of the current Game Config", MaxArgs: 0, Run: readsStored(statusCmd),
		Flags: []Flag{{Name: "show", Value: "connector", Help: "check local Workshop engine prerequisites without connecting"}}})
	register(&Command{Name: "list", Summary: "list mods", MaxArgs: 0,
		Flags: []Flag{{Name: "filter", Value: "<expr>", Help: "terms: source:<label|kind|loverslab|github|gitgud> status:live|tombstone|all residue unloadable copies pkg:<id> ws:<id> tag:<tag> autotag:<suggested tag> or words"},
			{Name: "active", Help: "the workspace Loadout in load order"}, {Name: "all", Help: "no truncation"}, offsetFlag}, Run: readsStored(listCmd)})
	register(&Command{Name: "find", Args: "<words…>", Summary: "search by name, package id, author, workshop id, folder", MinArgs: 1, MaxArgs: -1,
		Flags: []Flag{{Name: "all", Help: "no truncation"}, offsetFlag}, Run: readsStored(findCmd)})
	register(&Command{Name: "mod", Args: "<ref>", Summary: "mod details", MinArgs: 1, MaxArgs: 1, Run: readsStored(modCmd),
		Flags: []Flag{{Name: "diff", Value: "<ref>", Help: "list the semantic files that differ from another instance"},
			{Name: "view", Value: "versions|activity", Help: "cached Workshop versions or recorded copy activity; never refreshes"},
			{Name: "search", Value: "text", Help: "versions: filter cached notes and manifests before paging"},
			{Name: "offset", Value: "N", Help: "skip N rows in the selected view"}}})
	register(&Command{Name: "changes", Args: "[<ref>]", Summary: "what changed in the mods, one row per mod (default: the current plan since it was last played)", MaxArgs: 1,
		Flags: []Flag{{Name: "library", Help: "every mod, not only the current plan's"}, {Name: "since", Value: "scan:<n>|<days>d|YYYY-MM-DD", Help: "events since a scan, a number of days ago, or a date"},
			{Name: "all", Help: "no truncation"}}, Run: readsStored(changesCmd)})
}

// eventOrder fixes the order kinds are summarised in.
var eventOrder = []string{identity.EvDiscovered, identity.EvUpdated, identity.EvMoved, identity.EvCopied, identity.EvReappeared,
	identity.EvDisappeared, identity.EvPackageIDChanged, identity.EvRenamed, identity.EvAuthorChanged, identity.EvVersionSupport,
	identity.EvDependencies, identity.EvLoadRules}

func eventSummary(counts map[string]int) string {
	var parts []string
	for _, k := range eventOrder {
		if n := counts[k]; n > 0 {
			parts = append(parts, fmt.Sprintf("%d %s", n, k))
		}
	}
	if len(parts) == 0 {
		return "none"
	}
	return strings.Join(parts, ", ")
}

func scanCmd(c *Ctx, a *Args) (*render.Doc, error) {
	if a.Bool("background") {
		c.App.SetBackground() // a rescan the player did not start (04 §1.6)
	}
	// Archo Monitor (19 §6) is installed first, so this one scan reads its folder too; a
	// Monitor-only rescan after it reports through App.ScanProgress.
	progress := scanProgress(a.Bool("progress"))
	old := c.App.ScanProgress
	c.App.ScanProgress = progress
	defer func() { c.App.ScanProgress = old }()
	why := a.Str("why")
	if why == "" {
		why = "by hand"
	}
	r, m, err := c.App.ScanWithMonitor(app.ScanOptions{Full: a.Bool("full"), GameOnly: a.Bool("game-only"), Progress: progress,
		Unchanged: a.Bool("background"), Trigger: why})
	if err != nil {
		return nil, err
	}
	st := r.Stats
	line := fmt.Sprintf("scan:%d  %s  %s", r.ScanID, envRef(r.Env), app.Elapsed(st.DurationMS))
	if r.Full {
		line += "  [full]"
	}
	if r.GameOnly {
		line += "  [game only]"
	}
	d, root := render.New(line)
	srcs := root.Section("sources")
	var rows [][]string
	for _, s := range st.Sources {
		rows = append(rows, []string{"src:" + s.Label, sourceSummary(s)})
	}
	srcs.AddColumns(rows)
	root.KV("instances", fmt.Sprintf("%d live, %d tombstones", st.Live, st.Tombstones))
	root.KV("files", fmt.Sprintf("%d (%s), semantic hashed %d, reused %d", st.Files, render.Size(st.Bytes), st.Hashed, st.Reused))
	root.KV("changes", eventSummary(st.Events))
	if st.Questions > 0 {
		root.KV("questions", fmt.Sprintf("%d new (archo identity list)", st.Questions))
	}
	for _, n := range r.Followed {
		root.KV("steam", n)
	}
	for _, n := range r.Notices {
		root.KV("loadout", n)
	}
	for _, l := range r.GameLinks {
		if l.Code != "" {
			root.Addf("%s: %s -> %s: %s", l.Code, l.Path, l.Target, l.ShortReason())
		}
	}
	// New and updated Mods are scanned for what they can do (05 §5.7), within a budget;
	// the next scan or check reads the rest.
	if !a.Bool("no-security") {
		if n, left, err := securityLibrary(c, progress); err != nil {
			root.KV("security", "error: "+err.Error())
			d.AddNext("archo security --scan --library")
		} else if left > 0 {
			root.KV("security", fmt.Sprintf("%d mods read for what they can do, %d left for the next scan", n, left))
		}
	}
	if m.Err != nil {
		root.KV("monitor", "error: "+m.Err.Error())
	} else {
		for _, l := range MonitorLines(m, false) {
			root.KV("monitor", l)
		}
	}
	if len(st.Events) > 0 {
		d.AddNext("archo changes")
	}
	if st.Questions > 0 {
		d.AddNext("archo identity list")
	}
	return d, nil
}

// securityLibrary reads the installed Mods without a security report for what they can do
// (05 §5.7), within app.SecurityScanBudget, telling progress how many are read.
func securityLibrary(c *Ctx, progress func(app.ScanProgress)) (scanned, left int, err error) {
	defer perftrace.Span("scan: security")()
	var tell func(done, total int)
	if progress != nil {
		tell = func(done, total int) { progress(app.ScanProgress{Security: true, Done: done, Total: total}) }
	}
	return c.App.SecurityScanLibraryProgress(app.SecurityScanBudget, tell)
}

// scanProgress writes a scan's progress to Progress (stderr) with --progress, a few lines
// a second: the window reads them from its child scan (16 §8.4).
func scanProgress(on bool) func(app.ScanProgress) {
	out := Progress
	if !on || out == nil {
		return nil
	}
	var mu sync.Mutex
	var last time.Time
	return func(p app.ScanProgress) {
		mu.Lock()
		defer mu.Unlock()
		now := time.Now()
		if !p.Saving && !p.Listing && p.Done != 0 && p.Done != p.Total && now.Sub(last) < 250*time.Millisecond {
			return
		}
		last = now
		out(app.ScanProgressLine(p))
	}
}

func sourceSummary(s app.SourceStat) string {
	switch s.Status {
	case source.StatusMissing:
		return "missing (root not found; instances kept, not scanned)"
	case source.StatusRebindPending:
		return "rebind pending (not scanned; archo env list)"
	case source.StatusRetired:
		return "retired"
	}
	if s.Err != "" {
		return "error: " + s.Err
	}
	text := render.Plural(s.Mods, "mod")
	var extra []string
	if s.Folders != s.Mods {
		extra = append(extra, render.Plural(s.Folders, "folder"))
	}
	if s.Residue > 0 {
		extra = append(extra, fmt.Sprintf("%d residue", s.Residue))
	}
	if s.Disabled > 0 {
		extra = append(extra, fmt.Sprintf("%d about-disabled", s.Disabled))
	}
	if n := s.NoAbout + s.ResidueNoAbout; n > 0 {
		extra = append(extra, fmt.Sprintf("%d without About.xml", n))
	}
	if s.Aliases > 0 {
		extra = append(extra, render.Plural(s.Aliases, "alias"))
	}
	if (s.Kind == string(source.Workshop) || s.Kind == string(source.SteamCMD)) && !s.HasACF {
		extra = append(extra, "no ACF")
	}
	if len(extra) > 0 {
		text += " (" + strings.Join(extra, ", ") + ")"
	}
	return text
}

func statusCmd(c *Ctx, a *Args) (*render.Doc, error) {
	if a.Bool("show") {
		if a.Str("show") != "connector" {
			return nil, &UsageError{Msg: "use --show connector"}
		}
		return connectorStatus(c), nil
	}
	ix, err := c.App.Index()
	if err != nil {
		return nil, err
	}
	e := ix.Env
	d, root := render.New(envRef(e) + "  RimWorld " + versionText(e.GameVersion))
	live, tomb, residue := 0, 0, 0
	perSource := map[string]int{}
	for _, m := range ix.Mods {
		if m.Status == identity.Live {
			live++
			perSource[m.SourceLabel]++
			if m.Residue {
				residue++
			}
		} else {
			tomb++
		}
	}
	var parts []string
	for _, s := range ix.Sources {
		if n := perSource[s.Label]; n > 0 {
			parts = append(parts, fmt.Sprintf("%s %d", s.Label, n))
		}
	}
	mods := fmt.Sprintf("%d live", live)
	if len(parts) > 0 {
		mods += " (" + strings.Join(parts, ", ") + ")"
	}
	root.KV("mods", fmt.Sprintf("%s, %d tombstones", mods, tomb))
	if residue > 0 {
		root.KV("residue", fmt.Sprintf("%d (unsubscribed workshop folders still on disk; the game does not load them: archo list --filter residue)", residue))
	}
	withCopies := 0
	for _, l := range ix.ByLineage {
		if len(l) > 1 {
			withCopies++
		}
	}
	root.KV("lineages", fmt.Sprintf("%d (%d with several instances)", len(ix.ByLineage), withCopies))
	sc, st, err := c.App.LastScan(e.GameID)
	if err != nil {
		return nil, err
	}
	if sc == nil {
		root.KV("last-scan", "never")
		d.AddNext("archo scan")
	} else {
		root.KV("last-scan", fmt.Sprintf("scan:%d %s, %s", sc.ID, c.App.FormatTime(sc.Started), app.Elapsed(st.DurationMS)))
		root.KV("changes", fmt.Sprintf("%s (archo changes)", eventSummary(st.Events)))
	}
	// A game Steam updated since the last scan: until a scan, the list, its checks and the
	// game log use the version the scan recorded (04 §1.6).
	if live := app.LiveGameVersion(e); sc != nil && e.GameVersion != "" && live != e.GameVersion {
		root.KV("warning", fmt.Sprintf("the game was updated to %s since the last scan; checks still use %s until archo scan", versionText(live), versionText(e.GameVersion)))
		d.AddNext("archo scan")
	}
	qs, err := c.App.Store.Questions(e.GameID, false)
	if err != nil {
		return nil, err
	}
	if len(qs) > 0 {
		root.KV("questions", fmt.Sprintf("%d open (archo identity list)", len(qs)))
		d.AddNext("archo identity list")
	}
	for _, s := range ix.Sources {
		switch s.Status {
		case source.StatusMissing:
			root.KV("warning", fmt.Sprintf("%s root missing: %s (archo env set)", s.Ref(), s.Root))
		case source.StatusRebindPending:
			root.KV("warning", fmt.Sprintf("%s re-binding pending (archo env rebind %s yes|no)", s.Ref(), s.Ref()))
		}
	}
	if err := envsStatus(c, root, e); err != nil {
		return nil, err
	}
	loadoutStatus(c, root, d)
	automaticStatus(c, root)
	if line := undecidedStatus(c.App); line != "" {
		root.KV("undecided", line)
	}
	// Status never parses the log: it uses the stored report (logs are a problems command).
	c.App.LogCacheOnly = true
	ps, err := c.App.Problems(false, nil)
	c.App.LogCacheOnly = false
	if err == nil && ps.State != nil {
		previousRun := len(ps.Logs) > 0 && c.App.LiveLog(ps.State) != ""
		line := severityCounts(ps.List) + " (archo problems)"
		if ps.Analysis == nil || ps.Analysis.Run == nil {
			line = severityCounts(ps.List) + " in declarations; Defs and Patches not analysed yet (archo problems)"
		} else if !ps.Analysis.Fresh {
			line = severityCounts(ps.List) + "; Def/Patch analysis stale (archo problems)"
		}
		if previousRun {
			line += "; log findings are from a previous run (current run: archo log --follow)"
		}
		root.KV("problems", line)
		for _, r := range ps.Logs {
			text := logRunText(c, r)
			if previousRun {
				text = "previous run: " + text
			}
			switch {
			case r.Pending:
				text += ": not analysed yet, so its errors are not in the counts (archo problems)"
			case r.Stale():
				var lp []*app.Problem
				for _, p := range ps.Stale {
					if p.Log == r {
						lp = append(lp, p)
					}
				}
				text += ": " + shortCounts(lp) + ", not counted (" + logFoldedHint(c, r) + ")"
			}
			root.KV("log", text)
		}
	}
	return d, nil
}

// filterMods applies a list --filter expression; all terms must match.
// filterTerm is one term of a --filter expression; quoted: its value was in quotes.
type filterTerm struct {
	text   string
	quoted bool
}

// filterTerms splits a --filter expression at spaces outside quotes and takes the quotes
// away: 'tag:"I Dont Need It" residue' is two terms.
func filterTerms(expr string) []filterTerm {
	var out []filterTerm
	var b strings.Builder
	in, quoted, started := false, false, false
	for _, r := range expr {
		switch {
		case r == '"':
			in, quoted, started = !in, true, true
		case !in && (r == ' ' || r == '\t'):
			if started {
				out = append(out, filterTerm{b.String(), quoted})
			}
			b.Reset()
			quoted, started = false, false
		default:
			b.WriteRune(r)
			started = true
		}
	}
	if started {
		out = append(out, filterTerm{b.String(), quoted})
	}
	return out
}

// longestTag extends the tag value v of terms[i] with the words after it while together
// they name a tag some Mod has (case ignored), the longest such; it returns the tag and the
// index of the last term it took.
func longestTag(ix *app.Index, v string, terms []filterTerm, i int) (string, int) {
	known := map[string]bool{}
	for _, m := range ix.Mods {
		for _, t := range m.InTags() {
			known[strings.ToLower(t)] = true
		}
	}
	best, last := v, i
	name := v
	for j := i + 1; j < len(terms) && !terms[j].quoted; j++ {
		name += " " + terms[j].text
		if known[strings.ToLower(name)] {
			best, last = name, j
		}
	}
	return best, last
}

func filterMods(a *app.App, ix *app.Index, expr string) ([]*store.Mod, error) {
	status := identity.Live
	var preds []func(*store.Mod) bool
	terms := filterTerms(expr)
	for i := 0; i < len(terms); i++ {
		t := terms[i].text
		k, v, hasKV := strings.Cut(t, ":")
		k = strings.ToLower(k)
		switch {
		case hasKV && k == "status":
			switch v {
			case "live", "tombstone", "all":
				status = v
			default:
				return nil, &UsageError{Msg: "status: must be live, tombstone or all"}
			}
		case hasKV && k == "source":
			v := strings.ToLower(v)
			site := slices.Contains(app.LibSites, v) // else no record is read
			preds = append(preds, func(m *store.Mod) bool {
				return m.SourceLabel == v || string(m.Kind) == v || site && a.SiteOf(m) == v
			})
		case hasKV && k == "pkg":
			v := strings.ToLower(v)
			preds = append(preds, func(m *store.Mod) bool { return m.PackageID == v })
		case hasKV && k == "ws":
			preds = append(preds, func(m *store.Mod) bool { return m.WorkshopID() == v })
		case !hasKV && strings.ToLower(t) == "residue":
			preds = append(preds, func(m *store.Mod) bool { return m.Residue })
		case !hasKV && strings.ToLower(t) == "unloadable":
			preds = append(preds, func(m *store.Mod) bool { return m.Unloadable != "" })
		case !hasKV && strings.ToLower(t) == "copies":
			preds = append(preds, func(m *store.Mod) bool { return len(ix.ByLineage[m.LineageID]) > 1 })
		case hasKV && k == "tag":
			// a tag with spaces, as archo tag list hints it (tag:"I Dont Need It"): the shell
			// takes the quotes away, so the words after it that make a known tag belong to it
			if !terms[i].quoted {
				v, i = longestTag(ix, v, terms, i)
			}
			preds = append(preds, func(m *store.Mod) bool {
				return slices.ContainsFunc(m.InTags(), func(t string) bool { return strings.EqualFold(t, v) })
			})
		case hasKV && k == "autotag":
			v := strings.ToLower(v)
			preds = append(preds, func(m *store.Mod) bool { return hasAutoTag(ix, m.ID, v) })
		case hasKV && k == "has" && strings.EqualFold(v, "auto"):
			preds = append(preds, func(m *store.Mod) bool { return len(ix.AutoTagsFor(m.ID)) > 0 })
		case hasKV && k == "lineage":
			lin, err := ix.ResolveLineage("L#" + strings.TrimPrefix(strings.ToLower(v), "l#"))
			if err != nil {
				return nil, err
			}
			preds = append(preds, func(m *store.Mod) bool { return m.LineageID == lin })
		default:
			w := strings.ToLower(t)
			preds = append(preds, func(m *store.Mod) bool { return matchWord(m, w) })
		}
	}
	var out []*store.Mod
	for _, m := range ix.Mods {
		if status != "all" && m.Status != status {
			continue
		}
		ok := true
		for _, p := range preds {
			if !p(m) {
				ok = false
				break
			}
		}
		if ok {
			out = append(out, m)
		}
	}
	return out, nil
}

func matchWord(m *store.Mod, w string) bool {
	for _, f := range []string{m.Name, m.Alias, m.PackageID, m.Authors, m.WorkshopID(), m.Rel} {
		if strings.Contains(strings.ToLower(f), w) {
			return true
		}
	}
	return false
}

var offsetFlag = Flag{Name: "offset", Value: "<n>", Help: "rows to skip"}

// skipRows leaves out the first --offset rows.
func skipRows[T any](a *Args, rows []T) ([]T, error) {
	if !a.Bool("offset") {
		return rows, nil
	}
	n, err := strconv.Atoi(a.Str("offset"))
	if err != nil || n < 0 {
		return nil, &UsageError{Msg: "--offset must be a whole number from 0"}
	}
	return rows[min(n, len(rows)):], nil
}

func listCmd(c *Ctx, a *Args) (*render.Doc, error) {
	if a.Bool("active") {
		return activeList(c, a)
	}
	ix, err := c.App.Index()
	if err != nil {
		return nil, err
	}
	expr := a.Str("filter")
	ms, err := filterMods(c.App, ix, expr)
	if err != nil {
		return nil, err
	}
	head := fmt.Sprintf("mods: %d (%s", len(ms), envRef(ix.Env))
	if expr != "" {
		head += ", filter: " + expr
	}
	d, root := render.New(head + ")")
	limit := render.DefaultLimit
	if a.Bool("all") {
		limit = 0
	}
	none := len(ms) == 0
	if ms, err = skipRows(a, ms); err != nil {
		return nil, err
	}
	expand := "archo list --all"
	if expr != "" {
		expand = "archo list --filter " + quote(expr) + " --all"
	}
	addMods(c, root, ix, ms, limit, expand)
	if none && ix.Env != nil && len(ix.Mods) == 0 {
		d.AddNext("archo scan")
	}
	return d, nil
}

func findCmd(c *Ctx, a *Args) (*render.Doc, error) {
	ix, err := c.App.Index()
	if err != nil {
		return nil, err
	}
	var words []string
	for _, w := range a.Pos {
		words = append(words, strings.ToLower(w))
	}
	var ms []*store.Mod
	for _, m := range ix.Mods {
		ok := true
		for _, w := range words {
			if !matchWord(m, w) {
				ok = false
				break
			}
		}
		if ok {
			ms = append(ms, m)
		}
	}
	q := strings.Join(a.Pos, " ")
	// Live copies first; tombstones (removed copies) fold into one line unless --all
	// ("Hospitality" gave 17 rows, half of them tombstones; 2026-11-27).
	var live, tomb []*store.Mod
	for _, m := range ms {
		if m.Status == identity.Tombstone {
			tomb = append(tomb, m)
		} else {
			live = append(live, m)
		}
	}
	head := fmt.Sprintf("found: %d for %q (env:%s)", len(live), q, ix.Env.Name)
	if !a.Bool("all") {
		ms = live
	} else {
		ms = append(live, tomb...)
	}
	one := len(ms) == 1
	if ms, err = skipRows(a, ms); err != nil {
		return nil, err
	}
	d, root := render.New(head)
	limit := render.DefaultLimit
	if a.Bool("all") {
		limit = 0
	}
	addMods(c, root, ix, ms, limit, "archo find "+quote(q)+" --all")
	if len(tomb) > 0 && !a.Bool("all") {
		root.Addf("+%d removed copies (tombstones; archo find %s --all)", len(tomb), quote(q))
	}
	if one && len(ms) == 1 {
		d.AddNext("archo mod " + ix.Ref(ms[0].ID))
	}
	return d, nil
}

func modCmd(c *Ctx, a *Args) (*render.Doc, error) {
	ix, err := c.App.Index()
	if err != nil {
		return nil, err
	}
	m, err := ix.ResolveOne(a.Pos[0])
	if err != nil {
		return nil, err
	}
	if a.Bool("view") || a.Bool("offset") || a.Bool("search") {
		return modTimeline(c, a, ix, m.ID)
	}
	if ref := a.Str("diff"); ref != "" {
		o, err := ix.ResolveOne(ref)
		if err != nil {
			return nil, err
		}
		lines, err := c.App.DiffInstances(m, o)
		if err != nil {
			return nil, err
		}
		d, root := render.New(fmt.Sprintf("%s → %s: %d semantic files differ", ix.Ref(m.ID), ix.Ref(o.ID), len(lines)))
		for _, l := range lines {
			root.Add(l)
		}
		root.Truncate(render.DefaultLimit, "")
		return d, nil
	}
	return modDoc(c, ix, m)
}

// pkgRefs renders package ids with the instances that provide them.
func pkgRefs(ix *app.Index, pkgs []string) string {
	var parts []string
	for _, p := range pkgs {
		p = strings.ToLower(p)
		var refs []string
		for _, m := range ix.Mods {
			if m.PackageID == p && m.Status == identity.Live {
				refs = append(refs, ix.Ref(m.ID))
			}
		}
		s := "pkg:" + p
		if len(refs) == 0 {
			s += " (not installed)"
		} else {
			s += " (" + strings.Join(refs, ", ") + ")"
		}
		parts = append(parts, s)
	}
	return strings.Join(parts, ", ")
}

func modDoc(c *Ctx, ix *app.Index, m *store.Mod) (*render.Doc, error) {
	ref := ix.Ref(m.ID)
	d, root := render.New(fmt.Sprintf("%s %s  %s", ref, m.DisplayName(), tags(c, ix, m)))
	decl := m.Decl()
	modDocStatus(c, root, m)
	modDocLineage(c, ix, root, m)
	root.KV("authors", strings.Join(decl.Authors, ", "))
	root.KV("version", decl.ModVersion)
	root.KV("supports", strings.Join(decl.SupportedVersions, " "))
	if st, err := c.App.Loadout(); err == nil {
		if mutes, err := c.App.Store.VersionMutes(st.GameMM()); err == nil && mutes[store.VersionMuteKey(m.PackageID)] {
			root.KV("version-warning", "ignored for "+st.GameMM()+" (archo problems unmute-version "+ref+" --game-version "+st.GameMM()+")")
		}
	}
	mm := env.MajorMinor(ix.Env.GameVersion)
	modDocDepends(c, ix, root, &decl, mm)
	modDocRules(root, &decl, mm)
	if err := addModProblems(c, ix, m, root); err != nil {
		return nil, err
	}
	if err := modDocLocation(c, ix, root, m); err != nil {
		return nil, err
	}
	// Whether its files are the Workshop copy's, from what the last scan stored (04 §1.4).
	root.KV("provenance", c.App.Provenance(ix, m))
	root.KV("git", m.GitHead)
	subscriptionLines(c, root, c.App.SubscriptionOf(m))
	// a copy that misses Workshop updates (GitHub #80): its count from the cached change notes
	if b, err := c.App.BehindOf(m.ID, false); err == nil && b != nil && b.Known && (b.N > 0 || b.More) {
		root.KV("behind", behindCLI(b)+" (archo library sync-update "+ref+")")
	}
	if m.Origin != "" {
		root.KV("origin", ".rimarcho/origin.json")
	}
	root.KV("files", fmt.Sprintf("%d (%s), %d semantic", m.FileCount, render.Size(m.TotalSize), m.SemanticCount))
	root.KV("security", securityLine(c.App.Security(m), ref)) // 05 §5.7
	categoryKV(root, ix.CategoryDetail(m.ID))
	if ts := ix.AutoTagsFor(m.ID); len(ts) > 0 {
		autoTagsKV(root, ts)
	}
	root.KV("seen", fmt.Sprintf("first %s, last %s", c.App.FormatTime(m.FirstSeen), c.App.FormatTime(m.LastSeen)))
	evs, err := c.App.Store.Events(store.EventFilter{EnvID: ix.Env.GameID, InstanceIDs: []string{m.ID}})
	if err != nil {
		return nil, err
	}
	if len(evs) > 0 {
		last := evs[len(evs)-1]
		root.KV("changes", fmt.Sprintf("%d, latest %s %s (archo changes %s)", len(evs), last.Kind, c.App.FormatDate(last.ScanTime), ref))
	}
	if err := modDocQuestions(c, ix, root, m); err != nil {
		return nil, err
	}
	// Its settings as the game reads them now (16 §2.9 "Mod settings").
	if m.Status == identity.Live && m.Kind != source.Official {
		if sm, err := c.App.ModSettingsOf(m); err == nil && len(sm.Files) > 0 {
			settingsFiles(root.Section("settings"), sm, 10, "archo mod-settings "+ref)
		}
	}
	// The C# source it ships and how to rebuild it (05 §5.6).
	if m.Status == identity.Live && m.Kind != source.Official {
		if b := c.App.ModBuild(ix, m); b != nil {
			buildBlock(c, root, c.App.ModPath(ix, m), b)
		}
	}
	if decl.ParseError != "" {
		root.KV("warning", "About.xml: "+decl.ParseError)
	}
	if len(evs) > 0 {
		d.AddNext("archo changes " + ref)
	}
	return d, nil
}

// modDocStatus adds a mod's status, package id, alias, tags and note.
func modDocStatus(c *Ctx, root *render.Node, m *store.Mod) {
	switch {
	case m.Status == identity.Tombstone:
		until := m.TombstoneAt.AddDate(0, 0, c.App.Config.TombstoneDays)
		root.KV("status", fmt.Sprintf("tombstone since %s (kept until %s)", c.App.FormatDate(m.TombstoneAt), c.App.FormatDate(until)))
	case m.Residue:
		root.KV("status", "residue: not subscribed in Steam; the game will not load it")
	default:
		root.KV("status", "live")
	}
	pkg := m.PackageID
	if m.Decl().PackageIDDerived {
		pkg += " (inferred: About.xml has no <packageId>)"
	} else if m.PackageIDRaw != "" && m.PackageIDRaw != m.PackageID {
		pkg += " (declared " + m.PackageIDRaw + ")"
	}
	root.KV("package", pkg)
	if m.Alias != "" {
		root.KV("alias", fmt.Sprintf("%s (About.xml name: %s)", m.Alias, m.Name))
	}
	if len(m.Tags) > 0 {
		root.KV("tags", strings.Join(m.Tags, ", "))
	}
	if m.Note != "" {
		root.KV("note", m.Note)
	}
}

// modDocLineage adds a mod's lineage and its other copies.
func modDocLineage(c *Ctx, ix *app.Index, root *render.Node, m *store.Mod) {
	lin := ix.LRef(m.LineageID)
	if l := ix.Lineages[m.LineageID]; l != nil && l.PrimaryID != "" && l.PrimaryID != m.ID {
		lin += ", primary " + ix.Ref(l.PrimaryID)
	}
	if b := app.Basis(m.LineageBasis); b != "" {
		lin += ", membership " + b
	}
	ln := root.KV("lineage", lin)
	var others []*store.Mod
	for _, o := range ix.ByLineage[m.LineageID] {
		if o.ID != m.ID {
			others = append(others, o)
		}
	}
	if len(others) > 0 {
		addMods(c, ln, ix, others, 10, "archo list --filter lineage:"+ix.LRef(m.LineageID)[2:])
	}
}

// modDocDepends adds a mod's dependencies for game version mm, with those another
// enabled mod meets.
func modDocDepends(c *Ctx, ix *app.Index, root *render.Node, decl *scan.Decl, mm string) {
	all := decl.DependenciesFor(mm)
	var dl []string
	for _, x := range all {
		if !slices.ContainsFunc(dl, func(y string) bool { return strings.EqualFold(x.PackageID, y) }) {
			dl = append(dl, x.PackageID)
		}
	}
	if len(dl) == 0 {
		return
	}
	dn := root.KV("depends", pkgRefs(ix, dl))
	// A dependency met by another enabled Mod (16 §4.1): say which, as the window does.
	st, err := c.App.Loadout()
	if err != nil || dn == nil {
		return
	}
	seen := map[string]bool{}
	for _, x := range all {
		if seen[strings.ToLower(x.PackageID)] {
			continue
		}
		seen[strings.ToLower(x.PackageID)] = true
		if s, how := c.App.DependencyStandIn(st, x); s != nil {
			why := map[string]string{app.StandInAlternative: "an alternative it accepts", app.StandInReplacement: "Use This Instead", app.StandInRule: "your replaces rule"}[how]
			dn.Addf("pkg:%s met by %s %s (%s)", strings.ToLower(x.PackageID), ix.Ref(s.ID), s.DisplayName(), why)
		}
	}
}

// modDocRules adds a mod's load-order and incompatibility declarations for mm.
func modDocRules(root *render.Node, decl *scan.Decl, mm string) {
	for _, r := range []struct {
		key  string
		list []string
	}{
		{"load-before", decl.LoadBeforeFor(mm)},
		{"load-after", decl.LoadAfterFor(mm)},
		{"force-load-before", decl.ForceLoadBefore},
		{"force-load-after", decl.ForceLoadAfter},
		{"incompatible", decl.IncompatibleFor(mm)},
	} {
		if l := r.list; len(l) > 0 {
			var ps []string
			for _, p := range l {
				ps = append(ps, "pkg:"+strings.ToLower(p))
			}
			root.KV(r.key, strings.Join(ps, " "))
		}
	}
}

// modDocLocation adds where a mod is: its folder, link target, aliases and Workshop item.
func modDocLocation(c *Ctx, ix *app.Index, root *render.Node, m *store.Mod) error {
	loc := root.KV("location", fmt.Sprintf("src:%s %s", m.SourceLabel, m.Rel))
	if s := ix.Source(m.SourceID); s != nil {
		path := s.Root + string(pathSep) + m.Rel
		loc.KV("path", path)
		realRoot, err := source.RealPath(s.Root)
		if err != nil {
			realRoot = s.Root
		}
		if m.RealPath != "" && !strings.EqualFold(m.RealPath, realRoot+string(pathSep)+m.Rel) {
			loc.KV("links-to", m.RealPath)
		}
	}
	aliases, err := c.App.Store.Aliases(m.ID)
	if err != nil {
		return err
	}
	if len(aliases) > 0 {
		an := root.Section("aliases")
		for _, al := range aliases {
			an.Addf("src:%s %s", al.SourceLabel, al.Rel)
		}
	}
	if ws := m.WorkshopID(); ws != "" {
		w := "ws:" + ws
		if m.ACFManifest != "" {
			w += fmt.Sprintf(", manifest %s, updated %s", m.ACFManifest, c.App.FormatDate(unix(m.ACFTimeUpdated)))
		}
		root.KV("workshop", w)
	}
	return nil
}

// modDocQuestions adds the open identity questions that involve a mod, with their reasons.
func modDocQuestions(c *Ctx, ix *app.Index, root *render.Node, m *store.Mod) error {
	qs, err := c.App.Store.Questions(ix.Env.GameID, false)
	if err != nil {
		return err
	}
	for _, q := range qs {
		switch m.ID {
		case q.InstanceID:
			root.KV("question", fmt.Sprintf("q:%d may be %s back (archo identity list)", q.ID, ix.Ref(q.CandidateID)))
		case q.CandidateID:
			root.KV("question", fmt.Sprintf("q:%d %s may be this mod back (archo identity list)", q.ID, ix.Ref(q.InstanceID)))
		}
		if m.ID == q.InstanceID || m.ID == q.CandidateID {
			if err := addIdentityReasons(c.App.Store, q, func(line string) { root.Add(line) }); err != nil {
				return err
			}
		}
	}
	return nil
}

// changesCmd is the change history (16 §2.9) in text: one row per mod, by tier, for the
// current plan since it was last played (--library: every mod; --since: from then; a ref:
// that mod's Lineage, every change by day).
func changesCmd(c *Ctx, a *Args) (*render.Doc, error) {
	st, err := c.App.Loadout()
	if err != nil {
		return nil, err
	}
	ix := st.Ix
	o := modchanges.Opts{Library: a.Bool("library")}
	scope := "plan:" + st.Plan.Name
	if o.Library {
		scope = "library"
	}
	if len(a.Pos) == 1 {
		ms, err := ix.Resolve(a.Pos[0])
		if err != nil {
			return nil, err
		}
		for _, m := range ms {
			for _, id := range lineageIDs(ix, m.ID) {
				if !slices.Contains(o.Of, id) {
					o.Of = append(o.Of, id)
				}
			}
		}
		scope = a.Pos[0]
	}
	if since := a.Str("since"); since != "" {
		var f store.EventFilter
		if err := parseSince(c, since, &f); err != nil {
			return nil, err
		}
		o.MinScan, o.Since = f.MinScan, f.SinceTime
	}
	tx := modchanges.English(c.App.Loc)
	p, err := modchanges.Build(c.App, st, o, tx)
	if err != nil {
		return nil, err
	}
	if p.NoScan {
		d, _ := render.New("changes: 0 (no scan yet)")
		d.AddNext("archo scan")
		return d, nil
	}
	n := len(p.Rows)
	if p.Arrivals != nil {
		n += len(p.Arrivals.Rows)
	}
	if p.Of != "" {
		n = p.Count()
	}
	head := fmt.Sprintf("changes: %s (%s", render.Plural(n, "mod"), scope)
	if p.Since != "" {
		head += ", " + p.Since
	}
	d, root := render.New(head + ")")
	limit := render.DefaultLimit
	if a.Bool("all") {
		limit = 0
	}
	shown, more := 0, 0
	rows := func(parent *render.Node, rs []modchanges.Row) {
		var cells [][]string
		for _, r := range rs {
			cells = append(cells, []string{r.Ref, r.Mod, r.Text})
		}
		for i, l := range render.Columns(cells) {
			if limit > 0 && shown >= limit {
				more++
				continue
			}
			shown++
			rowLines(parent.Add(l), c.App, rs[i], len(a.Pos) == 1)
		}
	}
	tiered := func(parent *render.Node, rs []modchanges.Row) {
		for _, t := range []int{modchanges.TierLaunch, modchanges.TierWatch, modchanges.TierContent} {
			var in []modchanges.Row
			for _, r := range rs {
				if r.Tier == t {
					in = append(in, r)
				}
			}
			if len(in) > 0 {
				rows(parent.Section(modchanges.TierText(tx, t)), in)
			}
		}
	}
	tiered(root, p.Rows)
	if g := p.Arrivals; g != nil {
		rows(root.Section(g.Text), g.Rows)
	}
	if len(p.Rows) == 0 && p.Arrivals == nil && p.Of == "" {
		root.Add("nothing changed")
	}
	if len(p.Older) > 0 {
		var sec *render.Node
		if p.Of == "" {
			sec = root.Section("earlier")
		} else {
			sec = root
		}
		for _, day := range p.Older {
			dn := sec.Section(day.Day)
			tiered(dn, day.Rows)
			if g := day.Arrivals; g != nil {
				rows(dn.Section(g.Text), g.Rows)
			}
		}
	}
	if more > 0 {
		expand := "archo changes"
		if len(a.Pos) == 1 {
			expand += " " + a.Pos[0]
		}
		if o.Library {
			expand += " --library"
		}
		if s := a.Str("since"); s != "" {
			expand += " --since " + s
		}
		root.Addf("… %d more (%s --all)", more, expand)
	}
	if !o.Library && len(a.Pos) == 0 {
		d.AddNext("archo changes --library")
	}
	return d, nil
}

// lineageIDs is every instance of the Lineage of id (view.LineageIDs).
func lineageIDs(ix *app.Index, id string) []string {
	m := ix.ByID[id]
	if m == nil || m.LineageID == "" || len(ix.ByLineage[m.LineageID]) == 0 {
		return []string{id}
	}
	out := []string{id}
	for _, x := range ix.ByLineage[m.LineageID] {
		if x.ID != id {
			out = append(out, x.ID)
		}
	}
	return out
}

// activeList is `list --active`: the workspace in load order, missing entries included.
func activeList(c *Ctx, a *Args) (*render.Doc, error) {
	st, err := c.App.Loadout()
	if err != nil {
		return nil, err
	}
	c.st, c.stDone = st, true
	expr := a.Str("filter")
	var keep map[string]bool
	if expr != "" {
		ms, err := filterMods(c.App, st.Ix, "status:all "+expr)
		if err != nil {
			return nil, err
		}
		keep = map[string]bool{}
		for _, m := range ms {
			keep[m.ID] = true
		}
	}
	d, root := render.New(workspaceLine(st))
	var rows [][]string
	group := groupMark(st)
	for i, e := range st.List {
		pos := fmt.Sprint(i + 1)
		if e.Instance == "" {
			if keep == nil {
				rows = append(rows, []string{pos, "pkg:" + e.Missing, "(missing: no installed mod matches this entry)"})
			}
			continue
		}
		if keep != nil && !keep[e.Instance] {
			continue
		}
		m := st.Ix.ByID[e.Instance]
		if m == nil {
			rows = append(rows, []string{pos, st.Ix.Ref(e.Instance), "(gone)"})
			continue
		}
		rows = append(rows, []string{pos, st.Ix.Ref(m.ID), m.DisplayName(), tags(c, st.Ix, m) + group(i)})
	}
	if rows, err = skipRows(a, rows); err != nil {
		return nil, err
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
		root.Addf("… %d more (archo list --active --all)", len(rows)-len(shown))
	}
	if len(st.Changes()) > 0 {
		d.AddNext("archo loadout diff", "archo save")
	}
	return d, nil
}

// loadoutStatus adds the workspace lines to status (07 §4.1, §2.3).
func loadoutStatus(c *Ctx, root *render.Node, d *render.Doc) {
	st := c.Loadout()
	if st == nil {
		if c.stErr != nil {
			root.KV("loadout", "unavailable: "+c.stErr.Error())
		}
		return
	}
	missing := 0
	for _, e := range st.List {
		if e.Instance == "" {
			missing++
		}
	}
	line := fmt.Sprintf("%d active", len(st.List))
	if missing > 0 {
		line += fmt.Sprintf(" (%d missing entries)", missing)
	}
	if n := len(st.Changes()); n > 0 {
		line += fmt.Sprintf(", %s unsaved (archo loadout diff)", render.Plural(n, "change"))
		d.AddNext("archo save")
	} else if st.Latest != nil {
		line += fmt.Sprintf(", same as v%d (%s)", st.Latest.N, st.Latest.Source)
	}
	plan := app.PlanRef(st.Plan)
	if ps, err := c.App.Store.Plans(); err == nil && len(ps) > 1 {
		plan += fmt.Sprintf(" (%d plans: archo plan list)", len(ps))
	}
	root.KV("plan", plan)
	root.KV("loadout", line)
	// Archo Monitor (19 §6): shown once it is bundled or installed.
	if s, err := c.App.MonitorState(); err == nil && (s.Bundled != nil || s.Source != nil || s.Newest != nil || s.InPlan != nil) {
		root.KV("monitor", MonitorPlanLine(c, s))
	}
	root.KV("corpus", CorpusLine(c.App.Corpus()))
	if g, err := c.App.RunningGame(); err != nil {
		root.KV("game", "unavailable: "+err.Error())
	} else if g != nil {
		root.KV("game", g.Describe(c.App.Loc))
	}

	for _, n := range st.Notices {
		root.KV("notice", n)
	}
	addConflicts(c, root, st)
	if v := st.FileVersionMismatch(); v != "" {
		root.KV("warning", fmt.Sprintf("ModsConfig.xml was saved for %s; the game (%s) resets it on start. Launching from RimArcho or saving once (archo save) saves it for %s",
			env.MajorMinor(v), st.GameMM(), st.GameMM()))
	}
	if st.FileErr != nil {
		root.KV("warning", "ModsConfig.xml unreadable: "+st.FileErr.Error())
	}
}

// envsStatus lists every Game Config when there is more than one: name, game version (from
// Version.txt) and game folder, so an agent can pass env= to another tool (14 §2).
func envsStatus(c *Ctx, root *render.Node, cur *env.Environment) error {
	envs, err := c.App.Store.Envs()
	if err != nil || len(envs) < 2 {
		return err
	}
	n := root.Section(fmt.Sprintf("game configs: %d (env=<name> or env=<game version> in other calls)", len(envs)))
	for _, e := range envs {
		line := fmt.Sprintf("%s  RimWorld %s  %s", e.Name, versionText(app.LiveGameVersion(e)), e.GameRoot)
		if e.ID == cur.ID {
			line += "  [this call]"
		}
		n.Add(line)
	}
	return nil
}

// notesLines are an update's change notes for the CLI and MCP (16 §2.9, 13 §3): one line
// for the source, then an entry a line, its text's first words; three entries with fetch
// (one Mod, saying also why there are none), else the newest from the cache, if any.
func notesLines(a *app.App, id string, before, after int64, fetch bool) []string {
	n, err := a.ChangeNotesOf(id, before, after, fetch)
	if err != nil || n.Source == "" || !fetch && len(n.Entries) == 0 {
		return nil // a list says only what it has read
	}
	from := n.Source
	if n.File != "" {
		from = n.File
	}
	shown := 1
	if fetch {
		shown = 3
	}
	var out []string
	for i, e := range n.Entries {
		if i >= shown {
			break
		}
		line := strings.Join(strings.Fields(bbcode.Plain(bbcode.Parse(e.Text))), " ")
		if e.Title != "" {
			line = strings.TrimSpace(e.Title + ": " + line)
		}
		if e.Time != 0 {
			line = time.Unix(e.Time, 0).In(a.Loc).Format("Jan 2") + "  " + line
		}
		out = append(out, "  "+trimRunes(line, 160))
	}
	head := "notes (" + from + ")"
	switch {
	case len(n.Entries) == 0 && n.State == "":
		head += ": none written for this update"
	case len(n.Entries) == 0 && n.State == app.NotesNoRange:
		head += ": which commits this update brought is not known"
	case len(n.Entries) == 0:
		head += ": " + n.State
	}
	if more := len(n.Entries) - len(out) + n.Older; more > 0 {
		head += fmt.Sprintf(", %d more", more)
	}
	if n.Silent > 0 {
		head += fmt.Sprintf(", %d without notes", n.Silent)
	}
	if n.Link != "" && (len(n.Entries) == 0 || fetch) {
		head += "  " + n.Link
	}
	return append([]string{head}, out...)
}

// trimRunes cuts s to n characters, ending in "…" when it was longer.
func trimRunes(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return strings.TrimSpace(string(r[:n-1])) + "…"
}

// rowLines are a change row's lines under it: the details its sentence left out, then the
// author's notes (16 §2.9): from the cache, read with fetch for one Mod only (no mass reads).
func rowLines(n *render.Node, a *app.App, r modchanges.Row, fetch bool) {
	for _, x := range r.Details {
		if !strings.Contains(r.Text, x) {
			n.Add(x)
		}
	}
	if r.HasFiles() {
		for _, x := range notesLines(a, r.ID, r.Before, r.After, fetch) {
			n.Add(x)
		}
	}
}
