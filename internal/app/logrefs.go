package app

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"
	"sync"

	"github.com/ToumanLin/RimArcho/internal/content"
	"github.com/ToumanLin/RimArcho/internal/dotnet"
	"github.com/ToumanLin/RimArcho/internal/finding"
	"github.com/ToumanLin/RimArcho/internal/logs"
	"github.com/ToumanLin/RimArcho/internal/store"
)

// refQuery is a name the log reports missing, looked up in the enabled mods' own files: the
// effective Defs and Patches XML (element text, and for defs a ThingDefCountClass element name)
// and, with dll, the string literals of their assemblies (code that asks for it by name).
type refQuery struct {
	lc    *LogCluster
	def   string   // short def type of a missing def; "" for a texture
	names []string // the name and its alternatives (a Graphic_Multi base path)
	dll   bool
	// code: the name was asked for at run time (DefDatabase.GetNamed), so only a string
	// literal in an assembly can be the source; XML that lists the name is only mentioned
	// (log corpus: vanilla biome names in animal and plant XML).
	code bool
	// field: an XML error names an element and value ("XML error: <F>V</F> doesn't correspond
	// to any field"); the files holding exactly <F>V</F> are looked for.
	field string
	// ctx: the root element of the message's Context ("Context: <LayoutRoomDef>…" →
	// LayoutRoomDef). A file without it cannot hold the failing node: the same <F>V</F> in a
	// GeneDef file is another def type (G6: selectionWeight in GeneDefs for a LayoutRoomDef).
	ctx string
	// class: a type name the log reports missing and nothing installed defines; matched as
	// element text (<thingClass>NS.T</thingClass>) and as a Class="NS.T" attribute.
	class bool
	// over: what is found explains the error better than who met it: a source that does not have
	// the name is only mentioned.
	over bool
	// lost: types and members the runtime did not find; the assemblies that refer to one are
	// looked for (logapi.go). Such a query has no names.
	lost []lostRef
}

// wantAsmRe is Mono naming the assembly a type should have been in: 1 the type, 2 the assembly.
var wantAsmRe = regexp.MustCompile(`expected class '([^']+)' in assembly '([^',]+)`)

// ctxRootRe is the first element of a field error's Context.
var ctxRootRe = regexp.MustCompile(`Context: <([A-Za-z_][\w.]*)`)

// referrerQuery is the lookup a cluster needs, if any.
func referrerQuery(lc *LogCluster) *refQuery {
	msg := lc.First.Message
	if ts := slices.Concat(lc.missingTypes, lc.offTypes); len(ts) > 0 {
		return &refQuery{lc: lc, names: ts, class: true}
	}
	switch lc.Class {
	case logs.ClassXrefMissing:
		typ, name, ok := xrefName(msg)
		if !ok || strings.HasPrefix(msg, "Could not load reference") {
			// A save's reference: the save names the def, not a mod's files (log corpus: text
			// matches here were guesses).
			return nil
		}
		code := strings.HasPrefix(msg, "Failed to find ")
		return &refQuery{lc: lc, def: typ[strings.LastIndexByte(typ, '.')+1:], names: []string{name}, dll: code, code: code}
	case logs.ClassTexture:
		p := texturePath(msg)
		if p == "" {
			return nil
		}
		names := []string{p}
		if m := multiRe.FindStringSubmatch(p); m != nil {
			names = append(names, m[1]) // Graphic_Multi: the XML names the base path
		}
		// Apparel: the game adds the body type of who wears it (…/Shirt_Thin) to the path in the XML.
		if i := strings.LastIndexByte(p, '_'); i > strings.LastIndexByte(p, '/')+1 && slices.ContainsFunc(lc.First.Frames, func(fr logs.Frame) bool {
			return strings.Contains(fr.Method, "TryGetGraphicApparel") || strings.Contains(fr.Text, "ApparelGraphicRecordGetter")
		}) {
			names = append(names, p[:i])
		}
		return &refQuery{lc: lc, names: names, dll: true}
	case logs.ClassXMLLoad:
		if m := fieldErrRe.FindStringSubmatch(msg); m != nil && m[2] != "" {
			q := &refQuery{lc: lc, field: m[1], names: []string{m[2]}}
			if c := ctxRootRe.FindStringSubmatch(msg); c != nil {
				q.ctx = c[1]
			}
			return q
		}
	}
	return nil
}

func (cx *attrCtx) enabledMods() []*store.Mod {
	var mods []*store.Mod
	for _, e := range cx.st.List {
		if m := cx.st.Ix.ByID[e.Instance]; m != nil && !cx.official(m.ID) {
			mods = append(mods, m)
		}
	}
	return mods
}

// assemblyPaths are the effective DLLs of an analysed instance, known libraries left out.
func (cx *attrCtx) assemblyPaths(m *store.Mod) []string {
	asms, _ := cx.a.Store.Assemblies(m.ID)
	var out []string
	for _, as := range asms {
		if !as.Skipped {
			out = append(out, filepath.Join(cx.st.Ix.ModDir(m), filepath.FromSlash(as.File)))
		}
	}
	return out
}

