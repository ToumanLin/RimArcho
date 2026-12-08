package cmds

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/csharp"
	"github.com/ToumanLin/RimArcho/internal/render"
	"github.com/ToumanLin/RimArcho/internal/store"
)

func init() {
	register(&Command{Name: "source", Args: "<ref>", Summary: "decompile a mod's assemblies into the Source library (ilspycmd)", MinArgs: 1, MaxArgs: 1, Run: sourceCmd,
		Flags: []Flag{{Name: "type", Value: "<Namespace.Type>", Help: "show one type: whole up to 250 lines and 12 KB, else its first lines and a members: index"}, {Name: "member", Value: "<name>", Help: "with --type: only this member, with its line numbers"}, {Name: "all", Help: "with --type: the whole type"}}})
	register(&Command{Name: "source game", Summary: "read the current game's code from the Source library", Run: sourceGameCmd,
		Flags: []Flag{{Name: "type", Value: "<Namespace.Type>", Help: "show one type: whole up to 250 lines and 12 KB, else its first lines and a members: index"}, {Name: "member", Value: "<name>", Help: "with --type: only this member, with its line numbers"}, {Name: "all", Help: "with --type: the whole type"}}})
	register(&Command{Name: "source decompile", Summary: "decompile the current list's mods into the Source library", Run: sourceDecompileCmd,
		Flags: []Flag{{Name: "active", Help: "decompile every enabled mod"}}})
	register(&Command{Name: "source clean", Summary: "preview or remove unused Source library folders", Run: sourceCleanCmd,
		Flags: []Flag{{Name: "dry-run", Help: "preview folder count and size"}, {Name: "yes", Help: "remove the unused folders"}}})
	register(&Command{Name: "source search", Args: "<pattern>", Summary: "search decompiled C# (uncached assemblies are decompiled first)", MinArgs: 1, MaxArgs: 1, Run: sourceSearchCmd,
		Flags: []Flag{{Name: "in", Value: "<ref>", Multi: true, Help: "only these mods"}, {Name: "implicated", Help: "the mods the newest log and the Harmony warnings point at"},
			{Name: "active", Help: "every enabled mod (prints an estimate first; needs --yes)"}, {Name: "yes", Help: "confirm decompiling every enabled mod"},
			{Name: "game", Help: "include the current game's Assembly-CSharp.dll"}, {Name: "regex", Help: "the pattern is a regular expression"}, {Name: "all", Help: "no truncation"}, {Name: "budget", Value: "<seconds>", Help: "stop starting decompiles after this long; running work finishes"}}})
}

func noILSpy(err error) error {
	if errors.Is(err, app.ErrNoILSpy) {
		return fmt.Errorf("%v", err)
	}
	return err
}

func sourceCmd(c *Ctx, a *Args) (*render.Doc, error) {
	return sourceReadCmd(c, a, false)
}

func sourceGameCmd(c *Ctx, a *Args) (*render.Doc, error) { return sourceReadCmd(c, a, true) }

