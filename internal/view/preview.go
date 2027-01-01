package view

import (
	"errors"
	"fmt"
	"strings"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/cmds"
	"github.com/ToumanLin/RimArcho/internal/loadout"
	"github.com/ToumanLin/RimArcho/internal/order"
	"github.com/ToumanLin/RimArcho/internal/store"
)

// launchHintNow is the current plan's LaunchHint from the stored problems (no analysis).
func launchHintNow(a *app.App) *LaunchHint {
	st, err := a.Loadout()
	if err != nil {
		return nil
	}
	ps, err := a.Problems(false, nil)
	if err != nil {
		return nil
	}
	return BuildNeeds(a, st, ps).Launch
}

// Whole-list actions (16 §6): sort, save and launch act on one key or click and say what
// they did (sort: u undoes it). The preview is the CLI's dry run (read-only), reached from
// the palette (preview the sort / preview saving / preview the launch) or `archo … --dry-run`; it never asks to go on.

// Whole-list actions.
const (
	ListSort   = "sort"
	ListSave   = "save"
	ListLaunch = "launch"
)

// Preview is the dry run of a whole-list action, for reading.
type Preview struct {
	What  string   `json:"what"`
	Title string   `json:"title"`
	Lines []string `json:"lines"` // the dry run's text, #refs replaced by names
	Apply bool     `json:"apply"` // there is something to do and nothing blocks it
	// Ok, when set, are the positions (in the refs asked about) of the items that can go
	// ahead; the others cannot now and are left out. Unset: all of them.
	Ok []int `json:"ok,omitempty"`
	// Swap, for a backup the current list uses the original of: the setting backup.swap
	// ("on" or "off"), which the dialog offers to change (GitHub #71); "" otherwise.
	Swap string `json:"swap,omitempty"`
}

// Outcome is what a whole-list action did, for the status line.
type Outcome struct {
	app.SortNotices
	What    string   `json:"what"`
	Text    string   `json:"text"`
	Undo    bool     `json:"undo,omitempty"`    // u takes it back (sort)
	Refused []string `json:"refused,omitempty"` // refused: why, then the commands that resolve it
	// Direct: refused because Steam is not there to start the game; the GUI offers to start
	// it directly instead (16 §2.3), the TUI shows the command in Refused.
	Direct bool `json:"direct,omitempty"`
	// Moves: refused because Mods/ holds another version that can move into the lock
	// library (09 §3): what moving them does, for the one confirmation; RunMoving goes on.
	Moves []string `json:"moves,omitempty"`
	// Warnings: what the save or launch went past and did anyway (09 §2), one line each in
	// the interface language; the window shows the outcome as a warning, never a refusal.
	Warnings []string `json:"warnings,omitempty"`
	// Confirm: nothing was done; a launch with required mods missing asks first (RunAsking):
	// what will go wrong, then the missing ones.
	Confirm     []string `json:"confirm,omitempty"`
	CheckFailed bool     `json:"checkFailed,omitempty"`
	// Security: the Confirm is the security question (05 §5.7): each Mod with its level, and
	// Disable, which disables them all; the window makes disabling them the default.
	Security []SecurityAsk `json:"security,omitempty"`
	Disable  *Action       `json:"disable,omitempty"`
	// Reset: refused because the plan's list is not chosen yet (07 §4.3 "Reset"). The
	// interface asks, runs the chosen answer and then the action again.
	Reset *ResetAsk `json:"reset,omitempty"`
	// Weak: after a sort that only met weaker order preferences, which ones, each naming and
	// linking its Mods (GitHub #82).
	Weak *NeedFold `json:"weak,omitempty"`
	// Moved: how many Mods the sort moved; Sorted: the list before and after it, for View
	// changes and its Undo (GitHub #82). Zero and nil when the sort changed nothing.
	Moved  int           `json:"moved,omitempty"`
	Sorted *SortSnapshot `json:"-"`
	// Busy: refused because another connection or process held the database (a check or
	// a scan saving its results); nothing changed and the same action may simply run again.
	Busy bool `json:"-"`
}

