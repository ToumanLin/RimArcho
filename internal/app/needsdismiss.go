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
	Env  string    `json:"env,omitempty"` // the Game Config it was dismissed in (the ID is scoped by it)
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
// again (!on). It reports how many of ids it changed: an ID not dismissed is not shown again.
func (a *App) SetNeedsDismissed(ids []string, text string, on bool) (int, error) {
	env := ""
	if e, err := a.Store.CurrentEnv(); err == nil && e != nil {
		env = e.ID
	}
	n := 0
	err := a.Store.UpdateMeta(needsDismissedKey, func(old string) (string, error) {
		var list, cur []DismissedNeed
		json.Unmarshal([]byte(old), &list)
		n = 0
		for _, d := range list {
			if slices.Contains(ids, d.ID) {
				if !on {
					n++
				}
				continue
			}
			cur = append(cur, d)
		}
		if on {
			for _, id := range ids {
				cur = append(cur, DismissedNeed{ID: id, Text: text, Env: env, At: a.Now().UTC()})
			}
			n = len(ids)
		}
		if len(cur) > maxDismissed {
			cur = cur[len(cur)-maxDismissed:]
		}
		b, err := json.Marshal(cur)
		return string(b), err
	})
	return n, err
}