var defNameTag = []byte("defName")

// xmlRefs calls hit for each element's text (<a>TEXT</a>, trimmed) and each attribute-less
// start tag (<TEXT>1</TEXT>, elem true), with the byte offset. <defName> text is the def's own
// name, not a reference, and comments are skipped.
func xmlRefs(b []byte, hit func(tag, s []byte, elem bool, off int)) {
	for i := 0; i < len(b); i++ {
		if b[i] != '<' {
			continue
		}
		if bytes.HasPrefix(b[i:], []byte("<!--")) {
			k := bytes.Index(b[i:], []byte("-->"))
			if k < 0 {
				return
			}
			i += k + 2
			continue
		}
		j := i + 1
		if j < len(b) && (b[j] == '/' || b[j] == '!' || b[j] == '?') {
			continue
		}
		for j < len(b) && b[j] != '>' && b[j] != '/' && b[j] != ' ' && b[j] != '\t' && b[j] != '\r' && b[j] != '\n' {
			j++
		}
		name := b[i+1 : j]
		k := bytes.IndexByte(b[j:], '>')
		if k < 0 {
			return
		}
		k += j
		if b[k-1] == '/' { // <a/> or <a x="y"/>
			i = k
			continue
		}
		if j == k {
			hit(nil, name, true, i)
		}
		end := bytes.IndexByte(b[k+1:], '<')
		if end < 0 {
			return
		}
		if text := bytes.TrimSpace(b[k+1 : k+1+end]); len(text) > 0 && len(text) < 256 && !bytes.Equal(name, defNameTag) {
			hit(name, text, false, k+1)
		}
		i = k
	}
}

// referrers finds which enabled mods' files ask for each missing name (B2), reading every file
// once. Core and the DLCs are not searched: their files are full of names that are tags, enum
// values or defs of another type (log corpus), and a text match never makes them a source.
func (cx *attrCtx) referrers(qs []*refQuery) {
	mods := cx.enabledMods()
	if err := cx.a.Store.LoadDecls(mods); err != nil {
		return
	}
	ix := newRefIndexes(qs)
	hits := scanRefJobs(cx.refJobs(qs, mods, len(ix.lit) > 0 || len(ix.lost) > 0), ix)
	sort.Slice(hits, func(i, j int) bool {
		a, b := hits[i], hits[j]
		if a.q != b.q {
			return a.q < b.q
		}
		if pa, pb := cx.st.Position(a.inst), cx.st.Position(b.inst); pa != pb {
			return pa < pb
		}
		if a.file != b.file {
			return a.file < b.file
		}
		return a.line < b.line
	})
	cx.yieldReferrers(qs, hits)
}

// refIndexes are the names of a set of queries, by how a file can mention them.
type refIndexes struct {
	qs    []*refQuery
	text  map[string][]int // element text → queries
	elem  map[string][]int // element name → queries (defs only)
	lit   map[string][]int // assembly string literal → queries
	paths []int            // texture queries: a literal can also be the start of the path
	class map[string][]int // Class="…" attribute value → queries
	field map[string][]int // element name + "\x00" + text → queries
	lost  []int            // queries for the users of a lost type or member
}

// newRefIndexes indexes the names of qs.
func newRefIndexes(qs []*refQuery) *refIndexes {
	ix := &refIndexes{qs: qs, text: map[string][]int{}, elem: map[string][]int{}, lit: map[string][]int{}, class: map[string][]int{}, field: map[string][]int{}}
	for i, q := range qs {
		if len(q.lost) > 0 {
			ix.lost = append(ix.lost, i)
			continue
		}
		for _, n := range q.names {
			if q.field != "" {
				ix.field[q.field+"\x00"+n] = append(ix.field[q.field+"\x00"+n], i)
				continue
			}
			ix.text[n] = append(ix.text[n], i)
			if q.class {
				ix.class[n] = append(ix.class[n], i)
			}
			if q.def != "" {
				ix.elem[n] = append(ix.elem[n], i)
			}
			if q.dll {
				ix.lit[n] = append(ix.lit[n], i)
			}
		}
		if q.dll && !q.code && q.def == "" && q.field == "" && !q.class {
			ix.paths = append(ix.paths, i)
		}
	}
	return ix
}

// refJob is one file to search: a Defs or Patches XML file, or an assembly (dll).
type refJob struct {
	m    *store.Mod
	path string
	rel  string
	dll  bool
}

