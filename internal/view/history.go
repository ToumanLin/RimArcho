package view

import (
	"strings"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/loadout"
	"github.com/ToumanLin/RimArcho/internal/store"
)

// The history area (16 §2.5): where the workspace is, where u takes it, and the saved
// versions to go back to. The interfaces show it where the staging list is when staging is
// empty.

// HistItem is one row of the history area.
type HistItem struct {
	Kind  string `json:"kind"` // "redo", "now", "undo", "version"
	Text  string `json:"text"`
	Steps int    `json:"steps,omitempty"` // redo/undo: StepTo(Steps) goes there
	// Step is the redo/undo row's ID: StepToID(Step, Kind == "redo") goes there even when
	// the stacks changed since the rows were read (07 §3.3).
	Step    int64 `json:"step,omitempty"`
	Version int   `json:"version,omitempty"` // version: loadout checkout v<n>
}

// versionSource names how a version was saved; one saved by launching is "launched" (VM
// round 2026-12-02: the raw "launch" showed in every language).
func versionSource(src string) string {
	if t := map[string]string{"user": T("Saved"), "external": T("Changed outside RimArcho"), "import": T("First seen"), "undo": T("Went back"), "launch": T("Launched")}[src]; t != "" {
		return t
	}
	return src
}

// VersionWhen is when vs[i] was saved, for lists of versions: the date and the time, with
// seconds when another version in vs was saved in the same minute.
func VersionWhen(vs []*store.Version, i int) string {
	t := vs[i].Created.Local()
	return ShortDate(t) + " " + t.Format(app.VersionClock(vs, i))
}

// HistoryItems lists the redo steps (furthest first), now, the undo steps (latest first),
// then the versions (newest first, at most 20).
func HistoryItems(a *app.App, st *app.LoadoutState) ([]HistItem, error) {
	h, err := a.History()
	if err != nil {
		return nil, err
	}
	var out []HistItem
	for i := len(h.Redo) - 1; i >= 0; i-- {
		out = append(out, HistItem{Kind: "redo", Text: StepText(st, h.Redo[i]), Steps: h.Redo[i].Steps, Step: h.Redo[i].ID})
	}
	out = append(out, HistItem{Kind: "now", Text: nowText(st)})
	for _, s := range h.Undo {
		out = append(out, HistItem{Kind: "undo", Text: StepText(st, s), Steps: s.Steps, Step: s.ID})
	}
	for i, v := range h.Versions {
		if i == 20 {
			break
		}
		out = append(out, HistItem{Kind: "version", Text: Tf("v%d  %s  %s", v.N, VersionWhen(h.Versions, i), versionSource(v.Source)), Version: v.N})
	}
	return out, nil
}

// nowText names where the list is now among its steps.
func nowText(st *app.LoadoutState) string {
	if n := len(st.Changes()); n > 0 {
		return Tf("Now  %d unsaved", n)
	}
	return T("Now  same as the game")
}

// StepText says what one edit did, in plain words.
func StepText(st *app.LoadoutState, s app.HistoryStep) string {
	name := func(e loadout.Entry) string {
		if e.Instance == "" {
			return e.Missing
		}
		if m := st.Ix.ByID[e.Instance]; m != nil {
			return m.DisplayName()
		}
		return T("a removed mod")
	}
	group := strings.HasPrefix(s.Op, "group ") || s.Op == "ungroup"
	if len(s.Changes) == 1 && !group {
		c := s.Changes[0]
		switch c.Kind {
		case loadout.Added:
			return Tf("Enabled %s · position %d", name(c.Entry), c.To)
		case loadout.Removed:
			return Tf("Disabled %s", name(c.Entry))
		case loadout.Moved:
			return Tf("Moved %s to %d", name(c.Entry), c.To)
		case loadout.Replaced:
			return Tf("Switched to %s", name(c.Entry))
		}
	}
	op := s.Op
	if w, ok := stepWords[op]; ok {
		op = w
	}
	op = T(op)
	if rest, ok := strings.CutPrefix(s.Op, "import "); ok {
		op = Tf("Import %s", rest)
	}
	if group && len(s.Changes) == 0 {
		return op // only the groups changed
	}
	return Tf("%s · %d changes", op, len(s.Changes))
}

// stepWords are the edit names (app's op codes) the interface says in other words (16 §7.2).
var stepWords = map[string]string{"checkout": "Back to an older version", "use-order": "Use this order", "swap": "Switch version", "rotate": "Next copy", "restore": "Put back", "external": "Changed outside RimArcho",
	"group new": "New group", "group put": "Moved between groups", "group rename": "Renamed a group", "group lock": "Locked a group", "group unlock": "Unlocked a group",
	"ungroup": "Ungrouped", "group sort": "Sorted a group", "group move": "Moved a group", "group topics": "Group by topic"}