// Run carries out sort, save or launch at once (16 §6). A refusal (a game is running, an
// outside change not loaded, no user data folder …) is an Outcome with Refused set, not an
// error: the interface shows it and asks nothing.
func Run(a *app.App, what string) *Outcome { return run(a, what, false) }

// RunMoving is Run after the player agreed to move the folders in the way into the lock
// library (Outcome.Moves).
func RunMoving(a *app.App, what string) *Outcome { return run(a, what, true) }

func run(a *app.App, what string, move bool) *Outcome {
	o := &Outcome{What: what}
	var text string
	var err error
	if what == ListSort {
		var r *app.SortResult
		r, err = a.Sort(false)
		if err == nil {
			text = sortResultText(r)
			o.SortNotices = r.SortNotices
			o.Weak = weakSorted(r)
			o.Moved, o.Sorted = sortMoved(r), sortSnapshot(r)
		}
	} else {
		text, o.Warnings, err = apply(a, what, move)
	}
	if err != nil {
		return refused(a, o, err)
	}
	o.Text = text
	// a sort offers undo only when it changed the list: "Order already correct" with a note
	// after it (Archo Monitor not added) once offered it, and undo took back an earlier edit
	o.Undo = o.Sorted != nil
	return o
}

// refused fills an outcome from a refusal; a movable one carries the moves.
func refused(a *app.App, o *Outcome, err error) *Outcome {
	st, _ := a.Loadout()
	var de *app.DuplicatesError
	if errors.As(err, &de) && de.Movable() {
		o.Text = T("Mods/ holds another version of mods RimArcho must link")
		o.Refused = []string{o.Text}
		o.Moves = MoveLines(de)
		return o
	}
	var re *app.ResetError
	if errors.As(err, &re) {
		o.Reset = resetAsk(re.Question)
		o.Text = o.Reset.Line()
		o.Refused = []string{o.Text}
		return o
	}
	var busy *app.ErrBusy
	if errors.As(err, &busy) {
		o.Text = BusyError(err).Error()
		o.Refused = []string{o.Text}
		return o
	}
	// an unloaded outside change: the window's words and its page, not CLI commands (VM run B9)
	if errors.Is(err, app.ErrExternalConflict) {
		o.Text = T("ModsConfig.xml was changed outside RimArcho, and this list has its own edits. Nothing was written.")
		o.Refused = []string{o.Text, T("Choose which to keep on the Diagnostics page: see the difference, use the outside change, or ignore it")}
		return o
	}
	// never the database's own words (player report, 2026-12-02): what holds it,
	// and that trying again works
	if store.IsBusy(err) {
		o.Text, o.Busy = T("A check or scan is saving its results. Nothing changed. Try again in a moment."), true
		o.Refused = []string{o.Text}
		return o
	}
	// the error kind goes before the reason is translated (VM V3 bug 10: "no game executable
	// in …" stayed English behind "launch blocked: ")
	msg := err.Error()
	for _, pre := range []string{app.ErrLaunchBlocked.Error() + ": ", app.ErrExternalConflict.Error() + ": "} {
		msg = strings.TrimPrefix(msg, pre)
	}
	o.Refused = RefusalLines(Humanize(st, msg))
	o.Text = o.Refused[0]
	if errors.Is(err, app.ErrSteamNotFound) {
		o.Text, o.Direct = T("Steam isn't running or installed."), true
		o.Refused[0] = o.Text
	}
	return o
}

// MoveLines say what moving the folders in the way does (the confirmation's lines).
func MoveLines(de *app.DuplicatesError) []string {
	out := []string{T("These folders move from Mods/ into the backup library. Lists that use them keep them through a link:")}
	for _, m := range de.Moves {
		what := m.For
		if m.Pack != "" {
			what = Tf("pack %s's copy of %s", m.Pack, m.Mod)
		}
		out = append(out, Tf("Mods/%s → %s, so that Mods/%s can be linked for %s", m.Copy.Name, m.To, m.Link, what))
	}
	return out
}