// refJobs lists the files of mods to search. The reference index names the XML files that
// can mention each name; only those are read (06 §5). Without it every effective
// Defs/Patches file is read. Assemblies are read when a query is for a literal (dlls).
func (cx *attrCtx) refJobs(qs []*refQuery, mods []*store.Mod, dlls bool) []refJob {
	active := map[string]bool{}
	for _, e := range cx.st.List {
		if m := cx.st.Ix.ByID[e.Instance]; m != nil {
			active[strings.TrimSuffix(strings.ToLower(m.PackageID), "_steam")] = true
		}
	}
	var jobs []refJob
	x, err := cx.a.RefIndex(cx.st)
	if errors.Is(err, ErrRefIndexBuilding) {
		cx.refErr = err
		return nil
	}
	if x != nil {
		read := map[int]bool{}
		for _, q := range qs {
			for _, n := range q.names {
				for _, f := range x.filesWith(n) {
					read[f] = true
				}
			}
		}
		byID := map[string]*store.Mod{}
		for _, m := range mods {
			byID[m.ID] = m
		}
		idx := make([]int, 0, len(read))
		for f := range read {
			idx = append(idx, f)
		}
		sort.Ints(idx)
		for _, f := range idx {
			if m := byID[x.files[f].Inst]; m != nil {
				jobs = append(jobs, refJob{m, x.files[f].Path, x.files[f].Rel, false})
			}
		}
	}
	for _, m := range mods {
		dir := cx.st.Ix.ModDir(m)
		if x == nil {
			r := content.Resolve(dir, m.Decl().LoadFolders, cx.st.GameMM(), func(p string) bool { return active[strings.TrimSuffix(strings.ToLower(p), "_steam")] })
			for _, sub := range []string{"Defs", "Patches"} {
				for _, as := range content.Assets(dir, r.Folders, sub) {
					jobs = append(jobs, refJob{m, as.Path, as.Rel, false})
				}
			}
		}
		if dlls {
			for _, p := range cx.assemblyPaths(m) {
				rel, _ := filepath.Rel(dir, p)
				jobs = append(jobs, refJob{m, p, filepath.ToSlash(rel), true})
			}
		}
	}
	return jobs
}

// refHit is the first place a file mentions a query's name.
type refHit struct {
	q    int
	inst string
	file string
	line int    // 0: an assembly's string literal
	name string // the name or alternative that matched
}

// scanRefJobs searches the files of jobs with eight workers and returns their hits.
func scanRefJobs(jobs []refJob, ix *refIndexes) []refHit {
	var mu sync.Mutex
	var hits []refHit
	var wg sync.WaitGroup
	next := make(chan refJob)
	for w := 0; w < 8; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := range next {
				first := map[int]refHit{}
				if j.dll {
					ix.scanAssembly(j, first)
				} else {
					ix.scanXML(j, first)
				}
				if len(first) > 0 {
					mu.Lock()
					for _, h := range first {
						hits = append(hits, h)
					}
					mu.Unlock()
				}
			}
		}()
	}
	for _, j := range jobs {
		next <- j
	}
	close(next)
	wg.Wait()
	return hits
}

// scanAssembly records in first the queries an assembly's string literals name.
func (ix *refIndexes) scanAssembly(j refJob, first map[int]refHit) {
	a, err := dotnet.Open(j.path)
	if err != nil {
		return
	}
	var refs []dotnet.APIRef
	for _, q := range ix.lost {
		for _, l := range ix.qs[q].lost {
			if !l.namedIn(a) {
				continue
			}
			if refs == nil {
				refs = a.APIRefs()
			}
			if l.usedBy(refs) {
				first[q] = refHit{q, j.m.ID, j.rel, 0, l.String()}
				break
			}
		}
	}
	if len(ix.lit) == 0 {
		return
	}
	for _, s := range a.UserStrings() {
		for _, q := range ix.lit[s] {
			first[q] = refHit{q, j.m.ID, j.rel, 0, s}
		}
		// Code that builds the path: "OdysseyPatch/OutfitStands/OutfitStand_" + defName
		// (MCP eval h2). Only a literal shaped like a path prefix counts.
		if len(ix.paths) > 0 && pathPrefix(s) {
			for _, q := range ix.paths {
				if _, ok := first[q]; ok {
					continue
				}
				for _, n := range ix.qs[q].names {
					if strings.HasPrefix(n, s) && n != s {
						first[q] = refHit{q, j.m.ID, j.rel, 0, s}
						break
					}
				}
			}
		}
	}
}

