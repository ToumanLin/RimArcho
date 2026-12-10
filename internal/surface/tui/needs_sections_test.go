package tui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/charmbracelet/x/ansi"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/logs"
	"github.com/ToumanLin/RimArcho/internal/testkit"
	"github.com/ToumanLin/RimArcho/internal/view"
)

// G13 in the TUI (16 §2.4): Can it run shows the four sections in order with their counts,
// every item with its evidence chip, and the top bar's number equals the counted items,
// the running game's errors included.
func TestG13NeedsSectionsTUI(t *testing.T) {
	for _, set := range []string{"compat", "nerd"} {
		t.Run(set, func(t *testing.T) {
			SetIcons(set)
			defer SetIcons("compat")
			e, _ := fixture(t)
			m := direct(t, e, 160, 40)
			press(m, "@") // shift+2
			if m.tab != tabProblems {
				t.Fatalf("tab %d", m.tab)
			}
			s := ansi.Strip(m.View())
			chip := ic.evDeclared + " " + T("declared by the mod") + "  About.xml modDependencies"
			for _, want := range []string{T(view.SectionTitles[view.SectionBefore]) + "  1", "Alpha should load after Harmony", chip} {
				if !strings.Contains(s, want) {
					t.Fatalf("no %q:\n%s", want, s)
				}
			}
			for _, it := range m.prob.items {
				if it.evidence != nil && it.evidence.Label == "" {
					t.Errorf("chip without a label: %+v", it)
				}
			}
			if got, want := m.needCount(), countedNeeds(m); got != want {
				t.Fatalf("top bar %d, counted items %d", got, want)
			}
		})
	}
}

// 16 §2.4: the last run is one status line (its errors and the Mods with the most), not
// items under the cursor; memory that fits is a status line too; what is not counted is one
// line that m opens and shuts.
func TestNeedsStatusLinesAndMore(t *testing.T) {
	t.Parallel()
	e, _ := fixture(t)
	m := direct(t, e, 160, 40)
	press(m, "@")
	m.prob.reading, m.analyzing = false, false
	m.setNeeds(&view.Needs{
		Memory: &app.MemoryAssessment{RAMSeverity: "warning", VRAMSeverity: "ok"},
		Run:    &view.RunSummary{Errors: 5, Mods: []view.RunMod{{Name: "Alpha", Errors: 3, Means: "its code failed", Cause: &view.Related{ID: "a", Text: "Alpha should load after Harmony"}}, {Name: "Beta", Errors: 2}}, More: 1},
		Count:  1,
		Items: []view.Need{
			{ID: "a", Section: view.SectionBefore, Text: "Alpha should load after Harmony", Counted: true, Status: view.StatusWarn},
			{ID: "v", Section: view.SectionErrors, Text: "3 mods do not list 1.6", Status: view.StatusWarn},
			{ID: "h", Section: view.SectionHint, Text: "Delta often fails with Alpha", Status: view.StatusHint},
			{ID: "mem", Section: view.SectionHint, Kind: "memory.capacity", Text: "RAM / VRAM", Status: view.StatusHint},
			{ID: "r1", Group: view.GroupLastRun, Section: view.SectionRun, Text: "Alpha — 3 errors", Counted: true, Errors: 3},
			{ID: "r2", Group: view.GroupLastRun, Section: view.SectionRun, Text: "Beta — 2 errors", Counted: true, Errors: 2},
		},
	})
	lines := func() string { return ansi.Strip(strings.Join(m.needLines(30), "\n")) }
	s := lines()
	for _, want := range []string{
		T("memory") + "  " + T("RAM is tight"),
		Tf("%d errors last time", 5),
		"Alpha ×3  its code failed",
		"→ Alpha should load after Harmony",
		"Beta ×2",
		Tf("and %d more", 1),
		"1 " + T(view.SectionTitles[view.SectionErrors]) + T(", "),
		"1 " + T(view.SectionTitles[view.SectionHint]) + "   m " + T("show"),
	} {
		if !strings.Contains(s, want) {
			t.Fatalf("no %q:\n%s", want, s)
		}
	}
	if len(m.prob.items) != 1 || strings.Contains(s, "Alpha — 3 errors") || strings.Contains(s, "3 mods do not list") {
		t.Fatalf("only the counted item is listed: %d items\n%s", len(m.prob.items), s)
	}
	if text, level := m.needsConclusion(); text != T("1 to handle before you play") || level != view.ConcludeWarn {
		t.Fatalf("conclusion %q %s", text, level)
	}
	press(m, "m")
	s = lines()
	if len(m.prob.items) != 3 || !strings.Contains(s, "3 mods do not list 1.6") || !strings.Contains(s, "m "+T("hide")) || strings.Contains(s, "RAM / VRAM") {
		t.Fatalf("m did not open the uncounted groups: %d items\n%s", len(m.prob.items), s)
	}
	press(m, "m")
	if len(m.prob.items) != 1 {
		t.Fatalf("m did not shut them: %d items", len(m.prob.items))
	}
	// the blocks are always there (16 §2.4): Mod updates and the security check under the
	// list, and the uncounted groups' line also when both are empty
	m.prob.rail = &view.Rail{Updates: view.RailUpdates{Changed: 3, Attention: 1, Since: "since you last played", Pending: 2}, Security: view.RailSecurity{Read: 4, Mods: 5}}
	s = lines()
	for _, want := range []string{
		T("mod updates") + "  " + Tf("%d mods changed", 3) + T(", ") + T("1 needs a look") + " since you last played" + T("; ") + Tf("%d updates are waiting", 2),
		T("mod security check") + "  " + T("no problem found so far") + T("; ") + T("1 mod not read yet"),
	} {
		if !strings.Contains(s, want) {
			t.Fatalf("no %q:\n%s", want, s)
		}
	}
	m.prob.rail = &view.Rail{Updates: view.RailUpdates{Since: "since you last played"}, Security: view.RailSecurity{Read: 5, Mods: 5}}
	m.prob.base, m.prob.restErrors, m.prob.restHints = nil, 0, 0
	m.composeNeeds()
	s = lines()
	for _, want := range []string{
		T("mod updates") + "  " + T("no mod changed") + " since you last played" + T("; ") + T("updates not looked for yet"),
		T("mod security check") + "  " + T("no problem found"),
		"0 " + T(view.SectionTitles[view.SectionErrors]) + T(", ") + "0 " + T(view.SectionTitles[view.SectionHint]),
		T("nothing to handle in this list"),
	} {
		if !strings.Contains(s, want) {
			t.Fatalf("empty page: no %q:\n%s", want, s)
		}
	}
}

