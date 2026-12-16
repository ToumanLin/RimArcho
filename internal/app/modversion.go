package app

import (
	"github.com/ToumanLin/RimArcho/internal/identity"
	"github.com/ToumanLin/RimArcho/internal/store"
)

// noModVersion marks a snapshot read that declares no modVersion, so it is not read again.
const noModVersion = "\x00"

// modVersions is About.xml's modVersion of every live copy (of lineage only, when set) by
// snapshot id, for Mod library's Mod version column (16 §2.9). Snapshots are read once per
// process, only that field, in a few queries; a failed read leaves the column empty.
func (a *App) modVersions(ms []*store.Mod, only string) map[int64]string {
	out := map[int64]string{}
	var need []int64
	seen := map[int64]bool{}
	for _, m := range ms {
		if m.SnapID == 0 || m.Status != identity.Live || (only != "" && m.LineageID != only) || seen[m.SnapID] {
			continue
		}
		seen[m.SnapID] = true
		if v, ok := a.modVers.Load(m.SnapID); ok {
			if v != noModVersion {
				out[m.SnapID] = v.(string)
			}
			continue
		}
		need = append(need, m.SnapID)
	}
	if len(need) == 0 || a.Store == nil {
		return out
	}
	got, err := a.Store.ModVersions(need)
	for _, id := range need {
		v, ok := got[id]
		switch {
		case ok:
			out[id] = v
			a.modVers.Store(id, v)
		case err == nil:
			a.modVers.Store(id, noModVersion)
		}
	}
	return out
}
