package app_test

import (
	"strings"
	"testing"
	"time"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/machine"
	"github.com/ToumanLin/RimArcho/internal/testkit"
)

// TestRule16PlanCostSaysRunning: `archo plan cost` does not compare RAM while a game runs
// either, as Can it run does (16 §2.4 memory): its RAM line says [running] and why, and it
// compares again once the game exits.
func TestRule16PlanCostSaysRunning(t *testing.T) {
	t.Parallel()
	e := testkit.New(t)
	e.AddEnv(false)
	e.AddWorkshop("3101", testkit.Sample("tester.memory", "Memory"))
	e.WriteModsConfig("1.6.4633", "ludeon.rimworld", "tester.memory")
	e.MustRun("scan")
	e.App.MemoryProbe = func() machine.Memory {
		return machine.Memory{TotalRAM: 8 << 30, AvailableRAM: 1 << 30, SampledAt: time.Now(), Adapters: []machine.Adapter{{Name: "fixture", Dedicated: 1 << 30}}}
	}
	e.App.GameProbe = func(string) *app.GameRun { return &app.GameRun{PID: 42, Started: time.Now()} }
	if out := e.MustRun("plan", "cost"); !strings.Contains(out, "[running] (the game is running") || strings.Contains(out, "[severe]") {
		t.Fatalf("while the game runs:\n%s", out)
	}
	e.App.GameProbe = func(string) *app.GameRun { return nil }
	if out := e.MustRun("plan", "cost"); !strings.Contains(out, "RAM, available now: ") || strings.Contains(out, "[running]") {
		t.Fatalf("after the game exited:\n%s", out)
	}
}
