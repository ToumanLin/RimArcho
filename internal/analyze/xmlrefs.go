package analyze

import (
	"strings"
	"unicode"

	"github.com/ToumanLin/RimArcho/internal/xdoc"
)

// BrokenRef is one place of the patched document that names something that is not there.
type BrokenRef struct {
	Kind  string // "def", "class", "field"
	Name  string // what is missing
	Type  string // def: the Def type wanted; field: the class that has no such field
	Other string // def: the type of the Def that has the name
	Field string // the element it is in
	Mod   *Mod   // whose XML it is in: the Mod of the Def, or of the patch that added the element
	File  string
	Line  int    // of the Def or the operation
	In    string // the Def, Type/defName
	node  int32
	top   int32
	// Hidden: an earlier missing class of the same Def made the game give it up before this
	Hidden bool
	throws bool  // the game gives the whole Def up at this class
	def    int32 // the Def that inherits node, node's own top otherwise
}

type refWalk struct {
	s       *sim
	d       *xdoc.Doc
	w       *xmlWorld
	active  func(string) bool
	origin  map[int32]defLoc
	tops    []*topOp
	class   map[int32]*xmlType // a top-level element's class; nil value: none
	out     []*BrokenRef
	sink    *[]*BrokenRef
	parents map[parentWalk][]*BrokenRef
	sounds  map[string]bool
	inherit map[string][]int32 // names of Defs that take their defName from a parent
	may     map[[2]string]bool // MayRequire and MayRequireAnyOf → whether the game loads it
	top     int32
	thrown  bool
	lost    map[string]bool
	unsim   map[string]bool // every word of the operations that were not simulated
	parts   []string        // pieces of Def names in the Mods' code ("Blueprint_")
}

type parentWalk struct {
	node  int32
	class *xmlType
}

// loaderAttrs are the attributes the game's loader and XmlInheritance read, and the others
// its own Defs carry (TKey, Required, Parent).
var loaderAttrs = map[string]bool{"Name": true, "ParentName": true, "Abstract": true, "Class": true, "Inherit": true, "IsNull": true,
	"MayRequire": true, "MayRequireAnyOf": true, "IgnoreIfNoMatchingField": true, "IgnoreConfigErrors": true,
	"TKey": true, "Required": true, "Parent": true}

// required reports whether the game loads element n with this list.
func (r *refWalk) required(n int32) bool {
	if len(r.d.Attrs(n)) == 0 {
		return true
	}
	mr, _ := r.d.Attr(n, "MayRequire")
	mra, _ := r.d.Attr(n, "MayRequireAnyOf")
	if mr == "" && mra == "" {
		return true
	}
	k := [2]string{mr, mra}
	ok, seen := r.may[k]
	if !seen {
		ok = mayRequireOK(mr, mra, r.active)
		r.may[k] = ok
	}
	return ok
}

// foreign reports whether element n has an attribute the game does not know: a Mod's, whose
// code decides over the element (BadHygiene="True").
func (r *refWalk) foreign(n int32) bool {
	for _, a := range r.d.Attrs(n) {
		if !loaderAttrs[r.d.AttrName(a)] {
			return true
		}
	}
	return false
}

// checked reports whether the game certainly loads element n as it is written.
func (r *refWalk) checked(n int32) bool { return r.required(n) && !r.foreign(n) }

func (r *refWalk) add(b *BrokenRef, n int32) {
	b.node, b.top, b.Hidden = n, r.top, r.thrown
	if b.Field == "" {
		b.Field = r.d.Name(n)
		if b.Field == "li" {
			b.Field = r.d.Name(r.d.Parent(n))
		}
	}
	*r.sink = append(*r.sink, b)
}

func (r *refWalk) abstract(t int32) bool {
	a, _ := r.d.Attr(t, "Abstract")
	return strings.EqualFold(a, "true")
}

