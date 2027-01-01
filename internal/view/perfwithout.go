package view

import (
	"math"
	"strings"

	"github.com/ToumanLin/RimArcho/internal/app"
)

// "How much faster without this Mod" (16 §2.4.1, 19 §10.1): the setup's side B that leaves
// Mods out, and the comparison's answer.

// PerfWithoutView is what side B leaves out, for the setup page.
type PerfWithoutView struct {
	// Ask is the question the comparison answers; "" when nothing is left out after all.
	Ask string `json:"ask"`
	// Mod is the Mod asked about; With and Out say how many Mods each side runs.
	Mod  PerfModPic `json:"mod"`
	With string     `json:"with"`
	Out  string     `json:"out"`
	// Rows are the Mods that go with the one asked about: each can be put back. Family is one
	// row for the other parts of the same Mod.
	Rows   []PerfWithoutRow `json:"rows"`
	Family *PerfWithoutRow  `json:"family,omitempty"`
	// Notes: what is no longer as the report had it.
	Notes []string `json:"notes,omitempty"`
}

// PerfModPic is a Mod as its preview picture: Lib is its copy in the library.
type PerfModPic struct {
	Name string `json:"name"`
	Lib  string `json:"lib"`
}

// PerfWithoutRow is a tick: on, B runs without IDs.
type PerfWithoutRow struct {
	IDs  []string     `json:"ids"`
	Mods []PerfModPic `json:"mods"`
	Name string       `json:"name"`
	Note string       `json:"note"`
	Tip  string       `json:"tip,omitempty"`
	On   bool         `json:"on"`
	// Named: the spec names them in Without; otherwise they go because they need it.
	Named bool `json:"named,omitempty"`
}

// PerfWithoutOf is side B of spec as the lists are now. from is the report it was asked from
// (nil: none), whose side A the notes compare with.
func PerfWithoutOf(a *app.App, spec app.PerfSpec, from *app.PerfReport) (*PerfWithoutView, error) {
	v := &PerfWithoutView{Rows: []PerfWithoutRow{}}
	side := spec.B
	if side.Env == "" {
		side.Env = spec.A.Env
	}
	if side.Plan == "" {
		side.Plan = spec.A.Plan
	}
	w, err := a.PerfWithoutOf(side)
	if err != nil {
		return nil, err
	}
	if from != nil && len(from.Sides) > 0 {
		v.Notes = perfSince(a, side, from.Sides[0])
	}
	names := map[string]string{}
	if from != nil {
		names = perfNames(nil, from)
	}
	for _, id := range w.Gone {
		v.Notes = append(v.Notes, Tf("%s is not in this list", perfModName(id, "", names)))
	}
	if len(w.Asked) == 0 {
		return v, nil
	}
	pic := func(m app.PerfWithoutMod) PerfModPic { return PerfModPic{m.Name, m.Lib} }
	v.Ask, v.Mod = Tf("How much faster without %s?", w.Asked[0].Name), pic(w.Asked[0])
	v.With, v.Out = Plural(w.Listed, "Mod"), Plural(w.Listed-len(w.OutIDs()), "Mod")
	family := map[string]bool{}
	if len(w.Family) > 0 {
		f := &PerfWithoutRow{Note: T("Parts of the same Mod"), Named: true, On: true}
		var all []string
		for _, m := range w.Family {
			family[m.ID] = true
			f.IDs, all, f.On = append(f.IDs, m.ID), append(all, m.Name), f.On && m.Out
			f.Mods = append(f.Mods, pic(m))
		}
		f.Name, f.Tip = perfFew(all), strings.Join(all, "\n")
		v.Family = f
	}
	for _, m := range w.Asked[1:] {
		if !family[m.ID] {
			v.Rows = append(v.Rows, PerfWithoutRow{IDs: []string{m.ID}, Mods: []PerfModPic{pic(m)}, Name: m.Name, On: true, Named: true})
		}
	}
	for _, m := range w.Needs {
		v.Rows = append(v.Rows, PerfWithoutRow{IDs: []string{m.ID}, Mods: []PerfModPic{pic(m)}, Name: m.Name, Note: T("Needs it"), On: m.Out})
	}
	return v, nil
}

// perfSince says what of side was, of a report, is no longer so in the list it would run now.
func perfSince(a *app.App, side app.PerfSideSpec, was app.PerfSide) []string {
	if !strings.EqualFold(strings.TrimPrefix(side.Plan, "plan:"), was.Plan) {
		if _, err := a.FindPlan(was.Plan); err != nil {
			return []string{Tf("The list %s is gone, so this runs another one", was.Plan)}
		}
		return nil // the player chose another
	}
	if len(was.Mods) > 0 && a.PerfListChanged(side, was) {
		return []string{T("The list has changed since this report: it runs as it is now")}
	}
	return nil
}

