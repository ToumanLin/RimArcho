package analyze

import (
	"regexp"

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
	evs, err := xdoc.Parse(b)
	if err != nil {
		return nil
	}
	out := map[string]int{}
	for _, top := range patchFileOps(xdoc.NewNames(), evs) {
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
