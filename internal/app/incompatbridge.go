package app

import (
	"slices"

	"github.com/ToumanLin/RimArcho/internal/store"
)

// CodeIncompatBridged: two enabled Mods declared incompatible, and a third enabled Mod
// names both in its About.xml, which makes them work together (05 §4.3, issue #45). Info:
// what the author warned about is what the bridge exists for.
const CodeIncompatBridged = "incompat.bridged"

// IncompatBridge is an enabled Mod whose About.xml names both Mods of a declared
// incompatibility: as a dependency (modDependencies, its alternatives, the game version's
// modDependenciesByVersion) or a load-after requirement (loadAfter, the game version's
// loadAfterByVersion, forceLoadAfter). A mix counts: a patch usually requires the Mod it
// changes and loads after the other. Fields are the About.xml fields that name each side,
// in the order of the pair ("modDependencies", "loadAfter").
type IncompatBridge struct {
	Mod    *store.Mod
	Fields [2]string
}

// bridgeIndex maps a package to the enabled Mods that name it, built on first need: most
// lists have no incompatible pair enabled. A Mod the game does not load (whyNotLoadable: a
// tombstone, residue, a losing duplicate, a source not linked into Mods/) bridges nothing.
type bridgeIndex struct {
	st     *LoadoutState
	active []*store.Mod
	mm     string
	refs   map[string][]bridgeRef
}

type bridgeRef struct {
	m     *store.Mod
	field string
}

func newBridgeIndex(st *LoadoutState, active []*store.Mod) *bridgeIndex {
	return &bridgeIndex{st: st, active: active, mm: st.GameMM()}
}

func (ix *bridgeIndex) build() {
	ix.refs = map[string][]bridgeRef{}
	done := map[string]bool{}
	for _, m := range ix.active {
		if done[m.ID] || whyNotLoadable(ix.st, m) != "" {
			continue
		}
		done[m.ID] = true
		seen := map[string]bool{}
		add := func(p, field string) {
			if p = dependencyPackage(p); p != "" && !seen[p] {
				seen[p] = true
				ix.refs[p] = append(ix.refs[p], bridgeRef{m, field})
			}
		}
		for _, dep := range requiredDeps(m, ix.mm) {
			add(dep.pkg, "modDependencies")
			for _, alt := range dep.alts {
				add(alt, "modDependencies")
			}
		}
		d := m.Decl()
		for _, p := range append(append(slices.Clone(d.LoadAfter), d.LoadAfterByVersion["v"+ix.mm]...), d.ForceLoadAfter...) {
			add(p, "loadAfter")
		}
	}
}

// bridges are the enabled Mods other than x and y that name both, in list order.
func (ix *bridgeIndex) bridges(x, y *store.Mod) []IncompatBridge {
	if ix.refs == nil {
		ix.build()
	}
	return ix.byPkg(dependencyPackage(x.PackageID), dependencyPackage(y.PackageID))
}

// byPkg are the enabled Mods, other than copies of px and py, that name both packages.
func (ix *bridgeIndex) byPkg(px, py string) []IncompatBridge {
	if ix.refs == nil {
		ix.build()
	}
	if px == py {
		return nil
	}
	var out []IncompatBridge
	for _, rx := range ix.refs[px] {
		if p := dependencyPackage(rx.m.PackageID); p == px || p == py {
			continue
		}
		for _, ry := range ix.refs[py] {
			if ry.m == rx.m {
				out = append(out, IncompatBridge{Mod: rx.m, Fields: [2]string{rx.field, ry.field}})
			}
		}
	}
	return out
}

// IncompatBridges are the enabled Mods that make x and y work together (archo why, the
// details' conflicts row): those whose About.xml names both.
func (a *App) IncompatBridges(st *LoadoutState, x, y *store.Mod) ([]IncompatBridge, error) {
	var active []*store.Mod
	seen := map[string]bool{}
	for _, e := range st.List {
		if m := st.Ix.ByID[e.Instance]; m != nil && !seen[m.ID] {
			seen[m.ID] = true
			active = append(active, m)
		}
	}
	if err := a.Store.LoadDecls(active); err != nil {
		return nil, err
	}
	return newBridgeIndex(st, active).bridges(x, y), nil
}