func (r *refWalk) run() {
	d := r.d
	r.may = map[[2]string]bool{}
	r.class, r.parents, r.inherit = make(map[int32]*xmlType, len(r.origin)), map[parentWalk][]*BrokenRef{}, map[string][]int32{}
	r.sink, r.lost = &r.out, map[string]bool{}
	for t := d.FirstChild(r.s.root); t != xdoc.None; t = d.Next(t) {
		if d.Kind(t) != xdoc.KindElement || !r.required(t) || r.abstract(t) {
			continue
		}
		name := d.Name(t)
		if c, ok := d.Attr(t, "Class"); ok {
			name = c
		}
		c := r.w.link(r.w.find(name, ""))
		r.class[t] = c
		if d.Child(t, "defName") == xdoc.None {
			for _, p := range r.chain(t) {
				if x := d.Child(p, "defName"); x != xdoc.None {
					n := strings.TrimSpace(d.InnerText(x))
					r.inherit[n] = append(r.inherit[n], t)
					break
				}
			}
		}
	}
	for t := d.FirstChild(r.s.root); t != xdoc.None; t = d.Next(t) {
		c, ok := r.class[t]
		if !ok || r.foreign(t) {
			continue
		}
		r.top, r.thrown = t, false
		if c == nil {
			name := d.Name(t)
			if c, ok := d.Attr(t, "Class"); ok {
				name = c
			}
			r.add(&BrokenRef{Kind: "class", Name: name, Field: name, def: t, throws: true}, t)
			continue
		}
		if !c.def || c.unknown {
			continue
		}
		// the order of the resolved element: what the farthest parent holds first
		ch := r.chain(t)
		for i := len(ch) - 1; i >= 0; i-- {
			p := ch[i]
			if r.foreign(p) {
				continue
			}
			k := parentWalk{p, c}
			bs, ok := r.parents[k]
			if !ok {
				was := r.thrown
				bs = nil
				r.sink, r.top, r.thrown = &bs, p, false
				r.fields(p, c)
				r.sink, r.top, r.thrown = &r.out, t, was
				r.parents[k] = bs
			}
			for _, b := range bs {
				if r.survives(b.node, p, t, ch[:i]) {
					x := *b
					x.def, x.Hidden = t, r.thrown
					r.thrown = r.thrown || b.throws
					r.out = append(r.out, &x)
				}
			}
		}
		n0 := len(r.out)
		r.fields(t, c)
		for _, b := range r.out[n0:] {
			b.def = t
		}
		if r.thrown {
			r.lost[r.s.defKey(t)] = true
		}
	}
	r.unsim = unsimulated(r.tops)
	kept := r.out[:0]
	for _, b := range r.out {
		if !r.unknowable(b) {
			kept = append(kept, b)
		}
	}
	r.out = kept
	for _, b := range r.out {
		b.In = r.s.defKey(b.def)
		if o := r.s.creator(r.tops, b.node); o != nil {
			b.Mod, b.File, b.Line = o.mod, o.file, o.op.Line
		} else if o, ok := r.origin[b.top]; ok {
			b.Mod, b.File, b.Line = o.mod, o.fact.File, o.fact.Line
		}
	}
}

// unknowable reports whether an operation that was not simulated (a Mod's own class, or one
// over the step budget) names b's missing thing or the Def b is in: it may add the one or
// rewrite the other.
func (r *refWalk) unknowable(b *BrokenRef) bool {
	if r.unsim[b.Name] {
		return true
	}
	for _, t := range [2]int32{b.def, b.top} {
		if x := r.d.Child(t, "defName"); x != xdoc.None && r.unsim[strings.TrimSpace(r.d.InnerText(x))] {
			return true
		}
		if n, ok := r.d.Attr(t, "Name"); ok && r.unsim[n] {
			return true
		}
	}
	return false
}

// unsimulated gathers the words of the operations whose effect is not known: a Mod's own
// class, one over the step budget, one whose XPath the engine could not take.
func unsimulated(tops []*topOp) map[string]bool {
	out := map[string]bool{}
	var text func(d *xdoc.Doc, n int32)
	text = func(d *xdoc.Doc, n int32) {
		for _, a := range d.Attrs(n) {
			nameWords(a.Value, out)
		}
		for c := d.FirstChild(n); c != xdoc.None; c = d.Next(c) {
			switch d.Kind(c) {
			case xdoc.KindText:
				nameWords(d.Text(c), out)
			case xdoc.KindElement:
				out[d.Name(c)] = true
				text(d, c)
			}
		}
	}
	for _, top := range tops {
		if (top.slow || top.err) && top.op.valDoc != nil {
			text(top.op.valDoc, top.op.node)
			continue
		}
		top.op.walk(func(o *Op) {
			if !o.Known && o.ran && o.valDoc != nil {
				text(o.valDoc, o.node)
			}
		})
	}
	return out
}

