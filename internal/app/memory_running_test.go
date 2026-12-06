package app_test

import (
	"context"
	"testing"
	"time"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/machine"
	"github.com/ToumanLin/RimArcho/internal/testkit"
)

// While a game runs, the free memory leaves out what it holds: RAM is not compared until it
// exits, so the running game never makes its own list "cannot start" (VM 2026-12-06, 16 §2.4).
// VRAM is still compared with the card's capacity.
func TestMemoryNotComparedWhileGameRuns(t *testing.T) {
	t.Parallel()
	e := testkit.New(t)
	e.AddEnv(false)
	e.AddWorkshop("3101", testkit.Sample("tester.memory", "Memory"))
	e.WriteModsConfig("1.6.4633", "ludeon.rimworld", "tester.memory")
	e.MustRun("scan")
	hardware := machine.Memory{TotalRAM: 8 << 30, AvailableRAM: 1 << 30, SampledAt: time.Now(), Adapters: []machine.Adapter{{Name: "fixture", Dedicated: 1 << 30}}}
	e.App.MemoryProbe = func() machine.Memory { return hardware }
	e.App.GameProbe = func(string) *app.GameRun { return nil }
	st, err := e.App.Loadout()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := e.App.PlanLoadCost(context.Background(), st.Plan.ID, nil); err != nil {
		t.Fatal(err)
	}
	c := e.App.CachedMemoryAssessment(st)
	if c.RAMSeverity != "severe" {
		t.Fatalf("fixture not severe without a game: %+v", c)
	}
	vram := c.VRAMSeverity
	e.App.GameProbe = func(string) *app.GameRun { return &app.GameRun{PID: 42, Started: time.Now()} }
	c = e.App.CachedMemoryAssessment(st)
	if c.RAMSeverity != app.RAMWhileRunning || c.VRAMSeverity != vram || !c.Estimated {
		t.Fatalf("RAM compared while the game runs: %+v", c)
	}
	e.App.GameProbe = func(string) *app.GameRun { return nil }
	if c = e.App.CachedMemoryAssessment(st); c.RAMSeverity != "severe" {
		t.Fatalf("RAM not compared again after the game exited: %+v", c)
	}
	// nothing estimated yet: still unknown, not "running"
	hardware.TotalRAM = 0
	e.App.GameProbe = func(string) *app.GameRun { return &app.GameRun{PID: 42} }
	if c = e.App.CachedMemoryAssessment(st); c.RAMSeverity != "unknown" {
		t.Fatalf("unknown hardware: %+v", c)
	}
}
