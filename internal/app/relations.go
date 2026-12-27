package app

import (
	"slices"

	"github.com/ToumanLin/RimArcho/internal/scan"
)

// Relations is which installed copies a Mod's declared dependencies join it to (16 §2.5).
type Relations struct {
	Needs    []string `json:"needs"`    // copies of the Mods it requires
	NeededBy []string `json:"neededBy"` // copies that require it
}

// relationsMemo keeps the packages each snapshot requires for one game version: a changed Mod
// has a new snapshot, so after a scan only new ones are read.
type relationsMemo struct {
	mm    string
	needs map[int64][]string
}

// Relations reads the declared dependencies (About.xml, for the current game version, with
// their alternatives) between the Mod of copy id and every installed Mod, enabled or not.
func (a *App) Relations(st *LoadoutState, id string) (*Relations, error) {
	out := &Relations{Needs: []string{}, NeededBy: []string{}}
	me := st.Ix.ByID[id]
	if me == nil {
		return out, nil
	}
	a.relMu.Lock()
	defer a.relMu.Unlock()
	needs, err := a.requiredPackagesLocked(st)
	if err != nil {
		return nil, err
	}
	pkg, mine := dependencyPackage(me.PackageID), needs[me.SnapID]
	for _, m := range st.Ix.Mods {
		p := dependencyPackage(m.PackageID)
		if !m.TombstoneAt.IsZero() || m.Residue || p == "" || p == pkg {
			continue // another copy of the Mod itself is no relation
		}
		if slices.Contains(mine, p) {
			out.Needs = append(out.Needs, m.ID)
		}
		if pkg != "" && slices.Contains(needs[m.SnapID], pkg) {
			out.NeededBy = append(out.NeededBy, m.ID)
		}
	}
	return out, nil
}

// requiredPackagesLocked is the packages each snapshot requires, by snapshot id.
func (a *App) requiredPackagesLocked(st *LoadoutState) (map[int64][]string, error) {
	mm := st.GameMM()
	if a.relMemo == nil || a.relMemo.mm != mm {
		a.relMemo = &relationsMemo{mm: mm, needs: map[int64][]string{}}
	}
	known := a.relMemo.needs
	var ask []int64
	for _, m := range st.Ix.Mods {
		if _, ok := known[m.SnapID]; !ok && m.SnapID != 0 {
			known[m.SnapID] = nil
			ask = append(ask, m.SnapID)
		}
	}
	err := a.Store.Declared(ask, func(snap int64, decl *scan.Decl) {
		var ps []string
		for _, d := range toDeps(decl.DependenciesFor(mm)) {
			for _, p := range append([]string{d.pkg}, d.alts...) {
				if p = dependencyPackage(p); p != "" && !slices.Contains(ps, p) {
					ps = append(ps, p)
				}
			}
		}
		known[snap] = ps
	})
	if err != nil {
		a.relMemo = nil // ask again
		return nil, err
	}
	return known, nil
}
