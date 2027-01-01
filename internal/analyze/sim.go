package analyze

import (
	"errors"
	"github.com/ToumanLin/RimArcho/internal/content"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/antchfx/xpath"

	"github.com/ToumanLin/RimArcho/internal/xdoc"
)

type topOp struct {
	mod  *Mod
	file string
	seq  int
	op   *Op
	// folderReq: packages required by the conditional load folder the file is in.
	folderReq []string
	ok        bool
	err       bool
	// slow: an XPath evaluation of the operation went past the step budget (05 §5.2):
	// not simulated, its effect unknown; slowXPath is that expression.
	slow      bool
	slowXPath string

	allocFrom, allocTo int32 // node indices allocated by this operation

	// For the slow-check report: the time inside the operations nested in this one
	// (the rest is its own), how many operations ran in all, and the XPath whose single
	// evaluation took longest.
	innerDur  time.Duration
	ops       int
	worstDur  time.Duration
	worstExpr string
}

// guard is the protection an operation runs under.
type guard struct {
	findMods []string // inside FindMod(match)
	mayReq   []string // packageIds from MayRequire on a Sequence item
	cond     bool     // inside a Conditional
	folder   []string // packageIds of the conditional load folder (LoadFolders IfModActive)
	// always: inside an operation with <success>Always</success>, whose result the game
	// forces true: what it touches cannot make the top-level operation fail. Not a guard
	// for the failure reasons (any); only for ReasonGuarded (openTouch).
	always bool
}

func (g guard) any() bool {
	return len(g.findMods) > 0 || len(g.mayReq) > 0 || g.cond || len(g.folder) > 0
}

type sim struct {
	doc       *xdoc.Doc
	root      int32
	activePkg map[string]bool
	activeNm  map[string]bool
	cache     map[string]*xpath.Expr
	fast      map[string]*xdoc.Fast
	memo      map[string]memoEntry
	memoGen   uint64
	ix        *xdoc.Index
	evals     int
	// engineEvals: evaluations the XPath engine did; memoHits: answered from memo
	engineEvals, memoHits int
	// steps: nodes visited and navigator moves of every evaluation together
	steps int64
	plans map[string]*fastPlan
	// engineOnly sends every expression to the engine (tests); verify, if set, gets each
	// evaluation's result from both evaluators, and the simulation follows the engine's
	engineOnly bool
	verify     func(expr string, one bool, got, want []xdoc.Ref, gotErr, wantErr error)
	guards     map[*Op]guard
	// maxSteps overrides the evaluation budget (tests); 0 uses evalBudget.
	maxSteps int64

	mm        string
	folderOf  map[string][]string
	skippedOf map[string][]content.Skipped

	cur      *topOp
	depth    int                          // of apply inside the top-level operation
	contests map[string]map[*Mod][]*topOp // node key → mods that Replace/Remove it
	targets  map[*topOp]map[string]bool   // top-level defs touched
	// openTouch: the operation touched a def from outside any guard (ReasonGuarded)
	openTouch map[*topOp]bool

	// packs: the enabled Mods' packed files (Input.Files), readOnce's first source
	packs *filePacks
	// read: files readOnce kept, readBytes their size
	read      map[string][]byte
	readBytes int
	// otherXML: content.OtherXML of each instance, listed once per run (otherVersion; #34)
	otherXML map[string][]content.Asset
	// skippedXML: the Defs of an instance's conditional folder that does not load
	// (folderDefs), listed once per run
	skippedXML map[[2]string][]content.Asset
	// allocs: the operations that allocated nodes, by allocFrom (creator; built once)
	allocs []*topOp
}

var errRuntime = errors.New("runtime exception")

// errTooSlow: an XPath evaluation went past its step budget; the operation is not
// simulated (05 §5.2).
var errTooSlow = errors.New("xpath evaluation too slow")

// The step budget of one XPath evaluation (05 §5.2): navigator moves, so that a run gives
// the same result on every machine and priority. A walk of the whole document costs a few
// moves per node; expressions that the engine evaluates again for every candidate
// (`[last()]`, `position()`, `following::`, `count(//…)`, an absolute path inside a
// predicate) cost candidates × document and go past it on a large list.
const (
	EvalStepsMin     = 20_000_000
	EvalStepsPerNode = 10
)