func sourceReadCmd(c *Ctx, a *Args, game bool) (*render.Doc, error) {
	st, err := c.App.Loadout()
	if err != nil {
		return nil, err
	}
	var ds []*app.SourceDLL
	shipped := ""
	label, ref := "RimWorld "+st.Ix.Env.GameVersion, "game"
	if game {
		var d *app.SourceDLL
		d, err = c.App.GameSourceDLL(st)
		if err == nil {
			ds = []*app.SourceDLL{d}
		}
	} else {
		var m *store.Mod
		m, err = st.Ix.ResolveOne(a.Pos[0])
		if err != nil {
			return nil, err
		}
		label, ref = modLabel(st.Ix, m.ID), st.Ix.Ref(m.ID)
		ds, err = c.App.SourceDLLs(st, m)
		if err == nil {
			if b := c.App.ModBuild(st.Ix, m); b != nil {
				shipped = shippedSource(c.App.ModPath(st.Ix, m), b, a.Str("type"))
			}
		}
	}
	if err != nil {
		return nil, err
	}
	if len(ds) == 0 {
		d, root := render.New(label + "  no assemblies to decompile")
		root.Add("the effective content has no Assemblies/*.dll (or only known libraries such as 0Harmony.dll)")
		if shipped != "" {
			root.KV("shipped", shipped)
		}
		return d, nil
	}
	ctx := context.Background()
	if t := a.Str("type"); t != "" {
		src, path, err := c.App.DecompileType(ctx, st, ds, t)
		if err != nil {
			return nil, noILSpy(err)
		}
		d, err := typeDoc(label, ref, t, src, path, a.Str("member"), a.Bool("all"))
		if err == nil && shipped != "" {
			d.Nodes[0].KV("shipped", shipped)
		}
		return d, err
	}
	if a.Str("member") != "" {
		return nil, &UsageError{Msg: "--member needs --type"}
	}
	d, root := render.New(fmt.Sprintf("%s  %d assemblies", label, len(ds)))
	if shipped != "" {
		root.KV("shipped", shipped)
	}
	sec := root.Section("assemblies")
	for _, x := range ds {
		was := x.Cached
		if err := c.App.DecompileDLL(ctx, st, x); err != nil {
			if errors.Is(err, app.ErrNoILSpy) {
				return nil, noILSpy(err)
			}
			sec.Addf("%s  error: %v", x.File, err)
			continue
		}
		n := 0
		filepath.WalkDir(x.Dir, func(p string, de os.DirEntry, err error) error {
			if err == nil && !de.IsDir() && strings.HasSuffix(p, ".cs") {
				n++
			}
			return nil
		})
		state := "decompiled now"
		if was {
			state = "cached"
		}
		sec.Addf("%s  %s, %d .cs files  %s", x.File, state, n, x.Dir)
	}
	if game {
		d.AddNext("archo source search \"<pattern>\" --game")
	} else {
		d.AddNext(fmt.Sprintf("archo source search \"<pattern>\" --in %s", ref))
	}
	return d, nil
}

// A type is shown whole when it is short; a longer one gets its head and a member index.
// Agents read the first lines of a long type, then asked again with --all every time
// (h4 P5, h8 G5): both limits are generous enough that most types fit.
const (
	wholeTypeLines = 250
	wholeTypeBytes = 12 << 10
	typeHeadLines  = 34
	memberIndexMax = 80
)

func numberedLine(n int, l string) string {
	return fmt.Sprintf("%4d  %s", n, strings.ReplaceAll(strings.TrimRight(l, "\r"), "\t", "    "))
}

// typeDoc renders one type of the Source library: whole, or head plus member index, or the
// members named by member (their line numbers are the file's).
func typeDoc(label, ref, typ, src, path, member string, all bool) (*render.Doc, error) {
	lines := strings.Split(strings.TrimRight(src, "\n"), "\n")
	outline := csharp.Find(csharp.Parse(src), typ)
	if member != "" {
		if outline == nil {
			return nil, fmt.Errorf("no type declaration found in %s: read it whole with --all", path)
		}
		ms := outline.Match(member)
		if len(ms) == 0 {
			return nil, fmt.Errorf("%s has no member %q; members: %s", typ, member, outline.Index(memberIndexMax))
		}
		d, root := render.New(fmt.Sprintf("%s  %s.%s  (%s)", label, typ, ms[0].Name, memberLines(ms)))
		root.KV("file", path)
		for i, m := range ms {
			code := root.Section("source")
			if len(ms) > 1 {
				code = root.Addf("source %d of %d:", i+1, len(ms))
			}
			for n := m.Start; n <= m.End && n <= len(lines); n++ {
				code.Add(numberedLine(n, lines[n-1]))
			}
		}
		return d, nil
	}
	d, root := render.New(fmt.Sprintf("%s  %s  (%d lines)", label, typ, len(lines)))
	root.KV("file", path)
	whole := all || len(lines) <= wholeTypeLines && len(src) <= wholeTypeBytes
	if !whole && outline != nil {
		root.KV("members", outline.Index(memberIndexMax))
	}
	code := root.Section("source")
	limit := len(lines)
	if !whole {
		limit = typeHeadLines
	}
	for i, l := range lines {
		if i >= limit {
			code.Addf("… %d more lines (archo source %s --type %s --all, or --member <name>)", len(lines)-limit, ref, typ)
			break
		}
		code.Add(numberedLine(i+1, l))
	}
	return d, nil
}

