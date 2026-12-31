package app

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/ToumanLin/RimArcho/internal/analyze"
	"github.com/ToumanLin/RimArcho/internal/store"
)

// Defs as the other Mods' patches left them (06 §3). A def a log complains about is its own Mod's
// work, unless a patch of another Mod took it out of the game or changed it, or changed what it
// refers to. RimArcho's analysis knows which defs every patch operation touched.

// configErrRe is the game checking a loaded def: the def's name.
var configErrRe = regexp.MustCompile(`^(?:Config error in|Exception in ConfigErrors\(\) of) ([^\s:]+): `)

// patchIndex is what the patches of the enabled Mods touched, read once per log.
type patchIndex struct {
	byTarget map[string][]*analyze.PatchFact // "ThingDef/Gun_A", "ThingDef@BaseGun"
	byName   map[string]map[string]bool      // "Gun_A" → the Mods that patch a def of that name
	removed  map[string]map[string]int       // patch file → analyze.RemovedDefs
	ops      map[string][]*analyze.Op        // patch file → its operations
}

func (cx *attrCtx) patches() *patchIndex {
	if cx.patchMemo != nil {
		return cx.patchMemo
	}
	x := &patchIndex{byTarget: map[string][]*analyze.PatchFact{}, byName: map[string]map[string]bool{}, removed: map[string]map[string]int{}, ops: map[string][]*analyze.Op{}}
	cx.patchMemo = x
	if cx.run == nil {
		return x
	}
	fs, _ := cx.a.Store.PatchFacts(cx.run.ID, store.PatchFilter{})
	for _, f := range fs {
		if cx.st.Position(f.Instance) == 0 {
			continue
		}
		for _, t := range f.Targets {
			x.byTarget[t] = append(x.byTarget[t], f)
			if i := strings.IndexAny(t, "/@"); i >= 0 {
				n := t[i+1:]
				if x.byName[n] == nil {
					x.byName[n] = map[string]bool{}
				}
				x.byName[n][f.Instance] = true
			}
		}
	}
	return x
}

// removers are the enabled Mods whose patch takes the def out of the game, with where.
func (cx *attrCtx) removers(typ, name string) map[string]string {
	x := cx.patches()
	out := map[string]string{}
	for _, f := range x.byTarget[typ+"/"+name] {
		m := cx.st.Ix.ByID[f.Instance]
		if m == nil || out[f.Instance] != "" || cx.official(f.Instance) || f.Result != analyze.ResultOK {
			continue
		}
		p := filepath.Join(cx.st.Ix.ModDir(m), filepath.FromSlash(f.File))
		gone, ok := x.removed[p]
		if !ok {
			b, _ := os.ReadFile(p)
			gone = analyze.RemovedDefs(b)
			x.removed[p] = gone
		}
		if line := gone[typ+"/"+name]; line > 0 {
			out[f.Instance] = fmt.Sprintf("%s:%d", f.File, line)
		}
	}
	return out
}

// removedDef explains a reference to a def that an enabled Mod or the game does define: the Mod
// whose patch removes it is the source. Who asks for it rightly expects it to be there.
func (cx *attrCtx) removedDef(lc *LogCluster, typ, name string) {
	rm := cx.removers(typ, name)
	if len(rm) == 0 || len(rm) > 3 {
		return
	}
	for _, at := range lc.Attr {
		if at.Role == RoleSource && rm[at.Instance] == "" {
			cx.demote(lc, at.Instance, "asks for a def that another Mod's patch removes", true)
		}
	}
	for id, at := range rm {
		lc.add(id, RoleSource, fmt.Sprintf("its patch removes %s %s from the game (%s)", typ, name, at))
		lc.next("archo mod " + cx.st.Ix.Ref(id))
	}
	lc.removed = true
}

