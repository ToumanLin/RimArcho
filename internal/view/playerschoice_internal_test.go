package view

import (
	"testing"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/machine"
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
	}
	for i, it := range items {
		var keys []string
		for _, a := range it.Actions {
			if a.Kind == ActDismiss {
				keys = append(keys, a.Key)
			}
		}
		want := it.Status == StatusErr || it.Status == StatusWarn
		if want != (len(keys) == 1) || want && keys[0] != "I" {
			t.Errorf("item %d %q (status %d): dismiss %v", i, it.Text, it.Status, keys)
		}
	}
}

// A dismissal is kept by what the item is about, not by its words (16 §2.4): the free RAM a
// refresh measures and the interface language leave the key alone; another Game Config, another
// status or other Mods do not.
func TestDismissKeyIgnoresWords(t *testing.T) {
	mem := func(free int64, title string) Need {
		n := MemoryNeed(app.MemoryAssessment{RAMSeverity: "severe", Estimated: true, WorkingSetLow: 6 << 30, WorkingSetHigh: 7 << 30,
			RAMBudget: free, Hardware: machine.Memory{TotalRAM: 16 << 30}}, 1)
		if title != "" {
			n.Title, n.Text = title, title
			for i := range n.Actions {
				n.Actions[i].Label = title
			}
		}
		offerChoice(&n)
		return n
	}
	a, b := mem(5<<30, ""), mem(3<<30, "")
	if a.Text == b.Text {
		t.Fatal("the test needs texts that differ")
	}
	if dismissKey("e", &a) != dismissKey("e", &b) {
		t.Error("a new free-RAM figure changed the key")
	}
	if c := mem(5<<30, "RAM / VRAM in another language"); dismissKey("e", &a) != dismissKey("e", &c) {
		t.Error("another interface language changed the key")
	}
	if dismissKey("e", &a) == dismissKey("f", &a) {
		t.Error("the key is the same in another Game Config")
	}
	// a RAM warning and a VRAM warning look alike (status, code, actions): hiding one is
	// not hiding the other
	warn := func(ram, vram string) Need {
		n := MemoryNeed(app.MemoryAssessment{RAMSeverity: ram, VRAMSeverity: vram, Hardware: machine.Memory{TotalRAM: 16 << 30}}, 1)
		offerChoice(&n)
		return n
	}
	ramW, vramW := warn("warning", "ok"), warn("ok", "warning")
	if ramW.Status != vramW.Status || dismissKey("e", &ramW) == dismissKey("e", &vramW) {
		t.Error("a hidden RAM warning would hide a VRAM warning")
	}
	other := a
	other.Status = StatusWarn
	if dismissKey("e", &a) == dismissKey("e", &other) {
		t.Error("another status kept the key")
	}
	other = a
	other.Mods = []string{"x"}
	if dismissKey("e", &a) == dismissKey("e", &other) {
		t.Error("other Mods kept the key")
	}
}
