package view

import (
	"errors"
	"fmt"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/source"
	"github.com/ToumanLin/RimArcho/internal/store"
)

// Verbs (16 §3.5): each acts at once on the object (the selection, else the cursor's
// row) and is one undo step. The interfaces decide which key, click or drop runs them.

// Result is what a verb did, for the status line; Placed are the mods it put into the list
// (the next "m changes it" applies to them).
type Result struct {
	MissingDependencies []app.MissingDependency `json:"missingDependencies,omitempty"`
	Enabled             []string                `json:"enabled,omitempty"`
	WorkshopIDs         []string                `json:"workshopIds,omitempty"`
	Undo                bool                    `json:"undo,omitempty"`
	Problems            *ListProblems           `json:"problems,omitempty"`
	Text                string                  `json:"text"`
	Placed              []string                `json:"placed,omitempty"`
	// List is the list the edit left, for the window (gui.ListShape).
	List any `json:"list,omitempty"`
}

// Positions: the 1-based load positions of the mods that are in the list.
func Positions(st *app.LoadoutState, ids []string) []int {
	var ps []int
	for _, id := range ids {
		if p := st.Position(id); p > 0 {
			ps = append(ps, p)
		}
	}
	sort.Ints(ps)
	return ps
}

// PlacedText: "placed at position 352 · m changes it" for the mods now at positions ps.
func PlacedText(ps []int) string {
	if len(ps) == 0 {
		return ""
	}
	sort.Ints(ps)
	where := fmt.Sprint(ps[0])
	if len(ps) > 1 {
		where = fmt.Sprintf("%d–%d", ps[0], ps[len(ps)-1])
	}
	return Tf("Placed at position %s · m changes it", where)
}

// NowAt: "Alpha is now number 3" / "3 mods are now at 3–5".
func NowAt(st *app.LoadoutState, what string, ids []string) string {
	ps := Positions(st, ids)
	switch len(ps) {
	case 0:
		return ""
	case 1:
		return Tf("%s is now number %d", what, ps[0])
	}
	return Tf("%s are now at %d–%d", what, ps[0], ps[len(ps)-1])
}

// Named: the mod's name for one, "3 mods" for several.
func Named(st *app.LoadoutState, ids []string) string {
	if len(ids) == 1 && st != nil {
		if mod := st.Ix.ByID[ids[0]]; mod != nil {
			return mod.DisplayName()
		}
	}
	return Plural(len(ids), "mod")
}

// Plural: "1 mod" / "3 mods" (English), or the locale's count format with T(noun). A locale
// whose nouns change with the number (Russian) gives a noun its forms in @plural.<noun>:
// "%d мод|%d мода|%d модов" for one, few and many (pluralForm).
func Plural(n int, noun string) string {
	if forms, ok := localeFormat("@plural." + strings.ToLower(noun)); ok {
		if f := strings.Split(forms, "|"); len(f) == 3 {
			return fmt.Sprintf(f[pluralForm(n)], n)
		}
	}
	if format, ok := localeFormat("@plural"); ok {
		word := T(noun)
		if strings.HasSuffix(format, " \u4e2a%s") || strings.HasSuffix(format, " \u500b%s") {
			if word != "" && word[0] < utf8.RuneSelf {
				word = " " + word // Chinese sets a space between Han and Latin text
			}
		}
		return fmt.Sprintf(format, n, word)
	}
	if n == 1 {
		return fmt.Sprintf("%d %s", n, noun)
	}
	if strings.HasSuffix(noun, "s") { // class → classes
		return fmt.Sprintf("%d %ses", n, noun)
	}
	return fmt.Sprintf("%d %ss", n, noun)
}

// pluralForm is the East Slavic rule: 1, 21, 31… take the first form; 2–4, 22–24… the
// second; 0, 5–20, 25–30… the third.
func pluralForm(n int) int {
	if n < 0 {
		n = -n
	}
	switch m10, m100 := n%10, n%100; {
	case m10 == 1 && m100 != 11:
		return 0
	case m10 >= 2 && m10 <= 4 && (m100 < 12 || m100 > 14):
		return 1
	}
	return 2
}

// Object is what a verb acts on: the instances, their CLI references (a missing list entry
// has a pkg: reference and no instance) and its name for the status line.
type Object struct {
	IDs  []string `json:"ids"`
	Refs []string `json:"refs"`
	What string   `json:"what"`
}

// ObjectOf makes the object of instances.
func ObjectOf(st *app.LoadoutState, ids []string) Object {
	o := Object{IDs: ids, What: Named(st, ids)}
	for _, id := range ids {
		o.Refs = append(o.Refs, st.Ix.Ref(id))
	}
	return o
}

