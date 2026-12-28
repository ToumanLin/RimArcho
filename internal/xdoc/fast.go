package xdoc

import (
	"math"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Fast is a compiled expression of the XPath subset that a Doc evaluates itself, on its
// node indices, without the engine's navigator (05 §5.2). The subset is what patches
// commonly write: child and `//` steps, `.`, `..`, `self::`, attributes, text() and node(),
// `ancestor::` where only whether a node exists counts (ancestorsOK), boolean
// predicates (and, or, not, comparisons, starts-with, contains, count, name, …) and unions.
// For every expression it accepts, SelectFast returns the nodes the engine returns, in the
// engine's order; CompileFast refuses anything else (positions, arithmetic, other axes,
// anything it is not sure of), and the caller uses the engine.
type Fast struct {
	root  *fexpr
	steps []*fstep // every name-test step, to resolve names interned after compilation
}

type ftype uint8

const (
	tNodes ftype = iota
	tStr
	tNum
	tBool
)

type fkind uint8

const (
	kPath fkind = iota
	kUnion
	kStr
	kNum
	kOr
	kAnd
	kCmp
	kFunc
)

const (
	opEq uint8 = iota
	opNe
	opLt
	opLe
	opGt
	opGe
)

const (
	fnNot uint8 = iota
	fnBoolean
	fnTrue
	fnFalse
	fnStartsWith
	fnContains
	fnCount
	fnName
	fnLocalName
	fnString
	fnNormalizeSpace
	fnTranslate
	fnConcat
	fnStringLength
	fnNumber
)

type fexpr struct {
	kind fkind
	typ  ftype
	op   uint8
	fn   uint8
	str  string
	num  float64
	args []*fexpr
	path *fpath
	// free: the value does not depend on the context node (an absolute path)
	free bool
	// paren: written in parentheses
	paren bool
	// tr: translate()'s replacer when its second and third arguments are literals, built
	// once instead of for each context node (#34: Defs//*[translate(@MayRequire, …)=…]
	// built one per node of the document, 2 s on a 5.5 million node list)
	tr *strings.Replacer
}

type fpath struct {
	abs   bool   // from the document node
	start *fexpr // a parenthesised node-set the steps continue from
	steps []*fstep
	anc   bool // a step is ancestor::
}

const (
	axChild uint8 = iota
	axDesc        // `//name`: every descendant
	axSelf
	axParent
	axAttr
	axAnc // ancestor::, nearest first
)

const (
	ntName uint8 = iota
	ntAny
	ntText
	ntNode
)

// FastKey is a defName text or Name attribute value a step's predicates require.
type fastKey struct {
	attr  bool
	value string
}

type fstep struct {
	axis  uint8
	test  uint8
	name  string
	id    int32
	preds []*fexpr
	// byParent: a `//` step the engine does not walk in document order: it takes every
	// node below the context in turn and selects among that node's children
	byParent bool
	// keys: every node the predicates accept has one of these defName / Name values
	// (nil: no such guarantee)
	keys []fastKey
	// texts: every node the predicates accept has one of these string values (hashes,
	// TextHash; nil: no such guarantee), for Index.MayHoldText
	texts []uint64
}

// ---- parser ----

type ftok struct {
	k   byte // 'n' name, 's' string, 'd' number, 0 end, else the operator's first byte
	s   string
	two bool // `//`, `..`, `!=`, `<=`, `>=`, `::`
}

type fparser struct {
	toks  []ftok
	i     int
	bad   bool
	steps []*fstep
}

func flex(src string) ([]ftok, bool) {
	var out []ftok
	for i := 0; i < len(src); {
		c := src[i]
		switch {
		case c == ' ' || c == '\t' || c == '\n' || c == '\r':
			i++
		case c == '"' || c == '\'':
			j := strings.IndexByte(src[i+1:], c)
			if j < 0 {
				return nil, false
			}
			out = append(out, ftok{k: 's', s: src[i+1 : i+1+j]})
			i += j + 2
		case c >= '0' && c <= '9' || c == '.' && i+1 < len(src) && src[i+1] >= '0' && src[i+1] <= '9':
			j := i
			for j < len(src) && (src[j] >= '0' && src[j] <= '9' || src[j] == '.') {
				j++
			}
			if j < len(src) && isNameByte(src[j], false) {
				return nil, false
			}
			out = append(out, ftok{k: 'd', s: src[i:j]})
			i = j
		case isNameByte(c, true):
			j := i + 1
			for j < len(src) && isNameByte(src[j], false) {
				j++
			}
			if j < len(src) && src[j] >= utf8.RuneSelf {
				return nil, false
			}
			out = append(out, ftok{k: 'n', s: src[i:j]})
			i = j
		case c >= utf8.RuneSelf:
			return nil, false
		default:
			t := ftok{k: c}
			if i+1 < len(src) {
				switch two := src[i : i+2]; two {
				case "//", "..", "!=", "<=", ">=", "::":
					t.two = true
				}
			}
			switch c {
			case '/', '.', '<', '>', '|', '[', ']', '(', ')', '@', ',', '=', '*':
			case '!', ':':
				if !t.two {
					return nil, false
				}
			default:
				return nil, false
			}
			out = append(out, t)
			i++
			if t.two {
				i++
			}
		}
	}
	return append(out, ftok{}), true
}

func isNameByte(c byte, first bool) bool {
	switch {
	case c >= 'a' && c <= 'z', c >= 'A' && c <= 'Z', c == '_':
		return true
	case c >= '0' && c <= '9', c == '-', c == '.':
		return !first
	}
	return false
}

// CompileFast compiles expr when it is in the subset.
func CompileFast(expr string) (*Fast, bool) {
	toks, ok := flex(expr)
	if !ok {
		return nil, false
	}
	p := &fparser{toks: toks}
	x := p.orExpr()
	if p.bad || x == nil || p.peek().k != 0 || x.typ != tNodes || !ancestorsOK(x, false) {
		return nil, false
	}
	return &Fast{root: x, steps: p.steps}, true
}

func (p *fparser) peek() ftok { return p.toks[p.i] }

func (p *fparser) is(k byte, two bool) bool {
	t := p.toks[p.i]
	return t.k == k && t.two == two
}

func (p *fparser) take(k byte, two bool) bool {
	if p.is(k, two) {
		p.i++
		return true
	}
	return false
}

func (p *fparser) fail() *fexpr {
	p.bad = true
	return nil
}

func (p *fparser) isWord(w string) bool {
	t := p.toks[p.i]
	return t.k == 'n' && t.s == w
}

func (p *fparser) orExpr() *fexpr {
	l := p.andExpr()
	for !p.bad && p.isWord("or") {
		p.i++
		r := p.andExpr()
		if p.bad {
			return nil
		}
		l = &fexpr{kind: kOr, typ: tBool, args: []*fexpr{l, r}}
	}
	return l
}

func (p *fparser) andExpr() *fexpr {
	l := p.eqExpr()
	for !p.bad && p.isWord("and") {
		p.i++
		r := p.eqExpr()
		if p.bad {
			return nil
		}
		l = &fexpr{kind: kAnd, typ: tBool, args: []*fexpr{l, r}}
	}
	return l
}

func (p *fparser) eqExpr() *fexpr {
	l := p.relExpr()
	for !p.bad {
		var op uint8
		switch {
		case p.take('=', false):
			op = opEq
		case p.take('!', true):
			op = opNe
		default:
			return l
		}
		r := p.relExpr()
		if p.bad {
			return nil
		}
		l = &fexpr{kind: kCmp, typ: tBool, op: op, args: []*fexpr{l, r}}
	}
	return l
}

func (p *fparser) relExpr() *fexpr {
	l := p.unionExpr()
	for !p.bad {
		var op uint8
		switch {
		case p.take('<', false):
			op = opLt
		case p.take('<', true):
			op = opLe
		case p.take('>', false):
			op = opGt
		case p.take('>', true):
			op = opGe
		default:
			// arithmetic is outside the subset
			if t := p.peek(); t.k == '*' || t.k == 'n' && (t.s == "div" || t.s == "mod") {
				return p.fail()
			}
			return l
		}
		r := p.unionExpr()
		if p.bad {
			return nil
		}
		l = &fexpr{kind: kCmp, typ: tBool, op: op, args: []*fexpr{l, r}}
	}
	return l
}

func (p *fparser) unionExpr() *fexpr {
	l := p.pathExpr()
	if p.bad || !p.is('|', false) {
		return l
	}
	u := &fexpr{kind: kUnion, typ: tNodes, args: []*fexpr{l}}
	for p.take('|', false) {
		r := p.pathExpr()
		if p.bad {
			return nil
		}
		u.args = append(u.args, r)
	}
	u.free = true
	for _, a := range u.args {
		if a.typ != tNodes {
			return p.fail()
		}
		u.free = u.free && a.free
	}
	return u
}

// pathExpr: a location path, or a primary expression (literal, number, function call,
// parenthesised expression) optionally continued by steps.
func (p *fparser) pathExpr() *fexpr {
	t := p.peek()
	switch t.k {
	case 's':
		p.i++
		return &fexpr{kind: kStr, typ: tStr, str: t.s, free: true}
	case 'd':
		p.i++
		f, err := strconv.ParseFloat(t.s, 64)
		if err != nil {
			return p.fail()
		}
		return &fexpr{kind: kNum, typ: tNum, num: f, free: true}
	case '(':
		p.i++
		in := p.orExpr()
		if p.bad || !p.take(')', false) {
			return p.fail()
		}
		var filter *fstep
		if p.is('[', false) {
			// a predicate on a group: the group's nodes it holds for, in the group's order,
			// as a self::node() step with the predicates; one that may count positions over
			// the group stays the engine's (#52: `(/Defs/ThingDef[defName="…"]/comps/li |
			// /Defs/ThingDef[@Name="…"]/comps/li | …)[compClass="…"]`, 0.1 s an evaluation
			// on a small list, most of a 9.9 s operation on a large one)
			if in.typ != tNodes || mayBeAttrs(in) {
				return p.fail()
			}
			filter = &fstep{axis: axSelf, test: ntNode, id: -1}
			for p.take('[', false) {
				x := p.orExpr()
				if p.bad || x == nil || !p.take(']', false) {
					return p.fail()
				}
				if x.typ == tNum || numeric(x) {
					return p.fail() // a position over the group
				}
				filter.preds = append(filter.preds, x)
			}
		}
		if filter != nil || p.is('/', false) || p.is('/', true) {
			if in.typ != tNodes {
				return p.fail()
			}
			fp := &fpath{start: in}
			if filter != nil {
				fp.steps = append(fp.steps, filter)
			}
			if !p.steps_(fp) {
				return p.fail()
			}
			if mayBeAttrs(in) {
				return p.fail() // the engine steps on from an attribute to its element
			}
			return &fexpr{kind: kPath, typ: tNodes, path: fp, free: in.free}
		}
		if in.kind != kStr && in.kind != kNum {
			c := *in
			c.paren = true
			in = &c
		}
		return in
	case 'n':
		if p.toks[p.i+1].k == '(' && t.s != "text" && t.s != "node" {
			return p.call()
		}
	}
	fp := &fpath{}
	if p.is('/', false) {
		fp.abs = true
		p.i++
		// a lone "/" selects the document node
		if n := p.peek(); !(n.k == 'n' || n.k == '*' || n.k == '@' || n.k == '.') {
			return p.fail()
		}
		if !p.step(fp, axChild) {
			return p.fail()
		}
	} else if p.is('/', true) {
		fp.abs = true
	} else if !p.step(fp, axChild) {
		return p.fail()
	}
	if !p.steps_(fp) {
		return p.fail()
	}
	return &fexpr{kind: kPath, typ: tNodes, path: fp, free: fp.abs}
}

// steps_ parses the `/step` and `//step` continuations of a path.
func (p *fparser) steps_(fp *fpath) bool {
	for {
		switch {
		case p.take('/', false):
			if !p.step(fp, axChild) {
				return false
			}
		case p.take('/', true):
			if !p.step(fp, axDesc) {
				return false
			}
		default:
			return true
		}
	}
}

// step parses one step; axis is axChild, or axDesc after `//`.
func (p *fparser) step(fp *fpath, axis uint8) bool {
	if len(fp.steps) > 0 && fp.steps[len(fp.steps)-1].axis == axAttr {
		return false // nothing continues from an attribute
	}
	st := &fstep{axis: axis, id: -1}
	if !p.selfAxis(st) {
		return false
	}
	if !p.nodeTest(st, axis) {
		return false
	}
	for p.take('[', false) {
		if st.axis == axAttr {
			return false
		}
		x := p.orExpr()
		if p.bad || x == nil || !p.take(']', false) {
			return false
		}
		if x.typ == tNum || st.axis == axAnc && numeric(x) {
			return false // a position
		}
		st.preds = append(st.preds, x)
		if st.axis == axDesc && numeric(x) {
			st.byParent = true
		}
	}
	st.hints()
	if st.test == ntName {
		p.steps = append(p.steps, st)
	}
	fp.anc = fp.anc || st.axis == axAnc
	fp.steps = append(fp.steps, st)
	return true
}

// nodeTest parses st's node test: `.`, `..`, `@name`, `*`, a name, `text()` or `node()`.
func (p *fparser) nodeTest(st *fstep, axis uint8) bool {
	t := p.peek()
	switch {
	case t.k == '.' && !t.two:
		p.i++
		if axis == axDesc {
			return false
		}
		st.axis, st.test = axSelf, ntNode
	case t.k == '.' && t.two:
		p.i++
		if axis == axDesc {
			return false
		}
		st.axis, st.test = axParent, ntNode
	case t.k == '@':
		p.i++
		if axis == axDesc {
			return false
		}
		st.axis = axAttr
		n := p.peek()
		switch n.k {
		case 'n':
			st.test, st.name = ntName, n.s
		case '*':
			st.test = ntAny
		default:
			return false
		}
		p.i++
	case t.k == '*':
		p.i++
		st.test = ntAny
	case t.k == 'n':
		p.i++
		switch {
		case p.is(':', true):
			return false // any other explicit axis
		case p.is('(', false):
			p.i++
			if !p.take(')', false) {
				return false
			}
			switch t.s {
			case "text":
				st.test = ntText
			case "node":
				st.test = ntNode
			default:
				return false
			}
		default:
			st.test, st.name = ntName, t.s
		}
	default:
		return false
	}
	return true
}

// hints records what lets a step skip nodes without evaluating its predicates: the
// string values a descendant step's node must have (texts), or the defName/@Name keys a
// child step's Def must have (keys).
func (st *fstep) hints() {
	if st.axis == axDesc && st.test == ntName {
		for _, x := range st.preds {
			if h, ok := textsOf(x); ok && (st.texts == nil || len(h) < len(st.texts)) {
				st.texts = h
			}
		}
	}
	if st.axis == axChild && (st.test == ntName || st.test == ntAny) {
		for _, x := range st.preds {
			if k, ok := keysOf(x); ok && (st.keys == nil || len(k) < len(st.keys)) {
				st.keys = k
			}
		}
	}
}

// selfAxis takes a `self::` or `ancestor::` written before st's node test; false when what
// follows it, or the `//` before it, is outside the subset.
func (p *fparser) selfAxis(st *fstep) bool {
	ax := axSelf
	switch {
	case p.toks[p.i+1].k != ':':
		return true
	case p.isWord("ancestor"):
		ax = axAnc
	case !p.isWord("self"):
		return true
	}
	if st.axis == axDesc {
		return false // `//self::x` tests the context node too
	}
	p.i += 2
	st.axis = ax
	if ax == axAnc && p.toks[p.i+1].k == '(' {
		return false // ancestor::node() also selects the document node
	}
	return p.is('n', false) || p.is('*', false)
}

// ancestorsOK reports whether every path with an ancestor:: step in x is read only for
// whether it selects a node, or compared as a whole: there the order and repetition of its
// nodes, which the evaluator does not reproduce (ancestors come nearest first, and two
// context nodes share theirs), cannot change the result (#34: body-part patches test
// `ancestor::li[contains(def, 'Head')]` for each part, 0.4 s each in the engine).
// exists: x is read only for whether it selects a node (a predicate, and / or, not(),
// boolean()).
func ancestorsOK(x *fexpr, exists bool) bool {
	ok := func(a *fexpr, ex bool) bool { return ancestorsOK(a, ex) }
	switch x.kind {
	case kPath:
		fp := x.path
		if fp.anc && !exists || fp.start != nil && !ok(fp.start, exists) {
			return false
		}
		for _, st := range fp.steps {
			for _, pr := range st.preds {
				if !ok(pr, true) {
					return false
				}
			}
		}
	case kUnion:
		for _, a := range x.args {
			if !ok(a, exists) {
				return false
			}
		}
	case kOr, kAnd:
		return ok(x.args[0], true) && ok(x.args[1], true)
	case kCmp:
		// a node-set on the left against a string, a number or a node-set, or two
		// node-sets, is compared node by node; anything else reads the first node
		a, b := x.args[0], x.args[1]
		return ok(a, b.typ != tBool) && ok(b, a.typ == tNodes && b.typ == tNodes)
	case kFunc:
		ex := x.fn == fnNot || x.fn == fnBoolean
		for _, a := range x.args {
			if !ok(a, ex) {
				return false
			}
		}
	}
	return true
}

// mayBeAttrs reports whether node-set x can hold attributes.
func mayBeAttrs(x *fexpr) bool {
	if x.kind == kUnion {
		for _, a := range x.args {
			if mayBeAttrs(a) {
				return true
			}
		}
		return false
	}
	fp := x.path
	if n := len(fp.steps); n > 0 {
		return fp.steps[n-1].axis == axAttr
	}
	return fp.start != nil && mayBeAttrs(fp.start)
}

// numeric reports whether the engine takes predicate x for one that may count positions
// (its positionalCondition): a number, count(), string-length() or number() outside
// parentheses and outside a path's own predicates. Such a predicate on a `//` step makes
// the engine walk parent by parent (byParent).
func numeric(x *fexpr) bool {
	if x.paren {
		return false
	}
	switch x.kind {
	case kNum:
		return true
	case kFunc:
		if x.fn == fnCount || x.fn == fnStringLength || x.fn == fnNumber {
			return true
		}
	case kPath, kStr:
		return false
	}
	for _, a := range x.args {
		if numeric(a) {
			return true
		}
	}
	return false
}

// textsOf: the string values one of which a node must have for x to hold: `. = "…"`,
// `"…" = .` and `or` of them.
func textsOf(x *fexpr) ([]uint64, bool) {
	switch x.kind {
	case kCmp:
		if x.op != opEq {
			return nil, false
		}
		a, b := x.args[0], x.args[1]
		if b.kind == kStr && isDot(a) {
			return []uint64{TextHash(b.str)}, true
		}
		if a.kind == kStr && isDot(b) {
			return []uint64{TextHash(a.str)}, true
		}
	case kOr:
		a, ok := textsOf(x.args[0])
		if !ok {
			return nil, false
		}
		b, ok := textsOf(x.args[1])
		if !ok {
			return nil, false
		}
		return append(append([]uint64(nil), a...), b...), true
	case kAnd:
		if a, ok := textsOf(x.args[0]); ok {
			return a, true
		}
		return textsOf(x.args[1])
	}
	return nil, false
}

// isDot: x is `.`, the context node itself.
func isDot(x *fexpr) bool {
	if x.kind != kPath || x.path.abs || x.path.start != nil || len(x.path.steps) != 1 {
		return false
	}
	st := x.path.steps[0]
	return st.axis == axSelf && st.test == ntNode && len(st.preds) == 0
}

// keysOf: the defName / Name values one of which a node must have for x to hold.
func keysOf(x *fexpr) ([]fastKey, bool) {
	switch x.kind {
	case kCmp:
		if x.op != opEq || x.args[1].kind != kStr || x.args[0].kind != kPath {
			return nil, false
		}
		fp := x.args[0].path
		if fp.abs || fp.start != nil || len(fp.steps) != 1 {
			return nil, false
		}
		st := fp.steps[0]
		if st.test != ntName || len(st.preds) > 0 {
			return nil, false
		}
		switch {
		case st.axis == axChild && st.name == "defName":
			return []fastKey{{value: x.args[1].str}}, true
		case st.axis == axAttr && st.name == "Name":
			return []fastKey{{attr: true, value: x.args[1].str}}, true
		}
	case kOr:
		a, ok := keysOf(x.args[0])
		if !ok {
			return nil, false
		}
		b, ok := keysOf(x.args[1])
		if !ok {
			return nil, false
		}
		return append(append([]fastKey(nil), a...), b...), true
	case kAnd:
		a, oka := keysOf(x.args[0])
		b, okb := keysOf(x.args[1])
		switch {
		case oka && (!okb || len(a) <= len(b)):
			return a, true
		case okb:
			return b, true
		}
	}
	return nil, false
}

// ffunc is a function of the subset: its result type and the arguments it takes.
type ffunc struct {
	fn     uint8
	typ    ftype
	lo, hi int // argument count
	// args, if set, checks the argument types
	args func(a []*fexpr) bool
}

func nodesOnly(a []*fexpr) bool { return len(a) == 0 || a[0].typ == tNodes }

// strOrNodesThenStr: the engine takes a string or a node-set first and only a string second.
func strOrNodesThenStr(a []*fexpr) bool {
	return (a[0].typ == tStr || a[0].typ == tNodes) && a[1].typ == tStr
}

var ffuncs = map[string]ffunc{
	"not":             {fn: fnNot, typ: tBool, lo: 1, hi: 1},
	"boolean":         {fn: fnBoolean, typ: tBool, lo: 1, hi: 1},
	"true":            {fn: fnTrue, typ: tBool},
	"false":           {fn: fnFalse, typ: tBool},
	"starts-with":     {fn: fnStartsWith, typ: tBool, lo: 2, hi: 2, args: strOrNodesThenStr},
	"contains":        {fn: fnContains, typ: tBool, lo: 2, hi: 2, args: strOrNodesThenStr},
	"count":           {fn: fnCount, typ: tNum, lo: 1, hi: 1, args: nodesOnly},
	"name":            {fn: fnName, typ: tStr, hi: 1, args: nodesOnly},
	"local-name":      {fn: fnLocalName, typ: tStr, hi: 1, args: nodesOnly},
	"string":          {fn: fnString, typ: tStr, hi: 1},
	"normalize-space": {fn: fnNormalizeSpace, typ: tStr, lo: 1, hi: 1},
	"translate":       {fn: fnTranslate, typ: tStr, lo: 3, hi: 3},
	"concat":          {fn: fnConcat, typ: tStr, lo: 2, hi: 1 << 20},
	"string-length":   {fn: fnStringLength, typ: tNum, lo: 1, hi: 1},
	"number":          {fn: fnNumber, typ: tNum, lo: 1, hi: 1},
}

func (p *fparser) call() *fexpr {
	name := p.peek().s
	p.i += 2
	var args []*fexpr
	if !p.take(')', false) {
		for {
			a := p.orExpr()
			if p.bad || a == nil {
				return p.fail()
			}
			args = append(args, a)
			if p.take(')', false) {
				break
			}
			if !p.take(',', false) {
				return p.fail()
			}
		}
	}
	f, ok := ffuncs[name]
	if !ok || len(args) < f.lo || len(args) > f.hi || f.args != nil && !f.args(args) {
		return p.fail()
	}
	// with no argument a function reads the context node (true and false read nothing)
	free := len(args) > 0 || f.fn == fnTrue || f.fn == fnFalse
	for _, a := range args {
		free = free && a.free
	}
	x := &fexpr{kind: kFunc, typ: f.typ, fn: f.fn, args: args, free: free}
	if f.fn == fnTranslate && args[1].kind == kStr && args[2].kind == kStr {
		x.tr = translateReplacer(args[1].str, args[2].str)
	}
	return x
}

// translateReplacer maps each character of src to the one at its position in dst, or to
// nothing past dst's end; the first of a repeated character wins (XPath translate).
func translateReplacer(src, dst string) *strings.Replacer {
	d := []rune(dst)
	rep := make([]string, 0, 2*utf8.RuneCountInString(src))
	for i, s := range []rune(src) {
		t := ""
		if i < len(d) {
			t = string(d[i])
		}
		rep = append(rep, string(s), t)
	}
	return strings.NewReplacer(rep...)
}

// ---- evaluation ----

type feval struct {
	d     *Doc
	steps int64
	limit int64
	// free: the values of context-free node-sets compared in predicates, kept for the
	// evaluation (the document does not change during one)
	free map[*fexpr]*freeVals
}

type freeVals struct {
	list []string
	set  map[string]struct{}
}

const (
	skCollect uint8 = iota
	skExists
	skFirst
	skCmpStr
	skCmpNum
	skCmpSet
	skCount
	skValues
)

// sink receives the nodes a node-set expression selects, in order.
type sink struct {
	mode  uint8
	op    uint8
	one   bool
	hit   bool
	s     string
	f     float64
	n     int
	first Ref
	out   []Ref
	vals  []string
	set   *freeVals
	seen  map[Ref]struct{} // unions: each node once
}

func (e *feval) tick() {
	e.steps++
	if e.limit > 0 && e.steps > e.limit {
		panic(overBudget{})
	}
}

func (e *feval) value(r Ref) string {
	if r.A >= 0 {
		return e.d.attrs[e.d.at(r.N).attrs][r.A].Value
	}
	return e.d.InnerText(r.N)
}

// emit hands one node to the sink; false stops the walk.
func (e *feval) emit(sk *sink, r Ref) bool {
	if sk.seen != nil {
		if _, dup := sk.seen[r]; dup {
			return true
		}
		sk.seen[r] = struct{}{}
	}
	switch sk.mode {
	case skCollect:
		sk.out = append(sk.out, r)
		return !sk.one
	case skExists:
		sk.hit = true
		return false
	case skFirst:
		sk.hit, sk.first = true, r
		return false
	case skCmpStr:
		if sk.op <= opNe && r.A < 0 {
			// an element's text compared without building it (#34: //li[.="…"] built
			// the text of every li with a subtree, a few per patch op on a large list)
			if e.d.TextIs(r.N, sk.s) == (sk.op == opEq) {
				sk.hit = true
				return false
			}
		} else if cmpStr(sk.op, e.value(r), sk.s) {
			sk.hit = true
			return false
		}
	case skCmpNum:
		if cmpNum(sk.op, strNum(e.value(r)), sk.f) {
			sk.hit = true
			return false
		}
	case skCmpSet:
		v := e.value(r)
		if sk.op == opEq {
			if _, ok := sk.set.set[v]; ok {
				sk.hit = true
				return false
			}
			return true
		}
		for _, w := range sk.set.list {
			if cmpStr(sk.op, v, w) {
				sk.hit = true
				return false
			}
		}
	case skCount:
		sk.n++
	case skValues:
		sk.vals = append(sk.vals, e.value(r))
	}
	return true
}

// nodes feeds the node-set x, evaluated at context node n, to the sink; false: stopped.
func (e *feval) nodes(x *fexpr, n int32, sk *sink) bool {
	if x.kind == kUnion {
		// the engine's union: the left operand's nodes, then the right's that are new
		outer := sk.seen
		if outer == nil {
			sk.seen = map[Ref]struct{}{}
		}
		ok := true
		for _, a := range x.args {
			if ok = e.nodes(a, n, sk); !ok {
				break
			}
		}
		sk.seen = outer
		return ok
	}
	fp := x.path
	switch {
	case fp.start != nil:
		// the group's nodes first, each once when the group is a union
		var in sink
		in.mode = skCollect
		e.nodes(fp.start, n, &in)
		ok := true
		for _, r := range in.out {
			if r.A >= 0 {
				continue
			}
			if ok = e.walk(fp, 0, r.N, sk); !ok {
				break
			}
		}
		return ok
	case fp.abs:
		return e.walk(fp, 0, 0, sk)
	}
	return e.walk(fp, 0, n, sk)
}

func (e *feval) match(st *fstep, c int32) bool {
	cn := e.d.at(c)
	switch st.test {
	case ntName:
		return cn.kind == KindElement && cn.name == st.id
	case ntAny:
		return cn.kind == KindElement
	case ntText:
		return cn.kind == KindText
	}
	return true
}

func (e *feval) preds(st *fstep, c int32) bool {
	for _, x := range st.preds {
		if !e.truth(x, c) {
			return false
		}
	}
	return true
}

// walk runs fp's steps from i on context node n.
func (e *feval) walk(fp *fpath, i int, n int32, sk *sink) bool {
	if i == len(fp.steps) {
		return e.emit(sk, Ref{N: n, A: -1})
	}
	st := fp.steps[i]
	d := e.d
	switch st.axis {
	case axChild:
		return e.children(fp, i, st, n, sk)
	case axDesc:
		return e.descendants(fp, i, st, n, sk)
	case axSelf:
		e.tick()
		if e.match(st, n) && e.preds(st, n) {
			return e.walk(fp, i+1, n, sk)
		}
	case axParent:
		e.tick()
		if p := d.at(n).parent; p != None && e.match(st, p) && e.preds(st, p) {
			return e.walk(fp, i+1, p, sk)
		}
	case axAnc:
		for p := d.at(n).parent; p != None; p = d.at(p).parent {
			e.tick()
			if e.match(st, p) && e.preds(st, p) && !e.walk(fp, i+1, p, sk) {
				return false
			}
		}
	case axAttr:
		nd := d.at(n)
		if nd.kind != KindElement || nd.attrs == 0 {
			return true
		}
		for k, a := range d.attrs[nd.attrs] {
			e.tick()
			if (st.test == ntAny || a.Name == st.id) && !e.emit(sk, Ref{N: n, A: int32(k)}) {
				return false
			}
		}
	}
	return true
}

// children runs a child step: through the index when n is the indexed root.
func (e *feval) children(fp *fpath, i int, st *fstep, n int32, sk *sink) bool {
	d := e.d
	if ix := d.ix; ix != nil && n == ix.root && st.test != ntText && st.test != ntNode {
		if st.keys != nil {
			return e.keyed(fp, i, st, sk)
		}
		if st.test == ntName {
			if st.id < 0 {
				return true
			}
			for _, c := range ix.OfType(st.id) {
				e.tick()
				if e.preds(st, c) && !e.walk(fp, i+1, c, sk) {
					return false
				}
			}
			return true
		}
	}
	for c := d.at(n).first; c != None; c = d.at(c).next {
		e.tick()
		if e.match(st, c) && e.preds(st, c) && !e.walk(fp, i+1, c, sk) {
			return false
		}
	}
	return true
}

// childrenOf selects among p's children for a byParent step.
func (e *feval) childrenOf(fp *fpath, i int, st *fstep, p int32, sk *sink) bool {
	d := e.d
	for c := d.at(p).first; c != None; c = d.at(c).next {
		e.tick()
		if e.match(st, c) && e.preds(st, c) && !e.walk(fp, i+1, c, sk) {
			return false
		}
	}
	return true
}

// descendants runs a `//` step: every node below n, in document order. Below the indexed
// root it passes over a Def whose subtree holds no element of the step's name (MayHold).
func (e *feval) descendants(fp *fpath, i int, st *fstep, n int32, sk *sink) bool {
	d := e.d
	if st.byParent && !e.childrenOf(fp, i, st, n, sk) {
		return false
	}
	ix := d.ix
	if st.test != ntName || st.id < 0 {
		ix = nil
	}
	c := d.at(n).first
	for c != None {
		e.tick()
		// a Def with nothing of the name in its subtree: on to its next sibling
		if ix == nil || d.at(c).parent != ix.root || ix.MayHold(c, st.id) && (st.texts == nil || ix.MayHoldText(c, st.texts)) {
			if st.byParent {
				if !e.childrenOf(fp, i, st, c, sk) {
					return false
				}
			} else if e.match(st, c) && e.preds(st, c) && !e.walk(fp, i+1, c, sk) {
				return false
			}
			if f := d.at(c).first; f != None {
				c = f
				continue
			}
		}
		for {
			if nx := d.at(c).next; nx != None {
				c = nx
				break
			}
			if c = d.at(c).parent; c == n || c == None {
				return true
			}
		}
	}
	return true
}

// keyed runs a child step on the indexed root through the defName / Name keys its
// predicates require: the keys' Defs in document order, each still tested in full.
func (e *feval) keyed(fp *fpath, i int, st *fstep, sk *sink) bool {
	ix := e.d.ix
	ix.Hits++
	var cands []int32
	if len(st.keys) == 1 {
		k := st.keys[0]
		if k.attr {
			cands = ix.ByName(k.value)
		} else {
			cands = ix.ByDefName(k.value)
		}
		if len(cands) > 1 {
			cands = append([]int32(nil), cands...)
			ix.Sort(cands)
		}
	} else {
		for _, k := range st.keys {
			l := ix.ByDefName(k.value)
			if k.attr {
				l = ix.ByName(k.value)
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
		ix.Sort(cands)
	}
	for _, c := range cands {
		e.tick()
		if nd := e.d.at(c); st.test == ntName && (nd.kind != KindElement || nd.name != st.id) {
			continue
		}
		if e.preds(st, c) && !e.walk(fp, i+1, c, sk) {
			return false
		}
	}
	return true
}

// truth is a predicate's verdict on node n, as the engine's filter decides it.
func (e *feval) truth(x *fexpr, n int32) bool {
	switch x.typ {
	case tBool:
		return e.boolv(x, n)
	case tStr:
		return e.strv(x, n) != ""
	case tNodes:
		var sk sink
		sk.mode = skExists
		e.nodes(x, n, &sk)
		return sk.hit
	}
	return false
}

// asBool converts as the engine's `and` / `or` / boolean() do.
func (e *feval) asBool(x *fexpr, n int32) bool {
	if x.typ == tNum {
		return e.numv(x, n) != 0
	}
	return e.truth(x, n)
}

func (e *feval) firstNode(x *fexpr, n int32) (Ref, bool) {
	var sk sink
	sk.mode = skFirst
	e.nodes(x, n, &sk)
	return sk.first, sk.hit
}

func (e *feval) boolv(x *fexpr, n int32) bool {
	switch x.kind {
	case kOr:
		return e.asBool(x.args[0], n) || e.asBool(x.args[1], n)
	case kAnd:
		return e.asBool(x.args[0], n) && e.asBool(x.args[1], n)
	case kCmp:
		return e.cmp(x, n)
	case kFunc:
		switch x.fn {
		case fnTrue:
			return true
		case fnFalse:
			return false
		case fnBoolean:
			return e.asBool(x.args[0], n)
		case fnNot:
			// the engine negates a boolean, tests a node-set for emptiness, and answers
			// false for a string or a number
			switch a := x.args[0]; a.typ {
			case tBool:
				return !e.boolv(a, n)
			case tNodes:
				return !e.truth(a, n)
			}
			return false
		case fnStartsWith, fnContains:
			var m string
			if a := x.args[0]; a.typ == tNodes {
				r, ok := e.firstNode(a, n)
				if !ok {
					return false
				}
				m = e.value(r)
			} else {
				m = e.strv(a, n)
			}
			s := e.strv(x.args[1], n)
			if x.fn == fnContains {
				return strings.Contains(m, s)
			}
			return strings.HasPrefix(m, s)
		}
	}
	return false
}

// asString converts as the engine's asString does: a node-set is its first node's value.
func (e *feval) asString(x *fexpr, n int32) string {
	switch x.typ {
	case tStr:
		return e.strv(x, n)
	case tBool:
		if e.boolv(x, n) {
			return "true"
		}
		return "false"
	case tNum:
		return formatNum(e.numv(x, n))
	}
	if r, ok := e.firstNode(x, n); ok {
		return e.value(r)
	}
	return ""
}

func formatNum(f float64) string {
	switch {
	case math.IsNaN(f):
		return "NaN"
	case math.IsInf(f, 1):
		return "Infinity"
	case math.IsInf(f, -1):
		return "-Infinity"
	case f == 0:
		return "0"
	}
	return strconv.FormatFloat(f, 'f', -1, 64)
}

func (e *feval) strv(x *fexpr, n int32) string {
	if x.kind == kStr {
		return x.str
	}
	d := e.d
	switch x.fn {
	case fnName, fnLocalName:
		r := Ref{N: n, A: -1}
		if len(x.args) == 1 {
			var ok bool
			if r, ok = e.firstNode(x.args[0], n); !ok {
				return ""
			}
		}
		if r.A >= 0 {
			return d.names.strs[d.attrs[d.at(r.N).attrs][r.A].Name]
		}
		return d.Name(r.N)
	case fnString:
		if len(x.args) == 0 {
			return d.InnerText(n)
		}
		return e.asString(x.args[0], n)
	case fnNormalizeSpace:
		m := e.asString(x.args[0], n)
		rs := []rune(strings.TrimSpace(m))
		var b strings.Builder
		for i, r := range rs {
			sp := unicode.IsSpace(r)
			if !(sp && i+1 < len(rs) && unicode.IsSpace(rs[i+1])) {
				if sp {
					r = ' '
				}
				b.WriteRune(r)
			}
		}
		return b.String()
	case fnTranslate:
		str := e.asString(x.args[0], n)
		if x.tr != nil {
			return x.tr.Replace(str)
		}
		return translateReplacer(e.asString(x.args[1], n), e.asString(x.args[2], n)).Replace(str)
	case fnConcat:
		var b strings.Builder
		for _, a := range x.args {
			b.WriteString(e.asString(a, n))
		}
		return b.String()
	}
	return ""
}

func (e *feval) numv(x *fexpr, n int32) float64 {
	if x.kind == kNum {
		return x.num
	}
	switch x.fn {
	case fnCount:
		var sk sink
		sk.mode = skCount
		e.nodes(x.args[0], n, &sk)
		return float64(sk.n)
	case fnStringLength:
		a := x.args[0]
		if a.typ == tNodes {
			r, ok := e.firstNode(a, n)
			if !ok {
				return 0
			}
			return float64(utf8.RuneCountInString(e.value(r)))
		}
		return float64(utf8.RuneCountInString(e.asString(a, n)))
	case fnNumber:
		return e.asNum(x.args[0], n)
	}
	return math.NaN()
}

func (e *feval) asNum(x *fexpr, n int32) float64 {
	switch x.typ {
	case tNum:
		return e.numv(x, n)
	case tStr:
		return strNum(e.strv(x, n))
	case tBool:
		return b01(e.boolv(x, n))
	}
	return e.firstNum(x, n)
}

// firstNum is the number of a node-set's first node (NaN when empty).
func (e *feval) firstNum(x *fexpr, n int32) float64 {
	if r, ok := e.firstNode(x, n); ok {
		return strNum(e.value(r))
	}
	return math.NaN()
}

func b01(b bool) float64 {
	if b {
		return 1
	}
	return 0
}

func strNum(s string) float64 {
	f, err := strconv.ParseFloat(strings.TrimSpace(s), 64)
	if err != nil {
		return math.NaN()
	}
	return f
}

func cmpNum(op uint8, a, b float64) bool {
	switch op {
	case opEq:
		return a == b
	case opNe:
		return a != b
	case opLt:
		return a < b
	case opLe:
		return a <= b
	case opGt:
		return a > b
	}
	return a >= b
}

func cmpStr(op uint8, a, b string) bool {
	switch op {
	case opEq:
		return a == b
	case opNe:
		return a != b
	}
	return cmpNum(op, strNum(a), strNum(b))
}

// cmp compares as the engine's operator table does, by the operands' types (its
// conversions are not always XPath 1.0's: a string on the left of a node-set is compared
// as a number with the set's first node).
func (e *feval) cmp(x *fexpr, n int32) bool {
	a, b, op := x.args[0], x.args[1], x.op
	switch a.typ {
	case tBool:
		av := e.boolv(a, n)
		switch b.typ {
		case tBool:
			bv := e.boolv(b, n)
			switch op {
			case opEq:
				return av == bv
			case opNe:
				return av != bv
			}
			return false
		case tNum:
			return cmpNum(op, e.numv(b, n), b01(av))
		case tStr:
			return cmpNum(op, b01(av), strNum(e.strv(b, n)))
		}
		return cmpNum(op, e.firstNum(b, n), b01(av))
	case tNum:
		av := e.numv(a, n)
		switch b.typ {
		case tBool:
			return cmpNum(op, av, b01(e.boolv(b, n)))
		case tNum:
			return cmpNum(op, av, e.numv(b, n))
		case tStr:
			return cmpNum(op, av, strNum(e.strv(b, n)))
		}
		return cmpNum(op, av, e.firstNum(b, n))
	case tStr:
		av := e.strv(a, n)
		switch b.typ {
		case tBool:
			return cmpNum(op, strNum(av), b01(e.boolv(b, n)))
		case tNum:
			return cmpNum(op, strNum(av), e.numv(b, n))
		case tStr:
			return cmpStr(op, av, e.strv(b, n))
		}
		return cmpNum(op, strNum(av), e.firstNum(b, n))
	}
	// a node-set on the left
	var sk sink
	switch b.typ {
	case tBool:
		return cmpNum(op, e.firstNum(a, n), b01(e.boolv(b, n)))
	case tNum:
		sk.mode, sk.op, sk.f = skCmpNum, op, e.numv(b, n)
	case tStr:
		sk.mode, sk.op, sk.s = skCmpStr, op, e.strv(b, n)
	default:
		// any pair of nodes; the right side's values once per context node, or once per
		// evaluation when it does not depend on the context
		fv := e.free[b]
		if fv == nil {
			var bs sink
			bs.mode = skValues
			e.nodes(b, n, &bs)
			fv = &freeVals{list: bs.vals}
			if op == opEq {
				fv.set = make(map[string]struct{}, len(bs.vals))
				for _, v := range bs.vals {
					fv.set[v] = struct{}{}
				}
			}
			if b.free {
				if e.free == nil {
					e.free = map[*fexpr]*freeVals{}
				}
				e.free[b] = fv
			}
		}
		if len(fv.list) == 0 {
			return false
		}
		sk.mode, sk.op, sk.set = skCmpSet, op, fv
	}
	e.nodes(a, n, &sk)
	return sk.hit
}

// SelectFast evaluates f with the document node as the context and returns the selected
// nodes as the engine's Select does (one: at most the first). limit bounds the nodes the
// evaluation may visit (0: none); past it the result is ErrSteps.
func (d *Doc) SelectFast(f *Fast, one bool, limit int64) (out []Ref, err error) {
	for _, st := range f.steps {
		if st.id < 0 {
			st.id = d.names.Lookup(st.name)
			if st.id < 0 {
				st.id = -2 // no element or attribute has the name yet
			}
		} else if d.names.strs[st.id] != st.name {
			st.id = d.names.Lookup(st.name)
		}
	}
	e := feval{d: d, limit: limit}
	defer func() {
		d.steps = e.steps
		if r := recover(); r != nil {
			if _, over := r.(overBudget); !over {
				panic(r)
			}
			out, err = nil, ErrSteps
		}
	}()
	var sk sink
	sk.mode, sk.one = skCollect, one
	e.nodes(f.root, 0, &sk)
	if one && len(sk.out) > 1 {
		sk.out = sk.out[:1]
	}
	return sk.out, nil
}
