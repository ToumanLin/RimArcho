package analyze

import (
	"bytes"
	"fmt"
	"os"
	"regexp"
	"sort"
	"strings"

	"github.com/ToumanLin/RimArcho/internal/content"
	"github.com/ToumanLin/RimArcho/internal/finding"
	"github.com/ToumanLin/RimArcho/internal/xdoc"
)

// Finding is the shared problem type.
type Finding = finding.Finding

// Patch results.
const (
	ResultOK      = "ok"
	ResultFailed  = "failed"
	ResultUnknown = "unknown" // mod-defined operation class, or too slow to evaluate: not simulated
)

// No-match reasons (05 §4.4), plus node-absent: the def exists but the path inside it does not.
const (
	ReasonTargetInactive   = "target-inactive"
	ReasonTargetMissing    = "target-missing"
	ReasonTargetLater      = "target-later"
	ReasonWrongVersion     = "wrong-version-route"
	ReasonFolderInactive   = "folder-inactive" // only in a conditional load folder that does not load
	ReasonStaleName        = "stale-name"
	ReasonUnguarded        = "unguarded-optional"
	ReasonNodeAbsent       = "node-absent"
	ReasonUnclassified     = "unclassified"
	ReasonRuntimeException = "exception"
)

// ReasonGuarded marks an operation that succeeded but touched its defs only from inside a
// guard (FindMod, MayRequire, Conditional, a conditional load folder): without the guarded
// Mod it does not run, so it does not fail either. It is not a failure reason; the app's
// quick check after a list edit skips such operations (05 §4.4 "Between checks").
const ReasonGuarded = "guarded"

// PatchFact is one top-level PatchOperation and its simulated outcome (05 §2).
type PatchFact struct {
	Instance string   `json:"-"`
	Seq      int      `json:"seq"`
	File     string   `json:"file"`
	Line     int      `json:"line"`
	Class    string   `json:"class"`
	XPath    string   `json:"xpath,omitempty"`
	Desc     string   `json:"desc"` // the game's ToString, as in Player.log
	Result   string   `json:"result"`
	Hits     int      `json:"hits"`
	Reasons  []string `json:"reasons,omitempty"`
	Detail   string   `json:"detail,omitempty"`
	Targets  []string `json:"targets,omitempty"` // "ThingDef/Gun_A" of touched defs
	// Leaf is the innermost failed operation's XPath.
	Leaf string `json:"leaf,omitempty"`
}

type defLoc struct {
	mod  *Mod
	fact DefFact
}

// knowledge indexes the Def facts of every installed mod, for no-match reasons. The
// enabled Mods' are indexed at once; the disabled Mods' only when a reason needs them
// (a failed operation's target that no enabled Mod defines), as the check may still be
// reading them (inactive, 05 §3).
type knowledge struct {
	mods      []*Mod
	byDefName map[string][]defLoc // defName → active definers
	byName    map[string][]defLoc // Name attribute → active definers
	byPkg     map[string][]*Mod
	byName2   map[string][]*Mod // display name → mods

	inactive    func() map[string][]DefFact // the disabled Mods' facts, waiting for them
	offDefName  map[string][]defLoc         // as byDefName for inactive Mods, once loaded
	offName     map[string][]defLoc
	inactiveSet bool
	// owned: the enabled Mods' Def names by instance, built on similar's first call (#34)
	owned map[string]*ownedNames
}

// ownedNames are one Mod's Def names (byDefName) and Name attributes (byName), each by
// Def type and all together ("*"), in no particular order; a name may repeat.
type ownedNames struct{ defName, name map[string][]string }

func newKnowledge(mods []*Mod, defs map[string][]DefFact, inactive func() map[string][]DefFact) *knowledge {
	k := &knowledge{mods: mods, byDefName: map[string][]defLoc{}, byName: map[string][]defLoc{}, byPkg: map[string][]*Mod{}, byName2: map[string][]*Mod{}, inactive: inactive}
	for _, m := range mods {
		k.byPkg[m.Pkg] = append(k.byPkg[m.Pkg], m)
		k.byName2[m.Name] = append(k.byName2[m.Name], m)
		if m.Pos > 0 {
			indexDefs(m, defs[m.Instance], k.byDefName, k.byName)
		}
	}
	return k
}

func indexDefs(m *Mod, fs []DefFact, byDefName, byName map[string][]defLoc) {
	for _, f := range fs {
		if f.DefName != "" {
			byDefName[f.DefName] = append(byDefName[f.DefName], defLoc{m, f})
		}
		if f.Name != "" {
			byName[f.Name] = append(byName[f.Name], defLoc{m, f})
		}
	}
}

