package view

import (
	"slices"
	"testing"
	"time"
)

// TestRule16UpdatedBar: 16 §2.5 the editor offers four rolling windows
// even with no matches. Unknown dates never qualify. Typed ranges are
// inclusive local dates, not UTC dates, and do not add preset choices.
func TestRule16UpdatedBar(t *testing.T) {
	now := time.Date(2026, 4, 5, 12, 0, 0, 0, time.FixedZone("fixture", 8*3600))
	f := MatchFacts{Now: now}
	b := &Board{}
	for _, age := range []time.Duration{72 * time.Hour, 24*time.Hour + time.Second, 24 * time.Hour, 7 * 24 * time.Hour, 30 * 24 * time.Hour, 31 * 24 * time.Hour, -time.Second} {
		b.Cols[Inactive] = append(b.Cols[Inactive], Item{LocalUpdated: now.Add(-age).Unix()})
	}
	b.Cols[Inactive] = append(b.Cols[Inactive], Item{})
	start := time.Date(2026, 4, 3, 0, 0, 0, 0, now.Location())
	for _, delta := range []int64{-1, 0, 2*86400 - 1, 2 * 86400} {
		b.Cols[Active] = append(b.Cols[Active], Item{LocalUpdated: start.Unix() + delta})
	}
	presets := []string{"updated:24h", "updated:3d", "updated:7d", "updated:30d"}
	for i, want := range [][]int{{2}, {0, 1, 2}, {0, 1, 2, 3}, {0, 1, 2, 3, 4}} {
		got := FilterBoard(b, "", []string{presets[i]}, f, false, "")
		if !slices.Equal(got.Rows[Inactive], want) {
			t.Fatalf("%s: %v", presets[i], got.Rows)
		}
	}
	const span = "updated:2026-04-03..2026-04-04"
	for _, tc := range []struct {
		text string
		want []int
	}{{span, []int{1, 2}}, {"-" + span, []int{0, 3}}, {"updated:2026-04-03..2026-04-03", []int{1}},
		{"updated:2026-04-04..2026-04-03", nil}, {"updated:2026-02-30..2026-04-04", nil}} {
		got := FilterBoard(b, tc.text, nil, f, true, "")
		if !slices.Equal(got.Rows[Active], tc.want) || len(got.Conds) != 1 || got.Conds[0].Filter != tc.text {
			t.Fatalf("%s: %v %+v", tc.text, got.Rows, got.Conds)
		}
	}
	empty := FilterBoard(&Board{}, span, nil, f, true, "")
	var choices []string
	for _, group := range empty.Groups {
		if group.Key == "updated" {
			for _, choice := range group.Values {
				choices = append(choices, choice.Filter)
			}
		}
	}
	if !slices.Equal(choices, presets) {
		t.Fatal(choices)
	}
}
