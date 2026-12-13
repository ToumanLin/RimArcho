package view

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"slices"

	"github.com/ToumanLin/RimArcho/internal/app"
)

// offerChoice gives a warning or error of Can it run a way to stop it (16 §2.4 "Ignore and
// dismiss": the player's will is respected, whatever the last run showed): an item that rests
// on problems gets I, which ignores all of them until their Mod changes (05 §4.2), unless it
// already has its own ignore or settles itself (an answer, keep the outside change); any other
// item gets I, which dismisses it until it changes. The run's errors (StatusLog) are the game
// log's and get neither.
func offerChoice(it *Need) {
	if !stoppable(it) || it.Into != "" || slices.ContainsFunc(it.Actions, settles) {
		return
	}
	if refs := problemRefs(it); len(refs) > 0 {
		done := T("ignored until the mod changes")
		if len(it.Mods) == 0 { // a game link, a pack's links: no Mod to change
			done = T("ignored; Settings › ignored warnings brings it back")
		}
		it.Actions = append(it.Actions, withID(Action{Kind: ActIgnore, Key: freeKey(it.Actions, "I", "i"),
			Label: T("Ignore"), Tip: T("Do not warn about this again"), Refs: refs, Problem: refs[0], Done: done}))
		return
	}
	what := it.Title // what Settings › ignored warnings says it was (16 §2.14)
	if what == "" {
		what = it.Text
	}
	// Refs: the item's dismissKey, which playersChoice sets once the item is complete
	x := Action{Kind: ActDismiss, Key: freeKey(it.Actions, "I", "i", "H", "h"),
		Label: T("Hide until it changes"), Title: what, Done: T("hidden until it changes")}
	if w, ok := saidAs(what); ok { // the key and arguments it was made from
		x.Wording = &w
	}
	it.Actions = append(slices.Clip(it.Actions), x)
}

// stoppable: an item of Can it run the player must be able to stop, a warning or an error,
// also one that what shared logs taught made a hint of worth knowing (the folded weaker order
// preferences, a pair that often errs together: 1.1.11 VM round V3, Bug 13).
func stoppable(it *Need) bool {
	return it.Status == StatusErr || it.Status == StatusWarn || it.Status == StatusHint && it.Evidence != nil && it.Evidence.Kind == EvCorpus
}

// needPlace is where an item stood before it was dismissed.
type needPlace struct {
	Section           int
	Counted, Dim, Log bool
}

// playersChoice offers the choice to the items made after the first pass (promoteLogged's),
// gives each dismiss its key, then moves the dismissed items under worth knowing, uncounted,
// with "Show it again", and puts back those no longer dismissed (a refresh keeps the items
// it did not rebuild, in the state the last pass left them). Items may share their Actions
// with a cached Needs: they are copied before they change.
func playersChoice(a *app.App, items []Need) {
	scope, dismissed := dismissScope(a), a.DismissedNeeds()
	for i := range items {
		it := &items[i]
		offerChoice(it)
		j := slices.IndexFunc(it.Actions, func(x Action) bool { return x.Kind == ActDismiss || x.Kind == ActUndismiss })
		if j < 0 {
			continue
		}
		key := dismissKey(scope, it)
		on := dismissed[key] && stoppable(it)
		it.Actions = slices.Clone(it.Actions)
		x := it.Actions[j]
		if on {
			it.Actions[j] = withID(Action{Kind: ActUndismiss, Key: x.Key, Label: T("Show it again"), Refs: []string{key}, Title: x.Title, Wording: x.Wording, Done: T("shown again")})
		} else {
			it.Actions[j] = withID(Action{Kind: ActDismiss, Key: x.Key, Label: T("Hide until it changes"), Refs: []string{key}, Title: x.Title, Wording: x.Wording, Done: T("hidden until it changes")})
		}
		switch {
		case on && !it.Dismissed:
			it.undo = &needPlace{Section: it.Section, Counted: it.Counted, Dim: it.Dim, Log: it.Logged}
			it.Dismissed, it.Counted, it.Dim, it.Logged = true, false, true, false
			it.Section = SectionHint
		case !on && it.Dismissed:
			if u := it.undo; u != nil {
				it.Section, it.Counted, it.Dim, it.Logged = u.Section, u.Counted, u.Dim, u.Log
			}
			it.Dismissed, it.undo = false, nil
		}
	}
}

// dismissScope: a dismissal holds in its Game Config only.
func dismissScope(a *app.App) string {
	if e, err := a.Store.CurrentEnv(); err == nil && e != nil {
		return e.ID
	}
	return ""
}

// dismissKey is what a dismissal is kept by: the item's code (not Kind, which only BuildNeeds
// sets: a partial rebuild must give the same key), Mods, status, DismissKey and its actions'
// references and commands (not a process's tokens), in no language, so new words (a memory figure, another
// interface language) do not bring it back, and a change of what it is about does.
func dismissKey(scope string, it *Need) string {
	type act struct {
		Kind, Rule, Problem, Cluster, GameVersion string
		Refs, Argv                                []string
		Version                                   int
		QID                                       int64
		Options                                   [][]string
	}
	k := struct {
		Scope, Code, Phase, Target, Extra string
		Status, Group                     int
		Mods                              []string
		Acts                              []act
	}{Scope: scope, Code: it.code, Phase: it.Phase, Target: it.Target, Extra: it.DismissKey, Status: it.Status, Group: it.Group}
	k.Mods = slices.Sorted(slices.Values(it.Mods))
	for _, x := range it.Actions {
		if settles(x) {
			continue
		}
		y := act{Kind: x.Kind, Rule: x.Rule, Problem: x.Problem, Cluster: x.Cluster, GameVersion: x.GameVersion, Refs: x.Refs, Argv: x.Argv, Version: x.Version, QID: x.QID}
		if x.Kind == ActRepairLinks {
			y.Refs = nil // a token of this process (RememberLinkRepair); DismissKey names the links
		}
		for _, o := range x.Options {
			y.Options = append(y.Options, o.Refs)
		}
		k.Acts = append(k.Acts, y)
	}
	b, _ := json.Marshal(k)
	h := sha256.Sum256(b)
	return fmt.Sprintf("need:%x", h[:8])
}

// settles: an action that already lets the player stop the item.
func settles(a Action) bool {
	switch a.Kind {
	case ActIgnore, ActIgnoreRule, ActVersionMute, ActDismissConflict, ActKeepOutside, ActAnswer, ActDismiss, ActUndismiss, ActForgetRefused:
		return true
	}
	return false
}

// problemRefs are the item's problems that can still be ignored, each once.
func problemRefs(it *Need) []string {
	var out []string
	for _, p := range it.linkProblems {
		if p != nil && p.Ref != "" && !p.Ignored && !slices.Contains(out, p.Ref) {
			out = append(out, p.Ref)
		}
	}
	return out
}

// freeKey is the first of keys no action of acts uses.
func freeKey(acts []Action, keys ...string) string {
	for _, k := range keys {
		if !slices.ContainsFunc(acts, func(a Action) bool { return a.Key == k }) {
			return k
		}
	}
	return ""
}

// withID gives an action added after identifyNeed its ID the same way.
func withID(a Action) Action {
	a.ID = ""
	b, _ := json.Marshal(a)
	h := sha256.Sum256(b)
	a.ID = fmt.Sprintf("action:%x", h[:8])
	return a
}