// RefusalLines splits a refusal into its reason and the commands it names: "reason (a: archo
// x; b: archo y)" or "reason; do archo x". The app's error kinds ("launch blocked: ") go.
func RefusalLines(msg string) []string {
	for _, pre := range []string{app.ErrLaunchBlocked.Error() + ": ", app.ErrExternalConflict.Error() + ": "} {
		msg = strings.TrimPrefix(msg, pre)
	}
	if i := strings.LastIndex(msg, " ("); i > 0 && strings.HasSuffix(msg, ")") && strings.Contains(msg[i:], "archo ") {
		return append([]string{msg[:i]}, strings.Split(msg[i+2:len(msg)-1], "; ")...)
	}
	if i := strings.Index(msg, "; "); i > 0 && strings.Contains(msg[i:], "archo ") {
		return []string{msg[:i], msg[i+2:]}
	}
	return []string{msg}
}

// DryRun previews sort, save or launch.
func DryRun(a *app.App, what string) (*Preview, error) {
	p := &Preview{What: what}
	switch what {
	case ListSort:
		p.Title = T("Sort preview")
	case ListSave:
		p.Title = T("Preview saving")
	case ListLaunch:
		p.Title = T("Launch preview")
	default:
		return nil, fmt.Errorf("no preview for %s", what)
	}
	text, code := cmds.Execute(a, []string{what, "--dry-run"})
	st, _ := a.Loadout()
	for _, l := range strings.Split(strings.TrimRight(text, "\n"), "\n") {
		p.Lines = append(p.Lines, Humanize(st, l))
	}
	p.Apply = code == cmds.ExitOK && !(what == ListSort && strings.HasPrefix(text, "sort: 0 moved"))
	return p, nil
}

// Apply runs sort, save or launch and says what it did.
func Apply(a *app.App, what string) (string, error) {
	text, ws, err := apply(a, what, false)
	for _, w := range ws {
		text += "  " + w
	}
	return text, err
}

// apply carries out the action; ws are what a save or a launch went past (09 §2).
func apply(a *app.App, what string, move bool) (text string, ws []string, err error) {
	switch what {
	case ListSort:
		r, err := a.Sort(false)
		if err != nil {
			return "", nil, err
		}
		return sortResultText(r), nil, nil
	case ListSave:
		r, err := a.SaveWith(false, move)
		if err != nil {
			return "", nil, err
		}
		if r.Unchanged && r.SameFile {
			return T("No changes to save"), writeWarnings(r), nil
		}
		n := r.Version
		if r.Unchanged { // the game had another list; this one is a version already
			n = r.State.Latest.N
		}
		msg := Tf("Saved as v%d", n)
		if len(r.Links) > 0 {
			msg = Tf("Saved as v%d · %d Mods/ links updated", n, len(r.Links))
		}
		if r.Running != nil {
			msg += "  " + T("Game reads it on next start")
		}
		return msg, writeWarnings(r), nil
	case ListLaunch:
		r, err := a.LaunchWith(false, move)
		if err != nil {
			return "", nil, err
		}
		// The most likely trouble goes with it (16 §2.3, never blocking): the TUI has no
		// launch page, so its status line is where the player reads it.
		text := T("Game starting") + steamNoExeNote(r.Launch)
		if h := launchHintNow(a); h != nil {
			return text + "  " + Tf("Watch for: %s", h.Text), writeWarnings(r), nil
		}
		return text, writeWarnings(r), nil
	}
	return "", nil, fmt.Errorf("no action %s", what)
}

// writeWarnings also names generated Mods missing from the game XML even when
// the list itself has not changed.
func writeWarnings(r *app.SaveResult) []string {
	ws := WarningTexts(r.Warnings)
	if r.LooksError != "" {
		ws = append(ws, Tf("%s was left out: %s", app.LooksName, ErrorText(r.LooksError)))
	}
	if r.StylesError != "" {
		ws = append(ws, Tf("%s was left out: %s", app.StylesName, ErrorText(r.StylesError)))
	}
	return settingsWarnings(ws, r.Settings)
}

