package analyze

import (
	"crypto/sha256"
	"fmt"
	"sort"
	"strings"

	"github.com/ToumanLin/RimArcho/internal/finding"
)

// refEvidenceMax is how many broken references one finding names in its evidence.
const refEvidenceMax = 20

// xmlRefs checks the patched document against the classes of the game and the enabled Mods
// (05 §5.2 "Broken references"). refFindings makes the findings once the disabled Mods'
// Defs are known.
func (r *run) xmlRefs(s *sim, tops []*topOp) {
	if r.codes == nil {
		return
	}
	lc := <-r.codes
	if lc == nil {
		return
	}
	x := &refWalk{s: s, d: r.doc, w: lc.world, active: r.isActive, origin: r.origin, tops: tops, parts: lc.parts}
	x.run()
	if r.in.BrokenRefs != nil {
		defer func() { r.in.BrokenRefs(x.out, r.refs, x.lost) }()
	}
	other := map[string]*otherCode{}
	byPkg := map[string]*Mod{}
	for _, m := range r.active {
		byPkg[m.Pkg] = m
	}
	// hiddenClass: m, or a Mod it names as needed or as loading before it, may bring the
	// class in a way the files do not show
	hiddenClass := func(m *Mod, name string) bool {
		mods := []*Mod{m}
		for _, d := range m.Decl.DependenciesFor(r.in.MM) {
			mods = append(mods, byPkg[pkgKey(d.PackageID)])
		}
		for _, p := range m.Decl.LoadAfterFor(r.in.MM) {
			mods = append(mods, byPkg[pkgKey(p)])
		}
		for _, d := range mods {
			if d == nil {
				continue
			}
			if lc.loads[d.Instance] {
				return true
			}
			o := other[d.Instance]
			if o == nil {
				o = r.findOtherCode(d)
				other[d.Instance] = o
			}
			if o.has(name) {
				return true
			}
		}
		return false
	}
	seen := map[string]*BrokenRef{}
	for _, b := range x.out {
		switch {
		case b.Mod == nil || strings.HasPrefix(b.Mod.Pkg, "ludeon.rimworld"):
			continue
		case b.Kind == "def" && r.unread, b.Kind == "class" && lc.unread:
			continue
		}
		k := b.Mod.Instance + "|" + b.Kind + "|" + b.Type + "|" + b.Name
		if o := seen[k]; o != nil {
			if o.Hidden && !b.Hidden {
				*o = *b
			}
			continue
		}
		if b.Kind == "class" && (lc.renamed(b.Name) || hiddenClass(b.Mod, b.Name)) {
			continue
		}
		// detached from the document, which goes before the Harmony layer
		b.Name, b.Field, b.In = strings.Clone(b.Name), strings.Clone(b.Field), strings.Clone(b.In)
		seen[k] = b
		r.refs = append(r.refs, b)
	}
	r.code = lc.world
}

func pkgKey(p string) string {
	return strings.TrimSuffix(strings.ToLower(strings.TrimSpace(p)), "_steam")
}

// refFindings: one warning per Mod whose XML names what is not there (05 §4.3
// def.refs-missing). defs are the disabled Mods' Defs: one of them may have it.
func (r *run) refFindings(defs map[string][]DefFact) []*Finding {
	wanted := map[string][]*BrokenRef{}
	per := map[string][]*BrokenRef{}
	var order []string
	for _, b := range r.refs {
		if b.Hidden {
			continue // the game gives the Def up before it gets there
		}
		if b.Kind == "def" {
			wanted[b.Name] = append(wanted[b.Name], b)
		}
		if per[b.Mod.Instance] == nil {
			order = append(order, b.Mod.Instance)
		}
		per[b.Mod.Instance] = append(per[b.Mod.Instance], b)
	}
	if len(order) == 0 {
		return nil
	}
	// which disabled Mods have a missing Def
	has := map[*BrokenRef][]*Mod{}
	for _, m := range r.in.Mods {
		if m.Pos > 0 {
			continue
		}
		active := func(p string) bool { return r.isActive(p) || pkgKey(p) == m.Pkg }
		for i := range defs[m.Instance] {
			d := &defs[m.Instance][i]
			for _, b := range wanted[d.DefName] {
				if d.DefName == "" || d.Abstract || m.Pkg == b.Mod.Pkg || !d.Loaded(active) || !r.defIs(d.Type, b.Type) {
					continue
				}
				if l := has[b]; len(l) == 0 || l[len(l)-1] != m {
					has[b] = append(l, m)
				}
			}
		}
	}
	var out []*Finding
	for _, inst := range order {
		out = append(out, r.refFinding(inst, per[inst], has))
	}
	return out
}