// budget is the step budget of an evaluation on the document as it is now.
func (s *sim) budget() int64 {
	if s.maxSteps > 0 {
		return s.maxSteps
	}
	return max(EvalStepsMin, EvalStepsPerNode*int64(s.doc.Len()))
}

func newSim(doc *xdoc.Doc, root int32, active []*Mod, mm string, folders map[string][]string) *sim {
	s := &sim{doc: doc, root: root, mm: mm, folderOf: folders, activePkg: map[string]bool{}, activeNm: map[string]bool{},
		cache: map[string]*xpath.Expr{}, fast: map[string]*xdoc.Fast{}, plans: map[string]*fastPlan{}, memo: map[string]memoEntry{}, guards: map[*Op]guard{},
		contests: map[string]map[*Mod][]*topOp{}, targets: map[*topOp]map[string]bool{}, openTouch: map[*topOp]bool{}}
	for _, m := range active {
		s.activePkg[m.Pkg] = true
		s.activeNm[m.Name] = true
	}
	s.ix = doc.EnableIndex(root)
	s.verify, s.engineOnly, s.maxSteps = testVerify, testEngineOnly, testMaxSteps
	return s
}

func (s *sim) run(t *topOp) {
	s.cur = t
	t.allocFrom = int32(s.doc.Len())
	ok, err := s.apply(t.op, guard{folder: t.folderReq})
	if errors.Is(err, errTooSlow) {
		// not simulated: counted as successful, like a mod-defined class (patch.too-slow)
		t.slow, ok, err = true, true, nil
	}
	t.ok, t.err = ok && err == nil, err != nil
	t.allocTo = int32(s.doc.Len())
}

func (s *sim) apply(o *Op, g guard) (bool, error) {
	// the time of the operations directly inside the top-level one is its inner time
	if s.depth++; s.depth == 2 {
		t0 := time.Now()
		defer func() { s.cur.innerDur += time.Since(t0) }()
	}
	defer func() { s.depth-- }()
	s.cur.ops++
	o.ran = true
	if o.success == "Always" {
		g.always = true
	}
	s.guards[o] = g
	r, err := s.worker(o, g)
	if err != nil {
		o.err = err != errTooSlow
		return false, err
	}
	switch o.success {
	case "Always":
		r = true
	case "Never":
		r = false
	case "Invert":
		r = !r
	}
	o.result = r
	return r, nil
}

func (s *sim) compile(expr string) (*xpath.Expr, error) {
	if e, ok := s.cache[expr]; ok {
		if e == nil {
			return nil, errRuntime
		}
		return e, nil
	}
	e, err := xpath.Compile(expr)
	if err != nil {
		s.cache[expr] = nil
		return nil, errRuntime
	}
	s.cache[expr] = e
	return e, nil
}

func (s *sim) selectNodes(o *Op, one bool) ([]xdoc.Ref, error) {
	e, err := s.compile(o.XPath)
	if err != nil {
		return nil, err
	}
	s.evals++
	t0 := time.Now()
	out, err := s.eval(o.XPath, e, one)
	if d := time.Since(t0); d > s.cur.worstDur {
		s.cur.worstDur, s.cur.worstExpr = d, o.XPath
	}
	switch {
	case err == xdoc.ErrSteps:
		if s.cur != nil && s.cur.slowXPath == "" {
			s.cur.slowXPath = o.XPath
		}
		return nil, errTooSlow
	case err != nil:
		return nil, errRuntime
	}
	o.hits += len(out)
	if g := s.guards[o]; len(out) > 0 && !g.any() && !g.always {
		s.openTouch[s.cur] = true
	}
	s.noteTargets(out)
	return out, nil
}

// noteTargets records the top-level defs an operation touched (for `def` and `patches`).
func (s *sim) noteTargets(rs []xdoc.Ref) {
	if len(rs) == 0 {
		return
	}
	m := s.targets[s.cur]
	if m == nil {
		m = map[string]bool{}
		s.targets[s.cur] = m
	}
	for _, r := range rs {
		if len(m) >= 50 {
			return
		}
		if k := s.defKey(r.N); k != "" {
			m[k] = true
		}
	}
}