// Toggle is space: enable where the load order wants it (from Disabled), disable (from
// Enabled), or put back where it was (from Staging).
func Toggle(a *app.App, from Column, o Object) (*Result, error) {
	ids, refs := o.IDs, o.Refs
	switch from {
	case Inactive:
		st, err := a.Loadout()
		if err == nil {
			if r, err := takePlace(a, st, ids); r != nil || err != nil {
				return r, err
			}
		}
		var r *app.EditResult
		var p app.Placement // a Mod the list keeps a place for returns to it
		if err == nil && !slices.ContainsFunc(ids, st.HasPlace) {
			p.At, err = a.SuggestAt(ids)
		}
		if err == nil {
			r, err = a.Enable(refs, p)
		}
		if err != nil {
			return nil, enableRefused(a, ids, err)
		}
		if r != nil && len(r.LeftOut) > 0 {
			return leftOut(a, ids, r.LeftOut)
		}
		return placed(a, ids)
	case Staging:
		return restore(a, o)
	}
	if _, err := a.Disable(refs); err != nil {
		return nil, err
	}
	return &Result{Text: Tf("Disabled %s", o.What)}, nil
}

// restore puts staged Mods back where they were; one whose package another Mod has in the list
// by now takes that one's place, as when it is enabled.
func restore(a *app.App, o Object) (*Result, error) {
	st, err := a.Loadout()
	if err != nil {
		return nil, err
	}
	if r, err := takePlace(a, st, o.IDs); r != nil || err != nil {
		return r, err
	}
	r, err := a.Restore(o.Refs, app.Placement{})
	if err != nil {
		return nil, err
	}
	if len(r.LeftOut) > 0 {
		return leftOut(a, o.IDs, r.LeftOut)
	}
	return placed(a, o.IDs)
}

// takePlace: enabling one Mod while another with its package ID is enabled puts it in that
// one's place, one undo step: the game loads only one of the two, and the player just chose
// (player report 2026-12-30: the row went to Enabled and back). nil, nil: nothing to replace,
// or the game would not load the Mod (Enable then says why).
func takePlace(a *app.App, st *app.LoadoutState, ids []string) (*Result, error) {
	if len(ids) != 1 {
		return nil, nil
	}
	m := st.Ix.ByID[ids[0]]
	if m == nil || m.PackageID == "" || st.List.Index(m.ID) >= 0 {
		return nil, nil
	}
	if c, _ := app.UnloadableCause(st, m); c != "" {
		return nil, nil
	}
	for _, e := range st.List {
		old := st.Ix.ByID[e.Instance]
		if old == nil || !strings.EqualFold(old.PackageID, m.PackageID) {
			continue
		}
		if _, err := a.TakePlace(old.ID, m.ID); err != nil {
			return nil, err
		}
		return &Result{Text: Tf("Replaced %s with %s (same package id)", old.DisplayName(), libCopyName(st, m)), Placed: ids}, nil
	}
	return nil, nil
}

// EnableCopies enables the copies the window picked for several rows of Disabled (GitHub #71,
// 16 §2.5): each Mod's Workshop copy (kind "workshop") or its local one, and where it has none
// the copy it has; one undo step. The status line counts both.
func EnableCopies(a *app.App, st *app.LoadoutState, kind string, ids []string) (*Result, error) {
	other := map[string]bool{}
	for _, id := range ids {
		m := st.Ix.ByID[id]
		if m == nil {
			continue
		}
		if k := SourceKind(m); (kind == "workshop") != (k == "workshop") || k == "official" {
			other[id] = true
		}
	}
	r, err := Toggle(a, Inactive, ObjectOf(st, ids))
	if err != nil {
		return nil, err
	}
	rest := 0
	for _, id := range r.Placed {
		if other[id] {
			rest++
		}
	}
	n := Plural(len(ids)-rest, "mod")
	with, none := Tf("Enabled %s with the Workshop copy", n), Tf("no Workshop copy for %d: used the copy there is", rest)
	if kind != "workshop" {
		with, none = Tf("Enabled %s with the local copy", n), Tf("no local copy for %d: used the copy there is", rest)
	}
	// a Mod left out: the line already counts the enabled ones and says why
	if len(r.Placed) == len(ids) {
		r.Text = with
	}
	if rest > 0 {
		r.Text += " · " + none
	}
	return r, nil
}

func placed(a *app.App, ids []string) (*Result, error) {
	st, err := a.Loadout()
	if err != nil {
		return nil, err
	}
	return &Result{Text: PlacedText(Positions(st, ids)), Placed: ids}, nil
}