// configError names the Mod whose def fails the game's own checks. Nobody is the source when the
// values that fail may be another's: a patch of another Mod touches the def, a def it refers to
// or a parent of either; the message names a def that X's own XML does not (a clash with another
// def, a link that was added); or X's type is the Mod's own class, whose checks its author's defs
// pass until something else changes the game around them.
func (cx *attrCtx) configError(lc *LogCluster) {
	m := configErrRe.FindStringSubmatch(lc.First.Message)
	if m == nil || hasSource(lc) {
		return
	}
	name := m[1]
	ds := cx.enabledDefs(name)
	if base := impliedBase(name); len(ds) == 0 && base != "" {
		ds = cx.enabledDefs(base) // Make_X is the recipe the game writes for X
	}
	if len(ds) == 0 {
		return
	}
	// The game keeps the def of the Mod that loads last.
	d := ds[len(ds)-1]
	if cx.official(d.Instance) {
		return
	}
	said, fields := lc.First.Message[len(m[0]):], checkedFields(lc.First.Message)
	others := cx.patchedAround(d, fields)
	// The message can name a second def (the animal whose meat it uses): a patch of that one counts.
	for _, w := range uniqStr(wordRe.FindAllString(said, -1)) {
		if w == name || w == d.DefName {
			continue
		}
		if ds := cx.enabledDefs(w); len(ds) > 0 {
			for _, id := range cx.patchedAround(ds[len(ds)-1], fields) {
				if id != d.Instance && !slices.Contains(others, id) {
					others = append(others, id)
				}
			}
		}
	}
	if len(fields) > 0 && len(others) == 1 {
		lc.add(others[0], RoleSource, fmt.Sprintf("its patch changes what the game checks here (%s) in %s or a def it is built on", strings.NewReplacer("/", "", "-", "").Replace(strings.Join(fields, ", ")), d.DefName))
		lc.add(d.Instance, RoleMentioned, fmt.Sprintf("defines %s %s (%s:%d), which fails the game's check", d.Type, d.DefName, d.File, d.Line))
		return
	}
	if len(others) == 0 && strings.Contains(lc.First.Message, "trailing whitespace") && !cx.endsInSpace(d, m[1]) {
		lc.add(d.Instance, RoleMentioned, fmt.Sprintf("defines %s %s (%s:%d); the space at the end is in none of its files: a translation has it", d.Type, d.DefName, d.File, d.Line))
		return
	}
	if len(others) == 0 && (strings.Contains(d.Type, ".") || !cx.namesOwn(d, name, said)) {
		lc.add(d.Instance, RoleMentioned, fmt.Sprintf("defines %s %s (%s:%d), which fails a check that its own XML does not explain", d.Type, d.DefName, d.File, d.Line))
		return
	}
	if len(others) == 0 {
		lc.add(d.Instance, RoleSource, fmt.Sprintf("defines %s %s (%s:%d), which fails the game's check", d.Type, d.DefName, d.File, d.Line))
		return
	}
	lc.add(d.Instance, RoleMentioned, fmt.Sprintf("defines %s %s (%s:%d), which fails the game's check, but patches of other Mods change it or what it refers to", d.Type, d.DefName, d.File, d.Line))
	if len(others) <= 3 {
		for _, id := range others {
			lc.add(id, RolePatcher, "patches "+d.DefName+" or a def it is built on")
		}
	}
}

// wordRe is a word of a message that can be a def's name.
var wordRe = regexp.MustCompile(`\b[A-Z]\w{2,}`)

// namesOwn reports that the XML of the def has every other def the message names, twice when the
// message says that it is there more than once.
func (cx *attrCtx) namesOwn(d analyze.DefFact, name, said string) bool {
	m := cx.st.Ix.ByID[d.Instance]
	if m == nil {
		return false
	}
	count := map[string]int{}
	xmlRefs(defBytes(filepath.Join(cx.st.Ix.ModDir(m), filepath.FromSlash(d.File)), d.Type, d.Line), func(_, s []byte, _ bool, _ int) { count[string(s)]++ })
	want := 1
	if strings.Contains(said, "more than once") {
		want = 2
	}
	for _, w := range uniqStr(wordRe.FindAllString(said, -1)) {
		if w != name && w != d.DefName && count[w] < want && len(cx.enabledDefs(w)) > 0 {
			return false
		}
	}
	return true
}