// topDef returns the top-level def containing node n (None if n is not under one).
func (s *sim) topDef(n int32) int32 {
	for n != xdoc.None {
		p := s.doc.Parent(n)
		if p == s.root {
			return n
		}
		n = p
	}
	return xdoc.None
}

// release lets go of what only evaluating expressions needs; the facts and findings, which
// the analysis's peak of memory falls in, read the document and its index.
func (s *sim) release() {
	s.cache, s.fast, s.memo, s.plans = map[string]*xpath.Expr{}, map[string]*xdoc.Fast{}, map[string]memoEntry{}, map[string]*fastPlan{}
}

// defKey is "Type/defName" (or "Type@Name") of the def containing n.
func (s *sim) defKey(n int32) string {
	t := s.topDef(n)
	if t == xdoc.None {
		return ""
	}
	if c := s.doc.Child(t, "defName"); c != xdoc.None {
		return s.doc.Name(t) + "/" + strings.TrimSpace(s.doc.InnerText(c))
	}
	if v, ok := s.doc.Attr(t, "Name"); ok {
		return s.doc.Name(t) + "@" + v
	}
	return ""
}

// nodeKey identifies a node by its def and element path, for patch.contested.
func (s *sim) nodeKey(n int32) string {
	var path []string
	t := n
	for t != xdoc.None && s.doc.Parent(t) != s.root {
		path = append(path, s.doc.Name(t))
		t = s.doc.Parent(t)
	}
	if t == xdoc.None {
		return ""
	}
	k := s.defKey(t)
	if k == "" {
		return ""
	}
	for i := len(path) - 1; i >= 0; i-- {
		k += "/" + path[i]
	}
	return k
}

func (s *sim) contest(nodes []xdoc.Ref) {
	for _, r := range nodes {
		k := s.nodeKey(r.N)
		if k == "" {
			continue
		}
		m := s.contests[k]
		if m == nil {
			m = map[*Mod][]*topOp{}
			s.contests[k] = m
		}
		l := m[s.cur.mod]
		if len(l) == 0 || l[len(l)-1] != s.cur {
			m[s.cur.mod] = append(l, s.cur)
		}
	}
}

func (s *sim) valueChildren(o *Op) []int32 {
	if o.value == xdoc.None {
		return nil
	}
	return o.valDoc.ChildNodes(o.value)
}

func (s *sim) clone(o *Op, k int32) int32 { return s.doc.Clone(o.valDoc, k) }

// worker applies one operation to the document and reports whether it succeeded, as the
// game's ApplyWorker does; nested operations run under g.
func (s *sim) worker(o *Op, g guard) (bool, error) {
	switch o.Class {
	case "PatchOperationAdd":
		return s.opAdd(o)
	case "PatchOperationInsert":
		return s.opInsert(o)
	case "PatchOperationReplace":
		return s.opReplace(o)
	case "PatchOperationRemove":
		return s.opRemove(o)
	case "PatchOperationAttributeAdd", "PatchOperationAttributeSet", "PatchOperationAttributeRemove":
		return s.opAttribute(o)
	case "PatchOperationSetName":
		return s.opSetName(o)
	case "PatchOperationAddModExtension":
		return s.opAddModExtension(o)
	case "PatchOperationTest":
		n, err := s.selectNodes(o, true)
		return len(n) > 0, err
	case "PatchOperationConditional":
		return s.opConditional(o, g)
	case "PatchOperationFindMod":
		return s.opFindMod(o, g)
	case "PatchOperationSequence":
		return s.opSequence(o, g)
	case "PatchOperation":
		return false, nil
	}
	// A mod-defined operation class cannot be simulated; assume it succeeds.
	return true, nil
}

// opAdd appends (or prepends) the value's children to every selected node.
func (s *sim) opAdd(o *Op) (bool, error) {
	d := s.doc
	if o.value == xdoc.None {
		return false, errRuntime
	}
	nodes, err := s.selectNodes(o, false)
	if err != nil {
		return false, err
	}
	kids := s.valueChildren(o)
	for _, n := range nodes {
		if n.IsAttr() {
			return false, errRuntime
		}
		if o.order == "Prepend" {
			for i := len(kids) - 1; i >= 0; i-- {
				d.PrependChild(n.N, s.clone(o, kids[i]))
			}
		} else {
			for _, k := range kids {
				d.AppendChild(n.N, s.clone(o, k))
			}
		}
	}
	return len(nodes) > 0, nil
}

