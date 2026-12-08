package cmds_test

import (
	"strings"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/testkit"
)

// 16 §3.8: the RimWorld tag goes last among the Mod's tags when a scan gives it (a DLC
// installed later gets it on the scan that first sees it, after any tag its Lineage has).
func TestRule163OfficialTagGoesLast(t *testing.T) {
	t.Parallel()
	e := testkit.New(t)
	e.WriteModsConfig("1.6.4633 rev1261", "ludeon.rimworld")
	e.AddEnv(false)
	e.MustRun("scan")
	st, err := e.App.Loadout()
	if err != nil {
		t.Fatal(err)
	}
	env := st.Ix.Env.ID
	ls, err := e.App.Store.OfficialLineages(env)
	if err != nil || len(ls) == 0 {
		t.Fatalf("official lineages %v: %v", ls, err)
	}
	core := ls[0]
	// As if the scan had not tagged Core yet, but the player had tagged its Lineage.
	e.MustRun("tag", "remove", "pkg:ludeon.rimworld", "RimWorld")
	e.MustRun("tag", "add", "pkg:ludeon.rimworld", "mine")
	if err := e.App.Store.SetMeta("deftag:"+core, ""); err != nil {
		t.Fatal(err)
	}
	e.MustRun("scan", "--full")
	pd, err := e.App.Store.PlayerDataAll(env)
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(pd[core].Tags, ","); got != "mine,RimWorld" {
		t.Fatalf("Core's tags: %q, want mine,RimWorld", got)
	}
}