// enabledDefs are the defs of that name in the enabled Mods and the game, in load order.
func (cx *attrCtx) enabledDefs(name string) []analyze.DefFact {
	all, _ := cx.defsNamed(name, false)
	var ds []analyze.DefFact
	for _, d := range all {
		if cx.st.Position(d.Instance) > 0 {
			ds = append(ds, d)
		}
	}
	slices.SortStableFunc(ds, func(a, b analyze.DefFact) int { return cx.st.Position(a.Instance) - cx.st.Position(b.Instance) })
	return ds
}

// patchedAround are the other Mods whose patches touch the def, a def its XML names, or a parent
// of one of them.
// With fields, only patches that name one of them count: another change cannot have failed the check.
func (cx *attrCtx) patchedAround(d analyze.DefFact, fields []string) []string {
	x := cx.patches()
	found := map[string]bool{}
	note := func(name string) {
		for id := range x.byName[name] {
			// The game's own content is never at fault, and its patches fit its own checks.
			if id != d.Instance && !found[id] && !cx.official(id) && (len(fields) == 0 || cx.patchNames(id, name, fields)) {
				found[id] = true
			}
		}
	}
	parents := func(d analyze.DefFact) {
		for n := 0; d.Parent != "" && n < 6; n++ {
			note(d.Parent)
			ps, _ := cx.defsNamed(d.Parent, true)
			i := slices.IndexFunc(ps, func(p analyze.DefFact) bool { return p.Type == d.Type && cx.st.Position(p.Instance) > 0 })
			if i < 0 {
				return
			}
			d = ps[i]
		}
	}
	note(d.DefName)
	parents(d)
	if m := cx.st.Ix.ByID[d.Instance]; m != nil {
		n := 0
		for _, name := range defTexts(filepath.Join(cx.st.Ix.ModDir(m), filepath.FromSlash(d.File)), d.Type, d.Line) {
			if n++; n > 60 {
				break
			}
			note(name)
			if rs := cx.enabledDefs(name); len(rs) > 0 {
				parents(rs[len(rs)-1])
			}
		}
	}
	var out []string
	for id := range found {
		out = append(out, id)
	}
	slices.SortFunc(out, func(a, b string) int { return cx.st.Position(a) - cx.st.Position(b) })
	return out
}

// endsInSpace reports that the def's description ends with a space or a line break, in its XML or in
// a translation its own Mod ships. A recipe the game wrote (Make_X) has the text of X.
func (cx *attrCtx) endsInSpace(d analyze.DefFact, name string) bool {
	m := cx.st.Ix.ByID[d.Instance]
	if m == nil {
		return false
	}
	dir := cx.st.Ix.ModDir(m)
	spaced := func(b []byte, tag string) bool {
		_, b, ok := bytes.Cut(b, []byte("<"+tag+">"))
		b, _, end := bytes.Cut(b, []byte("</"+tag+">"))
		return ok && end && len(b) > 0 && len(bytes.TrimRight(b, " \t\r\n")) < len(b)
	}
	if spaced(defBytes(filepath.Join(dir, filepath.FromSlash(d.File)), d.Type, d.Line), "description") {
		return true
	}
	found := false
	_ = filepath.WalkDir(dir, func(p string, e os.DirEntry, err error) error {
		if err != nil || found {
			return filepath.SkipAll
		}
		if e.IsDir() {
			if notText[strings.ToLower(e.Name())] {
				return filepath.SkipDir
			}
			return nil
		}
		if strings.EqualFold(filepath.Ext(p), ".xml") && strings.Contains(filepath.ToSlash(p), "/DefInjected/") {
			if b, err := os.ReadFile(p); err == nil {
				found = spaced(b, name+".description") || spaced(b, d.DefName+".description")
			}
		}
		return nil
	})
	return found
}

// notText are a Mod's folders that hold no translation and can hold thousands of files.
var notText = map[string]bool{"textures": true, "sounds": true, "assemblies": true, "defs": true, "patches": true, "source": true, ".git": true}