// opInsert inserts the value's children before (or after) every selected node.
func (s *sim) opInsert(o *Op) (bool, error) {
	d := s.doc
	if o.value == xdoc.None {
		return false, errRuntime
	}
	nodes, err := s.selectNodes(o, false)
	if err != nil {
		return false, err
	}
	kids := s.valueChildren(o)
	for _, n := range nodes {
		if n.IsAttr() || d.Parent(n.N) == xdoc.None {
			return false, errRuntime
		}
		if o.order == "Append" {
			// InsertAfter(child, xmlNode) per child in order: later children end up first.
			for _, k := range kids {
				d.InsertAfter(n.N, s.clone(o, k))
			}
		} else {
			for i := len(kids) - 1; i >= 0; i-- {
				d.InsertBefore(n.N, s.clone(o, kids[i]))
			}
		}
		if d.Kind(n.N) == xdoc.KindText {
			d.Normalize(d.Parent(n.N))
		}
	}
	return len(nodes) > 0, nil
}

// opReplace puts the value's children in place of every selected node.
func (s *sim) opReplace(o *Op) (bool, error) {
	d := s.doc
	if o.value == xdoc.None {
		return false, errRuntime
	}
	nodes, err := s.selectNodes(o, false)
	if err != nil {
		return false, err
	}
	s.contest(nodes)
	kids := s.valueChildren(o)
	for _, n := range nodes {
		if n.IsAttr() || d.Parent(n.N) == xdoc.None {
			return false, errRuntime
		}
		for _, k := range kids {
			d.InsertBefore(n.N, s.clone(o, k))
		}
		d.Detach(n.N)
	}
	return len(nodes) > 0, nil
}

// opRemove detaches every selected node.
func (s *sim) opRemove(o *Op) (bool, error) {
	d := s.doc
	nodes, err := s.selectNodes(o, false)
	if err != nil {
		return false, err
	}
	s.contest(nodes)
	for _, n := range nodes {
		if n.IsAttr() || d.Parent(n.N) == xdoc.None {
			return false, errRuntime
		}
		d.Detach(n.N)
	}
	return len(nodes) > 0, nil
}

// opAttribute adds, sets or removes an attribute on every selected element.
func (s *sim) opAttribute(o *Op) (bool, error) {
	d := s.doc
	nodes, err := s.selectNodes(o, false)
	if err != nil {
		return false, err
	}
	res := false
	for _, n := range nodes {
		if n.IsAttr() || d.Kind(n.N) != xdoc.KindElement {
			if o.Class == "PatchOperationAttributeSet" {
				return false, errRuntime // Attributes is null on non-elements
			}
			continue
		}
		if s.changeAttribute(o, n.N) {
			res = true
		}
	}
	return res, nil
}

// changeAttribute applies an attribute operation to element n and reports whether it changed.
func (s *sim) changeAttribute(o *Op, n int32) bool {
	d := s.doc
	_, has := d.Attr(n, o.attribute)
	switch o.Class {
	case "PatchOperationAttributeAdd":
		if !has {
			d.SetAttr(n, o.attribute, o.attrValue)
			return true
		}
	case "PatchOperationAttributeSet":
		d.SetAttr(n, o.attribute, o.attrValue)
		return true
	case "PatchOperationAttributeRemove":
		if has {
			d.RemoveAttr(n, o.attribute)
			return true
		}
	}
	return false
}

// opSetName replaces every selected node by an element of the new name with its children.
func (s *sim) opSetName(o *Op) (bool, error) {
	d := s.doc
	nodes, err := s.selectNodes(o, false)
	if err != nil {
		return false, err
	}
	for _, n := range nodes {
		if n.IsAttr() || d.Parent(n.N) == xdoc.None {
			return false, errRuntime
		}
		nn := d.NewElement(o.name)
		for _, c := range d.ChildNodes(n.N) {
			d.AppendChild(nn, d.Clone(d, c))
		}
		d.InsertBefore(n.N, nn)
		d.Detach(n.N)
	}
	return len(nodes) > 0, nil
}

