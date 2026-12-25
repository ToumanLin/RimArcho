package app

import (
	"slices"
	"strings"

	"github.com/ToumanLin/RimArcho/internal/gametest"
)

// An offline run and the Mods that call Steam themselves (20 §2): the test hook refuses to
// load Steam's library for them, and the run goes on.

// Why an offline run was stopped, which the interface translates (view/accounttext.go).
const (
	LagNotRun     = "the lag analysis did not run: %s (its log: %s)"
	OfflineFailed = "RimArcho could not make sure that the game stays off Steam, so the run was stopped"
)

// nameSteamRefused fills in the Mod of each refused caller from its folder in the run's Mods.
func nameSteamRefused(st *LoadoutState, off *gametest.OfflineEvidence) {
	if off == nil || off.SteamRefused == nil {
		return
	}
	for i := range off.SteamRefused.Callers {
		c := &off.SteamRefused.Callers[i]
		for _, e := range st.List {
			if m := st.Ix.ByID[e.Instance]; c.Folder != "" && m != nil && strings.EqualFold(DeployName(m), c.Folder) {
				c.PackageID, c.Mod = m.PackageID, m.DisplayName()
			}
		}
	}
}

// steamRefused names the Mods that asked for Steam in vain, once each. A caller in no Mod's
// folder is left out while a Mod is known: .NET inlines a Mod's method into the game's that
// calls it, so later calls of the same Mod seem to come from Assembly-CSharp. Its assembly is
// named only when nothing better is known.
func (r *TestRunReport) steamRefused() []string {
	if r.Evidence == nil || r.Evidence.Offline == nil || r.Evidence.Offline.SteamRefused == nil {
		return nil
	}
	var mods, others []string
	for _, c := range r.Evidence.Offline.SteamRefused.Callers {
		switch {
		case c.Mod != "" && !slices.Contains(mods, c.Mod):
			mods = append(mods, c.Mod)
		case c.Mod == "" && !slices.Contains(others, c.Assembly):
			others = append(others, c.Assembly)
		}
	}
	if len(mods) > 0 {
		return mods
	}
	return others
}

// steamRefusedError: the cluster is a refused call itself, which the player's own game does not have.
func steamRefusedError(lc *LogCluster) bool {
	return lc.First != nil && (strings.Contains(lc.First.Message, gametest.SteamRefusedMark) ||
		slices.ContainsFunc(lc.First.Extra, func(l string) bool { return strings.Contains(l, gametest.SteamRefusedMark) }))
}

// steamAfterNote marks another error of a Mod that was refused.
const steamAfterNote = "this Mod asked for Steam, which this run refuses: the error may follow from that and not be in the player's own game"