// memberLines names the lines of the matched members: "lines 141-175", "lines 3-5 and 8-10".
func memberLines(ms []csharp.Member) string {
	var parts []string
	for _, m := range ms {
		parts = append(parts, fmt.Sprintf("%d-%d", m.Start, m.End))
	}
	return "lines " + strings.Join(parts, " and ")
}

// activeEstimate prints what searching every enabled mod would decompile (decisions-m4
// §7.4); nil when everything is cached already.
func activeEstimate(c *Ctx, st *app.LoadoutState, mods []*store.Mod, pattern string) (*render.Doc, error) {
	var total, todo int
	var bytes int64
	seen := map[string]bool{}
	for _, m := range mods {
		ds, err := c.App.SourceDLLs(st, m)
		if err != nil {
			return nil, err
		}
		for _, x := range ds {
			if seen[x.Hash] {
				continue
			}
			seen[x.Hash] = true
			total++
			if !x.Cached {
				todo++
				if fi, err := os.Stat(x.Path); err == nil {
					bytes += fi.Size()
				}
			}
		}
	}
	if todo == 0 {
		return nil, nil
	}
	d, root := render.New(fmt.Sprintf("source search --active: %d assemblies in %d enabled mods, %d not decompiled yet", total, len(mods), todo))
	root.KV("estimate", fmt.Sprintf("%.0f MB of DLLs → about %.0f MB in the Source library, roughly %d min with ilspycmd", float64(bytes)/(1<<20), 3*float64(bytes)/(1<<20), (todo*3/2+59)/60))
	root.Add("nothing was decompiled; confirm with --yes, or narrow the scope with --in / --implicated")
	d.AddNext(fmt.Sprintf("archo source search %q --active --yes", pattern), fmt.Sprintf("archo source search %q --implicated", pattern))
	return d, nil
}