func settingsWarnings(ws []string, copies []app.SettingsCarry) []string {
	for _, c := range copies {
		if c.Err != "" {
			ws = append(ws, Tf("Could not copy settings for %s (%s): %s", c.Mod, c.To, ErrorText(c.Err)))
		}
	}
	return ws
}

// UndoRedo steps the workspace back or forward. A change another RimArcho process made while
// this one was open is not taken back without a word (07 §3.1).
func UndoRedo(a *app.App, redo bool) (string, error) {
	r, _, err := a.UndoRedo(redo)
	if err != nil {
		return "", err
	}
	if r.Elsewhere && redo {
		return T("Redid a change another RimArcho process made"), nil
	}
	if r.Elsewhere {
		return T("Undid a change another RimArcho process made"), nil
	}
	if redo {
		return T("Redid the change"), nil
	}
	return T("Undid the last change"), nil
}

// RestoreAll puts every staged mod back where it was (T).
func RestoreAll(a *app.App) (string, error) {
	staged, st, err := a.Staged()
	if err != nil {
		return "", err
	}
	if len(staged) == 0 {
		return T("Staging is empty"), nil
	}
	var refs, ids []string
	for _, s := range staged {
		refs, ids = append(refs, st.Ix.Ref(s.Instance)), append(ids, s.Instance)
	}
	r, err := a.Restore(refs, app.Placement{})
	if err != nil {
		return "", err
	}
	if len(r.LeftOut) > 0 {
		x, err := leftOut(a, ids, r.LeftOut)
		if err != nil {
			return "", err
		}
		return x.Text, nil
	}
	return Tf("Put %s back in place", Plural(len(refs), "mod")), nil
}

// Swap replaces an enabled mod by another copy of it (x).
func Swap(a *app.App, st *app.LoadoutState, id string) (string, error) {
	if _, err := a.Swap(st.Ix.Ref(id), ""); err != nil {
		return "", err
	}
	return Tf("Switched the version of %s", Named(st, []string{id})), nil
}

// LaunchPack plays a pack as an Outcome: a refusal because of folders that can move into the
// lock library carries the moves (10 §3).
func LaunchPack(a *app.App, name string, move bool) *Outcome {
	o := &Outcome{What: "pack"}
	r, err := a.LaunchPackWith(name, false, move)
	if err != nil {
		return refused(a, o, err)
	}
	o.Text = Tf("Pack %s · game starting", name) + steamNoExeNote(r.Plan)
	if len(r.Moved) > 0 {
		o.Text += "  " + Tf("%d folders moved into the backup library", len(r.Moved))
	}
	o.Warnings = settingsWarnings(WarningTexts(r.Warnings), r.Settings)
	return o
}

// steamNoExeNote says why a Steam Game Config's game started directly (09 §2 "Steam's
// launch entry", GitHub #55): Steam's launch looks for a file this game version lacks.
func steamNoExeNote(p *app.LaunchPlan) string {
	if p == nil || p.SteamNoExe == "" {
		return ""
	}
	return "  " + Tf("Started directly, not through Steam: Steam would look for %s, which this game version does not have", p.SteamNoExe)
}

func sortResultText(r *app.SortResult) string {
	text := sortChangeText(r)
	if r.MonitorSkipped != "" {
		text += "  " + Tf("Archo Monitor not added: %s", T(r.MonitorSkipped))
	}
	return text
}

