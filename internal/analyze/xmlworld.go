package analyze

// What the game's XML loader knows of the classes of a list (05 §5.2 "Broken references"):
// Verse.GenTypes and Verse.DirectXmlToObjectNew of 1.6.4871 and 1.7.5041, which agree here.

import (
	"strings"

	"github.com/ToumanLin/RimArcho/internal/dotnet"
)

// xmlType is a class of the game or an enabled Mod with its base resolved.
type xmlType struct {
	dotnet.XMLType
	base    *xmlType
	linked  bool
	unknown bool // a base class is not in what was read
	fields  map[string]*xmlField
	lower   map[string]bool // every field and alias of the chain, lower case
	ignored map[string]bool
	custom  *xmlType // the class of the chain that declares LoadDataFromXmlCustom
	def     bool     // derives from Verse.Def
	shape   *xmlShape
}

type xmlField struct {
	dotnet.XMLField
	shape *xmlShape
}

// What the loader does with an element of a type.
type xmlShapeKind uint8

const (
	shapeOpaque xmlShapeKind = iota // not followed: text, numbers, enums, types not read
	shapeDef
	shapeType
	shapeList
	shapeDict
	shapeClass
	shapeCustom
)

type xmlShape struct {
	kind xmlShapeKind
	typ  *xmlType  // shapeDef, shapeClass, shapeCustom
	ns   string    // the namespace a Class="…" is searched in
	elem *xmlShape // list item, dictionary value
	key  *xmlShape
}

// xmlWorld is every class the game's XML loader can find with this list. A class is decoded
// when it is first asked for.
type xmlWorld struct {
	rows   []xmlRow
	exact  map[string]int32 // full name, lower case → rows: the first assembly's
	short  map[string]int32 // name alone, of the namespaces the game searches: the last assembly's
	shapes map[string]*xmlShape
	def    *xmlType
}

type xmlRow struct {
	line string // dotnet.DecodeXMLType's
	typ  *xmlType
}

// ignoredNamespaces is GenTypes.IgnoredNamespaceNames in its order.
var ignoredNamespaces = []string{"RimWorld", "Verse", "LudeonTK", "Verse.AI", "Verse.AI.Group", "Verse.Sound", "Verse.Grammar",
	"RimWorld.Planet", "RimWorld.BaseGen", "RimWorld.QuestGen", "RimWorld.SketchGen", "System"}

var ignoredNamespace = func() map[string]bool {
	m := map[string]bool{"": true}
	for _, n := range ignoredNamespaces {
		m[n] = true
	}
	return m
}()

func newXMLWorld() *xmlWorld {
	return &xmlWorld{exact: map[string]int32{}, short: map[string]int32{}, shapes: map[string]*xmlShape{}}
}

func typeNamespace(full string) string {
	if i := strings.IndexByte(full, '+'); i >= 0 {
		full = full[:i]
	}
	if i := strings.LastIndexByte(full, '.'); i >= 0 {
		return full[:i]
	}
	return ""
}

// add adds an assembly's classes, in the order the game loads the assemblies.
func (w *xmlWorld) add(lines []string) {
	for _, l := range lines {
		name := dotnet.XMLTypeName(l)
		n := int32(len(w.rows))
		w.rows = append(w.rows, xmlRow{line: l})
		k := strings.ToLower(name)
		if _, ok := w.exact[k]; !ok {
			w.exact[k] = n
		}
		if ns := typeNamespace(name); ignoredNamespace[ns] {
			if i := strings.LastIndexAny(name, ".+"); i >= 0 {
				name = name[i+1:]
			}
			w.short[name] = n
		}
	}
	if w.def == nil {
		w.def = w.named("verse.def")
	}
}

// at is the class of a row.
func (w *xmlWorld) at(n int32) *xmlType {
	r := &w.rows[n]
	if r.typ == nil {
		r.typ = &xmlType{XMLType: dotnet.DecodeXMLType(r.line)}
	}
	return r.typ
}

// named is the class of a full name in lower case.
func (w *xmlWorld) named(lower string) *xmlType {
	if n, ok := w.exact[lower]; ok {
		return w.at(n)
	}
	return nil
}

// find is GenTypes.GetTypeInAnyAssembly: what a class name in XML means in namespace ns.
func (w *xmlWorld) find(name, ns string) *xmlType {
	if ignoredNamespace[ns] {
		if n, ok := w.short[name]; ok {
			return w.at(n)
		}
	}
	l := strings.ToLower(name)
	if t := w.named(l); t != nil {
		return t
	}
	if ns != "" && ignoredNamespace[ns] {
		if t := w.named(strings.ToLower(ns) + "." + l); t != nil {
			return t
		}
	}
	for _, n := range ignoredNamespaces {
		if t := w.named(strings.ToLower(n) + "." + l); t != nil {
			return t
		}
	}
	return nil
}