func sourceSearchCmd(c *Ctx, a *Args) (*render.Doc, error) {
	st, err := c.App.Loadout()
	if err != nil {
		return nil, err
	}
	var mods []*store.Mod
	for _, r := range a.List("in") {
		m, err := st.Ix.ResolveOne(r)
		if err != nil {
			return nil, err
		}
		mods = append(mods, m)
	}
	scope := fmt.Sprintf("%d mods", len(mods))
	kind := "named" // how the scope was chosen: shown in the coverage line
	switch {
	case len(mods) > 0:
	case a.Bool("implicated"):
		kind = "implicated"
		for _, id := range c.App.ImplicatedMods(st) {
			mods = append(mods, st.Ix.ByID[id])
		}
		scope = fmt.Sprintf("%d implicated mods", len(mods))
		if len(mods) == 0 && !a.Bool("game") {
			d, root := render.New("source search: no implicated mods (no error clusters in the newest log, no Harmony warnings)")
			root.Add("name the mods with --in <ref>, or search every enabled mod with --active --yes")
			return d, nil
		}
	case a.Bool("active"):
		kind = "active"
		for _, e := range st.List {
			if m := st.Ix.ByID[e.Instance]; m != nil {
				mods = append(mods, m)
			}
		}
		scope = "the enabled mods"
		if !a.Bool("yes") {
			if d, err := activeEstimate(c, st, mods, a.Pos[0]); d != nil || err != nil {
				return d, err
			}
		}
	case a.Bool("game"):
		scope = "the game"
		kind = "game only"
	default:
		return nil, &UsageError{Msg: "source search needs a scope: --in <ref>, --implicated, or --active --yes"}
	}
	var re *regexp.Regexp
	alts := searchAlternatives(a.Pos[0])
	switch {
	case a.Bool("regex"):
		if re, err = regexp.Compile("(?i)" + a.Pos[0]); err != nil {
			return nil, &UsageError{Msg: "bad --regex pattern: " + err.Error()}
		}
	case len(alts) > 1:
		// "A|B|C": any of the literal texts (agents wrote it so and got 0 matches).
		quoted := make([]string, len(alts))
		for i, s := range alts {
			quoted[i] = regexp.QuoteMeta(s)
		}
		re = regexp.MustCompile("(?i)" + strings.Join(quoted, "|"))
	}
	var budget time.Duration
	if b := a.Str("budget"); b != "" {
		n, err := strconv.Atoi(b)
		if err != nil || n < 1 {
			return nil, &UsageError{Msg: "--budget takes whole seconds"}
		}
		budget = time.Duration(n) * time.Second
	}
	limit := boolLimit(a, render.DefaultLimit)
	if a.Bool("game") && scope != "the game" {
		scope += " and the game"
	}
	res, err := c.App.SourceSearchContext(context.Background(), st, mods, a.Pos[0], re, limit, budget, progress(), a.Bool("game"))
	if err != nil {
		return nil, noILSpy(err)
	}
	d, root := render.New(fmt.Sprintf("source search %q in %s: %d matches in %d assemblies", a.Pos[0], scope, res.Total, res.Assemblies))
	if res.Decompiled > 0 {
		// Why the call took long: the budget stops new decompiles but never one that runs.
		note := fmt.Sprintf("%s now, %.0f s", render.Plural(res.Decompiled, "assembly"), res.Took.Seconds())
		if res.Game {
			note += " (the game's code is decompiled once per game build)"
		}
		root.KV("decompiled", note)
	}
	if res.Pending > 0 {
		root.KV("pending", fmt.Sprintf("%d assemblies not decompiled yet (still computing; run again)", res.Pending))
	}
	for _, e := range res.Errors {
		root.KV("error", e)
	}
	switch {
	case a.Bool("regex"):
		root.KV("pattern", "regular expression, any case")
	case len(alts) > 1:
		root.KV("pattern", fmt.Sprintf("any of %d texts separated by |, any case (regex for a regular expression)", len(alts)))
	default:
		root.KV("pattern", "literal text, any case (A|B for any of several; regex for a regular expression)")
	}
	lst := root.Section("matches")
	sourceHits(st, lst, res.Hits)
	if len(res.Hits) == 0 {
		lst.Add("(none)")
	}
	if res.Total > len(res.Hits) {
		lst.Addf("… %d more (add --all)", res.Total-len(res.Hits))
	}
	named := mods
	if kind != "named" {
		named = nil
	}
	for _, l := range sourceCoverage(c, st, res, kind, a.Bool("game"), scope, named) {
		root.Add(l)
	}
	return d, nil
}

