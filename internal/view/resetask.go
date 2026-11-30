package view

import (
	"fmt"

	"github.com/ToumanLin/RimArcho/internal/app"
)

// ResetAsk is the question of a plan whose game list was left without mods outside RimArcho
// (07 §4.3 "Reset"): the same words and the same two answers in the editor, on Can it run
// and before a save or launch. Keep is the default.
type ResetAsk struct {
	Title string `json:"title"` // RimArcho kept your list: 212 mods
	Text  string `json:"text"`  // the game's list changed: only Core and DLC
	Keep  Action `json:"keep"`
	Use   Action `json:"use"`
	Diff  Action `json:"diff"`
}

// Line is the whole question in one line.
func (r *ResetAsk) Line() string { return r.Title + T("; ") + r.Text }

// ResetOf is the open question of st's plan, nil when there is none.
func ResetOf(a *app.App, st *app.LoadoutState) *ResetAsk {
	if st == nil || st.Plan == nil {
		return nil
	}
	q, err := a.ResetQuestion(st)
	if err != nil || q == nil {
		return nil
	}
	return resetAsk(q)
}

func resetAsk(q *app.ResetQuestion) *ResetAsk {
	r := &ResetAsk{Title: T("RimArcho kept your list"), Text: outsideText(q.Outside)}
	// each count is part of its sentence, so every language can word it
	switch {
	case q.Kept == 1:
		r.Title = T("RimArcho kept your list: 1 mod")
	case q.Kept > 1:
		r.Title = Tf("RimArcho kept your list: %d mods", q.Kept)
	}
	// Keeping changes nothing, so it needs no undo; the game's list is one step (16 §6).
	r.Keep = Action{Kind: ActDismissConflict, Key: "I", Label: T("keep my list"), Done: T("your list is kept; save or launch puts it in the game")}
	r.Use = Action{Kind: ActLoadExternal, Key: "L", Label: T("use the game's list"), Version: q.Version, Undo: true, Done: T("the game's list is in use")}
	r.Diff = viewAction(T("see the difference"), "loadout", "diff", fmt.Sprintf("v%d", q.Version), "workspace")
	return r
}

func outsideText(c app.ListContent) string {
	switch n := c.Mods + c.Own; {
	case n == 1:
		return T("the game's list changed: 1 mod")
	case n > 1:
		return Tf("the game's list changed: %d mods", n)
	case c.DLC > 0:
		return T("the game's list changed: only Core and DLC")
	case c.Core > 0:
		return T("the game's list changed: only Core")
	}
	return T("the game's list changed: it is empty")
}

// resetNeeds are Can it run's items: the list's own question, then the other lists', which
// do not stop this one's launch and are kept here without switching.
func resetNeeds(a *app.App, st *app.LoadoutState) []Need {
	qs, err := a.ResetQuestions(st)
	if err != nil {
		return nil
	}
	var out []Need
	for _, q := range qs {
		r := resetAsk(q)
		why := Tf("%s. Choose before saving or launching", r.Text)
		if q.Outside.Own+q.Outside.Mods == 0 {
			why = Tf("%s. Mods failing to load can empty it, and so can the game's mod menu. Choose before saving or launching", r.Text)
		}
		n := Need{Group: GroupConfirm, Counted: true, Status: StatusWarn, Text: r.Line(), Title: r.Title, Why: why,
			Evidence: evidence(EvInferred, T("ModsConfig.xml differs from what RimArcho wrote")),
			Actions:  []Action{r.Keep, r.Use, r.Diff}}
		if !q.Current {
			n.Title = Tf("list %s", q.Plan.Name) + T(": ") + r.Title
			n.Text = n.Title + T("; ") + r.Text
			n.Why = Tf("%s. Launching this list is not stopped. Switch to %s to use the game's list", r.Text, q.Plan.Name)
			keep := r.Keep
			keep.Refs, keep.Done = []string{q.Plan.Name}, Tf("list %s is kept", q.Plan.Name)
			n.Actions = []Action{keep, {Kind: ActManageLists, Key: "M", Label: T("go to list management"), Argv: []string{"plan", "list"}}}
		}
		out = append(out, n)
	}
	return out
}
