package tui

import "testing"

// 16 §2.5 "Four areas", "Narrow widths": at 160 columns the TUI shows Disabled, Enabled and
// Staging/history at about 30 : 40 : 26 with details taking the rest (at least 40); at
// 110–139 area 3 is hidden and focusing it puts it in the first column's place; at 80–109
// details are hidden; below 80 one list at a time (tabs).
func TestRule1625W2TUIAreasByWidth(t *testing.T) {
	t.Parallel()
	e, _ := fixture(t)
	m := direct(t, e, 160, 30)
	l := m.layout()
	if len(l.slots) != 3 || l.slots[0].kind != cInactive || l.slots[1].kind != cActive || l.slots[2].kind != cStaging || l.tabs {
		t.Fatalf("160: slots %+v", l.slots)
	}
	if w := [3]int{l.slots[0].w, l.slots[1].w, l.slots[2].w}; w[1] <= w[0] || w[0] <= w[2] || w[1] < 35 || w[1] > 45 || w[0] < 25 || w[0] > 35 || w[2] < 21 || w[2] > 31 {
		t.Fatalf("160: widths %v, want about 30 : 40 : 26", w)
	}
	if l.detailW < minDetailW || l.detailX+l.detailW != 160 {
		t.Fatalf("160: details at %d width %d", l.detailX, l.detailW)
	}

	m = direct(t, e, 120, 30)
	if l := m.layout(); len(l.slots) != 2 || l.has(cStaging) || l.detailW < minDetailW {
		t.Fatalf("120: %+v", l)
	}
	m.focus = cStaging
	if l := m.layout(); l.slots[0].kind != cStaging || !l.has(cActive) || l.has(cInactive) {
		t.Fatalf("120 with area 3 focused: %+v", l.slots)
	}

	m = direct(t, e, 95, 30)
	if l := m.layout(); len(l.slots) != 2 || l.detailW != 0 || l.tabs {
		t.Fatalf("95: %+v", l)
	}

	m = direct(t, e, 70, 30)
	if l := m.layout(); !l.tabs || len(l.slots) != 1 || l.slots[0].w != 70 {
		t.Fatalf("70: %+v", l)
	}
}

// 16 §2.5 "Widths and wrapping": when space runs short, the widest unfocused column shrinks
// first, and never below 12 cells.
func TestRule1625W2TUIWidestUnfocusedShrinksFirst(t *testing.T) {
	t.Parallel()
	e, _ := fixture(t)
	m := direct(t, e, 160, 30)
	m.focus = cActive
	ws := m.fitWidths([]colKind{cInactive, cActive, cStaging}, []int{40, 60, 30}, 120)
	if ws[1] != 60 || ws[0] != 30 || ws[2] != 30 {
		t.Fatalf("10 cells short: %v, want the widest unfocused (Disabled) to give them", ws)
	}
	ws = m.fitWidths([]colKind{cInactive, cActive, cStaging}, []int{40, 60, 30}, 20)
	for i, w := range ws {
		if w < minColW {
			t.Fatalf("column %d shrank to %d, below %d", i, w, minColW)
		}
	}
	if minColW != 12 {
		t.Fatalf("minColW = %d, want 12", minColW)
	}
}
