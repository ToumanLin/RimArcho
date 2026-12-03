package app

import (
	"slices"
	"strings"

	"github.com/ToumanLin/RimArcho/internal/known"
	"github.com/ToumanLin/RimArcho/internal/store"
)

// An observed prerequisite names one provider of what was missing in the shared logs, but
// another enabled Mod may provide the same content (issue #38: the full Dubs Bad Hygiene
// defines what its Lite version does, and the two cannot run together). knownProviders
// answers that from the stored facts of the last check (05 §4.3); no Mod file is read. It
// is built for the prerequisites a list could report, usually none to a few, with a few
// indexed queries.
type knownProviders struct {
	a       *App
	st      *LoadoutState
	byID    map[string]*store.Mod
	pkgs    map[string]bool     // the enabled packages
	incompt map[string][]string // packages an enabled Mod declares incompatible → those Mods' packages
	bridges *bridgeIndex        // enabled Mods that make a declared pair work together (05 §4.3)
	current map[string]bool     // by instance: its facts are of its present content
	items   map[string][]string // by item: the enabled instances that provide it
}

func (a *App) newKnownProviders(st *LoadoutState, active []*store.Mod) *knownProviders {
	k := &knownProviders{a: a, st: st, byID: map[string]*store.Mod{}, pkgs: map[string]bool{},
		incompt: map[string][]string{}, current: map[string]bool{}, items: map[string][]string{}, bridges: newBridgeIndex(st, active)}
	for _, m := range active {
		k.byID[m.ID], k.pkgs[dependencyPackage(m.PackageID)] = m, true
		for _, p := range incompatiblePackages(m, st.GameMM()) {
			k.incompt[p] = append(k.incompt[p], dependencyPackage(m.PackageID))
		}
	}
	return k
}

// incompatiblePackages are the packages m's About.xml declares incompatible on mm.
func incompatiblePackages(m *store.Mod, mm string) []string {
	d := m.Decl()
	var out []string
	for _, p := range append(slices.Clone(d.IncompatibleWith), d.IncompatibleByVersion["v"+mm]...) {
		out = append(out, dependencyPackage(p))
	}
	return out
}

// conflicts: pkg cannot be added to this list: an enabled Mod declares it incompatible, or
// every installed copy of it (cands) declares an enabled Mod incompatible. A pair an enabled
// Mod bridges (names both, 05 §4.3 incompat.bridged) is no conflict.
func (k *knownProviders) conflicts(pkg string, cands []*store.Mod) bool {
	bridged := func(p string) bool { return len(k.bridges.byPkg(p, pkg)) > 0 }
	if slices.ContainsFunc(k.incompt[pkg], func(p string) bool { return !bridged(p) }) {
		return true
	}
	for _, c := range cands {
		if !slices.ContainsFunc(incompatiblePackages(c, k.st.GameMM()), func(p string) bool { return k.pkgs[p] && !bridged(p) }) {
			return false
		}
	}
	return len(cands) > 0
}

// provided returns, for the items of pr that enabled Mods are known to provide, those
// instances; all says that covers everything the entry knows to be missing. Unknown is
// never provided: a Mod without stored facts or with facts of older content, an item of
// another kind than a Def, a parent or a type, and an entry that lists only the first
// known.ItemsKept items.
func (k *knownProviders) provided(pr *known.Prereq) (by map[string][]string, all bool) {
	by = map[string][]string{}
	for _, it := range pr.Items {
		l, ok := k.items[it]
		if !ok {
			l = k.providers(it)
			k.items[it] = l
		}
		if len(l) > 0 {
			by[it] = l
		}
	}
	return by, len(pr.Items) > 0 && len(pr.Items) < known.ItemsKept && len(by) == len(pr.Items)
}

// providers are the enabled instances whose current facts provide the item ("def <type>
// <defName>", "abstract <Name>", "type <full name>").
func (k *knownProviders) providers(item string) []string {
	f := strings.Fields(item)
	s := k.a.Store
	mm := s.MM
	s.MM = k.st.GameMM()
	defer func() { s.MM = mm }()
	var ids []string
	add := func(id string) {
		if k.byID[id] != nil && !slices.Contains(ids, id) && k.isCurrent(id) {
			ids = append(ids, id)
		}
	}
	switch {
	case len(f) == 3 && f[0] == "def", len(f) == 2 && f[0] == "abstract":
		parent := f[0] == "abstract"
		defs, err := s.DefsNamed(f[len(f)-1], parent)
		if err != nil {
			return nil
		}
		for _, d := range defs {
			if (parent || !d.Abstract && d.Type == f[1]) && d.Loaded(k.isActive) {
				add(d.Instance)
			}
		}
	case len(f) == 2 && f[0] == "type":
		m, err := s.TypeDefiners(f[1:])
		if err != nil {
			return nil
		}
		for _, id := range m[f[1]] {
			add(id)
		}
	}
	return ids
}

func (k *knownProviders) isActive(pkg string) bool { return k.pkgs[dependencyPackage(pkg)] }

// isCurrent: id's stored facts are of its present content and load folders. Core and the
// DLCs are Mods like the others here.
func (k *knownProviders) isCurrent(id string) bool {
	ok, seen := k.current[id]
	if !seen {
		if key := k.a.Store.ContentKey(id); key != "" {
			ok, _, _ = parentIndex(k.st, k.byID[id], key, k.isActive)
		}
		k.current[id] = ok
	}
	return ok
}
