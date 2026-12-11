package view_test

import (
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/logs"
	"github.com/ToumanLin/RimArcho/internal/testkit"
	"github.com/ToumanLin/RimArcho/internal/view"
)

// ratingLog is a 1.6 Player.log without Archo Monitor: an exception once, a Config error
// once, a failed patch three times, a missing def twice, a cross-reference and a missing
// texture once each, every one of them written by the game as an error.
func ratingLog() string {
	lines := []struct {
		msg string
		n   int
	}{
		{"Exception ticking Synth_Heater12: System.NullReferenceException: Object reference not set to an instance of an object\n  at SynthTweaks.CompHeat.CompTick () [0x00012] in <0>:0", 1},
		{"Config error in Synth_Heater: has no label", 1},
		{`[Synthetic Mod Patch] Patch operation Verse.PatchOperationReplace(Defs/ThingDef[defName="Synth_Bed"]/statBases) failed`, 3},
		{"Failed to find RimWorld.ThingDef named Synth_Steel_Plate", 2},
		{"Could not resolve cross-reference: No Verse.ThingDef named Synth_Old_Gun found to give to RimWorld.RecipeDef Make_Synth_Gun", 1},
		{"Could not load Texture2D at 'Things/Item/Synth/Plate' in any active mod or in base resources.", 1},
	}
	var b strings.Builder
	b.WriteString("Mono path[0] = 'x'\nRimWorld 1.6.4633 rev1261\n")
	for _, l := range lines {
		for range l.n {
			b.WriteString(l.msg + "\n(Filename: C:/buildslave/unity/build/Runtime/Export/Debug/Debug.bindings.h Line: 39)\n\n")
		}
	}
	return b.String()
}

// TestRule16LogLinesTakeRimArchosRating: 16 §2.10, decision 2026-12-11 Q2: a game log line
// is coloured by RimArcho's rating of its kind (app.LogSeverity, as Can it run and archo
// problems rate it), not by the level the game wrote: a failed patch and a reference the game
// could not resolve are warnings (amber) though the game wrote them as errors; an exception
// and an XML error stay errors (red). The game's own level, where the log has one (1.7), is
// on hover. A log without phases
// lists the errors first, so the exception comes before a failed patch that repeated three
// times, then the warnings, each most repeated first.
func TestRule16LogLinesTakeRimArchosRating(t *testing.T) {
	t.Parallel()
	view.SetLang("en")
	e := testkit.New(t)
	e.WriteModsConfig("1.6.4633 rev1261", "ludeon.rimworld")
	e.AddEnv(false)
	e.MustRun("scan")
	player := filepath.Join(e.UserData, "Player.log")
	e.WriteFile(player, ratingLog())
	st, err := e.App.Loadout()
	if err != nil {
		t.Fatal(err)
	}
	p, err := view.BuildLogPage(e.App, st, player, nil)
	if err != nil {
		t.Fatal(err)
	}
	status := map[string]int{}
	var order []string
	for _, r := range p.Rows {
		if r.GameLevel != "" {
			t.Errorf("%s: game level %q: a Unity log carries no level, so nothing is said on hover", r.Code, r.GameLevel)
		}
		want := view.LevelError
		if r.Status == view.StatusWarn {
			want = view.LevelWarning
		}
		if r.Level != want {
			t.Errorf("%s: colour %q with status %d", r.Code, r.Level, r.Status)
		}
		if _, ok := status[r.Code]; !ok {
			order = append(order, r.Code)
		}
		status[r.Code] = r.Status
	}
	for class, want := range map[string]int{
		logs.ClassException: view.StatusErr, logs.ClassXMLLoad: view.StatusErr,
		logs.ClassPatchFailed: view.StatusWarn, logs.ClassXrefMissing: view.StatusWarn, logs.ClassTexture: view.StatusWarn,
	} {
		if got, ok := status[class]; !ok || got != want {
			t.Errorf("%s: status %d (listed %v), want %d; rows %v", class, got, ok, want, order)
		}
	}
	// errors first: the exception before the failed patch (×3); the failed patch heads the warnings
	at := func(class string) int { return slicesIndex(order, class) }
	if at(logs.ClassException) > at(logs.ClassPatchFailed) || at(logs.ClassXMLLoad) > at(logs.ClassPatchFailed) {
		t.Errorf("order %v: errors must come before the failed patch", order)
	}
	if at(logs.ClassPatchFailed) > at(logs.ClassTexture) {
		t.Errorf("order %v: the warning repeated three times comes before the one seen once", order)
	}
}