// sourceCoverage ends a source search with what it did not search (05 §5.4): a search of
// the implicated pair that finds nothing says nothing about the other enabled mods, and
// agents took it for an answer (h7 G2). A restricted search with no match also says where
// to look next.
func sourceCoverage(c *Ctx, st *app.LoadoutState, res *app.SourceSearchResult, kind string, game bool, scope string, named []*store.Mod) []string {
	enabled := map[string]bool{}
	for _, e := range st.List {
		if st.Ix.ByID[e.Instance] != nil {
			enabled[e.Instance] = true
		}
	}
	in, other := 0, 0
	for _, id := range res.Searched {
		if enabled[id] {
			in++
		} else {
			other++
		}
	}
	rest := len(enabled) - in
	hint := "--active --yes"
	if IsMCP(c.Context) {
		hint = `scope="active": repeat while pending`
	}
	var sb strings.Builder
	switch {
	case kind == "game only":
		sb.WriteString("searched the game only")
	case kind == "named":
		// Each named Mod: searched or not, and why (an agent could not tell from counts
		// whether its one not-enabled Mod was searched; 2026-11-27).
		searched := map[string]bool{}
		for _, id := range res.Searched {
			searched[id] = true
		}
		var parts []string
		for _, m := range named {
			state := "enabled"
			if !enabled[m.ID] {
				state = "not enabled"
			}
			why := "searched"
			if !searched[m.ID] {
				why = "not searched: no assemblies of its own for " + st.GameMM()
				if res.Pending > 0 {
					why = "not searched yet: not decompiled within the budget"
				}
			}
			parts = append(parts, fmt.Sprintf("%s (%s): %s", modLabel(st.Ix, m.ID), state, why))
		}
		sb.WriteString("named: " + strings.Join(parts, "; "))
		if game {
			sb.WriteString("; and the game")
		}
	default:
		fmt.Fprintf(&sb, "searched %d of %d enabled mods", in, len(enabled))
		if other > 0 {
			fmt.Fprintf(&sb, " and %d not enabled", other)
		}
		if game {
			sb.WriteString(" and the game")
		}
		fmt.Fprintf(&sb, " (%s)", kind)
	}
	if res.Pending > 0 {
		fmt.Fprintf(&sb, "; %d of %d assemblies not decompiled yet: repeat the call", res.Pending, res.Assemblies)
	}
	switch {
	case rest > 0 && kind == "named":
		fmt.Fprintf(&sb, "; the other %d enabled mods: not searched (%s)", rest, hint)
	case rest > 0:
		fmt.Fprintf(&sb, "; not searched: %d (%s)", rest, hint)
	}
	out := []string{sb.String()}
	if res.Total == 0 && res.Pending == 0 && rest > 0 {
		out = append(out, fmt.Sprintf("no matches in %s: the code you look for may be in one of the %d enabled mods not searched; search them with %s", scope, rest, hint))
	}
	return out
}

func sourceDecompileCmd(c *Ctx, a *Args) (*render.Doc, error) {
	if !a.Bool("active") {
		return nil, &UsageError{Msg: "source decompile requires --active"}
	}
	err := c.App.DecompileActive(context.Background(), func(done, total int, file string) {
		if p := progress(); p != nil {
			p(fmt.Sprintf("decompiled %d/%d assemblies: %s", done, total, file))
		}
	})
	if err != nil {
		return nil, noILSpy(err)
	}
	d, _ := render.New("the current list's mods are in the source library")
	return d, nil
}

func sourceCleanCmd(c *Ctx, a *Args) (*render.Doc, error) {
	remove := a.Bool("yes") && !a.Bool("dry-run")
	p, err := c.App.CleanSourceLibrary(context.Background(), remove)
	if err != nil {
		return nil, err
	}
	verb := "unused"
	if remove {
		verb = "removed"
	}
	d, root := render.New(fmt.Sprintf("source library: %d folders %s, %s", p.Folders, verb, render.Size(p.Bytes)))
	for _, path := range p.Paths {
		root.Add(path)
	}
	if !remove && p.Folders > 0 {
		d.AddNext("archo source clean --yes")
	}
	return d, nil
}

// shippedSource is the shipped: line of read_source for a Mod that ships a C# project (05 §5.6):
// the code shown is decompiled, the Mod's own source is the one to edit, and a rebuild goes
// through dotnet build. Agents read a Mod with read_source, found the shipped source and
// compiled it with csc, which the game refuses for publicized code (MCP eval h8).
func shippedSource(modRoot string, b *app.BuildInfo, typ string) string {
	var projs []string
	publicizer := false
	for _, p := range b.Source.Projects {
		if p.Err != "" {
			continue
		}
		rel, err := filepath.Rel(modRoot, p.File)
		if err != nil {
			rel = p.File
		}
		projs = append(projs, filepath.ToSlash(rel))
		publicizer = publicizer || p.Publicizer
	}
	if len(projs) == 0 {
		return ""
	}
	s := "the Mod ships its source: " + strings.Join(firstN(projs, 2), ", ")
	if len(projs) > 2 {
		s += fmt.Sprintf(" and %d more", len(projs)-2)
	}
	if typ != "" {
		if f := typeFile(modRoot, b, typ); f != "" {
			s += "; this type: " + f
		}
	}
	s += ". To change the Mod, edit that source and rebuild it with dotnet build (get_mod build:, guide topic=rebuild)"
	if publicizer {
		s += "; it uses a publicizer, so a DLL compiled with csc throws FieldAccessException in the game"
	}
	return s
}