// scanXML records in first the queries an XML file's element texts, element names, fields
// and Class attributes name.
func (ix *refIndexes) scanXML(j refJob, first map[int]refHit) {
	b, err := os.ReadFile(j.path)
	if err != nil {
		return
	}
	xmlRefs(b, func(tag, s []byte, isElem bool, off int) {
		idx := ix.text[string(s)]
		if isElem {
			idx = ix.elem[string(s)]
		} else if len(ix.field) > 0 {
			for _, q := range ix.field[string(tag)+"\x00"+string(s)] {
				if c := ix.qs[q].ctx; c == "" || bytes.Contains(b, []byte("<"+c)) || bytes.Contains(b, []byte(c+"[")) || bytes.Contains(b, []byte("/"+c)) {
					idx = append(idx[:len(idx):len(idx)], q)
				}
			}
		}
		for _, q := range idx {
			if _, ok := first[q]; !ok {
				first[q] = refHit{q, j.m.ID, j.rel, bytes.Count(b[:off], []byte{'\n'}) + 1, string(s)}
			}
		}
	})
	if len(ix.class) > 0 {
		classAttrs(b, func(v []byte, off int) {
			for _, q := range ix.class[string(v)] {
				if _, ok := first[q]; !ok {
					first[q] = refHit{q, j.m.ID, j.rel, bytes.Count(b[:off], []byte{'\n'}) + 1, string(v)}
				}
			}
		})
	}
}

// selfDefiners finds, per def query, the mods that define the missing def themselves, with
// where. A mod that defines the missing def itself and refers to it is not an ordinary
// referrer: the game did not have its definition (log corpus: the current version of the
// mod often defines what the player's version lacked).
func (cx *attrCtx) selfDefiners(qs []*refQuery) []map[string]string {
	defines := make([]map[string]string, len(qs))
	for i, q := range qs {
		if q.def == "" {
			continue
		}
		defines[i] = map[string]string{}
		ds, _ := cx.defsNamed(q.names[0], false)
		for _, d := range ds {
			if d.Type == q.def || strings.HasSuffix(d.Type, "."+q.def) {
				defines[i][d.Instance] = fmt.Sprintf("%s:%d", d.File, d.Line)
			}
		}
	}
	return defines
}

// beforeReferrers applies the rules that decide who is the source before the plain text matches do,
// and says which queries have one.
func (cx *attrCtx) beforeReferrers(qs []*refQuery, hits []refHit, refs, selfs []map[string]bool) []bool {
	patched := make([]map[string]bool, len(qs)) // the Mods whose Patches file names the missing def
	for _, h := range hits {
		if qs[h.q].def != "" && h.line > 0 && patchesFile(h.file) {
			if patched[h.q] == nil {
				patched[h.q] = map[string]bool{}
			}
			patched[h.q][h.inst] = true
		}
	}
	hadSource := make([]bool, len(qs))
	for i, q := range qs {
		if len(q.lost) > 0 {
			cx.lostUsers(q.lc, hits, i)
			continue
		}
		cx.graphicBuilders(q, refs[i])
		if q.over && len(refs[i]) > 0 && len(refs[i]) <= 3 {
			for _, at := range q.lc.Attr {
				if at.Role == RoleSource && !refs[i][at.Instance] {
					cx.demote(q.lc, at.Instance, "only meets the def whose "+q.field+" is null", true)
				}
			}
		}
		cx.innocentWanters(q, refs[i], selfs[i], patched[i])
		cx.classWanter(q)
		hadSource[i] = hasSource(q.lc)
	}
	return hadSource
}

// yieldReferrers adds the mods of the sorted hits to their queries' clusters and ranks them.
func (cx *attrCtx) yieldReferrers(qs []*refQuery, hits []refHit) {
	defines := cx.selfDefiners(qs)
	refs := make([]map[string]bool, len(qs))
	selfs := make([]map[string]bool, len(qs))
	for _, h := range hits {
		set := &refs[h.q]
		if _, ok := defines[h.q][h.inst]; ok {
			set = &selfs[h.q]
		} else if qs[h.q].code && h.line > 0 {
			continue
		}
		if *set == nil {
			*set = map[string]bool{}
		}
		(*set)[h.inst] = true
	}
	touch := cx.fileTouchers(qs, hits, refs)
	hadSource := cx.beforeReferrers(qs, hits, refs, selfs)
	// A text match is weak evidence: when many mods match, or another rule already found the
	// source, the matches are only mentioned.
	for _, h := range hits {
		q := qs[h.q]
		if len(q.lost) > 0 {
			continue
		}
		where := fmt.Sprintf("at %s:%d", h.file, h.line)
		if h.line == 0 {
			where = "in its code (" + h.file + " string literal)"
		}
		name := h.name
		at, self := defines[h.q][h.inst]
		if q.code && h.line > 0 && !(self && len(refs[h.q]) == 0) {
			q.lc.add(h.inst, RoleMentioned, fmt.Sprintf("references %s %s (XML; the failed lookup was made by code)", name, where))
			continue
		}
		if self {
			if len(refs[h.q]) > 0 {
				continue
			}
			role := RoleSource
			if len(selfs[h.q]) > 3 || hadSource[h.q] {
				role = RoleMentioned
			}
			q.lc.add(h.inst, role, fmt.Sprintf("references %s %s and defines it itself (%s), but the game did not have that definition", name, where, at))
			continue
		}
		role := RoleSource
		if n := len(refs[h.q]); hadSource[h.q] || touch[h.q] == nil && n > 3 || touch[h.q] != nil && (len(touch[h.q]) > 3 || !touch[h.q][h.inst]) {
			role = RoleMentioned
		}
		if q.field != "" {
			q.lc.add(h.inst, role, fmt.Sprintf("has <%s>%s</%s> %s", q.field, name, q.field, where))
			continue
		}
		if q.class {
			// Nothing installed defines the class: a typo or a wrong namespace in this XML, or
			// a framework that is not installed (06 §2).
			why := "which no installed mod defines"
			if slices.Contains(q.lc.offTypes, name) {
				why = "which only a Mod that is not enabled defines"
			}
			q.lc.add(h.inst, role, fmt.Sprintf("names class %s %s, %s", name, where, why))
			continue
		}
		if h.line == 0 && !slices.Contains(q.names, name) {
			q.lc.add(h.inst, role, fmt.Sprintf("builds the path from %q + … %s", name, where))
			continue
		}
		q.lc.add(h.inst, role, fmt.Sprintf("references %s %s", name, where))
	}
	for i, q := range qs {
		if q.class && len(refs[i]) == 0 && !hadSource[i] {
			cx.namespaceOwner(q.lc)
		}
		if len(refs[i]) == 0 && len(selfs[i]) > 0 {
			q.lc.Details = append(q.lc.Details, "the mod that refers to it also defines it now: the player's version likely lacked the definition (update the mod), or a MayRequire or load-folder condition skipped it")
		}
		cx.rank(q.lc)
	}
}