// loadInactive indexes the disabled Mods' facts, in the Mods' order, the first time.
func (k *knowledge) loadInactive() {
	if k.inactiveSet {
		return
	}
	k.inactiveSet = true
	k.offDefName, k.offName = map[string][]defLoc{}, map[string][]defLoc{}
	var defs map[string][]DefFact
	if k.inactive != nil {
		defs = k.inactive()
	}
	for _, m := range k.mods {
		if m.Pos == 0 {
			indexDefs(m, defs[m.Instance], k.offDefName, k.offName)
		}
	}
}

type target struct {
	typ  string // element name or "*"
	key  string
	attr bool // @Name
}

func (t target) String() string {
	if t.attr {
		return t.typ + "@" + t.key
	}
	return t.typ + "/" + t.key
}

var (
	targetRe  = regexp.MustCompile(`Defs/([A-Za-z_][\w.\-]*|\*)\s*\[([^\]]*)\]`)
	keyRe     = regexp.MustCompile(`(defName|@Name)\s*=\s*(?:"([^"]*)"|'([^']*)')`)
	defNameRe = regexp.MustCompile(`defName\s*=\s*(?:"([^"]*)"|'([^']*)')`)
)

// targets extracts the defs an XPath addresses, e.g. Defs/ThingDef[defName="A" or defName="B"].
func targets(xp string) []target {
	var out []target
	for _, m := range targetRe.FindAllStringSubmatch(xp, -1) {
		for _, k := range keyRe.FindAllStringSubmatch(m[2], -1) {
			out = append(out, target{typ: m[1], key: k[2] + k[3], attr: k[1] == "@Name"})
		}
	}
	if len(out) == 0 {
		// //ThingDef[defName="X"] and similar.
		for _, k := range defNameRe.FindAllStringSubmatch(xp, -1) {
			out = append(out, target{typ: "*", key: k[1] + k[2]})
		}
	}
	return out
}

// definers are the Mods that define t: the active ones, or when there is none, the
// inactive ones (who else defines it then decides nothing in reasons).
func (k *knowledge) definers(t target) []defLoc {
	pick := func(byDefName, byName map[string][]defLoc) []defLoc {
		src := byDefName[t.key]
		if t.attr {
			src = byName[t.key]
		}
		var out []defLoc
		for _, l := range src {
			if t.typ == "*" || l.fact.Type == t.typ {
				out = append(out, l)
			}
		}
		return out
	}
	if out := pick(k.byDefName, k.byName); len(out) > 0 {
		return out
	}
	k.loadInactive()
	return pick(k.offDefName, k.offName)
}

func (s *sim) facts(tops []*topOp, k *knowledge) []*PatchFact {
	out := make([]*PatchFact, 0, len(tops))
	for _, t := range tops {
		f := &PatchFact{Instance: t.mod.Instance, Seq: t.seq, File: t.file, Line: t.op.Line, Class: t.op.Class,
			XPath: t.op.XPath, Desc: t.op.String()}
		hits := 0
		t.op.walk(func(o *Op) { hits += o.hits })
		f.Hits = hits
		f.Targets = sortedKeys(s.targets[t])
		switch {
		case t.slow:
			f.Result = ResultUnknown
			f.Detail = "not simulated: evaluating " + t.slowXPath + " went past the step budget (05 §5.2)"
		case !t.op.Known:
			f.Result = ResultUnknown
		case t.ok:
			f.Result = ResultOK
			if len(f.Targets) > 0 && !s.openTouch[t] {
				f.Reasons = []string{ReasonGuarded}
			}
		default:
			f.Result = ResultFailed
			leaf := t.op.failedLeaf()
			f.Leaf = leaf.XPath
			f.Reasons, f.Detail = s.reasons(t, leaf, k, tops)
		}
		out = append(out, f)
	}
	return out
}

