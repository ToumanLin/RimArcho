package view_test

import (
	"strings"
	"testing"
	"time"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/logs"
	"github.com/ToumanLin/RimArcho/internal/machine"
	"github.com/ToumanLin/RimArcho/internal/view"
)

// The rail shows the last run's figures and a running game's note under the bars when
// memory fits (barsNote), as the TUI does; a running game never makes the item red (VM
// 2026-12-06, 16 §2.4). A menu sample taken as the menu appeared is named so: the estimate
// is the figure a minute later.
func TestMemoryNeedNoteRunningAndLastRun(t *testing.T) {
	view.SetLang("en")
	t.Cleanup(func() { view.SetLang("en") })
	r := &app.LoadCost{LoadingRAMLow: 2 << 30, LoadingRAMHigh: 4 << 30}
	m := machine.Memory{TotalRAM: 8 << 30, AvailableRAM: 1 << 30, SampledAt: time.Now(), Adapters: []machine.Adapter{{Name: "fixture", Dedicated: 8 << 30}}}
	c := app.AssessMemory(m, r)
	if c.RAMSeverity != "severe" {
		t.Fatalf("fixture: %+v", c)
	}
	c.RAMSeverity = app.RAMWhileRunning // as CachedMemoryAssessment sets it while a game runs
	c.LastRun = &app.LastRunMemory{SameCount: true, Menu: &logs.MemorySample{Phase: "menu", PrivateWorkingSet: 945 << 20}, Play: &logs.MemorySample{Phase: "play", After: 60, PrivateWorkingSet: 1700 << 20}}
	n := view.MemoryNeed(c, 1)
	if n.Status != view.StatusHint || n.Counted || n.Section != view.SectionHint {
		t.Fatalf("a running game made the item a problem: %+v", n)
	}
	if !strings.Contains(n.BarsNote, "RAM is compared once it exits") || !strings.Contains(n.BarsNote, "as the main menu appeared") || !strings.Contains(n.BarsNote, "in play") {
		t.Fatalf("note: %q", n.BarsNote)
	}
	if !strings.Contains(n.Why, n.BarsNote) {
		t.Fatalf("Why lost the note: %q", n.Why)
	}
	// a settled menu sample keeps "at the main menu"; with no running game the note is the last run alone
	c = app.AssessMemory(machine.Memory{TotalRAM: 32 << 30, AvailableRAM: 30 << 30, CommitAvailable: 40 << 30, SampledAt: time.Now()}, r)
	c.LastRun = &app.LastRunMemory{SameCount: true, Menu: &logs.MemorySample{Phase: "menu", After: 60, PrivateWorkingSet: 1200 << 20}}
	n = view.MemoryNeed(c, 1)
	if n.Status != view.StatusHint || n.BarsNote != "Last run: the game used 1.2 GB at the main menu (Archo Monitor)." {
		t.Fatalf("settled: %v %q", n.Status, n.BarsNote)
	}
	for _, lang := range []string{"zh", "ja", "ko", "ru"} {
		view.SetLang(lang)
		c.RAMSeverity = app.RAMWhileRunning
		c.LastRun.Menu.After = 0
		n = view.MemoryNeed(c, 1)
		if strings.Contains(n.BarsNote, "main menu") || strings.Contains(n.BarsNote, "compared") {
			t.Fatalf("%s untranslated: %q", lang, n.BarsNote)
		}
	}
}
