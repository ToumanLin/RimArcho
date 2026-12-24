package cmds

import (
	"errors"
	"strings"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/app"
)

// A batch history refresh names every item, the failed one with its reason: the command
// printed only "1 Workshop history indexes failed" (pre-release run of 2026-12-23).
func TestWorkshopHistoryBatchNamesEveryItem(t *testing.T) {
	d, failed := historyBatchDoc([]app.HistoryRefresh{{Item: "42", Total: 5}, {Item: "1", Err: errors.New("not on the Workshop")}})
	out := d.String()
	if failed != 1 || !strings.Contains(out, "42: 5 changes saved") || !strings.Contains(out, "1: failed: not on the Workshop") {
		t.Fatalf("failed=%d:\n%s", failed, out)
	}
}