// defIs reports whether a Def element typ is a Def of class want.
func (r *run) defIs(typ, want string) bool {
	w := r.code.find(want, "")
	t := r.code.link(r.code.find(typ, ""))
	if t == nil || w == nil {
		return typ == want[strings.LastIndexAny(want, ".+")+1:]
	}
	return t.derives(w)
}

func (r *run) refFinding(inst string, bs []*BrokenRef, has map[*BrokenRef][]*Mod) *Finding {
	sort.SliceStable(bs, func(i, j int) bool {
		if bs[i].File != bs[j].File {
			return bs[i].File < bs[j].File
		}
		return bs[i].Line < bs[j].Line
	})
	// the disabled Mod that has the most of them comes first
	n := map[*Mod]int{}
	for _, b := range bs {
		for _, m := range has[b] {
			n[m]++
		}
	}
	best := func(l []*Mod) *Mod {
		var x *Mod
		for _, m := range l {
			if x == nil || n[m] > n[x] || n[m] == n[x] && m.Name < x.Name {
				x = m
			}
		}
		return x
	}
	var provs []*Mod
	var ev []finding.Evidence
	var names, keys []string
	for _, b := range bs {
		keys = append(keys, b.Kind+"|"+b.Type+"|"+b.Name)
		if len(names) < 3 {
			names = append(names, b.what())
		}
		p := best(has[b])
		if p != nil && !containsMod(provs, p) {
			provs = append(provs, p)
		}
		if len(ev) >= refEvidenceMax {
			continue
		}
		e := finding.Evidence{Source: finding.Inferred, Text: fmt.Sprintf("%s:%d: %s", b.File, b.Line, b.text())}
		if p != nil {
			e.Ref = finding.Inst(p.Instance)
			e.Text += "; " + e.Ref + " (not enabled) has it"
		}
		ev = append(ev, e)
	}
	if len(bs) > len(ev) {
		ev = append(ev, finding.Evidence{Source: finding.Inferred, Text: fmt.Sprintf("+%d more", len(bs)-len(ev))})
	}
	sort.SliceStable(provs, func(i, j int) bool { return n[provs[i]] > n[provs[j]] })
	list := strings.Join(names, ", ")
	if len(bs) > len(names) {
		list += fmt.Sprintf(" +%d more", len(bs)-len(names))
	}
	what := "something"
	if len(bs) > 1 {
		what = fmt.Sprintf("%d things", len(bs))
	}
	sort.Strings(keys)
	sum := sha256.Sum256([]byte(strings.Join(keys, "\n")))
	f := &Finding{Code: "def.refs-missing", Layer: "def", Severity: finding.Warning, Confidence: finding.Likely,
		Key: fmt.Sprintf("%x", sum[:6]), Subjects: []string{finding.Inst(inst)}, Evidence: ev,
		Claim: fmt.Sprintf("its XML names %s that neither the game nor the enabled mods have (%s): the game logs an error for each when it starts and leaves that part out", what, list)}
	for _, p := range provs {
		f.Subjects = append(f.Subjects, finding.Inst(p.Instance))
		f.Suggestions = append(f.Suggestions, "archo enable "+finding.Inst(p.Instance))
	}
	if len(f.Suggestions) == 0 {
		f.Suggestions = []string{"archo mod " + finding.Inst(inst)}
	}
	return f
}

func containsMod(l []*Mod, m *Mod) bool {
	for _, x := range l {
		if x == m {
			return true
		}
	}
	return false
}

// what names the missing thing: "ThingDef Steel", "class X", "field x of ThingDef".
func (b *BrokenRef) what() string {
	typ := b.Type[strings.LastIndexAny(b.Type, ".+")+1:]
	switch b.Kind {
	case "def":
		return typ + " " + b.Name
	case "field":
		return "field " + b.Name + " of " + typ
	}
	return "class " + b.Name
}

// text says it for the evidence, with the Def it is in and what follows.
func (b *BrokenRef) text() string {
	s := b.what() + " is not there"
	switch {
	case b.throws:
		return s + ", so " + b.in() + " does not load"
	case b.Other != "":
		s += " (a " + b.Other[strings.LastIndexAny(b.Other, ".+")+1:] + " has that name)"
	}
	s += ": " + b.in()
	if b.Kind != "field" && b.Field != "" {
		s += ", " + b.Field
	}
	return s
}

func (b *BrokenRef) in() string {
	if b.In == "" {
		return "the definition"
	}
	return strings.NewReplacer("/", " ", "@", " ").Replace(b.In)
}
