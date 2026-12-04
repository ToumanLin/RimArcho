package view

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"slices"
)

// offerChoice gives a warning or error of Can it run a way to stop it (16 §2.4 "Ignore and
// dismiss": the player's will is respected, whatever the last run showed): an item that rests
// on problems gets I, which ignores all of them until their Mod changes (05 §4.2), unless it
// already has its own ignore or settles itself (an answer, keep the outside change); any other
// item gets I, which dismisses it until it changes. The run's errors (StatusLog) are the game
// log's and get neither.
func offerChoice(it *Need) {
	if it.Status != StatusErr && it.Status != StatusWarn || it.Into != "" || slices.ContainsFunc(it.Actions, settles) {
		return
	}
	if refs := problemRefs(it); len(refs) > 0 {
		it.Actions = append(it.Actions, withID(Action{Kind: ActIgnore, Key: freeKey(it.Actions, "I", "i"),
			Label: T("do not warn about this again"), Refs: refs, Problem: refs[0], Done: T("ignored until the mod changes")}))
		return
	}
	if it.ID == "" {
		identifyNeed(it)
	}
	what := it.Title // what Settings › ignored warnings says it was (16 §2.14)
	if what == "" {
		what = it.Text
	}
	it.Actions = append(it.Actions, withID(Action{Kind: ActDismiss, Key: freeKey(it.Actions, "I", "i"),
		Label: T("hide it until it changes"), Refs: []string{it.ID}, Title: what, Done: T("hidden until it changes")}))
}

// playersChoice offers the choice to the items made after the first pass (promoteLogged's),
// then moves the dismissed items under worth knowing, uncounted, with "show it again".
func playersChoice(items []Need, dismissed map[string]bool) {
	for i := range items {
		it := &items[i]
		offerChoice(it)
		if !dismissed[it.ID] || it.Status != StatusErr && it.Status != StatusWarn {
			continue
		}
		for j, a := range it.Actions {
			if a.Kind == ActDismiss {
				it.Actions[j] = withID(Action{Kind: ActUndismiss, Key: a.Key, Label: T("show it again"), Refs: a.Refs, Done: T("shown again")})
			}
		}
		it.Dismissed, it.Counted, it.Dim, it.Logged = true, false, true, false
		it.Section = SectionHint
	}
}

// settles: an action that already lets the player stop the item.
func settles(a Action) bool {
	switch a.Kind {
	case ActIgnore, ActIgnoreRule, ActVersionMute, ActDismissConflict, ActKeepOutside, ActAnswer, ActDismiss, ActUndismiss:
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