// a 1.7 log has the game's levels: each rated line says the level the game wrote on hover,
// and one the game wrote as an error that RimArcho rates a warning is amber
func TestRule16LogLinesSayTheGamesLevel(t *testing.T) {
	e, player, _ := realRun(t)
	st, err := e.App.Loadout()
	if err != nil {
		t.Fatal(err)
	}
	p, err := view.BuildLogPage(e.App, st, player, nil)
	if err != nil {
		t.Fatal(err)
	}
	amberError := false
	for _, r := range p.Rows {
		if r.Info {
			continue
		}
		if r.GameLevel == "" {
			t.Errorf("%s %q: no game level on hover", r.Code, r.Text)
		}
		amberError = amberError || r.Status == view.StatusWarn && r.GameLevel == "the game logged this as an error"
	}
	if !amberError {
		for _, r := range p.Rows {
			t.Logf("%s status %d level %q game %q", r.Code, r.Status, r.Level, r.GameLevel)
		}
		t.Error("no line the game wrote as an error is rated a warning")
	}
}

func slicesIndex(l []string, s string) int {
	for i, x := range l {
		if x == s {
			return i
		}
	}
	return len(l)
}

// TestRule16MonitorEntriesTakeRimArchosRating: 16 §2.10, decision 2026-12-11 Q2: an Archo
// Monitor entry is coloured and counted as the Player.log tab rates it: by the class of the
// Player.log cluster it matches, else by its inferred type; ERROR from the Monitor on a
// failed patch or a missing reference is a warning, an exception stays an error, and the
// Monitor's own level is on hover.
func TestRule16MonitorEntriesTakeRimArchosRating(t *testing.T) {
	view.SetLang("en")
	a := &app.App{Loc: time.UTC}
	c := logs.NewCompanion("x/ArchoMonitor.log")
	c.Feed([]byte(`{"timestamp":"2026-12-11 14:05:03.120","level":"ERROR","message":"Exception ticking Synth_Heater12: System.NullReferenceException","source":"archo-monitor","schema":1,"id":"00000001","count":1,"total":1,"context":{}}
{"timestamp":"2026-12-11 14:05:03.121","level":"ERROR","message":"[Synthetic Mod Patch] Patch operation Verse.PatchOperationReplace(Defs/ThingDef[defName=\"Synth_Bed\"]/statBases) failed","source":"archo-monitor","schema":1,"id":"00000002","count":1,"total":1,"context":{"inferredType":"PatchError"}}
{"timestamp":"2026-12-11 14:05:03.122","level":"ERROR","message":"Could not resolve cross-reference: No Verse.ThingDef named Synth_Old_Gun found","source":"archo-monitor","schema":1,"id":"00000003","count":1,"total":1,"context":{"inferredType":"CrossRefError"}}
{"timestamp":"2026-12-11 14:05:03.123","level":"ERROR","message":"Failed to find RimWorld.ThingDef named Synth_Steel_Plate","source":"archo-monitor","schema":1,"id":"00000004","count":1,"total":1,"context":{}}
`), true)
	if len(c.Entries) != 4 {
		t.Fatalf("%d entries", len(c.Entries))
	}
	// the last has no inferred type: its matching Player.log cluster's class rates it
	links := map[string]view.LogLink{c.Entries[3].Match: {Cluster: "E4", Class: logs.ClassXrefMissing}}
	m := view.MonitorOf(a, nil, c, links, false)
	if len(m.Entries) != 4 {
		t.Fatalf("%d rows", len(m.Entries))
	}
	want := []int{view.StatusErr, view.StatusWarn, view.StatusWarn, view.StatusWarn}
	for i, e := range m.Entries {
		if e.Status != want[i] {
			t.Errorf("%q: status %d, want %d", e.Text, e.Status, want[i])
		}
		if e.GameLevel != "the game logged this as an error" {
			t.Errorf("%q: game level %q", e.Text, e.GameLevel)
		}
	}
	if m.Errors != 1 || m.Warnings != 3 {
		t.Errorf("counted %d errors, %d warnings; want 1 and 3", m.Errors, m.Warnings)
	}
}
