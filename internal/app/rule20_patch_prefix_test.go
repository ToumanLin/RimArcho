package app_test

import (
	"path/filepath"
	"slices"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/testkit"
)

// TestRule20TestRunPatchFailureWithoutPrefix: a 1.7 test run's log can write a failed patch
// without the "[Mod] " prefix the player's log has (1.1.11 V2, lines of Integrated Implants).
// The test run takes it for the player's same failure (20 §2): in the player's log, never
// "fixed", and named for the Mod the player's log analysis names.
func TestRule20TestRunPatchFailureWithoutPrefix(t *testing.T) {
	t.Parallel()
	e := testRunEnv(t)
	e.WriteMod(filepath.Join(e.Game, "Mods", "IntegratedImplants"), testkit.Mod{PackageID: "lts.i", Name: "Integrated Implants"})
	e.MustRun("scan")
	e.MustRun("enable", "pkg:lts.i")
	ops := []string{
		`Verse.PatchOperationReplace(Defs/ThingDef[defName="Apparel_CerebrexNode"]/destroyable)`,
		`Verse.PatchOperationAdd(/Defs/HediffDef[defName="Coagulator"])`,
		`Verse.PatchOperationAdd(/Defs/RecipeDef[defName="InstallCoagulator"])`,
	}
	player, run := "", ""
	for _, op := range ops {
		player += "[Integrated Implants] Patch operation " + op + " failed\nfile: C:/Games/RimWorld/Mods/IntegratedImplants/1.6/Patches/Implants.xml\n\n"
		run += "Patch operation " + op + " failed\n\n"
	}
	writePlayerLog(e, player)
	r := testRunWith(t, e, "menu", run)
	if p := r.PlayerLog; p == nil || p.Present != 3 || p.Absent != 0 || p.Fixed != 0 || len(r.Fixed) != 0 {
		t.Fatalf("player log %+v, fixed %+v", r.PlayerLog, r.Fixed)
	}
	n := 0
	for _, c := range r.Clusters {
		if c.Class != "patch-failed" {
			continue
		}
		n++
		if c.Before != "present" || !slices.Equal(c.Mods, []string{"Integrated Implants"}) {
			t.Errorf("%s: before %q, mods %v", c.Message, c.Before, c.Mods)
		}
	}
	if n != 3 {
		t.Fatalf("%d patch-failed clusters: %+v", n, r.Clusters)
	}
}