// nameWords adds the parts of s that can be the name of a Def or a class.
func nameWords(s string, out map[string]bool) {
	for _, w := range strings.FieldsFunc(s, func(c rune) bool {
		return !(c == '_' || c == '-' || c == '.' || c >= '0' && c <= '9' || unicode.IsLetter(c))
	}) {
		out[w] = true
	}
}

// chain is t's parents, the nearest first, as XmlInheritance picks them.
func (r *refWalk) chain(t int32) []int32 {
	var out []int32
	for n := 0; n < 64; n++ {
		pn, ok := r.d.Attr(t, "ParentName")
		if !ok {
			return out
		}
		p := r.parent(t, pn)
		if p == xdoc.None {
			return out
		}
		for _, x := range out {
			if x == p {
				return out
			}
		}
		out = append(out, p)
		t = p
	}
	return out
}

func (r *refWalk) pos(t int32) int {
	if o, ok := r.origin[t]; ok {
		return o.mod.Pos
	}
	return 0 // added by a patch: no Mod
}

func (r *refWalk) parent(t int32, name string) int32 {
	own := r.pos(t)
	best, bestPos := xdoc.None, 0
	free, first, firstPos := xdoc.None, xdoc.None, 0
	for _, c := range r.s.ix.ByName(name) {
		if mr, _ := r.d.Attr(c, "MayRequire"); !mayRequireOK(mr, "", r.active) {
			continue
		}
		p := r.pos(c)
		switch {
		case p == 0:
			if free == xdoc.None {
				free = c
			}
			continue
		case first == xdoc.None || p < firstPos:
			first, firstPos = c, p
		}
		if p <= own && p > bestPos {
			best, bestPos = c, p
		}
	}
	if own == 0 {
		if free != xdoc.None {
			return free
		}
		return first
	}
	if best != xdoc.None {
		return best
	}
	return free
}

// survives reports whether node n of parent p is still in what Def t inherits: no class
// between them (between, nearest to t first) nor t itself writes over it.
func (r *refWalk) survives(n, p, t int32, between []int32) bool {
	d := r.d
	var path []int32 // from the Def's own field down to n
	for x := n; x != p; x = d.Parent(x) {
		path = append([]int32{x}, path...)
	}
	for i := len(between); i >= 0; i-- {
		l := t
		if i > 0 {
			l = between[i-1]
		}
		if v, _ := d.Attr(l, "Inherit"); strings.EqualFold(v, "false") {
			return false
		}
		at := l
		for k, e := range path {
			if d.Name(e) == "li" {
				break
			}
			c := d.Child(at, d.Name(e))
			if c == xdoc.None {
				break
			}
			if k == len(path)-1 || len(d.Attrs(c)) > 0 || len(d.Attrs(e)) > 0 {
				return false // overwritten, or its attributes are
			}
			if f := d.FirstChild(c); f != xdoc.None && d.Kind(f) == xdoc.KindText {
				return false
			}
			at = c
		}
	}
	return true
}

// fields checks the children of n as the fields of class c.
func (r *refWalk) fields(n int32, c *xmlType) {
	d := r.d
	for x := d.FirstChild(n); x != xdoc.None; x = d.Next(x) {
		if d.Kind(x) != xdoc.KindElement || !r.checked(x) {
			continue
		}
		name := d.Name(x)
		f := c.field(name)
		if f == nil {
			if v, _ := d.Attr(x, "IgnoreIfNoMatchingField"); strings.EqualFold(v, "true") || c.ignored[strings.ToLower(name)] {
				continue
			}
			r.add(&BrokenRef{Kind: "field", Name: name, Type: c.Name}, x)
			continue
		}
		if f.shape == nil {
			f.shape = r.w.shapeOf(f.Type)
		}
		r.value(x, f.shape)
	}
}