// wanterEv starts the evidence of a Mod that defines the def a missing reference is for.
const wanterEv = "defines "

// graphicBuilders: the game reports a missing texture where the graphic is built, and whoever
// draws or measures the thing first builds it: a loading screen, an ammo Mod that reads every
// sprite, an apparel framework. The Mod whose files name the path is at fault, so when one to
// three do, a source that rests on stack frames alone is only the caller (06 §3).
func (cx *attrCtx) graphicBuilders(q *refQuery, refs map[string]bool) {
	if q.lc.Class != logs.ClassTexture || len(refs) == 0 || len(refs) > 3 {
		return
	}
	for _, at := range q.lc.Attr {
		if at.Role == RoleSource && !refs[at.Instance] {
			cx.demote(q.lc, at.Instance, "only builds the graphic: another Mod's files name the missing texture", false)
		}
	}
}

// classWanter: "found to give to C C" is an object of the class C inside some def; the game does not
// say which def. When C is a Mod's own class and that Mod is no framework, its own XML or
// patches made the object: that Mod is the source, and a Mod whose files only name the missing def
// (often the one that had it and renamed it) is not (06 §3).
func (cx *attrCtx) classWanter(q *refQuery) {
	m := objWanterRe.FindStringSubmatch(q.lc.First.Message)
	if m == nil || m[1] != m[2] || logs.GameNamespace(m[1]) || q.def == "" || hasSource(q.lc) {
		return
	}
	ids := cx.ran(m[1])
	if len(ids) != 1 || cx.st.Position(ids[0]) == 0 || cx.builtOn(ids[0]) {
		return
	}
	cx.yieldFirst(q.lc, ids[0], RoleSource, "the reference is held by its class "+m[1]+", which no other Mod uses")
}

// objWanterRe is a reference held by an object that is no def: its class, twice.
var objWanterRe = regexp.MustCompile(`found to give to ([\w.+]+) ([\w.+]+)`)

// builtOn reports that other Mods fill this one's classes: an enabled Mod names it as a dependency,
// or at least three Mods do that are switched off. So many show a framework, and Mods that use a
// framework do not always say so; one add-on that is off had no part in this game.
func (cx *attrCtx) builtOn(id string) bool {
	built, ok := cx.builtMemo[id]
	if !ok {
		built = cx.framework(cx.st.Ix.ByID[id])
		if cx.builtMemo == nil {
			cx.builtMemo = map[string]bool{}
		}
		cx.builtMemo[id] = built
	}
	return built
}

func (cx *attrCtx) framework(m *store.Mod) bool {
	if m == nil {
		return true
	}
	pkg := strings.TrimSuffix(strings.ToLower(m.PackageID), "_steam")
	named, err := cx.a.Store.SnapshotsNaming(pkg)
	if err != nil {
		return true
	}
	mods := slices.DeleteFunc(slices.Clone(cx.st.Ix.Mods), func(o *store.Mod) bool { return !named[o.SnapID] })
	if cx.a.Store.LoadDecls(mods) != nil {
		return true
	}
	off := map[string]bool{} // by package ID: copies of one Mod count once
	for _, o := range mods {
		d := o.Decl()
		if !slices.ContainsFunc(append(toDeps(d.Dependencies), toDepsAll(d.DependenciesByVersion)...), func(dep scanDep) bool {
			return strings.TrimSuffix(strings.ToLower(dep.pkg), "_steam") == pkg
		}) {
			continue
		}
		if cx.st.Position(o.ID) > 0 {
			return true
		}
		off[strings.ToLower(o.PackageID)] = true
	}
	return len(off) >= 3
}

