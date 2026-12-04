package view

import (
	"testing"

	"github.com/ToumanLin/RimArcho/internal/app"
)

// The page's own items with no problem behind them, which a synthetic home does not stage
// through BuildNeeds here (a severe memory shortage, broken game links, a cut-short
// resubscribe): offerChoice gives each a dismiss on I (16 §2.4); the run's errors (StatusLog)
// get none, as the game log handles them, and a hint gets none.
func TestPageItemsCanBeDismissed(t *testing.T) {
	severe := MemoryNeed(app.MemoryAssessment{RAMSeverity: "severe"}, 1)
	items := []Need{
		severe,
		{code: "mods.link-health", Group: GroupList, Counted: true, Status: StatusErr, Text: "game mod links need attention"},
		{Group: GroupConfirm, Counted: true, Status: StatusWarn, Text: "a resubscribe was cut short: A"},
		{Group: GroupLastRun, Counted: true, Status: StatusLog, Text: "Deco — 1 warning"},
		{Group: GroupList, Status: StatusHint, Text: "a hint"},
	}
	for i := range items {
		offerChoice(&items[i])
		identifyNeed(&items[i])
	}
	for i, it := range items {
		var kinds []string
		for _, a := range it.Actions {
			if a.Kind == ActDismiss {
				kinds = append(kinds, a.Key+":"+a.Refs[0])
			}
		}
		want := it.Status == StatusErr || it.Status == StatusWarn
		if want != (len(kinds) == 1) || want && kinds[0] != "I:"+it.ID {
			t.Errorf("item %d %q (status %d): dismiss %v", i, it.Text, it.Status, kinds)
		}
	}
}