// reasons classifies a failed operation (05 §4.4).
func (s *sim) reasons(t *topOp, leaf *Op, k *knowledge, tops []*topOp) ([]string, string) {
	var rs, details []string
	add := func(r, d string) {
		for _, x := range rs {
			if x == r {
				return
			}
		}
		rs = append(rs, r)
		if d != "" {
			details = append(details, d)
		}
	}
	if leaf.err {
		add(ReasonRuntimeException, "the operation threw (tree edit on an attribute node, missing <value>, or an invalid XPath)")
		return rs, strings.Join(details, "; ")
	}
	if leaf.XPath == "" {
		if len(rs) == 0 {
			add(ReasonUnclassified, "")
		}
		return rs, strings.Join(details, "; ")
	}
	g := s.guards[leaf]
	if mr, _ := topMayRequire(t.op); mr != "" {
		details = append(details, "MayRequire on a top-level Operation is ignored by the game ("+mr+")")
	}
	// Created later by another mod's patch?
	if nodes := s.evalAtEnd(leaf.XPath); len(nodes) > 0 {
		by := map[string]bool{}
		for _, n := range nodes {
			if o := s.creator(tops, n.N); o != nil && o.mod.Pos > t.mod.Pos {
				by[finding.Inst(o.mod.Instance)] = true
			}
		}
		d := "matches once later patches have run"
		if len(by) > 0 {
			d += ": created by " + strings.Join(sortedKeys(by), ", ")
		}
		add(ReasonTargetLater, d)
		return rs, strings.Join(details, "; ")
	}
	tgs := targets(leaf.XPath)
	if len(tgs) == 0 {
		if len(rs) == 0 {
			add(ReasonUnclassified, "no def name in the XPath")
		}
		return rs, strings.Join(details, "; ")
	}
	deps := map[string]bool{}
	for _, d := range t.mod.Decl.DependenciesFor(s.mmOf()) {
		deps[strings.ToLower(d.PackageID)] = true
	}
	for _, tg := range tgs {
		defs := k.definers(tg)
		var activeDef, inactiveDef []defLoc
		for _, l := range defs {
			if l.mod.Pos > 0 {
				activeDef = append(activeDef, l)
			} else {
				inactiveDef = append(inactiveDef, l)
			}
		}
		switch {
		case len(activeDef) > 0:
			l := activeDef[0]
			add(ReasonNodeAbsent, fmt.Sprintf("%s is defined by %s (%s:%d) but the rest of the path is not there", tg, finding.Inst(l.mod.Instance), l.fact.File, l.fact.Line))
		case len(inactiveDef) > 0:
			var who []string
			hard := false
			for _, l := range inactiveDef {
				who = append(who, finding.Inst(l.mod.Instance))
				hard = hard || deps[l.mod.Pkg]
			}
			add(ReasonTargetInactive, fmt.Sprintf("%s is defined by %s, which is not active", tg, strings.Join(uniq(who), ", ")))
			if !g.any() && !hard {
				add(ReasonUnguarded, "the patch is not wrapped in PatchOperationFindMod, a Conditional or a MayRequire list item")
			}
		default:
			if where, needs := s.inactiveFolder(t.mod, tg, k, g, deps); where != "" {
				d := fmt.Sprintf("%s is only in %s, which loads only when %s", tg, where, needs)
				add(ReasonFolderInactive, d)
				continue
			}
			if where := s.otherVersion(t.mod, tg, k, g, deps); where != "" {
				add(ReasonWrongVersion, fmt.Sprintf("%s exists on disk but not in the effective content: %s", tg, where))
				continue
			}
			owners := s.intendedOwners(g, deps, k)
			var activeOwners []*Mod
			for _, m := range owners {
				if m.Pos > 0 {
					activeOwners = append(activeOwners, m)
				}
			}
			if len(activeOwners) > 0 {
				c := similar(tg, activeOwners, k)
				d := fmt.Sprintf("%s does not exist in %s", tg, modTokens(activeOwners))
				if len(c) > 0 {
					d += "; similar: " + strings.Join(c, ", ")
				}
				add(ReasonStaleName, d)
				continue
			}
			add(ReasonTargetMissing, fmt.Sprintf("no installed mod defines %s", tg))
		}
	}
	return rs, strings.Join(details, "; ")
}

func (s *sim) mmOf() string { return s.mm }

func topMayRequire(o *Op) (string, bool) {
	if o.mayReq != "" {
		return o.mayReq, true
	}
	if o.mayReqAny != "" {
		return o.mayReqAny, true
	}
	return "", false
}

// intendedOwners are the mods a patch evidently targets: FindMod names, MayRequire
// packages, and hard dependencies (by package ID).
func (s *sim) intendedOwners(g guard, deps map[string]bool, k *knowledge) []*Mod {
	seen := map[*Mod]bool{}
	var out []*Mod
	addAll := func(ms []*Mod) {
		for _, m := range ms {
			if !seen[m] {
				seen[m] = true
				out = append(out, m)
			}
		}
	}
	for _, n := range g.findMods {
		addAll(k.byName2[n])
	}
	for _, p := range g.mayReq {
		addAll(k.byPkg[p])
	}
	for _, p := range g.folder {
		addAll(k.byPkg[p])
	}
	for _, p := range sortedKeys(deps) { // in a fixed order: the evidence lists them
		if !strings.HasPrefix(p, "brrainz.harmony") && !strings.HasPrefix(p, "ludeon.") {
			addAll(k.byPkg[p])
		}
	}
	return out
}