func perfWithoutName(names []string) string { return Tf("Without %s", perfFew(names)) }

// perfFew names up to two and counts the rest.
func perfFew(names []string) string {
	if len(names) > 3 {
		return strings.Join(names[:2], ", ") + ", " + Tf("%d more", len(names)-2)
	}
	return strings.Join(names, ", ")
}

func perfModNames(ms []app.PerfListMod, names map[string]string) []string {
	out := make([]string, 0, len(ms))
	for _, m := range ms {
		out = append(out, perfModName(m.ID, m.Name, names))
	}
	return out
}

// PerfCostBar is one of the two figures a comparison without a Mod puts side by side.
type PerfCostBar struct {
	Label string  `json:"label"`
	Text  string  `json:"text"`
	Frac  float64 `json:"frac"`
	B     bool    `json:"b,omitempty"` // in side B's colour
	Tip   string  `json:"tip"`
}

// perfWithoutFindings are the first sentences of a comparison without a Mod: the answer,
// with what the Mod was charged beside what leaving it out saved, then what else went.
func perfWithoutFindings(c *app.PerfComparison, names map[string]string, note string) ([]PerfFinding, []PerfCostBar) {
	w, ch := c.Without, c.Speed(app.PerfSpeed3)
	n := perfFew(perfModNames(w.Mods, names))
	f := PerfFinding{Note: note}
	saved := ""
	switch ch.Verdict {
	case "up":
		f.Level, f.Text = "ok", Tf("Without %s: about %s ticks/s faster, %s ms less per tick", n, perfNum(w.TPS), perfMsTick(w.SavedMs))
		f.Note = joinFacts(Tf("%s faster at speed 3", pctText(ch.Change)), note)
		saved = Tf("%s ms per tick", perfMsTick(w.SavedMs))
	case "down":
		f.Level, f.Text = "bad", Tf("Without %s: about %s ticks/s slower, %s ms more per tick", n, perfNum(-w.TPS), perfMsTick(-w.SavedMs))
		f.Note = joinFacts(Tf("%s slower at speed 3", pctText(-ch.Change)), note)
		saved = T("Nothing")
	case "same":
		f.Level, f.Text = "ok", Tf("No difference found without %s", n)
		saved = T("No difference found")
	default: // perfCompareFindings' own sentence says why not
		return nil, nil
	}
	if w.Capped {
		f.Note = joinFacts(f.Note, T("the game reaches its full speed without it, so it may save more"))
	}
	var bars []PerfCostBar
	if w.Charged {
		bars = perfWithoutBars(w, ch.Verdict, saved)
	}
	out := []PerfFinding{f}
	if len(w.Also) > 0 {
		out = append(out, PerfFinding{Level: "info", Text: Tf("%d Mods that need it were left out too", len(w.Also)), Note: perfFew(perfModNames(w.Also, names))})
	}
	if len(w.Kept) > 0 {
		out = append(out, PerfFinding{Level: "info", Text: Tf("%d Mods that need it stayed", len(w.Kept)), Note: perfFew(perfModNames(w.Kept, names))})
	}
	return out, bars
}

func perfWithoutBars(w *app.PerfWithoutResult, verdict, saved string) []PerfCostBar {
	gain := 0.0
	if verdict == "up" {
		gain = math.Max(0, w.SavedMs)
	}
	top := math.Max(w.ChargedMs, gain)
	frac := func(v float64) float64 {
		if top <= 0 {
			return 0
		}
		return v / top
	}
	tip := perfShareTip()
	if len(w.Also) > 0 || len(w.Mods) > 1 {
		tip = T("Together with the Mods left out with it.") + "\n" + tip
	}
	return []PerfCostBar{
		{Label: T("Charged to it"), Text: joinFacts(Tf("%s ms per tick", perfMsTick(w.ChargedMs)), pctText(w.Share)), Frac: frac(w.ChargedMs),
			Tip: tip},
		{Label: T("Saved without it"), Text: saved, Frac: frac(gain), B: true, Tip: T("How much sooner a tick was done at speed 3, measured with and without it")},
	}
}

// perfCanLeave marks the Mods of a report's list that can be left out of it. Archo Monitor
// measures, and what it needs has to stay with it.
func perfCanLeave(rows []PerfModRow, side app.PerfSide) {
	in := map[string]bool{}
	for _, m := range side.Mods {
		in[strings.ToLower(m.ID)] = true
	}
	for i := range rows {
		id := strings.ToLower(rows[i].ID)
		rows[i].CanLeave = in[id] && id != app.MonitorPackage && id != "brrainz.harmony" && !strings.HasPrefix(id, "ludeon.")
	}
}

// perfShareTip says what a Mod's share is and is not.
func perfShareTip() string {
	return T("Only the Mods' code is timed. Game code a Mod calls counts as the Mod's, and so does a part of the game it replaces. So taking the Mod out can save less than its share.")
}