// innocentWanters: "No T named X found to give to W": W's Mod is the source because its def
// holds the reference. When none of its files names X and another Mod's patch that changes W
// does, the patch put X into W, and the patching Mod is the source (06 §3).
func (cx *attrCtx) innocentWanters(q *refQuery, refs, selfs, patched map[string]bool) {
	w := wanterRe.FindStringSubmatch(q.lc.First.Message)
	if w == nil || q.def == "" || q.code {
		return
	}
	for id := range patched {
		if !cx.patches().byName[w[2]][id] {
			delete(patched, id)
		}
	}
	if len(patched) == 0 || len(patched) > 3 {
		return
	}
	for _, at := range q.lc.Attr {
		if at.Role != RoleSource || refs[at.Instance] || selfs[at.Instance] || patched[at.Instance] || len(at.Evidence) != 1 || !strings.HasPrefix(at.Evidence[0], wanterEv) {
			continue
		}
		at.Role = RoleMentioned
		at.Evidence = append(at.Evidence, "none of its own files names "+q.names[0]+": another Mod's patch does")
		for id := range patched {
			q.lc.add(id, RoleSource, "its patch names "+q.names[0])
		}
	}
}

// patchesFile reports a file of a Patches folder.
func patchesFile(rel string) bool {
	return strings.Contains("/"+strings.ToLower(filepath.ToSlash(rel)), "/patches/")
}

// fileTouchers narrows down the Mods whose XML names a class the game did not find while it read
// def file F: a Mod that uses the same class on defs of its own did not break F. Per query, the
// Mods that ship a file F with the class or patch a def of F; nil when that is not known, or
// when only one Mod names the class (06 §2).
func (cx *attrCtx) fileTouchers(qs []*refQuery, hits []refHit, refs []map[string]bool) []map[string]bool {
	out := make([]map[string]bool, len(qs))
	patched := map[string]map[string]bool{} // Mod → the defs its patches touch
	asks := func(i int) string {            // the file query i is about, when that can narrow it down
		m := defFileExcRe.FindStringSubmatch(qs[i].lc.First.Message)
		if !qs[i].class || len(refs[i]) < 2 || m == nil || cx.run == nil {
			return ""
		}
		return m[1]
	}
	var files []string
	for i := range qs {
		if f := asks(i); f != "" {
			files = append(files, f)
		}
	}
	cx.loadFileDefs(files)
	for i := range qs {
		file := asks(i)
		if file == "" {
			continue
		}
		ds := cx.fileDefs[file]
		touch := map[string]bool{}
		for _, h := range hits {
			if h.q == i && strings.EqualFold(path.Base(filepath.ToSlash(h.file)), file) {
				touch[h.inst] = true
			}
		}
		for inst := range refs[i] {
			if patched[inst] == nil {
				patched[inst] = map[string]bool{}
				pf, _ := cx.a.Store.PatchFacts(cx.run.ID, store.PatchFilter{Instance: inst})
				for _, p := range pf {
					for _, t := range p.Targets {
						patched[inst][t] = true
					}
				}
			}
			for _, d := range ds {
				if patched[inst][d.Type+"/"+d.DefName] {
					touch[inst] = true
				}
			}
		}
		if len(touch) > 0 {
			out[i] = touch
		}
	}
	return out
}

// namespaceOwner names the Mod whose own assembly should hold a missing type that no installed
// Mod defines and no enabled Mod's XML names: the enabled Mod that loads an assembly named
// after the type's namespace (06 §2). Its files and its DLL are of different versions: the
// player's copy still names a type that the DLL lost, or does not have yet.
func (cx *attrCtx) namespaceOwner(lc *LogCluster) {
	// "expected class 'T' in assembly 'A'": the caller was built against A. An add-on often
	// shares its main Mod's namespace, so a Mod that does not load A is not the one.
	want := map[string]string{}
	for _, m := range wantAsmRe.FindAllStringSubmatch(lc.First.Message+"\n"+strings.Join(lc.First.Extra, "\n"), -1) {
		want[m[1]] = m[2]
	}
	for _, t := range lc.missingTypes {
		ids, via := cx.typeOwners(t)
		if len(ids) != 1 || want[t] != "" && !slices.Contains(cx.assemblyOwners(want[t]), ids[0]) {
			continue
		}
		lc.add(ids[0], RoleSource, "the missing type "+t+" is in this Mod's own namespace ("+via+"), but the assembly does not have it")
	}
}

// rank orders a cluster's candidates by role and sets its confidence after a late rule.
func (cx *attrCtx) rank(lc *LogCluster) {
	lc.order()
	if len(lc.Attr) > 0 && lc.Attr[0].Role == RoleSource && (lc.Confidence == finding.Possible || lc.Why == whyProviderOff) {
		lc.Confidence, lc.Why = finding.Likely, ""
	}
}