// opAddModExtension appends the value's children to each selected node's modExtensions,
// creating it when missing.
func (s *sim) opAddModExtension(o *Op) (bool, error) {
	d := s.doc
	if o.value == xdoc.None {
		return false, errRuntime
	}
	nodes, err := s.selectNodes(o, false)
	if err != nil {
		return false, err
	}
	kids := s.valueChildren(o)
	for _, n := range nodes {
		if n.IsAttr() {
			return false, errRuntime
		}
		ext := d.Child(n.N, "modExtensions")
		if ext == xdoc.None {
			ext = d.NewElement("modExtensions")
			d.AppendChild(n.N, ext)
		}
		for _, k := range kids {
			d.AppendChild(ext, s.clone(o, k))
		}
	}
	return len(nodes) > 0, nil
}

// opConditional runs match or nomatch, by whether the xpath selects anything, as guarded.
func (s *sim) opConditional(o *Op, g guard) (bool, error) {
	n, err := s.selectNodes(o, true)
	if err != nil {
		return false, err
	}
	cg := g
	cg.cond = true
	if len(n) > 0 {
		if o.match != nil {
			return s.apply(o.match, cg)
		}
	} else if o.nomatch != nil {
		return s.apply(o.nomatch, cg)
	}
	if o.match == nil {
		return o.nomatch != nil, nil
	}
	return true, nil
}

// opFindMod runs match when one of the named mods is active (guarded by them), else nomatch.
func (s *sim) opFindMod(o *Op, g guard) (bool, error) {
	found := false
	for _, m := range o.mods {
		if s.activeNm[m] {
			found = true
			break
		}
	}
	if found {
		if o.match != nil {
			mg := g
			mg.findMods = append(append([]string(nil), g.findMods...), o.mods...)
			return s.apply(o.match, mg)
		}
	} else if o.nomatch != nil {
		return s.apply(o.nomatch, g)
	}
	return true, nil
}

// opSequence runs the active list items in order and stops at the first that fails.
func (s *sim) opSequence(o *Op, g guard) (bool, error) {
	for _, c := range o.ops {
		if !s.listItemActive(c) {
			continue
		}
		cg := g
		if c.mayReq != "" || c.mayReqAny != "" {
			cg.mayReq = append(append([]string(nil), g.mayReq...), splitPkgs(c.mayReq+","+c.mayReqAny)...)
		}
		ok, err := s.apply(c, cg)
		if err != nil {
			return false, err
		}
		if !ok {
			o.lastFailed = c
			return false, nil
		}
	}
	return true, nil
}

func splitPkgs(s string) []string {
	var out []string
	for _, p := range strings.Split(s, ",") {
		if p = strings.TrimSuffix(strings.ToLower(strings.TrimSpace(p)), "_steam"); p != "" {
			out = append(out, p)
		}
	}
	return out
}

// listItemActive mirrors DirectXmlToObject.ListFromXml's MayRequire handling.
func (s *sim) listItemActive(o *Op) bool {
	if o.mayReq != "" {
		for _, id := range splitPkgs(o.mayReq) {
			if !s.activePkg[id] {
				return false
			}
		}
	}
	if o.mayReqAny != "" {
		for _, id := range splitPkgs(o.mayReqAny) {
			if s.activePkg[id] {
				return true
			}
		}
		return false
	}
	return true
}

// ---- evaluation ----

// memoEntry is an expression's result on the document as it is at sim.memoGen.
type memoEntry struct {
	out []xdoc.Ref
	err error
}

// fastOf returns expr compiled for the document's own evaluator, nil when it is outside
// the subset (05 §5.2).
func (s *sim) fastOf(expr string) *xdoc.Fast {
	f, ok := s.fast[expr]
	if !ok {
		f, _ = xdoc.CompileFast(expr)
		s.fast[expr] = f
	}
	return f
}