// checks are the game's def checks that read a few fields only: a part of the message → what a patch
// must touch to decide it (ThingDef.ConfigErrors, Def.ConfigErrors, VerbProperties). "/x" is the
// def's own field x, "-x" an x replaced or taken out as a whole, "x" an element at any depth.
var checks = []struct {
	said   string
	fields []string
}{
	{"description has trailing whitespace", []string{"/description"}},
	{"label contains illegal", []string{"/label"}},
	{"null compClass", []string{"/comps", "compClass"}},
	{"has null thingClass", []string{"/thingClass"}},
	{"thingClass is not a ThingWithComps", []string{"/thingClass", "/comps"}},
	{"hediffClass is not HediffWithComps", []string{"/hediffClass", "/comps"}},
	{"incorrect forcedMiss settings", []string{"/verbs", "forcedMissRadius", "projectile", "explosionRadius", "/thingClass", "defaultProjectile", "verbClass"}},
	{"does not have an authored mass value", []string{"Mass", "-statBases"}},
	{"ends with a numerical digit", []string{"/defName"}},
	{"is not in any thing category", []string{"/thingCategories", "/minifiedDef"}},
	{"tries to use meat from", []string{"useMeatFrom"}},
	{"can't be worn together", []string{"bodyPartGroups", "layers", "apparelRequired"}},
	{"more than once on", []string{"/descriptionHyperlinks"}},
}

// checkedFields are the fields that the check behind a config error reads (nil when not known).
func checkedFields(msg string) []string {
	for _, c := range checks {
		if strings.Contains(msg, c.said) {
			return c.fields
		}
	}
	return nil
}

// patchNames reports an operation of the Mod on a def of that name that touches one of the fields.
func (cx *attrCtx) patchNames(id, name string, fields []string) bool {
	m := cx.st.Ix.ByID[id]
	if m == nil {
		return false
	}
	x := cx.patches()
	for t, fs := range x.byTarget {
		if i := strings.IndexAny(t, "/@"); i < 0 || t[i+1:] != name {
			continue
		}
		for _, f := range fs {
			if f.Instance != id {
				continue
			}
			p := filepath.Join(cx.st.Ix.ModDir(m), filepath.FromSlash(f.File))
			ops, ok := x.ops[p]
			if !ok {
				b, _ := os.ReadFile(p)
				ops = analyze.ParsePatches(b)
				x.ops[p] = ops
			}
			i := slices.IndexFunc(ops, func(o *analyze.Op) bool { return o.Line == f.Line })
			if i < 0 {
				continue
			}
			on := ops[i].Touches(name)
			for _, n := range fields {
				if on.Own[strings.TrimPrefix(n, "/")] && n[0] == '/' || on.Gone[strings.TrimPrefix(n, "-")] && n[0] == '-' || on.Inside[n] {
					return true
				}
			}
		}
	}
	return false
}

// afterLines is b without its first n lines.
func afterLines(b []byte, n int) []byte {
	for ; n > 0; n-- {
		i := bytes.IndexByte(b, '\n')
		if i < 0 {
			return nil
		}
		b = b[i+1:]
	}
	return b
}

// defBytes is the XML of the def of type typ that starts on that line.
func defBytes(file, typ string, line int) []byte {
	b, err := os.ReadFile(file)
	if err != nil {
		return nil
	}
	b = afterLines(b, line-1)
	if i := bytes.Index(b, []byte("</"+typ+">")); i >= 0 {
		b = b[:i]
	}
	return b
}

// defTexts are the element texts of the def of type typ that starts on that line which can be a
// def's name.
func defTexts(file, typ string, line int) []string {
	var out []string
	xmlRefs(defBytes(file, typ, line), func(_, s []byte, _ bool, _ int) {
		if t := string(s); defNameRe.MatchString(t) && !slices.Contains(out, t) {
			out = append(out, t)
		}
	})
	return out
}

// defNameRe is text that can be a def's name and is no number, truth value or class.
var defNameRe = regexp.MustCompile(`^[A-Za-z_]\w*[_A-Z]\w*$`)
