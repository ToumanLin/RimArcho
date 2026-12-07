package app

import (
	"testing"

	"github.com/ToumanLin/RimArcho/internal/loadcost"
)

// 16 §2.17: FitTo keeps the working set at or below the resident private bytes: the
// private working set is part of them, even where loadcost.WorkingSet's per-Mod term
// alone would pass them (here 5,000 Mods and no measured payload).
func TestRule16217W3WorkingSetNotAboveResident(t *testing.T) {
	cost := &LoadCost{Game: loadcost.Game17, Mods: 5000}
	cost.Baseline.RAM, cost.Baseline.VRAM = loadcost.Baseline(loadcost.Game17)
	if low, high := loadcost.WorkingSet(cost.Game, cost.Report, cost.Mods); high <= cost.Baseline.RAM || low <= cost.Baseline.RAM {
		t.Fatalf("fixture: the unclamped working set %d–%d should pass the resident %d", low, high, cost.Baseline.RAM)
	}
	for _, dedicated := range []int64{0, 8 << 30} {
		f := cost.FitTo(dedicated)
		if f.WSLow > f.RAMLow || f.WSHigh > f.RAMHigh {
			t.Errorf("card %d: working set %d–%d above resident %d–%d", dedicated, f.WSLow, f.WSHigh, f.RAMLow, f.RAMHigh)
		}
	}
}
