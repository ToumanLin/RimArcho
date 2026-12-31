package app

import (
	"fmt"
	"slices"
	"strings"

	"github.com/ToumanLin/RimArcho/internal/dotnet"
	"github.com/ToumanLin/RimArcho/internal/logs"
)

// The Mod that asks for what is not there (06 §3): the runtime names the type or member it did
// not find, never who asked. It throws where the asking method is compiled or where all types of
// an assembly are listed, so the stack shows whoever called or listed it. The metadata of the
// enabled Mods' DLLs says who refers to it.

// lostRef is a type or member the runtime did not find.
type lostRef struct {
	owner  string // full type name, '+' for nested types
	member string // "" for a type
	params int    // of a method
	method bool
	scope  string // the assembly a type was looked for in ("" for a member)
}

func (l lostRef) String() string {
	if l.member == "" {
		return l.owner
	}
	return l.owner + "." + l.member
}

// lostRefs reads what the runtime did not find from an error's text.
func lostRefs(text string) []lostRef {
	var out []lostRef
	add := func(l lostRef) {
		if !slices.Contains(out, l) && len(out) < 8 {
			out = append(out, l)
		}
	}
	for _, m := range loadTypeRe.FindAllStringSubmatch(text, -1) {
		add(lostRef{owner: strings.ReplaceAll(m[1], "/", "+"), scope: m[2]})
	}
	for _, m := range noMemberRe.FindAllStringSubmatch(text, -1) {
		l := lostRef{owner: strings.ReplaceAll(m[1]+m[4], "/", "+"), member: m[2] + m[5], method: m[5] == ""}
		if l.method {
			l.params = len(dotnet.SplitParams(m[3]))
		}
		add(l)
	}
	return out
}

// namedIn reports that a has the names a reference to it needs.
func (l lostRef) namedIn(a *dotnet.Assembly) bool {
	return a.HasName(l.owner[strings.LastIndexAny(l.owner, ".+")+1:]) && (l.member == "" || a.HasName(l.member))
}

// usedBy reports among an assembly's references one to the type, the method (with that many
// parameters) or the field. A type counts in the assembly it was looked for in: the same name
// elsewhere is there.
func (l lostRef) usedBy(refs []dotnet.APIRef) bool {
	for _, r := range refs {
		if r.Owner != l.owner {
			continue
		}
		if l.member == "" {
			if strings.EqualFold(r.Scope, l.scope) {
				return true
			}
			continue
		}
		if r.Name != l.member || (r.Kind == 'M') != l.method {
			continue
		}
		if !l.method {
			return true
		}
		if i := strings.IndexByte(r.Text, '('); i >= 0 && len(dotnet.SplitParams(strings.TrimSuffix(r.Text[i+1:], ")"))) == l.params {
			return true
		}
	}
	return false
}

// lostQuery is the search for the Mods that refer to what an error says is not there (nil when it
// names nothing, when a source is known, or when an older copy of the library explains it).
func lostQuery(lc *LogCluster) *refQuery {
	if lc.olderCopy || hasSource(lc) {
		return nil
	}
	switch lc.Class {
	case logs.ClassException, logs.ClassHarmony, logs.ClassModReport, logs.ClassXMLLoad:
	default:
		return nil
	}
	if ls := lostRefs(lc.First.Message + "\n" + strings.Join(lc.First.Extra, "\n")); len(ls) > 0 {
		return &refQuery{lc: lc, lost: ls}
	}
	return nil
}

// walks reports an error thrown inside reflection: code that lists the types of all assemblies or
// reads the bodies of methods meets the faults of others. Code that runs fails at its own.
func walks(e *logs.Entry) bool {
	for _, fr := range e.Frames {
		if fr.Caller {
			continue
		}
		return !strings.Contains(fr.Method, "Invoke") && (strings.HasPrefix(fr.Type, "System.Reflection.") || strings.HasPrefix(fr.Type, "System.ModuleHandle") ||
			strings.HasPrefix(fr.Type, "System.Runtime") || strings.HasPrefix(fr.Type, "System.MonoCustomAttrs"))
	}
	return false
}

// lostUsers names the Mod whose code asks for the lost type or member, when there is no source yet:
// a known source that fails there may ask for it in the player's version of that Mod, which can
// differ from the copy read here. Of the Mods the cluster lists already (their code or patches are
// on the stack) it is the only one that does; else the only enabled Mod that does. When several
// fit, the runtime reached the use in one of them, and nothing says in which: nobody is named.
func (cx *attrCtx) lostUsers(lc *LogCluster, hits []refHit, q int) {
	what := map[string]string{} // Mod → what it refers to
	for _, h := range hits {
		if h.q == q && what[h.inst] == "" {
			what[h.inst] = h.name + " (" + h.file + ")"
		}
	}
	var listed []string
	for _, at := range lc.Attr {
		if what[at.Instance] != "" && !slices.Contains(listed, at.Instance) {
			listed = append(listed, at.Instance)
		}
	}
	user := ""
	switch {
	case hasSource(lc):
	case len(listed) == 1:
		user = listed[0]
	case len(listed) == 0 && len(what) == 1:
		for id := range what {
			user = id
		}
	}
	if user == "" {
		return
	}
	cx.yieldFirst(lc, user, RoleSource, fmt.Sprintf("its code uses %s, which is not in the game or in any enabled Mod", what[user]))
	lc.next("archo source " + cx.st.Ix.Ref(user))
	cx.rank(lc)
}
