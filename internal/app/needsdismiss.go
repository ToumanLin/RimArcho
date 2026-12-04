package app

import (
	"encoding/json"
	"slices"
	"time"
)

// needsDismissedKey holds the Can it run items the player dismissed (16 §2.4 "Ignore and
// dismiss"), a JSON list oldest first. An item's ID changes with the item (its kind, its Mods,
// its text and so its count), so a changed item shows again. Text and the time say what it was
// in Settings › ignored warnings (16 §2.14).
const needsDismissedKey = "needs.dismissed"

// maxDismissed is how many dismissals are kept; the oldest go first.
const maxDismissed = 500

// DismissedNeed is one dismissed Can it run item.
type DismissedNeed struct {
	ID   string    `json:"id"`
	Text string    `json:"text,omitempty"`
	At   time.Time `json:"at"`
}

// DismissedList is every dismissed item, oldest first.
func (a *App) DismissedList() []DismissedNeed {
	var out []DismissedNeed
	json.Unmarshal([]byte(a.Store.Meta(needsDismissedKey)), &out)
	return out
}

// DismissedNeeds are the dismissed Can it run items' IDs.
func (a *App) DismissedNeeds() map[string]bool {
	out := map[string]bool{}
	for _, d := range a.DismissedList() {
		out[d.ID] = true
	}
	return out
}

// SetNeedsDismissed dismisses these items (on, text says what they were) or shows them
// again (!on).
func (a *App) SetNeedsDismissed(ids []string, text string, on bool) error {
	var cur []DismissedNeed
	for _, d := range a.DismissedList() {
		if !slices.Contains(ids, d.ID) {
			cur = append(cur, d)
		}
	}
	if on {
		for _, id := range ids {
			cur = append(cur, DismissedNeed{ID: id, Text: text, At: a.Now().UTC()})
		}
	}
	if len(cur) > maxDismissed {
		cur = cur[len(cur)-maxDismissed:]
	}
	b, err := json.Marshal(cur)
	if err != nil {
		return err
	}
	return a.Store.SetMeta(needsDismissedKey, string(b))
}