// The running game's errors are a status line, "N errors in this run", not items; the top
// bar counts them, the conclusion says the game is running, and the last run's errors come
// from the run before, not from the log the game writes (VM run 2026-10-28).
func TestNeedsSectionsLive(t *testing.T) {
	t.Parallel()
	e := testkit.New(t)
	text := e.HarmonyLogFixture()
	// the run before this one: the game moved its log aside when it started
	prev := filepath.Join(e.UserData, "Player-prev.log")
	e.WriteFile(prev, text)
	os.Chtimes(prev, e.Now().Add(-20*time.Minute), e.Now().Add(-20*time.Minute))
	e.App.GameProbe = func(string) *app.GameRun {
		return &app.GameRun{PID: 42, Started: e.Now().Add(-10 * time.Minute)}
	}
	m := direct(t, e, 160, 60)
	m.Update(liveTick{})
	press(m, "@")
	s := ansi.Strip(m.View())
	if m.live == nil || !m.live.Running || m.live.Errors == 0 {
		t.Fatalf("the fixture's game is not running with errors: %+v", m.live)
	}
	run := Tf("%d errors in this run", m.live.Errors)
	if m.live.Errors == 1 {
		run = T("1 error in this run")
	}
	if !strings.Contains(s, run) || !strings.Contains(s, T("the game is running")) || !strings.Contains(s, m.needsHead()) {
		t.Fatalf("no %q or no running conclusion:\n%s", run, s)
	}
	for i, it := range m.prob.items {
		if it.section >= view.SectionRun || i > 0 && it.section < m.prob.items[i-1].section {
			t.Fatalf("item %d is a run's error or out of its section: %+v", i, m.prob.items)
		}
	}
	if ps, err := e.App.Problems(false, nil); err != nil || len(ps.Logs) != 1 || ps.Logs[0].Path != prev {
		t.Fatalf("problem log while running: %+v %v", ps.Logs, err)
	}
	// the top bar: what to handle, and this run's errors
	if got := m.needCount(); got <= m.prob.need || countedNeeds(m) != m.prob.need {
		t.Fatalf("top bar %d, the list's counted items %d (analysis alone %d)", got, countedNeeds(m), m.prob.need)
	}
	// ← → and the number keys move between the sections shown
	if len(m.prob.items) > 0 {
		press(m, "end")
		press(m, "1")
		if m.prob.cursor != 0 {
			t.Fatalf("1 went to %d", m.prob.cursor)
		}
	}
}