// eval selects expr's nodes on the document as it is now (one: at most the first). An
// expression of the subset runs on the document's own evaluator, any other on the XPath
// engine; a result is kept until the document next changes, so an expression that several
// operations evaluate in a row costs one evaluation.
func (s *sim) eval(expr string, e *xpath.Expr, one bool) ([]xdoc.Ref, error) {
	key := expr
	if one {
		key = "1|" + expr
	}
	gen := s.ix.Gen()
	if gen != s.memoGen {
		clear(s.memo) // nothing in it holds for the changed document
		s.memoGen = gen
	}
	if m, ok := s.memo[key]; ok {
		s.memoHits++
		return m.out, m.err
	}
	defer func() { s.steps += s.doc.Steps() }()
	var out []xdoc.Ref
	var err error
	f := s.fastOf(expr)
	if f != nil && !s.engineOnly {
		out, err = s.doc.SelectFast(f, one, s.budget())
		if s.verify != nil {
			want, werr := s.doc.SelectLimit(e, s.doc.Root(), one, 0)
			s.verify(expr, one, out, want, err, werr)
			out, err = want, werr
		}
	} else if p := s.plan(expr); s.usable(p) && !s.engineOnly {
		// outside the subset, but its first steps name Defs by defName or Name: those
		// from the index, the remainder by the engine inside each
		out, err = s.keyedSelect(p, one)
		if s.verify != nil {
			want, werr := s.doc.SelectLimit(e, s.doc.Root(), one, 0)
			s.verify(expr, one, out, want, err, werr)
			out, err = want, werr
		}
	} else {
		s.engineEvals++
		out, err = s.doc.SelectLimit(e, s.doc.Root(), one, s.budget())
		if s.verify != nil && f == nil {
			s.verify(expr, one, nil, nil, errNotFast, nil)
		}
	}
	s.memo[key] = memoEntry{out: out, err: err}
	return out, err
}

// testVerify, testEngineOnly and testMaxSteps preset a new sim's verify, engineOnly and
// maxSteps (tests).
var (
	testVerify     func(expr string, one bool, got, want []xdoc.Ref, gotErr, wantErr error)
	testEngineOnly bool
	testMaxSteps   int64
	// testAfterSim, if set, gets the sim when its last operation has run
	testAfterSim func(*sim)
)

// errNotFast marks, for verify, an expression outside the subset.
var errNotFast = errors.New("outside the fast subset")

// ---- keyed plans: a defName / @Name step from the index, the rest by the engine ----

type fastPlan struct {
	elem  string // element name or "*"
	attr  bool   // @Name instead of defName
	value string
	alts  []fastKey   // [k1 or k2 or …]: any of these keys; nil = the single attr/value
	rest  *xpath.Expr // nil = the candidate itself
	// anyRoot: the root step is `*`, which is Defs only while Defs is the document's one
	// element (usable)
	anyRoot bool
}

type fastKey struct {
	attr  bool
	value string
}

// orRe and condRe recognise a predicate of defName / @Name equalities joined by `or`, the
// common way a patch names several defs at once (Defs/ThingDef[defName="A" or defName="B"]).
var (
	orRe   = regexp.MustCompile(`(?s)^/?(?:Defs|\*)/([A-Za-z_][\w.\-]*|\*)\s*\[((?:\s*(?:defName|@Name)\s*=\s*(?:"[^"]*"|'[^']*')\s*(?:or\b)?)+)\](.*)$`)
	condRe = regexp.MustCompile(`\s*(defName|@Name)\s*=\s*(?:"([^"]*)"|'([^']*)')\s*(or\b)?`)
)

// orPlan splits Defs/T[k1 or k2 or …]rest into T, its keys and rest; ok is false unless the
// predicate is nothing but two or more such equalities joined by `or`.
func orPlan(expr string) (elem string, alts []fastKey, rest string, ok bool) {
	m := orRe.FindStringSubmatch(expr)
	if m == nil {
		return
	}
	in := m[2]
	ms := condRe.FindAllStringSubmatchIndex(in, -1)
	at := 0
	for k, x := range ms {
		if x[0] != at {
			return
		}
		at = x[1]
		hasOr := x[8] >= 0
		if hasOr == (k == len(ms)-1) {
			return
		}
		alts = append(alts, fastKey{attr: in[x[2]:x[3]] == "@Name", value: sub(in, x[4], x[5]) + sub(in, x[6], x[7])})
	}
	if at != len(in) || len(alts) < 2 {
		return
	}
	return m[1], alts, m[3], true
}

func sub(s string, a, b int) string {
	if a < 0 {
		return ""
	}
	return s[a:b]
}