// value checks element n, whose type has shape s.
func (r *refWalk) value(n int32, s *xmlShape) {
	d := r.d
	if len(d.Attrs(n)) > 0 {
		if v, _ := d.Attr(n, "IsNull"); strings.EqualFold(v, "true") {
			return
		}
		if cl, ok := d.Attr(n, "Class"); ok && s != opaque {
			t := r.w.find(cl, s.ns)
			if t == nil {
				r.class_(cl, n)
				if l := *r.sink; len(l) > 0 && l[len(l)-1].node == n {
					l[len(l)-1].throws = true
				}
				r.thrown = true
				return
			}
			s = r.w.shapeOfType(t)
		}
	}
	switch s.kind {
	case shapeDef:
		r.ref(n, d.InnerText(n), s.typ)
	case shapeType:
		if f := d.FirstChild(n); f != xdoc.None && d.Kind(f) == xdoc.KindText {
			v := strings.TrimSpace(d.Text(f))
			if v == "null" || v == "Null" {
				return
			}
			if r.w.find(v, "") == nil {
				r.class_(v, n)
			}
		}
	case shapeList:
		if s.elem.kind == shapeDef && s.elem.typ.Name == "Verse.SoundDef" {
			return // a list takes the undefined sound in silence (SoundDef.Named)
		}
		for x := d.FirstChild(n); x != xdoc.None; x = d.Next(x) {
			if d.Kind(x) == xdoc.KindElement && r.checked(x) && (d.Name(x) == "li" || s.elem.kind == shapeCustom) {
				r.value(x, s.elem)
			}
		}
	case shapeDict:
		for x := d.FirstChild(n); x != xdoc.None; x = d.Next(x) {
			if d.Kind(x) != xdoc.KindElement || !r.checked(x) {
				continue
			}
			if k := d.Child(x, "key"); k != xdoc.None {
				r.value(k, s.key)
			}
			if v := d.Child(x, "value"); v != xdoc.None {
				r.value(v, s.elem)
			}
		}
	case shapeClass:
		r.fields(n, s.typ)
	case shapeCustom:
		r.customValue(n, s.typ)
	}
}

func (r *refWalk) customValue(n int32, t *xmlType) {
	d, c := r.d, t.custom
	name := d.Name(n)
	refTo := func(x int32, field, v string) {
		if f := t.field(field); f != nil && v != "" {
			if f.shape == nil {
				f.shape = r.w.shapeOf(f.Type)
			}
			if f.shape.kind == shapeDef {
				r.ref(x, v, f.shape.typ)
			}
		}
	}
	for _, f := range c.CustomRefs {
		if name != "li" {
			refTo(n, f, name)
		}
	}
	if c.Name == "Verse.DefHyperlink" {
		if w := r.w.link(r.w.find(name, "")); w != nil && w.def {
			r.ref(n, d.InnerText(n), w)
		}
	}
	if c.Elements == nil {
		return
	}
	one := d.FirstChild(n)
	lone := one != xdoc.None && one == d.LastChild(n) && d.Kind(one) == xdoc.KindText
	if name == "li" {
		if lone {
			refTo(n, c.Elements[0], d.Text(one))
		}
		return
	}
	refTo(n, c.Elements[0], name)
	if lone {
		refTo(n, c.Elements[1], d.Text(one))
		return
	}
	for _, x := range d.Children(n) {
		refTo(x, d.Name(x), d.InnerText(x))
	}
}

func (r *refWalk) class_(name string, n int32) {
	if name = strings.TrimSpace(name); name == "" || strings.ContainsAny(name, "`[,") || strings.HasPrefix(name, "System.") || strings.HasPrefix(name, "UnityEngine.") || primitiveName[strings.TrimSuffix(name, "?")] || oldClass[name] {
		return
	}
	r.add(&BrokenRef{Kind: "class", Name: name}, n)
}

