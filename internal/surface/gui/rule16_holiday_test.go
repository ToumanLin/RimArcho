//go:build windows || cgo

package gui

import "testing"

// 16 §7.1 "Holiday look" (js/holiday.js; testdata/rule16_holiday.mjs, each case states its part):
// Archo wears a Santa hat from 11 December to 8 January by the player's own calendar, wherever
// she is shown; within a week of New Year (25 December to 7 January) the first visit to Diagnostics
// since the start of the window opens with the year change, with the digits that change (2029 to
// 2030: "29", "30"). Outside those days nothing is read, drawn or timed; with motion still or
// reduced the hat rests and the year change does not play; Archo off shows neither.
func TestRule16HolidayLook(t *testing.T) {
	t.Parallel()
	rule164W2Node(t, "testdata/rule16_holiday.mjs")
}