// otherVersion searches the non-effective Defs of the patching mod and the mods it
// targets for the def (wrong-version-route).
func (s *sim) otherVersion(m *Mod, tg target, k *knowledge, g guard, deps map[string]bool) string {
	cands := append([]*Mod{m}, s.intendedOwners(g, deps, k)...)
	needle := []byte(">" + tg.key + "<")
	if tg.attr {
		needle = []byte(`Name="` + tg.key + `"`)
	}
	for _, c := range cands {
		for _, a := range s.otherDefs(c) {
			b, err := s.readOnce(a.Path)
			if err == nil && bytes.Contains(b, needle) {
				return finding.Inst(c.Instance) + " " + a.Rel
			}
		}
	}
	return ""
}

// inactiveFolder searches the conditional load folders of this game version that do not
// load (LoadFolders IfModActive …) of the patching mod and the mods it targets for the def
// (folder-inactive): where it is, and the condition, naming installed Mods by token so the
// item can offer to enable them. A def there is not another version's: enabling that Mod
// makes the patch work (VM 2026-11-23: Progression: Storage's Reel patches and Reel's VE
// Props folder read "only in another game version's files").
func (s *sim) inactiveFolder(m *Mod, tg target, k *knowledge, g guard, deps map[string]bool) (where, needs string) {
	needle := []byte(">" + tg.key + "<")
	if tg.attr {
		needle = []byte(`Name="` + tg.key + `"`)
	}
	for _, c := range append([]*Mod{m}, s.intendedOwners(g, deps, k)...) {
		for _, sk := range s.skippedOf[c.Instance] {
			for _, a := range s.folderDefs(c, sk.Folder) {
				b, err := s.readOnce(a.Path)
				if err != nil || !bytes.Contains(b, needle) {
					continue
				}
				return finding.Inst(c.Instance) + " " + a.Rel, s.condWords(sk, k)
			}
		}
	}
	return "", ""
}

// condWords: "@{x} is active", "@{x} and @{y} are active", "pkg:a or @{b} is active", or
// "@{z} is not active"; an installed Mod by its token, else by package ID.
func (s *sim) condWords(sk content.Skipped, k *knowledge) string {
	name := func(p string) string {
		if ms := k.byPkg[p]; len(ms) > 0 {
			return finding.Inst(ms[0].Instance)
		}
		return "pkg:" + p
	}
	var off []string
	for _, p := range sk.Needs {
		if !s.activePkg[p] {
			off = append(off, name(p))
		}
	}
	if len(off) > 0 {
		sep, verb := " or ", " is active"
		if sk.All {
			sep = " and "
			if len(off) > 1 {
				verb = " are active"
			}
		}
		return strings.Join(off, sep) + verb
	}
	var on []string
	for _, p := range sk.Not {
		if s.activePkg[p] {
			on = append(on, name(p))
		}
	}
	return strings.Join(on, " and ") + " is not active"
}

func (s *sim) folders(m *Mod) []string { return s.folderOf[m.Instance] }

// creator is the top-level operation whose run allocated node n, or nil. The document only
// grows and the operations run one after another, so their [allocFrom, allocTo) ranges do
// not overlap: one binary search instead of a pass over every operation per node (#34).
func (s *sim) creator(tops []*topOp, n int32) *topOp {
	if s.allocs == nil {
		s.allocs = make([]*topOp, 0, len(tops))
		for _, o := range tops {
			if o.allocTo > o.allocFrom {
				s.allocs = append(s.allocs, o)
			}
		}
		sort.Slice(s.allocs, func(i, j int) bool { return s.allocs[i].allocFrom < s.allocs[j].allocFrom })
	}
	i := sort.Search(len(s.allocs), func(i int) bool { return s.allocs[i].allocTo > n })
	if i < len(s.allocs) && s.allocs[i].allocFrom <= n {
		return s.allocs[i]
	}
	return nil
}