// link resolves t's base classes and gathers what they add.
func (w *xmlWorld) link(t *xmlType) *xmlType {
	if t == nil || t.linked {
		return t
	}
	t.linked = true
	t.def = t == w.def
	if t.Custom {
		t.custom = t
	}
	t.lower, t.ignored = map[string]bool{}, map[string]bool{}
	for _, n := range t.Ignored {
		t.ignored[strings.ToLower(n)] = true
	}
	t.fields = make(map[string]*xmlField, len(t.Fields))
	for _, f := range t.Fields {
		t.fields[f.Name] = &xmlField{XMLField: f}
		t.lower[strings.ToLower(f.Name)] = true
		for _, a := range f.Alias {
			t.lower[strings.ToLower(a)] = true
		}
	}
	switch {
	case t.Base == "" || t.Base == "System.Object" || t.Base == "System.ValueType" || t.Base == "System.Enum" || t.Base == "System.MulticastDelegate":
		return t
	case strings.ContainsAny(t.Base, "<!"):
		t.unknown = true
		return t
	}
	b := w.link(w.named(strings.ToLower(t.Base)))
	if b == nil || b.Name != t.Base || b.lower == nil {
		t.unknown = true
		return t
	}
	t.base, t.unknown, t.def = b, b.unknown, t.def || b.def
	if t.custom == nil {
		t.custom = b.custom
	}
	for k := range b.lower {
		t.lower[k] = true
	}
	for k := range b.ignored {
		t.ignored[k] = true
	}
	return t
}

// field finds a field of t as the loader does: its name, then any case, then an alias.
func (t *xmlType) field(name string) *xmlField {
	for c := t; c != nil; c = c.base {
		if f := c.fields[name]; f != nil {
			return f
		}
	}
	for c := t; c != nil; c = c.base {
		if !c.lower[strings.ToLower(name)] {
			return nil
		}
		for _, f := range c.fields {
			if strings.EqualFold(f.Name, name) {
				return f
			}
			for _, a := range f.Alias {
				if strings.EqualFold(a, name) {
					return f
				}
			}
		}
	}
	return nil
}

// derives reports whether t is base or derives from it.
func (t *xmlType) derives(base *xmlType) bool {
	for c := t; c != nil; c = c.base {
		if c == base || c.Name == base.Name { // a Mod may bring its own copy of a class
			return true
		}
	}
	return false
}

var opaque = &xmlShape{}

// shapeOf is the shape of a field's type as SigKey writes it.
func (w *xmlWorld) shapeOf(sig string) *xmlShape {
	if s := w.shapes[sig]; s != nil {
		return s
	}
	w.shapes[sig] = opaque // a type that holds itself
	s := opaque
	name, args := sig, []string(nil)
	if i := strings.IndexByte(sig, '<'); i >= 0 && strings.HasSuffix(sig, ">") {
		name, args = sig[:i], splitTypeArgs(sig[i+1:len(sig)-1])
	}
	switch {
	case sig == "System.Type":
		s = &xmlShape{kind: shapeType}
	case name == "System.Nullable`1" && len(args) == 1:
		s = w.shapeOf(args[0])
	case name == "System.Collections.Generic.List`1" && len(args) == 1:
		s = &xmlShape{kind: shapeList, elem: w.shapeOf(args[0]), ns: "System.Collections.Generic"}
	case name == "System.Collections.Generic.Dictionary`2" && len(args) == 2:
		s = &xmlShape{kind: shapeDict, key: w.shapeOf(args[0]), elem: w.shapeOf(args[1]), ns: "System.Collections.Generic"}
	case args == nil && !strings.ContainsAny(sig, "[&*!`"):
		if t := w.named(strings.ToLower(sig)); t != nil && t.Name == sig {
			s = w.shapeOfType(t)
		}
	}
	w.shapes[sig] = s
	return s
}

func (w *xmlWorld) shapeOfType(t *xmlType) *xmlShape {
	if t.shape == nil {
		t.shape = w.newShape(t)
	}
	return t.shape
}

func (w *xmlWorld) newShape(t *xmlType) *xmlShape {
	w.link(t)
	s := &xmlShape{typ: t, ns: typeNamespace(t.Name)}
	switch {
	case t.Enum || t.Base == "System.MulticastDelegate":
		return opaque
	case t.def:
		s.kind = shapeDef
	case t.custom != nil:
		s.kind = shapeCustom
	case t.unknown:
		return opaque
	default:
		s.kind = shapeClass
	}
	return s
}

func splitTypeArgs(s string) []string {
	var out []string
	depth, from := 0, 0
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case '<':
			depth++
		case '>':
			depth--
		case ',':
			if depth == 0 {
				out = append(out, s[from:i])
				from = i + 1
			}
		}
	}
	return append(out, s[from:])
}
