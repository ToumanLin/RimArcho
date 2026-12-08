package cmds

import (
	"testing"
	"time"
)

// 05 §5.3: harmony --mod reads the assemblies of a Mod outside the list for at most 10 s
// (TestHarmonyOutsideList checks the read itself).
func TestRule05HarmonyReadNowLimit(t *testing.T) {
	if harmonyScanBudget != 10*time.Second {
		t.Errorf("harmony --mod reads for %s, want 10 s", harmonyScanBudget)
	}
}