// otherDefs is content.OtherXML of the Mod's Defs, listed once per run: each failed target
// searched the whole folder again (#34, a list of hundreds of failed targets in Mods that
// depend on a few large frameworks).
func (s *sim) otherDefs(m *Mod) []content.Asset {
	if as, ok := s.otherXML[m.Instance]; ok {
		return as
	}
	if s.otherXML == nil {
		s.otherXML = map[string][]content.Asset{}
	}
	as := content.OtherXML(m.Dir, s.folders(m), "Defs")
	s.packs.list(m, as)
	s.otherXML[m.Instance] = as
	return as
}

// folderDefs is content.Assets of one conditional folder's Defs, listed once per run
// (inactiveFolder; #34).
func (s *sim) folderDefs(m *Mod, folder string) []content.Asset {
	k := [2]string{m.Instance, folder}
	if as, ok := s.skippedXML[k]; ok {
		return as
	}
	if s.skippedXML == nil {
		s.skippedXML = map[[2]string][]content.Asset{}
	}
	as := content.Assets(m.Dir, []string{folder}, "Defs")
	s.packs.list(m, as)
	s.skippedXML[k] = as
	return as
}

// ownedBy is the index similar reads: every enabled Mod's Def names by owner.
func (k *knowledge) ownedBy(inst string) *ownedNames {
	if k.owned == nil {
		k.owned = map[string]*ownedNames{}
		add := func(src map[string][]defLoc, pick func(*ownedNames) map[string][]string) {
			for name, locs := range src {
				for _, l := range locs {
					o := k.owned[l.mod.Instance]
					if o == nil {
						o = &ownedNames{defName: map[string][]string{}, name: map[string][]string{}}
						k.owned[l.mod.Instance] = o
					}
					m := pick(o)
					m[l.fact.Type] = append(m[l.fact.Type], name)
					m["*"] = append(m["*"], name)
				}
			}
		}
		add(k.byDefName, func(o *ownedNames) map[string][]string { return o.defName })
		add(k.byName, func(o *ownedNames) map[string][]string { return o.name })
	}
	return k.owned[inst]
}

func similar(tg target, owners []*Mod, k *knowledge) []string {
	type cand struct {
		name string
		d    int
	}
	// Only three suggestions are displayed. Insert in order instead of
	// sorting every candidate in a large family of near-identical names.
	var best [3]cand
	cs := best[:0]
	seen := map[string]bool{}
	limit := max(3, len(tg.key)/3)
	key := strings.ToLower(tg.key)
	// Only the owners' names: a name any owner defines with the target's type (each once).
	// The result is sorted by distance and name, so the order of this walk does not matter.
	for _, m := range owners {
		o := k.ownedBy(m.Instance)
		if o == nil {
			continue
		}
		src := o.defName
		if tg.attr {
			src = o.name
		}
		for _, name := range src[tg.typ] {
			if seen[name] || abs(len(name)-len(tg.key)) > limit {
				continue
			}
			seen[name] = true
			if d := editDistance(strings.ToLower(name), key); d <= limit {
				pos := 0
				for pos < len(cs) && (cs[pos].d < d || cs[pos].d == d && cs[pos].name < name) {
					pos++
				}
				if pos < cap(cs) {
					if len(cs) < cap(cs) {
						cs = cs[:len(cs)+1]
					}
					copy(cs[pos+1:], cs[pos:])
					cs[pos] = cand{name, d}
				}
			}
		}
	}
	var out []string
	for i := 0; i < len(cs) && i < 3; i++ {
		out = append(out, cs[i].name)
	}
	return out
}

func abs(x int) int {
	if x < 0 {
		return -x
	}
	return x
}

// Work only on the differing middle of two names. Def families often
// share long prefixes and suffixes. Keep a single row for the shorter side.
func editDistance(a, b string) int {
	ra, rb := []rune(a), []rune(b)
	for len(ra) > 0 && len(rb) > 0 && ra[0] == rb[0] {
		ra, rb = ra[1:], rb[1:]
	}
	for len(ra) > 0 && len(rb) > 0 && ra[len(ra)-1] == rb[len(rb)-1] {
		ra, rb = ra[:len(ra)-1], rb[:len(rb)-1]
	}
	if len(ra) < len(rb) {
		ra, rb = rb, ra
	}
	if len(rb) == 0 {
		return len(ra)
	}
	var small [64]int
	row := small[:]
	if len(rb) >= len(row) {
		row = make([]int, len(rb)+1)
	}
	row = row[:len(rb)+1]
	for j := range row {
		row[j] = j
	}
	for i, x := range ra {
		diag := row[0]
		row[0] = i + 1
		for j, y := range rb {
			cost := 0
			if x != y {
				cost = 1
			}
			diag, row[j+1] = row[j+1], min(row[j]+1, row[j+1]+1, diag+cost)
		}
	}
	return row[len(rb)]
}