// textureProviders: an installed mod that ships a missing texture but is not enabled is a
// missing dependency (only for textures no enabled mod's files asked for).
func (cx *attrCtx) textureProviders(qs []*refQuery) {
	var need []*refQuery
	for _, q := range qs {
		if q.def == "" && q.field == "" && !q.class && len(q.lost) == 0 && (!hasSource(q.lc) || codeSource(q.lc)) {
			need = append(need, q)
		}
	}
	if len(need) == 0 {
		return
	}
	files, err := cx.a.Store.InstanceFiles(cx.st.Ix.Env.GameID, "%Textures/%")
	if err != nil {
		return
	}
	// Texture path (lower case, no extension) → instance → file.
	by := map[string]map[string]string{}
	for inst, rels := range files {
		for _, rel := range rels {
			r := filepath.ToSlash(rel)
			k := strings.LastIndex(strings.ToLower(r), "textures/")
			if k < 0 {
				continue
			}
			key := strings.ToLower(strings.TrimSuffix(r[k+len("textures/"):], path.Ext(r)))
			if by[key] == nil {
				by[key] = map[string]string{}
			}
			if _, ok := by[key][inst]; !ok {
				by[key][inst] = r
			}
		}
	}
	for _, q := range need {
		var ids []string
		owners := map[string]string{}
		for _, n := range q.names {
			for inst, rel := range by[strings.ToLower(n)] {
				if _, ok := owners[inst]; !ok {
					owners[inst] = rel
					ids = append(ids, inst)
				}
			}
		}
		sort.Strings(ids)
		if len(ids) == 0 && codeSource(q.lc) {
			// The mod's own code asks for art nobody ships (MCP eval h2: the Odyssey Patch's
			// outfit stand textures, in the log before and after the fix): a defect of that mod
			// that only affects drawing. Adding the files elsewhere hides it but fixes nothing.
			q.lc.Details = append(q.lc.Details, ownArtNote)
		}
		for _, inst := range ids {
			if cx.st.Ix.ByID[inst] == nil || cx.official(inst) {
				continue
			}
			if cx.st.Position(inst) == 0 {
				q.lc.add(inst, RoleDependency, fmt.Sprintf("ships %s but is not enabled", owners[inst]))
				q.lc.next("archo enable " + cx.st.Ix.Ref(inst))
			} else {
				q.lc.add(inst, RoleMentioned, fmt.Sprintf("ships %s and is enabled (a load folder the game does not use, or a newer version than the player's)", owners[inst]))
			}
		}
		cx.rank(q.lc)
	}
}

// ownArtNote marks a missing texture that only its source mod's code asks for.
const ownArtNote = "own art missing: the source mod's code asks for this texture and no installed mod ships it; a defect of that mod, rendering only (adding the file elsewhere hides it, it fixes nothing that loads)"

// renderingOnlyNote is on every missing-texture cluster that ownArtNote does not cover.
const renderingOnlyNote = "rendering only: the game draws a placeholder (or nothing) where this texture belongs; nothing stops loading or playing because of it, and it causes none of the other errors in this log"

// codeSource: the cluster's first candidate is a source by a string literal in its code.
func codeSource(lc *LogCluster) bool {
	if len(lc.Attr) == 0 || lc.Attr[0].Role != RoleSource {
		return false
	}
	for _, ev := range lc.Attr[0].Evidence {
		if strings.Contains(ev, " string literal)") {
			return true
		}
	}
	return false
}

// pathPrefix: a literal that can start a texture path built in code — it has a '/', ends in
// '/', '_' or '-' and is at least 8 characters long.
func pathPrefix(s string) bool {
	if len(s) < 8 || !strings.Contains(s, "/") {
		return false
	}
	switch s[len(s)-1] {
	case '/', '_', '-':
		return true
	}
	return false
}

// roUse is how a mod's code uses the ReflectionOnly APIs.
type roUse struct {
	resolver string // the DLL hooking AppDomain.ReflectionOnlyAssemblyResolve
	loader   string // the DLL calling Assembly.ReflectionOnlyLoad(From)
}

// reflectionOnly reads, once per log, which enabled mods' assemblies use the ReflectionOnly APIs.
func (cx *attrCtx) reflectionOnly() map[string]roUse {
	if cx.roMemo != nil {
		return cx.roMemo
	}
	cx.roMemo = map[string]roUse{}
	for _, m := range cx.enabledMods() {
		var u roUse
		for _, p := range cx.assemblyPaths(m) {
			a, err := dotnet.Open(p)
			if err != nil {
				continue
			}
			if u.resolver == "" && a.HasMemberRef("System.AppDomain", "add_ReflectionOnlyAssemblyResolve") {
				u.resolver = filepath.Base(p)
			}
			if u.loader == "" && (a.HasMemberRef("System.Reflection.Assembly", "ReflectionOnlyLoad") || a.HasMemberRef("System.Reflection.Assembly", "ReflectionOnlyLoadFrom")) {
				u.loader = filepath.Base(p)
			}
		}
		if u != (roUse{}) {
			cx.roMemo[m.ID] = u
		}
	}
	return cx.roMemo
}