// leftOut is a batch enable that left some Mods out (a second copy of a package, a copy the
// game cannot load): the rest are placed, and the status line names what was left out and
// the first reason.
func leftOut(a *app.App, ids []string, left []app.LeftOut) (*Result, error) {
	skip := map[string]bool{}
	var names []string
	for _, l := range left {
		skip[l.ID] = true
		names = append(names, l.Name)
	}
	var in []string
	for _, id := range ids {
		if !skip[id] {
			in = append(in, id)
		}
	}
	r, err := placed(a, in)
	if err != nil {
		return nil, err
	}
	what := names[0]
	if len(names) > 1 {
		what = Tf("%d Mods (%s…)", len(names), names[0])
	}
	st, _ := a.Loadout()
	why := Fragment(Humanize(st, withoutCode(left[0].Why)))
	if m := st.Ix.ByID[left[0].ID]; m != nil && ownWords(st, m) {
		why = unloadableFragment(st, m)
	}
	r.Text = Tf("Enabled %d · left out %s: %s", len(in), what, why)
	return r, nil
}

// enableRefused is an enable refusal of a Mod the game cannot load in the player's words: why, and
// what to do about it (EnableRefusal). The app's English sentence ("cannot enable #ref:
// residue: …") reached a Chinese status line as it was, and the row it named only went back
// to Not enabled: the 1.1.11 report read it as "nothing happens". Other errors pass as they
// are.
func enableRefused(a *app.App, ids []string, err error) error {
	st, e := a.Loadout()
	if e != nil {
		return err
	}
	for _, id := range ids {
		m := st.Ix.ByID[id]
		if m == nil || (!strings.HasPrefix(err.Error(), "cannot enable "+st.Ix.Ref(id)+": ") && !strings.HasPrefix(err.Error(), "Can't enable "+st.Ix.Ref(id)+": ")) {
			continue
		}
		if ownWords(st, m) {
			return errors.New(EnableRefusal(st, m))
		}
	}
	return err
}

// ownWords: a refusal of m is said by EnableRefusal. A losing duplicate keeps the app's
// sentence, which names the folder of the copy that loads (Humanize translates it).
func ownWords(st *app.LoadoutState, m *store.Mod) bool {
	c, _ := app.UnloadableCause(st, m)
	return c != "" && c != app.CauseDuplicate
}

// codeRe is a finding's code at the start of a refusal ("pkg.duplicate-installed: …").
var codeRe = regexp.MustCompile(`^[a-z]+(?:\.[a-z0-9-]+)+: `)

// withoutCode is a refusal without the finding code the CLI starts it with: the status line
// says the reason in words (VM 2026-12-10 recheck-r1: a batch enable read "left out 3 Mods
// (Scenario Searchbars…): pkg.dup…", the code filling the line).
func withoutCode(why string) string {
	return codeRe.ReplaceAllString(why, "")
}

// Stage is t: stage the mods; from Staging put them back where they were.
func Stage(a *app.App, from Column, o Object) (*Result, error) {
	if from == Staging {
		return restore(a, o)
	}
	if _, err := a.Stage(o.Refs); err != nil {
		return nil, err
	}
	return &Result{Text: Tf("Staged %s", o.What)}, nil
}

// Unstage takes mods out of staging without enabling them (a drop on Disabled).
func Unstage(a *app.App, o Object) (*Result, error) {
	if _, err := a.Unstage(o.Refs); err != nil {
		return nil, err
	}
	return &Result{Text: Tf("Took %s out of staging", o.What)}, nil
}

// MoveBy is J / K: move enabled mods d places as one block (a selection that is not
// contiguous first gathers at its first mod's place).
func MoveBy(a *app.App, o Object, d int) (*Result, error) {
	st, err := a.Loadout()
	if err != nil {
		return nil, err
	}
	ps := Positions(st, o.IDs)
	if len(ps) == 0 {
		return nil, fmt.Errorf("%s", T("Only enabled mods can be moved"))
	}
	rest := len(st.List) - len(o.IDs)
	return Place(a, Active, o, max(1, min(ps[0]+d, rest+1)))
}

// Place puts mods at a 1-based place in the list without them: enabled mods move as one
// block, the others are enabled there (and leave staging). One undo step.
func Place(a *app.App, from Column, o Object, at int) (*Result, error) {
	var err error
	if from == Active {
		_, err = a.MoveBlock(o.IDs, at)
	} else {
		if st, e := a.Loadout(); e == nil {
			if r, err := takePlace(a, st, o.IDs); r != nil || err != nil {
				return r, err
			}
		}
		if _, err = a.Enable(o.Refs, app.Placement{At: at}); err != nil {
			err = enableRefused(a, o.IDs, err)
		}
	}
	if err != nil {
		return nil, err
	}
	st, err := a.Loadout()
	if err != nil {
		return nil, err
	}
	return &Result{Text: NowAt(st, o.What, o.IDs)}, nil
}

// ---- the position input (16 §3.6) ----

