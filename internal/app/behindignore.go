package app

import (
	"encoding/json"
	"fmt"
	"slices"
	"time"
)

// behindIgnoredKey holds the copies whose "N updates behind" the player ignored (GitHub #80,
// respect the player's will: every reminder offers ignore), a JSON list oldest first. An ignore holds up
// to the newest Workshop update known when it was made: a newer update shows the mark again,
// with the whole count. Settings › ignored warnings lists and restores them (16 §2.14).
const behindIgnoredKey = "behind.ignored"

// BehindIgnore is one ignored mark.
type BehindIgnore struct {
	ID         string    `json:"id"`  // the copy (Instance ID)
	WorkshopID string    `json:"wid"` // the Workshop item it follows
	UpTo       int64     `json:"up_to"`
	Mod        string    `json:"mod,omitempty"` // the copy's name then
	At         time.Time `json:"at"`
}

// IgnoredBehind is a kind of IgnoredEntry: a copy's "N updates behind" ignored until the
// next Workshop update. Its ID is b:<Instance ID>.
const IgnoredBehind = "behind"

func (a *App) behindIgnores() []BehindIgnore {
	var out []BehindIgnore
	json.Unmarshal([]byte(a.Store.Meta(behindIgnoredKey)), &out)
	return out
}

func (a *App) setBehindIgnores(list []BehindIgnore) error {
	if len(list) > maxDismissed {
		list = list[len(list)-maxDismissed:]
	}
	if len(list) == 0 {
		return a.Store.SetMeta(behindIgnoredKey, "")
	}
	b, err := json.Marshal(list)
	if err != nil {
		return err
	}
	return a.Store.SetMeta(behindIgnoredKey, string(b))
}

// behindIgnoredUpTo is the newest update copy id's ignore holds (0: not ignored).
func behindIgnoredUpTo(list []BehindIgnore, id, wid string) int64 {
	for _, g := range list {
		if g.ID == id && g.WorkshopID == wid {
			return g.UpTo
		}
	}
	return 0
}

// newestNote is the newest Workshop update the cache knows (0: none).
func (c *workshopNotesCache) newestNote() int64 {
	if c == nil || len(c.Entries) == 0 {
		return 0
	}
	return c.Entries[0].Time
}

// IgnoreBehind stops copy id's "N updates behind" until the Workshop has an update newer than
// the newest one known now (undo: shows it again). It reads no page.
func (a *App) IgnoreBehind(id string, undo bool) error {
	list := slices.DeleteFunc(a.behindIgnores(), func(g BehindIgnore) bool { return g.ID == id })
	if undo {
		return a.setBehindIgnores(list)
	}
	ix, err := a.Index()
	if err != nil {
		return err
	}
	m := ix.ByID[id]
	if m == nil {
		return fmt.Errorf("no such mod: %s", id)
	}
	wid, since := a.copyWorkshopTime(ix, m)
	if wid == "" || since == 0 {
		return fmt.Errorf("%s: its Workshop version is not known", ix.Ref(id))
	}
	upTo := since
	var c workshopNotesCache
	if a.readNotesCache("ws-"+wid, &c) && c.ID == wid && c.newestNote() > upTo {
		upTo = c.newestNote()
	}
	return a.setBehindIgnores(append(list, BehindIgnore{ID: id, WorkshopID: wid, UpTo: upTo, Mod: m.Name, At: a.Now().UTC()}))
}

// ignoredBehindEntries are the ignores still holding (no newer update cached), for Ignored.
func (a *App) ignoredBehindEntries() []IgnoredEntry {
	var out []IgnoredEntry
	for _, g := range a.behindIgnores() {
		var c workshopNotesCache
		if a.readNotesCache("ws-"+g.WorkshopID, &c) && c.ID == g.WorkshopID && c.newestNote() > g.UpTo {
			continue // over: a newer update shows the mark again
		}
		out = append(out, IgnoredEntry{ID: "b:" + g.ID, Kind: IgnoredBehind, Mod: g.Mod, Key: "workshop " + g.WorkshopID,
			What: "Updates behind, until the next Workshop update", At: g.At})
	}
	return out
}
