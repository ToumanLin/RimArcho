package app_test

import (
	"fmt"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/feedback"
	"github.com/ToumanLin/RimArcho/internal/testkit"
)

// 13 §4.3, 13 §6 I8: with an unloaded outside change of the plan's own list, save and launch
// refuse, dry run included, naming diff, checkout and ignore-external, and write nothing.
func TestRule13OutsideConflictRefusesDryRuns(t *testing.T) {
	t.Parallel()
	e := loadoutEnv(t)
	scanNow(t, e)
	e.MustRun("disable", "pkg:gone.mod")
	e.MustRun("save")
	e.MustRun("enable", refOf(t, e, "B", ""))
	e.WriteFile(filepath.Join(e.Steam, "steam.exe"), "")
	e.WriteModsConfig("1.6.4633 rev1261", "ludeon.rimworld", "brrainz.harmony")
	file := e.ReadModsConfig()
	for _, argv := range [][]string{{"save", "--dry-run"}, {"launch", "--dry-run"}, {"save"}, {"launch"}} {
		out, code := e.Run(argv...)
		if code == 0 || !strings.Contains(out, "nothing was written") || !strings.Contains(out, "archo loadout diff v3 workspace") ||
			!strings.Contains(out, "archo loadout checkout v3") || !strings.Contains(out, "archo loadout ignore-external") {
			t.Errorf("archo %s: exit %d\n%s", strings.Join(argv, " "), code, out)
		}
	}
	if e.ReadModsConfig() != file || len(e.Launched) != 0 {
		t.Fatal("a refused call wrote ModsConfig.xml or launched")
	}
}

// 13 §4.2: a stored yes to usage.ping holds only for the data kinds it was given for: without
// that version, or with another one, nothing counts as chosen and no count is sent.
func TestRule13UsagePingYesNeedsItsVersion(t *testing.T) {
	t.Parallel()
	e := testkit.New(t)
	for stored, chosen := range map[string]bool{
		app.UsagePingOn: true, "on": false, "on:0": false,
		fmt.Sprintf("on:%d", feedback.PingSet+1): false, "off": false, "": false,
	} {
		if err := e.App.Store.SetMeta("cfg:usage.ping", stored); err != nil {
			t.Fatal(err)
		}
		if got := e.App.UsagePingChosen(); got != chosen {
			t.Errorf("stored usage.ping %q: chosen %v, want %v", stored, got, chosen)
		}
	}
}
