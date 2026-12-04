package app

import (
	"slices"
	"strings"
)

// needsDismissedKey holds the Can it run items the player dismissed (16 §2.4 "Ignore and
// dismiss"): their item IDs, one per line, oldest first. An item's ID changes with the item
// (its kind, its Mods, its text and so its count), so a changed item shows again.
const needsDismissedKey = "needs.dismissed"

// maxDismissed is how many dismissals are kept; the oldest go first.
const maxDismissed = 500

// DismissedNeeds are the dismissed Can it run items' IDs.
func (a *App) DismissedNeeds() map[string]bool {
	out := map[string]bool{}
	for _, id := range strings.Split(a.Store.Meta(needsDismissedKey), "\n") {
		if id = strings.TrimSpace(id); id != "" {
			out[id] = true
		}
	}
	return out
}

// SetNeedsDismissed dismisses these items (on) or shows them again (!on).
func (a *App) SetNeedsDismissed(ids []string, on bool) error {
	var cur []string
	for _, id := range strings.Split(a.Store.Meta(needsDismissedKey), "\n") {
		if id = strings.TrimSpace(id); id != "" && !slices.Contains(ids, id) {
			cur = append(cur, id)
		}
	}
	if on {
		cur = append(cur, ids...)
	}
	if len(cur) > maxDismissed {
		cur = cur[len(cur)-maxDismissed:]
	}
	return a.Store.SetMeta(needsDismissedKey, strings.Join(cur, "\n"))
}
