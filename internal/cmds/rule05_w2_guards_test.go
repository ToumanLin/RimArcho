package cmds_test

import (
	"testing"

	"github.com/ToumanLin/RimArcho/internal/cmds"
)

// 05 §4.5: `problems --all` folds the info rows into one row per code only above 30 of them
// (TestProblemsAllFoldsInfo checks the folding with a lower limit).
func TestRule05InfoFoldsAbove30(t *testing.T) {
	if *cmds.InfoFoldLimit != 30 {
		t.Errorf("info rows fold above %d, want 30", *cmds.InfoFoldLimit)
	}
}
