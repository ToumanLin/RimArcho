package app

import (
	"encoding/json"
	"slices"
	"time"

	"github.com/ToumanLin/RimArcho/internal/l10ndata"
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
	ID   string `json:"id"`
	Text string `json:"text,omitempty"` // as shown, in the language it was hidden in
	// Format and Args: the English format Text was made from (kept from when the item was
	// built, else l10ndata.WordingOf), so the item is said in the current language; empty
	// when none was found (Text is kept).
	Format string    `json:"format,omitempty"`
	Args   []string  `json:"args,omitempty"`
	Keys   []int     `json:"keys,omitempty"` // the Args that are interface texts (Wording.Keys)
	Env    string    `json:"env,omitempty"`  // the Game Config it was dismissed in (the ID is scoped by it)
	At     time.Time `json:"at"`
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

// Wording is what a hidden item said: its English format and arguments, else empty.
func (d DismissedNeed) Wording() (l10ndata.Wording, bool) {
	if d.Format != "" {
		return l10ndata.Wording{Format: d.Format, Args: d.Args, Keys: d.Keys}, true
	}
	// hidden before 1.1.10: only the text, in a language not recorded
	return l10ndata.WordingIn(l10ndata.LanguageCodes()[1:], d.Text)
}

// SetNeedsDismissed dismisses these items (on, text says what they were, in the interface
// language lang) or shows them again (!on). said, when given, is the wording text was made
// from (its English key and arguments, kept when the item was built); without it the
// wording is found from text. It reports how many of ids it changed: an ID not dismissed is
// not shown again.
func (a *App) SetNeedsDismissed(ids []string, text, lang string, on bool, said ...l10ndata.Wording) (int, error) {
	w, _ := l10ndata.WordingOf(lang, text)
	if len(said) > 0 && said[0].Format != "" {
		w = said[0]
	}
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
				cur = append(cur, DismissedNeed{ID: id, Text: text, Format: w.Format, Args: w.Args, Keys: w.Keys, Env: env, At: a.Now().UTC()})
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