// oldClass: names the game itself still takes for a class it renamed
// (Verse.BackCompatibilityConverter_Universal).
var oldClass = map[string]bool{"Hediff_PsychicAmplifier": true, "Graphic_MotePulse": true, "Building_AncientUltraDiabolusRemains": true}

var primitiveName = map[string]bool{"int": true, "uint": true, "short": true, "ushort": true, "float": true, "double": true,
	"long": true, "ulong": true, "byte": true, "sbyte": true, "char": true, "bool": true, "decimal": true, "string": true}

// ref checks that a Def of class want named name is loaded.
func (r *refWalk) ref(n int32, name string, want *xmlType) {
	if name = strings.TrimSpace(name); name == "" {
		return
	}
	other := ""
	for _, l := range [2][]int32{r.s.ix.ByDefName(name), r.inherit[name]} {
		for _, t := range l {
			c, ok := r.class[t]
			if !ok {
				continue
			}
			// a Def of a class that is not there is that class's finding
			if c == nil || c.unknown || c.derives(want) {
				return
			}
			other = c.Name
		}
	}
	if want.Name == "Verse.AnimationDef" || want.Name == "Verse.GraphicStateDef" {
		return // the game makes them for flying animals, named by their textures
	}
	if want.Name == "Verse.SoundDef" && r.soundEvents()[name] || r.generated(name) {
		return
	}
	r.add(&BrokenRef{Kind: "def", Name: name, Type: want.Name, Other: other}, n)
}

// generatedPrefixes and generatedSuffixes: how the game names the Defs it makes in code from
// another Def (RimWorld.DefGenerator).
var (
	generatedPrefixes = []string{"Blueprint_Install_", "Blueprint_", "Frame_", "Meat_", "Corpse_", "UnnaturalCorpse_", "Techprint_", "Neurotrainer_",
		"Psytrainer_", "Administer_", "Make_", "GeneticChemicalDependency_", "WorkPriority_", "Trainable_", "Architect_", "MainTab_"}
	generatedSuffixes = []string{"_Rough", "_RoughHewn", "_Smooth", "Bulk"}
)

// generated reports whether the game makes a Def of this name from one that is loaded.
func (r *refWalk) generated(name string) bool {
	has := func(n string) bool { return len(r.s.ix.ByDefName(n)) > 0 || len(r.inherit[n]) > 0 }
	for _, p := range generatedPrefixes {
		if b, ok := strings.CutPrefix(name, p); ok && (has(b) || r.generated(b)) {
			return true
		}
	}
	for _, p := range generatedSuffixes {
		if b, ok := strings.CutSuffix(name, p); ok && (has(b) || r.generated(b)) {
			return true
		}
	}
	// a Mod's own code: a fixed part and the name of a loaded Def, with more between them or
	// not (Numbers_RimWorld_NeedDef_Beauty)
	for _, p := range r.parts {
		if b, ok := strings.CutPrefix(name, p); ok {
			for b != "" {
				if has(b) {
					return true
				}
				_, b, _ = strings.Cut(b, "_")
			}
		}
		if b, ok := strings.CutSuffix(name, p); ok && has(b) {
			return true
		}
	}
	// a template and what it is for (GeneTemplateDef_SkillDef), a carpet and its colour
	for i := 1; i < len(name); i++ {
		if a, b := name[:i], name[i:]; has(a) && (b[0] == '_' && has(b[1:]) || has(b) || has("Structure_"+b)) {
			return true
		}
	}
	return false
}

// soundEvents are the eventNames of the SoundDefs, by which SoundDef.Named also finds them.
func (r *refWalk) soundEvents() map[string]bool {
	if r.sounds == nil {
		r.sounds = map[string]bool{}
		for t, c := range r.class {
			if c == nil || c.Name != "Verse.SoundDef" {
				continue
			}
			for _, p := range append([]int32{t}, r.chain(t)...) {
				if e := r.d.Child(p, "eventNames"); e != xdoc.None {
					for _, x := range r.d.Children(e) {
						r.sounds[strings.TrimSpace(r.d.InnerText(x))] = true
					}
				}
			}
		}
	}
	return r.sounds
}