func uniq(l []string) []string {
	seen := map[string]bool{}
	var out []string
	for _, s := range l {
		if !seen[s] {
			seen[s] = true
			out = append(out, s)
		}
	}
	return out
}

func modTokens(ms []*Mod) string {
	var l []string
	for _, m := range ms {
		l = append(l, finding.Inst(m.Instance))
	}
	return strings.Join(uniq(l), ", ")
}

// ---- findings ----

func defFindings(active []*Mod, defs map[string][]DefFact, isActive func(string) bool) []*Finding {
	var out []*Finding
	type loc struct {
		m *Mod
		f DefFact
	}
	byDef := map[string][]loc{}
	byName := map[string][]loc{}
	names := map[string]bool{}
	var order []string
	for _, m := range active {
		for _, f := range defs[m.Instance] {
			if !f.Loaded(isActive) {
				continue
			}
			if f.DefName != "" && !f.Abstract {
				k := f.Type + "/" + f.DefName
				if byDef[k] == nil {
					order = append(order, k)
				}
				byDef[k] = append(byDef[k], loc{m, f})
			}
			if f.Name != "" {
				byName[f.Name] = append(byName[f.Name], loc{m, f})
				names[f.Name] = true
			}
		}
	}
	distinct := func(ls []loc) int {
		seen := map[*Mod]bool{}
		for _, l := range ls {
			seen[l.m] = true
		}
		return len(seen)
	}
	ev := func(l loc, note string) finding.Evidence {
		return finding.Evidence{Source: finding.Declared, Ref: finding.Inst(l.m.Instance), Text: fmt.Sprintf("%s:%d%s", l.f.File, l.f.Line, note)}
	}
	for _, k := range order {
		ls := byDef[k]
		if distinct(ls) < 2 {
			continue
		}
		win := ls[len(ls)-1]
		f := &Finding{Code: "def.override", Severity: finding.Info, Layer: "def", Key: k, Confidence: finding.Certain,
			Subjects: []string{finding.Inst(win.m.Instance), "def:" + k},
			Claim:    fmt.Sprintf("def:%s is defined by %d mods; %s loads last and wins", k, distinct(ls), finding.Inst(win.m.Instance))}
		for i, l := range ls {
			note := ""
			if i == len(ls)-1 {
				note = "  ← effective"
			}
			f.Evidence = append(f.Evidence, ev(l, note))
			if i < len(ls)-1 && l.m != win.m {
				f.Subjects = append(f.Subjects, finding.Inst(l.m.Instance))
			}
		}
		f.Suggestions = []string{"archo def " + k}
		out = append(out, f)
	}
	var nameKeys []string
	for n := range byName {
		nameKeys = append(nameKeys, n)
	}
	sort.Strings(nameKeys)
	for _, n := range nameKeys {
		ls := byName[n]
		if distinct(ls) < 2 {
			continue
		}
		win := ls[len(ls)-1]
		f := &Finding{Code: "def.abstract-collision", Severity: finding.Warning, Layer: "def", Key: n, Confidence: finding.Certain,
			Subjects: []string{finding.Inst(win.m.Instance)},
			Claim:    fmt.Sprintf("Name=%q is defined by %d mods; children inherit from %s, which loads last", n, distinct(ls), finding.Inst(win.m.Instance))}
		for _, l := range ls {
			f.Evidence = append(f.Evidence, ev(l, ""))
			if l.m != win.m {
				f.Subjects = append(f.Subjects, finding.Inst(l.m.Instance))
			}
		}
		out = append(out, f)
	}
	return out
}