var typeDeclRx = regexp.MustCompile(`\b(?:class|struct|interface|enum|record)\s+(\w+)`)

// typeFile finds the shipped .cs file that declares typ's short name (outside bin/ and obj/).
func typeFile(modRoot string, b *app.BuildInfo, typ string) string {
	short := typ
	if i := strings.LastIndexAny(short, ".+"); i >= 0 {
		short = short[i+1:]
	}
	found := ""
	for _, p := range b.Source.Projects {
		filepath.WalkDir(p.Dir, func(path string, de os.DirEntry, err error) error {
			if err != nil || found != "" {
				return filepath.SkipDir
			}
			if de.IsDir() {
				if n := strings.ToLower(de.Name()); n == "bin" || n == "obj" || strings.HasPrefix(n, ".") {
					return filepath.SkipDir
				}
				return nil
			}
			if !strings.HasSuffix(path, ".cs") {
				return nil
			}
			src, err := os.ReadFile(path)
			if err != nil {
				return nil
			}
			for _, m := range typeDeclRx.FindAllSubmatch(src, -1) {
				if string(m[1]) == short {
					if rel, err := filepath.Rel(modRoot, path); err == nil {
						found = filepath.ToSlash(rel)
					}
					return filepath.SkipAll
				}
			}
			return nil
		})
		if found != "" {
			break
		}
	}
	return found
}

// searchAlternatives splits a literal search pattern at "|" into the texts it means any of;
// one text when a part would be empty ("a || b" is C#, not three texts).
func searchAlternatives(p string) []string {
	parts := strings.Split(p, "|")
	for _, s := range parts {
		if strings.TrimSpace(s) == "" {
			return []string{p}
		}
	}
	return parts
}

// sourceHits lists the matches by assembly and file: the decompiled project's folder once,
// each file relative to it once, then its lines (an agent's 53 matches were 9 KB, half of it
// the absolute path repeated on every line; 2026-11-27).
func sourceHits(st *app.LoadoutState, lst *render.Node, hits []app.SourceHit) {
	var group, file *render.Node
	groupKey, fileKey := "", ""
	for _, h := range hits {
		ref := st.Ix.Ref(h.Instance)
		if strings.HasPrefix(h.Instance, "game:") {
			ref = "game"
		}
		root, rel := sourceRoot(h)
		if k := ref + "\x00" + root; k != groupKey || group == nil {
			groupKey, fileKey = k, ""
			group = lst.Addf("%s  %s", ref, root)
		}
		if rel != fileKey || file == nil {
			fileKey = rel
			file = group.Add(rel)
			if len(h.Shared) > 1 {
				copies := make([]string, 0, len(h.Shared))
				for _, id := range h.Shared {
					copies = append(copies, modLabel(st.Ix, id))
				}
				file.KV("same code in", strings.Join(copies, ", "))
			}
		}
		t := h.Text
		if len(t) > 140 {
			t = t[:137] + "..."
		}
		file.Addf("%d  %s", h.Line, t)
	}
}

// sourceRoot splits a hit's file into the decompiled project's folder and the file's path in
// it (File is <dll>/<path in project>).
func sourceRoot(h app.SourceHit) (string, string) {
	_, inProject, ok := strings.Cut(filepath.ToSlash(h.File), "/")
	path := filepath.ToSlash(h.Path)
	if !ok || !strings.HasSuffix(strings.ToLower(path), strings.ToLower("/"+inProject)) {
		return filepath.Dir(h.Path), filepath.Base(h.Path)
	}
	return filepath.FromSlash(path[:len(path)-len(inProject)-1]), inProject
}
