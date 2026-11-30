package view

import (
	"strings"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/app"
)

// A Workshop copy another manager hid (09 §5) is unhidden: the line says so, and whether
// the list uses it.
func TestUnpinLinesOfAHiddenWorkshopCopy(t *testing.T) {
	used := unpinLines(&app.FileOp{Op: "rename", InPlan: true}, "Alpha")
	if len(used) != 1 || !strings.Contains(used[0], "unhides the workshop copy of Alpha and uses it instead of the backup version") {
		t.Fatal(used)
	}
	unused := unpinLines(&app.FileOp{Op: "rename"}, "Alpha")
	if len(unused) != 1 || unused[0] != "RimArcho unhides the workshop copy of Alpha; the current list stays as it is" {
		t.Fatal(unused)
	}
}