// parentFindings checks ParentName against the patched document: patches run before
// inheritance is resolved, and mods do add Name attributes to existing defs.
func (s *sim) parentFindings(origin map[int32]defLoc, tops []*topOp, isActive func(string) bool) []*Finding {
	d := s.doc
	loaded := func(t int32) bool {
		mr, _ := d.Attr(t, "MayRequire")
		mra, _ := d.Attr(t, "MayRequireAnyOf")
		return mayRequireOK(mr, mra, isActive)
	}
	names := map[string]bool{}
	for t := d.FirstChild(s.root); t != xdoc.None; t = d.Next(t) {
		if d.Kind(t) == xdoc.KindElement && loaded(t) {
			if n, ok := d.Attr(t, "Name"); ok {
				names[n] = true
			}
		}
	}
	// A mod-defined operation is counted as successful (patch.unknown-op). When one that
	// ran names the missing parent in its own XML, it most likely adds that Name
	// (Chimera Creation's PatchOperationAddNameOrReplaceAllUses does): no error.
	custom := map[string]bool{}
	for _, top := range tops {
		top.op.walk(func(o *Op) {
			if !o.Known && o.ran && o.valDoc != nil {
				texts(o.valDoc, o.node, custom)
			}
		})
	}
	var out []*Finding
	for t := d.FirstChild(s.root); t != xdoc.None; t = d.Next(t) {
		if d.Kind(t) != xdoc.KindElement || !loaded(t) {
			continue
		}
		parent, ok := d.Attr(t, "ParentName")
		if !ok || names[parent] || custom[parent] {
			continue
		}
		id := ""
		if c := d.Child(t, "defName"); c != xdoc.None {
			id = strings.TrimSpace(d.InnerText(c))
		} else if n, ok := d.Attr(t, "Name"); ok {
			id = "@" + n
		}
		typ := d.Name(t)
		f := &Finding{Code: "def.parent-missing", Severity: finding.Error, Layer: "def", Confidence: finding.Likely,
			Key:   typ + "/" + id + "<" + parent,
			Claim: fmt.Sprintf("%s %s inherits ParentName=%q, which no loaded def has as its Name (after patches)", typ, id, parent)}
		if o, ok := origin[t]; ok {
			f.Subjects = []string{finding.Inst(o.mod.Instance)}
			f.Evidence = []finding.Evidence{{Source: finding.Declared, Ref: finding.Inst(o.mod.Instance), Text: fmt.Sprintf("%s:%d", o.fact.File, o.fact.Line)}}
		} else if o := s.creator(tops, t); o != nil {
			f.Subjects = []string{finding.Inst(o.mod.Instance)}
			f.Evidence = []finding.Evidence{{Source: finding.Inferred, Ref: finding.Inst(o.mod.Instance), Text: fmt.Sprintf("added by the patch at %s:%d", o.file, o.op.Line)}}
		}
		if len(f.Subjects) == 0 {
			continue
		}
		f.Suggestions = []string{"archo def " + typ + "@" + parent}
		out = append(out, f)
	}
	return out
}

// texts adds the trimmed text of every text node under n.
func texts(d *xdoc.Doc, n int32, out map[string]bool) {
	for c := d.FirstChild(n); c != xdoc.None; c = d.Next(c) {
		switch d.Kind(c) {
		case xdoc.KindText:
			if v := strings.TrimSpace(d.Text(c)); v != "" {
				out[v] = true
			}
		case xdoc.KindElement:
			texts(d, c, out)
		}
	}
}

