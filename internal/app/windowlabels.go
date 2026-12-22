package app

import (
	"slices"

	"github.com/ToumanLin/RimArcho/internal/logs"
)

// onlyShown is w without what was drawn wholly left of the window: a Mod may draw its
// settings once far outside to measure them (Node Research, at -9999), and each would show twice.
func onlyShown(w *SeenSettingsWindow) *SeenSettingsWindow {
	out := func(c logs.SettingsControl) bool { return len(c.R) == 4 && c.R[2] > 0 && c.R[0]+c.R[2] <= 0 }
	if !slices.ContainsFunc(w.Controls, out) {
		return w
	}
	v := *w
	v.Controls = slices.DeleteFunc(slices.Clone(w.Controls), out)
	return &v
}

// labelsLevel is w with each checkbox under the text on its own line (16 §2.9). Archo Monitor
// gives a control the text drawn just before it; a Mod that draws the checkbox first and its
// text after (Level Up!, 2026-12-22) then has every label one line off. A checkbox whose
// label is on another line takes the next text when that one is on its line, left of it.
func labelsLevel(w *SeenSettingsWindow) *SeenSettingsWindow {
	level := func(l, r []int) bool {
		return len(l) == 4 && len(r) == 4 && l[1] < r[1]+r[3]/2 && l[1]+l[3] > r[1]+r[3]/2 && l[0] < r[0]
	}
	cs := w.Controls
	off := func(i int) bool {
		c := &cs[i]
		if c.Kind != "checkbox" || len(c.LR) != 4 || level(c.LR, c.R) || i+1 >= len(cs) || cs[i+1].In != c.In {
			return false
		}
		n := &cs[i+1]
		return n.Kind == "label" && level(n.R, c.R) || n.Kind == "checkbox" && level(n.LR, c.R)
	}
	if !slices.ContainsFunc(cs, func(c logs.SettingsControl) bool { return c.Kind == "checkbox" && len(c.LR) == 4 && !level(c.LR, c.R) }) {
		return w
	}
	var out []logs.SettingsControl
	shifted := false // the last control took this one's label
	for i := 0; i < len(cs); i++ {
		c := cs[i]
		if !shifted && !off(i) {
			out = append(out, c)
			continue
		}
		if !shifted { // the text it had is one of its own: a heading above
			out = append(out, logs.SettingsControl{Kind: "label", Label: c.Label, Tip: c.Tip, R: c.LR, In: c.In})
		}
		c.Label, c.Tip, c.LR = "", "", nil
		shifted = false
		if i+1 < len(cs) && cs[i+1].In == c.In {
			switch n := &cs[i+1]; {
			case n.Kind == "label" && level(n.R, c.R):
				c.Label, c.Tip, c.LR = n.Label, n.Tip, n.R
				i++
			case n.Kind == "checkbox" && level(n.LR, c.R):
				c.Label, c.Tip, c.LR = n.Label, n.Tip, n.LR
				shifted = true
			}
		}
		out = append(out, c)
	}
	v := *w
	v.Controls = out
	return &v
}