// 16 §3.5: Mod library's areas are numbered, 1 the filter, 2 the table, 3 the details.
func TestLibraryAreaKeys(t *testing.T) {
	t.Parallel()
	e, _ := fixture(t)
	m := direct(t, e, 160, 40)
	press(m, "^")
	s := ansi.Strip(strings.Join(m.libraryLines(30), "\n"))
	for _, want := range []string{"1 ", "2 " + Tf("%d mods", m.libr.page.Total), "3 " + T("details")} {
		if !strings.Contains(s, want) {
			t.Fatalf("no %q:\n%s", want, s)
		}
	}
	press(m, "1")
	if !m.libr.bar.open {
		t.Fatal("1 did not open the filter")
	}
	press(m, "esc")
	press(m, "3")
	if !m.libr.detail && !m.libr.full {
		t.Fatal("3 did not focus the details")
	}
	press(m, "2")
	if m.libr.detail || m.libr.full {
		t.Fatal("2 did not go back to the table")
	}
}

// VM round 2026-12-02 (V2 #6): with memory that fits, the memory status line was all the TUI
// showed, so Archo Monitor's "Last run" sentence was nowhere. It is a muted line under the
// memory line, whatever the level; a run of another list size shows none (16 §2.4).
func TestNeedsMemoryLastRunLine(t *testing.T) {
	t.Parallel()
	e, _ := fixture(t)
	m := direct(t, e, 160, 40)
	press(m, "@")
	m.prob.reading, m.analyzing = false, false
	run := &app.LastRunMemory{SameCount: true, Menu: &logs.MemorySample{WorkingSet: 5 << 30}, Play: &logs.MemorySample{WorkingSet: 7 << 30}}
	want := view.LastRunMemoryText(run)
	for _, sev := range []string{"ok", "warning"} {
		m.setNeeds(&view.Needs{Memory: &app.MemoryAssessment{RAMSeverity: sev, VRAMSeverity: "ok", LastRun: run}})
		s := ansi.Strip(strings.Join(m.needLines(30), "\n"))
		if want == "" || !strings.Contains(s, want) {
			t.Fatalf("%s: no %q:\n%s", sev, want, s)
		}
	}
	other := *run
	other.SameCount = false
	m.setNeeds(&view.Needs{Memory: &app.MemoryAssessment{RAMSeverity: "ok", VRAMSeverity: "ok", LastRun: &other}})
	if s := ansi.Strip(strings.Join(m.needLines(30), "\n")); strings.Contains(s, "Archo Monitor") {
		t.Fatalf("a run of another size is shown:\n%s", s)
	}
}

// A severe shortage is an item under cannot start whose text already has the "Last run"
// sentence (view.MemoryNeed): the muted line under the memory line is left out then, so it
// shows once (main-session review).
func TestNeedsMemoryLastRunOnce(t *testing.T) {
	t.Parallel()
	e, _ := fixture(t)
	m := direct(t, e, 160, 40)
	press(m, "@")
	m.prob.reading, m.analyzing = false, false
	run := &app.LastRunMemory{SameCount: true, Menu: &logs.MemorySample{WorkingSet: 5 << 30}}
	c := app.MemoryAssessment{RAMSeverity: "severe", VRAMSeverity: "ok", LastRun: run, Estimated: true}
	it := view.MemoryNeed(c, 1)
	it.ID = "mem"
	m.setNeeds(&view.Needs{Memory: &c, Count: 1, Items: []view.Need{it}})
	want := view.LastRunMemoryText(run)
	if !strings.Contains(it.Text+it.Why, want) {
		t.Fatalf("the item has no last run: %+v", it)
	}
	s := ansi.Strip(strings.Join(m.needLines(30), "\n"))
	if n := strings.Count(s, want); n > 1 {
		t.Fatalf("the last run is shown %d times:\n%s", n, s)
	}
}

// TestRule16RunLineCountsWarnings: a last run without errors whose log had warnings (failed
// patches, missing references) is "N warnings last time", never "no errors last time" (16
// §2.4; 1.1.11 VM run V2).
func TestRule16RunLineCountsWarnings(t *testing.T) {
	m := &model{}
	m.prob.run = &view.RunSummary{Warnings: 12}
	if l := m.runLine(); !strings.Contains(l, Tf("%d warnings last time", 12)) || strings.Contains(l, T("no errors last time")) {
		t.Fatalf("run line %q", l)
	}
	m.prob.run = &view.RunSummary{}
	if l := m.runLine(); !strings.Contains(l, T("no errors last time")) {
		t.Fatalf("a quiet run %q", l)
	}
}