// missingAssembly: "Cannot resolve dependency to assembly 'X' because it has not been preloaded.
// When using the ReflectionOnly APIs, …". No stack trace names the caller.
func (cx *attrCtx) missingAssembly(lc *LogCluster, name string) {
	lc.Details = append(lc.Details, "missing: assembly "+name)
	if gameAssembly(name) {
		// Log corpus: always UnityEngine.InputLegacyModule or System; 718 of 773 logs have a mod
		// that hooks reflection-only resolution enabled.
		lc.Details = append(lc.Details, name+" ships with the game (Unity/.NET), not with a mod: the line comes from code that resolves the dependencies of assemblies loaded reflection-only; usually harmless")
		ro := cx.reflectionOnly()
		var ids []string
		for id := range ro {
			ids = append(ids, id)
		}
		sort.Slice(ids, func(i, j int) bool { return cx.st.Position(ids[i]) < cx.st.Position(ids[j]) })
		for _, id := range ids {
			u := ro[id]
			if u.resolver != "" {
				lc.add(id, RoleSource, fmt.Sprintf("its code handles reflection-only assembly resolution (%s: AppDomain.ReflectionOnlyAssemblyResolve)", u.resolver))
			}
			if u.loader != "" {
				lc.add(id, RoleMentioned, fmt.Sprintf("its code loads assemblies reflection-only (%s: Assembly.ReflectionOnlyLoad)", u.loader))
			}
		}
		return
	}
	files, _ := cx.a.Store.InstanceFiles(cx.st.Ix.Env.GameID, "%"+name+".dll")
	var ids []string
	for id := range files {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	var prov []string
	for _, id := range ids {
		for _, rel := range files[id] {
			if !strings.EqualFold(path.Base(filepath.ToSlash(rel)), name+".dll") || cx.st.Ix.ByID[id] == nil {
				continue
			}
			if cx.st.Position(id) == 0 {
				lc.add(id, RoleDependency, fmt.Sprintf("ships %s but is not enabled", rel))
				lc.next("archo enable " + cx.st.Ix.Ref(id))
				prov = append(prov, cx.st.Ix.Ref(id)+" (not enabled)")
			} else {
				lc.add(id, RoleMentioned, fmt.Sprintf("ships %s and is enabled (a load folder the game does not use?)", rel))
				prov = append(prov, cx.st.Ix.Ref(id)+" (active)")
			}
			break
		}
	}
	if len(prov) == 0 {
		lc.Details = append(lc.Details, "providers: none among installed mods")
	} else {
		lc.Details = append(lc.Details, "providers: "+strings.Join(prov, ", "))
	}
}

// saveLoad explains save-load references. Only the holder of a dangling reference is
// attributable: the save names objects and think-tree keys, not the mods that made them.
func (cx *attrCtx) saveLoad(lc *LogCluster) {
	msg := lc.First.Message
	switch {
	case strings.HasPrefix(msg, "Could not resolve reference to object with loadID"):
		what := "an object"
		if m := loadIDRe.FindStringSubmatch(msg); m != nil {
			what = m[2] + " " + m[1]
		}
		lc.Details = append(lc.Details, "raised while loading a save: a saved object refers to "+what+", which the save no longer has (destroyed, or from a removed mod)")
		m := curParentRe.FindStringSubmatch(msg)
		if m == nil {
			return
		}
		t := m[1]
		if logs.GameNamespace(t) {
			lc.Details = append(lc.Details, "the reference is held by the game's own "+t+"; the game drops it (usually harmless)")
			return
		}
		found := false
		for _, id := range cx.types(t) {
			if cx.st.Position(id) > 0 && !cx.official(id) {
				lc.add(id, RoleSource, fmt.Sprintf("its type %s holds the reference (curParent): it saved a reference to %s and did not clear it", t, what))
				lc.next(fmt.Sprintf("archo source %s --type %s", cx.st.Ix.Ref(id), outerType(t)))
				found = true
			}
		}
		if na := cx.notAnalysed(); !found && na != "" {
			lc.Details = append(lc.Details, "the holder "+t+": owner unknown, "+na)
		} else if !found {
			lc.Details = append(lc.Details, "the holder "+t+" is in no enabled mod's code")
		}
	case strings.HasPrefix(msg, "Could not find think node with key"):
		lc.Details = append(lc.Details, "raised while loading a save: the save's think-tree node keys no longer match the think trees, because a mod that patches think trees (ThinkTreeDef) was added, removed or updated since the save; usually harmless, pawns start a new job")
	}
}