// fastRe: Defs/T[defName="X"]rest or Defs/T[@Name="X"]rest. The root step may be `*`: the
// merged document's only top-level element is Defs. Whitespace before `[` and line breaks
// inside the expression are allowed, as the engine allows them.
var fastRe = regexp.MustCompile(`(?s)^/?(?:Defs|\*)/([A-Za-z_][\w.\-]*|\*)\s*\[\s*(defName|@Name)\s*=\s*(?:"([^"]*)"|'([^']*)')\s*\](.*)$`)

func (s *sim) plan(expr string) *fastPlan {
	if p, ok := s.plans[expr]; ok {
		return p
	}
	var p *fastPlan
	m := fastRe.FindStringSubmatch(strings.TrimSpace(expr))
	var alts []fastKey
	if m == nil {
		if e, a, r, ok := orPlan(strings.TrimSpace(expr)); ok {
			m, alts = []string{"", e, "", "", "", r}, a
		}
	}
	if m != nil {
		rest := strings.TrimSpace(m[5])
		// Absolute references or unions in the remainder need the whole document.
		if !strings.Contains(rest, "/Defs") && !strings.Contains(rest, "..") && !strings.Contains(rest, "ancestor") &&
			!strings.Contains(rest, "preceding") && !strings.Contains(rest, "following") && !strings.Contains(rest, "|") && !strings.HasPrefix(rest, "//") {
			p = &fastPlan{elem: m[1], attr: m[2] == "@Name", value: m[3] + m[4], alts: alts,
				anyRoot: strings.HasPrefix(strings.TrimPrefix(strings.TrimSpace(expr), "/"), "*")}
			if rest != "" {
				var src string
				switch rest[0] {
				case '/':
					src = "." + rest
				case '[':
					src = "self::node()" + rest
				}
				if src != "" {
					if e, err := xpath.Compile(src); err == nil {
						p.rest = e
					} else {
						p = nil
					}
				} else {
					p = nil
				}
			}
		}
	}
	s.plans[expr] = p
	return p
}

// usable reports whether p may answer for the engine now: a plan whose root step is `*`
// only while the document's sole element is the Defs root.
func (s *sim) usable(p *fastPlan) bool {
	if p == nil {
		return false
	}
	if !p.anyRoot {
		return true
	}
	n := 0
	for c := s.doc.FirstChild(s.doc.Root()); c != xdoc.None; c = s.doc.Next(c) {
		if s.doc.Kind(c) == xdoc.KindElement {
			if n++; n > 1 || c != s.root {
				return false
			}
		}
	}
	return n == 1
}

// keyedSelect answers a keyed plan: the keys' Defs from the index, in document order,
// each continued by the engine.
func (s *sim) keyedSelect(p *fastPlan, one bool) ([]xdoc.Ref, error) {
	s.ix.Hits++
	keys := p.alts
	if keys == nil {
		keys = []fastKey{{attr: p.attr, value: p.value}}
	}
	var cands []int32
	for _, k := range keys {
		l := s.ix.ByDefName(k.value)
		if k.attr {
			l = s.ix.ByName(k.value)
		}
	next:
		for _, c := range l {
			for _, x := range cands {
				if x == c {
					continue next
				}
			}
			cands = append(cands, c)
		}
	}
	s.ix.Sort(cands)
	var out []xdoc.Ref
	for _, c := range cands {
		if p.elem != "*" && s.doc.Name(c) != p.elem {
			continue
		}
		if p.rest == nil {
			out = append(out, xdoc.Ref{N: c, A: -1})
		} else if r, err := s.doc.SelectLimit(p.rest, c, one, s.budget()); err == nil {
			out = append(out, r...)
		} else if err == xdoc.ErrSteps {
			return nil, err
		}
		if one && len(out) > 0 {
			return out[:1], nil
		}
	}
	return out, nil
}

// evalAtEnd re-evaluates an expression against the final document (target-later check).
func (s *sim) evalAtEnd(expr string) []xdoc.Ref {
	e, err := s.compile(expr)
	if err != nil {
		return nil
	}
	r, _ := s.eval(expr, e, false)
	return r
}

func sortedKeys(m map[string]bool) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}
