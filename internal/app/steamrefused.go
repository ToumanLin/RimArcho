package app

import (
	"bytes"
	"fmt"
	"os"
	"slices"
	"strings"
	"unicode/utf16"

	"github.com/ToumanLin/RimArcho/internal/gametest"
	"github.com/ToumanLin/RimArcho/internal/source"
)

// An offline run and the Mods that call Steam themselves (20 §2): the test hook refuses to
// load Steam's library for them, and the run goes on; a library that loads all the same ends it.

// Why an offline run was stopped, which the interface translates (view/accounttext.go).
const (
	LagNotRun      = "the lag analysis did not run: %s (its log: %s)"
	SteamTouched   = "a Mod in the list loaded Steam's library, and this run stays off Steam, so it was stopped. RimArcho does not know which Mod; turn off the Mods that use Steam themselves and try again"
	SteamTouchedBy = "a Mod in the list loaded Steam's library, and this run stays off Steam, so it was stopped. The code of these Mods names that library: %s. Turn them off and try again"
	OfflineFailed  = "RimArcho could not make sure that the game stays off Steam, so the run was stopped"
)

// steamTouchedText says why a run ended steam-touched; mods are the ones steamCodeMods found.
func steamTouchedText(mods []string) string {
	if len(mods) == 0 {
		return SteamTouched
	}
	return fmt.Sprintf(SteamTouchedBy, strings.Join(mods, ", "))
}

// steamCodeMods names the list's Mods whose code has the name of Steam's library, as an import
// (UTF-8 in the metadata) or a string (UTF-16): the ones that can have loaded it.
func steamCodeMods(st *LoadoutState) []string {
	var needles [][]byte
	for _, s := range []string{"steam_api", "steamclient"} {
		wide := make([]byte, 0, 2*len(s))
		for _, u := range utf16.Encode([]rune(s)) {
			wide = append(wide, byte(u), byte(u>>8))
		}
		needles = append(needles, []byte(s), wide)
	}
	var out []string
	for _, e := range st.List {
		m := st.Ix.ByID[e.Instance]
		if m == nil || m.Kind == source.Official {
			continue
		}
		if slices.ContainsFunc(modCode(st.Ix, m), func(path string) bool {
			b, err := os.ReadFile(path)
			return err == nil && slices.ContainsFunc(needles, func(n []byte) bool { return bytes.Contains(b, n) })
		}) {
			out = append(out, m.DisplayName())
		}
	}
	return out
}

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

// steamRefused names who asked for Steam in vain, once each: the Mod, or the assembly of a
// caller in no Mod's folder.
func (r *TestRunReport) steamRefused() []string {
	if r.Evidence == nil || r.Evidence.Offline == nil || r.Evidence.Offline.SteamRefused == nil {
		return nil
	}
	var out []string
	for _, c := range r.Evidence.Offline.SteamRefused.Callers {
		name := c.Mod
		if name == "" {
			name = c.Assembly
		}
		if !slices.Contains(out, name) {
			out = append(out, name)
		}
	}
	return out
}

// steamRefusedError: the cluster is a refused call itself, which the player's own game does not have.
func steamRefusedError(lc *LogCluster) bool {
	return lc.First != nil && (strings.Contains(lc.First.Message, gametest.SteamRefusedMark) ||
		slices.ContainsFunc(lc.First.Extra, func(l string) bool { return strings.Contains(l, gametest.SteamRefusedMark) }))
}

// steamAfterNote marks another error of a Mod that was refused.
const steamAfterNote = "this Mod asked for Steam, which this run refuses: the error may follow from that and not be in the player's own game"
