package app

import (
	"testing"

	"github.com/ToumanLin/RimArcho/internal/identity"
	"github.com/ToumanLin/RimArcho/internal/source"
	"github.com/ToumanLin/RimArcho/internal/store"
)

// 09 §3 "Deployable": an Instance is deployable only if its source is steamcmd or extra (or
// another game's Mods/), it is live, neither residue nor unloadable, and the game does not
// already see it through a non-RimArcho alias in Data/, Mods/ or the Workshop; an alias
// through RimArcho's own _Archo_ link does not count.
func TestRule09DeployableOnlyWhereGameDoesNotLook(t *testing.T) {
	ix := &Index{Sources: []*source.Source{
		{ID: "cmd", Kind: source.SteamCMD}, {ID: "x", Kind: source.Extra},
		{ID: "mods", Kind: source.Local}, {ID: "ws", Kind: source.Workshop}, {ID: "data", Kind: source.Official},
	}}
	mod := func(kind source.Kind) *store.Mod {
		return &store.Mod{ID: "m", Kind: kind, Status: identity.Live}
	}
	for kind, want := range map[source.Kind]bool{source.SteamCMD: true, source.Extra: true, source.Local: false, source.Workshop: false, source.Official: false} {
		if got := deployable(ix, nil, mod(kind)); got != want {
			t.Errorf("%s: deployable %v, want %v", kind, got, want)
		}
	}
	gone := mod(source.SteamCMD)
	gone.Status = "missing"
	residue := mod(source.SteamCMD)
	residue.Residue = true
	unloadable := mod(source.Extra)
	unloadable.Unloadable = "about-disabled"
	for name, m := range map[string]*store.Mod{"not live": gone, "residue": residue, "unloadable": unloadable} {
		if deployable(ix, nil, m) {
			t.Errorf("%s: deployable, want not", name)
		}
	}
	for src, want := range map[string]bool{"mods": false, "ws": false, "data": false, "x": true} {
		al := map[string][]store.Alias{"m": {{SourceID: src, Rel: "OtherToolLink"}}}
		if got := deployable(ix, al, mod(source.SteamCMD)); got != want {
			t.Errorf("alias in source %s: deployable %v, want %v", src, got, want)
		}
	}
	own := map[string][]store.Alias{"m": {{SourceID: "mods", Rel: "_Archo_steamcmd_8888"}}}
	if !deployable(ix, own, mod(source.SteamCMD)) {
		t.Error("an alias through RimArcho's own link made it not deployable")
	}
}
