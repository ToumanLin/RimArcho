package analyze

import (
	"regexp"
	"slices"
	"strings"

	"github.com/ToumanLin/RimArcho/internal/xdoc"
)

// PatchTarget is one Def a Mod's Patches XML addresses, kept with the Mod's Def facts so a
// Mod with only patches can be told by what it changes (suggested tags, 07 §6.1): the Def
// type ("*" when the XPath does not say), its defName or Name, and the first element the
// XPath goes into below it ("graphicData", "statBases"; "" for the Def itself).
type PatchTarget struct {
	Type, Key, Field string
}

// MaxPatchTargets bounds what one Mod keeps.
const MaxPatchTargets = 200

var fieldAfter = regexp.MustCompile(`^\s*/\s*([A-Za-z_][\w.]*)`)

// patchTargets lists the Defs the operations address, each once, nested operations
// included (Sequence, FindMod, Conditional).
func patchTargets(ops []*Op) []PatchTarget {
	var out []PatchTarget
	seen := map[PatchTarget]bool{}
	var walk func(o *Op)
	walk = func(o *Op) {
		if o == nil || len(out) >= MaxPatchTargets {
			return
		}
		if o.XPath != "" {
			for _, t := range xpathTargets(o.XPath) {
				if !seen[t] && len(out) < MaxPatchTargets {
					seen[t] = true
					out = append(out, t)
				}
			}
		}
		walk(o.match)
		walk(o.nomatch)
		for _, c := range o.ops {
			walk(c)
		}
	}
	for _, o := range ops {
		walk(o)
	}
	return out
}

// xpathTargets reads Defs/Type[defName="X" or …]/field from one XPath.
func xpathTargets(xp string) []PatchTarget {
	var out []PatchTarget
	for _, m := range targetRe.FindAllStringSubmatchIndex(xp, -1) {
		typ, sel := xp[m[2]:m[3]], xp[m[4]:m[5]]
		field := ""
		if f := fieldAfter.FindStringSubmatch(xp[m[1]:]); f != nil {
			field = f[1]
		}
		for _, k := range keyRe.FindAllStringSubmatch(sel, -1) {
			out = append(out, PatchTarget{Type: typ, Key: k[2] + k[3], Field: field})
		}
	}
	if len(out) == 0 {
		for _, k := range defNameRe.FindAllStringSubmatch(xp, -1) {
			out = append(out, PatchTarget{Type: "*", Key: k[1] + k[2]})
		}
	}
	return out
}

// patchFileOps parses one Patches file's top-level operations ("" document: none).
func patchFileOps(names *xdoc.Names, evs []xdoc.Event) []*Op {
	pd := xdoc.New(names)
	pd.Build(pd.Root(), evs, false, true)
	de := pd.DocElement()
	if de == xdoc.None || pd.Name(de) != "Patch" {
		return nil
	}
	var ops []*Op
	for _, c := range pd.Children(de) {
		if pd.Name(c) == "Operation" {
			ops = append(ops, parseOp(pd, c))
		}
	}
	return ops
}

// RemovedDefs lists the Defs that a Patches file takes out of the game: "Type/defName" → the
// line of the PatchOperationRemove whose XPath selects the Def itself, nested operations
// (Sequence, FindMod, Conditional) included. Whether an operation ran is not looked at.
func RemovedDefs(b []byte) map[string]int {
	out := map[string]int{}
	for _, top := range ParsePatches(b) {
		top.walk(func(o *Op) {
			if o.Class != "PatchOperationRemove" {
				return
			}
			for _, t := range xpathTargets(o.XPath) {
				if k := t.Type + "/" + t.Key; t.Field == "" && t.Type != "*" && out[k] == 0 {
					out[k] = max(o.Line, 1)
				}
			}
		})
	}
	return out
}

// ParsePatches is a Patches file's top-level operations (nil when the file is no XML).
func ParsePatches(b []byte) []*Op {
	evs, err := xdoc.Parse(b)
	if err != nil {
		return nil
	}
	return patchFileOps(xdoc.NewNames(), evs)
}

