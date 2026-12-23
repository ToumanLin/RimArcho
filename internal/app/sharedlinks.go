package app

import (
	"path/filepath"
	"strings"
	"time"

	"github.com/ToumanLin/RimArcho/internal/env"
	"github.com/ToumanLin/RimArcho/internal/identity"
	"github.com/ToumanLin/RimArcho/internal/source"
	"github.com/ToumanLin/RimArcho/internal/store"
)

// Older game-only scans registered managed links as separate local instances. Fold
// those records back into the shared instance of the exact same directory. Package
// IDs and similar content alone are deliberately insufficient to merge two mods.
func (a *App) repairSharedLinkInstances(mods []*store.Mod, sources []*source.Source) (bool, error) {
	shared := map[string]*store.Mod{}
	bySource := map[string]*source.Source{}
	for _, s := range sources {
		bySource[s.ID] = s
	}
	for _, m := range mods {
		s := bySource[m.SourceID]
		if s != nil && s.EnvID == store.Shared && s.Status == source.StatusOK && m.Status == identity.Live && m.RealPath != "" {
			shared[env.PathKey(m.RealPath)] = m
		}
	}
	replace := map[string]string{}
	for _, m := range mods {
		if m.Kind != source.Local || !managedLink(m.Rel) || m.RealPath == "" {
			continue
		}
		canonical := shared[env.PathKey(m.RealPath)]
		if canonical == nil {
			continue
		}
		s := bySource[canonical.SourceID]
		if sameDir(filepath.Join(s.Root, canonical.Rel), m.RealPath) {
			replace[m.ID] = canonical.ID
		}
	}
	scannedTwice(mods, replace)
	if len(replace) == 0 {
		return false, nil
	}
	return true, a.Store.MergeLinkedInstances(replace)
}

// scannedTwice adds the records two scans running at once made of one new folder (before
// store.ErrScannedMeanwhile): the next scan kept one and called the other gone, and a list
// may name that one. Both were first seen within minutes, at the same place with the same
// packageId; anything looser may be another Mod.
func scannedTwice(mods []*store.Mod, replace map[string]string) {
	type gone struct{ src, rel, pkg string }
	at := map[gone][]*store.Mod{}
	key := func(m *store.Mod) gone { return gone{m.SourceID, strings.ToLower(m.Rel), strings.ToLower(m.PackageID)} }
	for _, m := range mods {
		if m.Status != identity.Live && m.PackageID != "" && m.FirstSeen.Equal(m.LastSeen) {
			at[key(m)] = append(at[key(m)], m)
		}
	}
	if len(at) == 0 {
		return
	}
	for _, m := range mods {
		if m.Status != identity.Live {
			continue
		}
		for _, g := range at[key(m)] {
			if m.FirstSeen.Sub(g.FirstSeen).Abs() < 10*time.Minute {
				replace[g.ID] = m.ID
			}
		}
	}
}