func (s *sim) findings(tops []*topOp, facts []*PatchFact) []*Finding {
	var out []*Finding
	unknown := map[*Mod]map[string]int{}
	var umods []*Mod
	slow := map[*Mod][]*topOp{}
	var smods []*Mod
	for i, t := range tops {
		p := facts[i]
		switch p.Result {
		case ResultUnknown:
			if t.slow {
				if slow[t.mod] == nil {
					smods = append(smods, t.mod)
				}
				slow[t.mod] = append(slow[t.mod], t)
				continue
			}
			if unknown[t.mod] == nil {
				unknown[t.mod] = map[string]int{}
				umods = append(umods, t.mod)
			}
			unknown[t.mod][t.op.Class]++
		case ResultFailed:
			f := &Finding{Code: "patch.no-match", Severity: finding.Warning, Layer: "patch", Confidence: finding.Likely,
				Key:      fmt.Sprintf("%s|%s", p.File, p.Desc),
				Subjects: []string{finding.Inst(t.mod.Instance)},
				Claim:    fmt.Sprintf("%s:%d %s matched nothing (%s)", p.File, p.Line, shortDesc(p), strings.Join(p.Reasons, ", "))}
			for _, r := range p.Reasons {
				f.Evidence = append(f.Evidence, finding.Evidence{Source: finding.Inferred, Text: "reason " + r})
			}
			if p.Detail != "" {
				f.Evidence = append(f.Evidence, finding.Evidence{Source: finding.Inferred, Text: p.Detail})
			}
			for _, r := range p.Reasons {
				from := ""
				switch r {
				case ReasonTargetInactive:
					from = p.Detail
				case ReasonFolderInactive:
					// the Mods to enable, after the folder's place; none when another Mod
					// being active keeps the folder off
					if _, cond, ok := strings.Cut(p.Detail, "which loads only when "); ok && !strings.HasSuffix(cond, " is not active") {
						from = cond
					}
				}
				if from != "" {
					for _, tok := range regexp.MustCompile(`@\{[a-z0-9]+\}`).FindAllString(from, -1) {
						f.Subjects = append(f.Subjects, tok)
						f.Suggestions = append(f.Suggestions, "archo enable "+tok)
					}
				}
			}
			f.Suggestions = append(f.Suggestions, fmt.Sprintf("archo patches --mod %s", finding.Inst(t.mod.Instance)))
			out = append(out, f)
		}
	}
	for _, m := range umods {
		var cls []string
		n := 0
		for c, k := range unknown[m] {
			cls = append(cls, fmt.Sprintf("%s ×%d", c, k))
			n += k
		}
		sort.Strings(cls)
		out = append(out, &Finding{Code: "patch.unknown-op", Severity: finding.Info, Layer: "patch", Confidence: finding.Possible,
			Key: "unknown", Subjects: []string{finding.Inst(m.Instance)},
			Claim:    fmt.Sprintf("%d operations use mod-defined classes that cannot be simulated · effect unknown", n),
			Evidence: []finding.Evidence{{Source: finding.Inferred, Text: strings.Join(cls, ", ")}}})
	}
	for _, m := range smods {
		f := &Finding{Code: "patch.too-slow", Severity: finding.Info, Layer: "patch", Confidence: finding.Possible,
			Key: "too-slow", Subjects: []string{finding.Inst(m.Instance)},
			Claim: fmt.Sprintf("%d operations not simulated: their XPath takes too long on this list · effect unknown", len(slow[m]))}
		for k, t := range slow[m] {
			if k == 10 {
				f.Evidence = append(f.Evidence, finding.Evidence{Source: finding.Inferred, Text: fmt.Sprintf("… %d more", len(slow[m])-k)})
				break
			}
			f.Evidence = append(f.Evidence, finding.Evidence{Source: finding.Declared, Ref: finding.Inst(m.Instance),
				Text: fmt.Sprintf("%s:%d %s", t.file, t.op.Line, t.slowXPath)})
		}
		out = append(out, f)
	}
	var keys []string
	for k, ms := range s.contests {
		if len(ms) > 1 {
			keys = append(keys, k)
		}
	}
	sort.Strings(keys)
	for _, k := range keys {
		ms := s.contests[k]
		var mods []*Mod
		for m := range ms {
			mods = append(mods, m)
		}
		sort.Slice(mods, func(i, j int) bool { return mods[i].Pos < mods[j].Pos })
		f := &Finding{Code: "patch.contested", Severity: finding.Info, Layer: "patch", Confidence: finding.Certain, Key: k,
			Claim: fmt.Sprintf("%d mods replace or remove %s; %s runs last", len(mods), k, finding.Inst(mods[len(mods)-1].Instance))}
		for i := len(mods) - 1; i >= 0; i-- {
			f.Subjects = append(f.Subjects, finding.Inst(mods[i].Instance))
		}
		for _, m := range mods {
			for _, t := range ms[m] {
				f.Evidence = append(f.Evidence, finding.Evidence{Source: finding.Declared, Ref: finding.Inst(m.Instance),
					Text: fmt.Sprintf("%s:%d %s", t.file, t.op.Line, t.op.Class)})
			}
		}
		out = append(out, f)
	}
	return out
}

func shortDesc(p *PatchFact) string {
	d := p.Desc
	if len(d) > 160 {
		d = d[:157] + "..."
	}
	return d
}

var _ = xdoc.None

// readFile reads the files readOnce keeps (tests count the reads).
var readFile = os.ReadFile

// readOnceCap bounds the bytes readOnce keeps for a run.
const readOnceCap = 64 << 20

// readOnce reads a file of another version or an inactive folder for the not-found reasons
// (otherVersion, inactiveFolder), at most once per run while the kept files stay under
// readOnceCap: failed operations often name the same Mods, whose files were read again for
// each (18 §2: 1,485 reads of 828 files on a 720-Mod list, single-threaded on a cold disk).
// The enabled Mods' come from their packs once a check has read them (Input.Files).
func (s *sim) readOnce(path string) ([]byte, error) {
	if b, ok := s.read[path]; ok {
		return b, nil
	}
	b, packed := s.packs.get(path)
	var err error
	if !packed {
		if b, err = readFile(path); err == nil {
			s.packs.keep(path, b)
		}
	}
	if err == nil && s.readBytes+len(b) <= readOnceCap {
		if s.read == nil {
			s.read = map[string][]byte{}
		}
		s.read[path] = b
		s.readBytes += len(b)
	}
	return b, err
}