// PosOpt is one place the position input offers.
type PosOpt struct {
	Label string `json:"label"`          // "after  Harmony"
	Note  string `json:"note,omitempty"` // "(position 1)"
	At    int    `json:"at"`             // 1-based, in the list without the moving mods
	Edge  bool   `json:"edge,omitempty"` // first / last
}

// PosOptions: a number is "position N"; a name lists the enabled mods it matches ("after
// X", or "before X"); then the suggested place, then first and last.
func PosOptions(a *app.App, st *app.LoadoutState, ids []string, text string, before bool) []PosOpt {
	moving := map[string]bool{}
	for _, id := range ids {
		moving[id] = true
	}
	type ent struct {
		name string
		pos  int // shown: its number now
		at   int // its place in the list without the moving mods, 1-based
	}
	var rest []ent
	for i, e := range st.List {
		if moving[e.Instance] && e.Instance != "" {
			continue
		}
		name := e.Missing
		if mod := st.Ix.ByID[e.Instance]; mod != nil {
			name = mod.DisplayName()
		}
		rest = append(rest, ent{name, i + 1, len(rest) + 1})
	}
	n := len(rest)
	var opts []PosOpt
	q := strings.ToLower(strings.TrimSpace(text))
	if v, err := strconv.Atoi(q); err == nil && v > 0 {
		v = min(v, n+1)
		opts = append(opts, PosOpt{Label: Tf("Position %d", v), At: v})
	} else if q != "" {
		type hit struct {
			e     ent
			score int
		}
		var hits []hit
		for _, e := range rest {
			l := strings.ToLower(e.name)
			s := 0
			switch {
			case strings.HasPrefix(l, q):
				s = 3
			case strings.Contains(l, q):
				s = 2
			case Subsequence(q, l):
				s = 1
			}
			if s > 0 {
				hits = append(hits, hit{e, s})
			}
		}
		sort.SliceStable(hits, func(i, j int) bool { return hits[i].score > hits[j].score })
		for i, h := range hits {
			if i == 5 {
				break
			}
			o := PosOpt{Label: T("After") + "  " + h.e.name, Note: Tf("(position %d)", h.e.pos), At: h.e.at + 1}
			if before {
				o.Label, o.At = T("Before")+"  "+h.e.name, h.e.at
			}
			opts = append(opts, o)
		}
	}
	if at, err := a.SuggestAt(ids); err == nil {
		opts = append(opts, PosOpt{Label: Tf("Position %d", at), Note: T("(suggested)"), At: at})
	}
	return append(opts, PosOpt{Label: T("First"), At: 1, Edge: true}, PosOpt{Label: T("Last"), At: n + 1, Edge: true})
}

// StageAll is T: every enabled mod goes to staging, each remembering its place, in one
// undo step; Core and the DLCs stay enabled (the game needs Core, and t puts the rest back
// where it was). Entries that are not installed stay in the list.
func StageAll(a *app.App) (*Result, error) {
	st, err := a.Loadout()
	if err != nil {
		return nil, err
	}
	var refs []string
	for _, e := range st.List {
		if m := st.Ix.ByID[e.Instance]; e.Instance != "" && m != nil && m.Kind != source.Official {
			refs = append(refs, st.Ix.Ref(m.ID))
		}
	}
	if len(refs) == 0 {
		return &Result{Text: T("Only Core and the DLCs are enabled already")}, nil
	}
	if _, err := a.Stage(refs); err != nil {
		return nil, err
	}
	return &Result{Text: Tf("Staged %s · Core and DLCs stay enabled", Plural(len(refs), "mod"))}, nil
}

// CompleteDependencies enables installed prerequisites and sorts as one undo step.
func CompleteDependencies(a *app.App) (*Result, error) {
	r, err := a.CompleteDependencies()
	if err != nil {
		return nil, err
	}
	return &Result{
		Text:                Tf("enabled %s", Plural(len(r.Enabled), "mod")),
		MissingDependencies: r.MissingDependencies, Enabled: r.Enabled,
		WorkshopIDs: r.WorkshopIDs, Undo: len(r.Edit.Changes) > 0,
	}, nil
}

// ReplaceRecommended applies the current game's installed recommendations in one step.
func ReplaceRecommended(a *app.App, refs []string) (*Result, error) {
	r, err := a.ReplaceRecommended(refs)
	if err != nil {
		return nil, err
	}
	return &Result{Text: T("Replaced with recommended mods"), Undo: len(r.Changes) > 0}, nil
}

// UseInstalled keeps unresolved entries in place while binding installed copies.
func UseInstalled(a *app.App, packageIDs []string) (*Result, error) {
	r, err := a.UseInstalled(packageIDs)
	if err != nil {
		return nil, err
	}
	return &Result{Text: T("Using installed copies"), Undo: len(r.Changes) > 0}, nil
}