// Touched is what a patch operation does below the Defs of one name.
type Touched struct {
	Own    map[string]bool // direct children of the Def that it writes, takes out or goes into
	Inside map[string]bool // all elements below the Def, these included
	Gone   map[string]bool // elements it replaces or takes out as a whole
}

// Touches reads o and its nested operations. name is the Def's defName or Name; an XPath that
// selects Defs in another way counts for every name. A test touches nothing. An operation of a
// Mod's own class uses its elements as it likes, so they only count as inside.
func (o *Op) Touches(name string) Touched {
	t := Touched{map[string]bool{}, map[string]bool{}, map[string]bool{}}
	o.walk(func(o *Op) {
		switch o.Class {
		case "PatchOperation", "PatchOperationSequence", "PatchOperationTest", "PatchOperationConditional", "PatchOperationFindMod":
			return
		}
		if ts := xpathTargets(o.XPath); len(ts) > 0 && !slices.ContainsFunc(ts, func(x PatchTarget) bool { return x.Key == name }) {
			return
		}
		if !o.Known {
			o.inside(o.node, &t)
			delete(t.Inside, "xpath")
		}
		for _, path := range belowDef(o.XPath) {
			o.touch(path, &t)
		}
	})
	return t
}

// touch adds what o does at one path below the Def ("" is a step of any depth).
func (o *Op) touch(path []string, t *Touched) {
	for i, s := range path {
		if s != "" {
			t.Inside[s] = true
			t.Own[s] = t.Own[s] || i == 0
		}
	}
	if (o.Class == "PatchOperationReplace" || o.Class == "PatchOperationRemove") && len(path) > 0 {
		t.Gone[path[len(path)-1]] = true
	}
	if o.Class == "PatchOperationSetName" && o.name != "" {
		t.Inside[o.name] = true
		t.Own[o.name] = t.Own[o.name] || len(path) == 1
	}
	if o.value == xdoc.None {
		return
	}
	o.inside(o.value, t)
	at := o.value // its children stand where the path ends …
	depth := len(path)
	switch o.Class {
	case "PatchOperationReplace", "PatchOperationInsert": // … or beside it: a new Def, or its fields
		if depth--; depth < 0 {
			for _, def := range o.valDoc.Children(at) {
				for _, c := range o.valDoc.Children(def) {
					t.Own[o.valDoc.Name(c)] = true
				}
			}
			return
		}
	case "PatchOperationAddModExtension":
		t.Own["modExtensions"] = true
		return
	}
	if depth == 0 {
		for _, c := range o.valDoc.Children(at) {
			t.Own[o.valDoc.Name(c)] = true
		}
	}
}

// inside adds the names of all elements below n.
func (o *Op) inside(n int32, t *Touched) {
	for _, c := range o.valDoc.Children(n) {
		t.Inside[o.valDoc.Name(c)] = true
		o.inside(c, t)
	}
}

// belowDef reads the steps that an XPath takes below Defs/Type, one list for each part of a union.
// A step of any depth ("//") is "".
func belowDef(xp string) [][]string {
	var plain strings.Builder // the XPath without its predicates
	depth := 0
	for _, r := range xp {
		switch {
		case r == '[':
			depth++
		case r == ']':
			depth--
		case depth == 0:
			plain.WriteRune(r)
		}
	}
	var out [][]string
	for part := range strings.SplitSeq(plain.String(), "|") {
		steps := strings.Split(strings.TrimLeft(strings.TrimSpace(part), "/"), "/")
		if s := strings.TrimSpace(steps[0]); s == "Defs" || s == "*" {
			steps = steps[1:]
		}
		if len(steps) == 0 {
			continue
		}
		path := []string{}
		for _, s := range steps[1:] { // after the Def's type
			s = strings.TrimSpace(s)
			if strings.HasPrefix(s, "@") || strings.HasSuffix(s, ")") {
				break
			}
			path = append(path, s)
		}
		out = append(out, path)
	}
	return out
}