// weakSorted lists the weaker order preferences a sort put right when it put no strong one
// right and added nothing, the sorts whose line says "only weaker preferences" (GitHub #82):
// "X should load after Y", each Mod a link as in Can it run. Nil otherwise.
func weakSorted(r *app.SortResult) *NeedFold {
	if r == nil || r.State == nil || len(r.Changes) == 0 {
		return nil
	}
	for _, ch := range r.Changes {
		if ch.Kind == loadout.Added {
			return nil
		}
	}
	f := &NeedFold{Line: sortChangeText(r)}
	seen := map[[2]int]bool{}
	for _, b := range order.Broken(r.Input, r.Result) {
		if b.Strength == order.Strong {
			return nil
		}
		if b.From < 0 || b.To < 0 || b.From >= len(r.Input.Nodes) || b.To >= len(r.Input.Nodes) || seen[[2]int{b.From, b.To}] {
			continue
		}
		seen[[2]int{b.From, b.To}] = true
		x, y := r.State.Ix.ByID[r.Input.Nodes[b.To].Instance], r.State.Ix.ByID[r.Input.Nodes[b.From].Instance]
		if x == nil || y == nil {
			continue
		}
		px, py := namedInstance(x), namedInstance(y)
		names := &needNames{}
		names.addFor(px, x.ID)
		names.addFor(py, y.ID)
		text := Tf("%s should load after %s", px.Text, py.Text)
		f.Parts = append(f.Parts, text)
		f.Content = append(f.Content, names.parts(text, map[string]int{x.ID: 1, y.ID: 2}))
		f.Keys = append(f.Keys, r.Input.Nodes[b.From].PackageID+">"+r.Input.Nodes[b.To].PackageID)
	}
	if len(f.Parts) == 0 {
		return nil
	}
	return f
}

func sortChangeText(r *app.SortResult) string {
	if len(r.Changes) == 0 {
		return T("Order already correct")
	}
	var added []string
	moved := 0
	for _, ch := range r.Changes {
		if ch.Kind == loadout.Added {
			name := ch.Entry.Instance
			if r.State != nil {
				if m := r.State.Ix.ByID[ch.Entry.Instance]; m != nil {
					name = m.DisplayName()
				}
			}
			added = append(added, name)
		}
		if ch.Kind == loadout.Moved {
			moved++
		}
	}
	if len(added) > 0 {
		// what the sort put in (Core, Archo Monitor: 08 §1.1) by name
		return Tf("Sorted · added %s · %d moved", strings.Join(added, T(", ")), moved)
	}
	strong := 0
	for _, b := range order.Broken(r.Input, r.Result) {
		if b.Strength == order.Strong {
			strong++
		}
	}
	if strong > 0 {
		// Strong ones first (08 §1.3): they are what the sort mattered for.
		return Tf("Sorted · %d moved · %d strong requirements put right", len(r.Changes), strong)
	}
	return Tf("Sorted · %d moved · only weaker preferences were out of order", len(r.Changes))
}

// Rotate puts the next copy (back: the previous) of each Mod among ids in the current list
// in place of the one it uses, one undo step (GitHub #71; app.RotateCopies). Mods with no
// other copy are passed over without a word. Placed is ids as they are after it, each
// switched one by its new copy, so the selection follows the rows.
func Rotate(a *app.App, st *app.LoadoutState, ids []string, back bool) (*Result, error) {
	refs := make([]string, 0, len(ids))
	for _, id := range ids {
		refs = append(refs, st.Ix.Ref(id))
	}
	r, err := a.RotateCopies(refs, back)
	if err != nil {
		return nil, err
	}
	now := map[string]string{}
	for _, s := range r.Switched {
		now[s.From.ID] = s.To.ID
	}
	res := &Result{Undo: len(r.Switched) > 0}
	for _, id := range ids {
		if to := now[id]; to != "" {
			id = to
		}
		res.Placed = append(res.Placed, id)
	}
	switch len(r.Switched) {
	case 0:
		res.Text = T("No other copy to switch to")
	case 1:
		res.Text = Tf("The current list now uses %s", libCopyName(st, r.Switched[0].To))
	default:
		res.Text = Tf("Switched the copy of %d mods", len(r.Switched))
	}
	return res, nil
}
