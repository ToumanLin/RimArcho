package app

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/ToumanLin/RimArcho/internal/source"
	"github.com/ToumanLin/RimArcho/internal/store"
	"github.com/ToumanLin/RimArcho/internal/subscribe"
)

// Change notes (16 §2.9): what the author wrote about an update, read from the Workshop's
// change notes page, a GitHub or GitLab repository (releases, else the commits between two
// versions), or a changelog file shipped inside the Mod. Read on demand when an update is
// shown, through the Steam gate of each origin (11 §2.1), and cached per Mod; offline the
// cache answers, and without notes the windows keep the link to the source page.

// ChangeNote is one entry: an update on the Workshop, a release, a commit, a section of a
// changelog file.
type ChangeNote struct {
	Time  int64  `json:"time,omitempty"`  // Unix seconds; 0 when unknown (a file's section)
	Title string `json:"title,omitempty"` // a release's name, a section's heading
	Text  string `json:"text"`            // BBCode (16 §4.3 item 5); "" for a commit list's item
	URL   string `json:"url,omitempty"`
}

// ChangeNotes is what an update's notes say, and where they come from.
type ChangeNotes struct {
	// Source: "workshop", "github", "gitlab", "file", or "" when the Mod has none.
	Source  string       `json:"source,omitempty"`
	Kind    string       `json:"kind,omitempty"` // github / gitlab: "releases" or "commits"
	File    string       `json:"file,omitempty"` // file: its path inside the Mod
	Entries []ChangeNote `json:"entries,omitempty"`
	// Silent: updates in the range whose notes are Steam's placeholder (the uploader
	// wrote none); Older: entries in the range beyond the ones listed.
	Silent int `json:"silent,omitempty"`
	Older  int `json:"older,omitempty"`
	// Latest: the range is unknown, so the entries are the newest ones, not this update's.
	Latest bool `json:"latest,omitempty"`
	// Fetched: when the source was read (Unix seconds); 0 for a file.
	Fetched int64 `json:"fetched,omitempty"`
	// State: "" (read), "not cached" (fetch to read), "offline" (workshop.fetch off: the
	// cache only), or why the read failed (the cache, if any, is still shown).
	State string `json:"state,omitempty"`
	// Link: the page with the whole log, the windows' fallback.
	Link string `json:"link,omitempty"`
}

// NotesNotCached is ChangeNotes.State before the source was read; NotesNoRange a
// repository without releases whose update's commits are not known.
const (
	NotesNotCached = "not cached"
	NotesNoRange   = "no range"
)

// notesShown is the most entries one update shows; notesText the most characters of one.
const (
	notesShown = 10
	notesText  = 6000
)

// ChangeNotesOf returns the notes of the update of Instance id from snapshot before to
// after (a row of already updated); before and after 0 mean the update waiting for the
// player (installed → available). With fetch, a source not cached or out of date is read
// (unless workshop.fetch is off); without, only the cache and the Mod's files are read.
func (a *App) ChangeNotesOf(id string, before, after int64, fetch bool) (*ChangeNotes, error) {
	ix, err := a.Index()
	if err != nil {
		return nil, err
	}
	m := ix.ByID[id]
	if m == nil {
		return nil, fmt.Errorf("no such mod: %s", id)
	}
	pending := before == 0 && after == 0
	var lo, hi int64 // the range's times (Unix seconds); 0 = unknown / open
	if !pending {
		infos, _ := a.Store.SnapInfos([]int64{before, after})
		if x := infos[before]; x != nil {
			lo = x.ACFTimeUpdated
		}
		if y := infos[after]; y != nil {
			hi = y.ACFTimeUpdated
		}
	} else {
		lo = m.ACFTimeUpdated
	}
	var n *ChangeNotes
	r := a.SubscriptionOf(m)
	switch {
	case r != nil && r.Kind == "git":
		n = a.gitNotes(m, r, pending, after, fetch)
	case notesWorkshopID(m, r) != "":
		wid := notesWorkshopID(m, r)
		var known int64 // when the update waiting was found: a cache read before knows nothing of it
		if pending {
			if r != nil && r.Kind == "steamcmd" {
				if t, err := time.Parse(time.RFC3339, r.Installed); err == nil {
					lo = t.Unix()
				}
			}
			kind := LibWorkshop
			if m.Kind == source.SteamCMD || r != nil && r.Kind == "steamcmd" {
				kind = LibSteamCMD
			}
			c := a.SubscriptionSourceCheck(kind)
			if t := c.Latest[m.ID]; t > lo {
				hi = t // the remote copy's time: the range is closed
			}
			if !c.At.IsZero() {
				known = c.At.Unix()
			}
		}
		n = a.workshopNotes(wid, lo, hi, known, pending, fetch)
	}
	// A changelog file in the Mod says what the remote source did not. A remote source not
	// read yet has said nothing: it is read first (the window asks again with fetch).
	if (n == nil || len(n.Entries) == 0 && n.State != NotesNotCached) && !pending {
		if f := a.fileNotes(ix, m, before, after); f != nil {
			if n != nil {
				f.Link = n.Link
			}
			n = f
		}
	}
	if n == nil {
		n = &ChangeNotes{}
	}
	return n, nil
}

// notesWorkshopID is the Workshop item whose change notes are m's: a Workshop copy's, or a
// SteamCMD subscription's. Only digits: source.json's workshop_id goes into a file name
// and a URL.
func notesWorkshopID(m *store.Mod, r *subscribe.Record) string {
	if r != nil && r.Kind == "steamcmd" && isDigits(r.WorkshopID) {
		return r.WorkshopID
	}
	if (m.Kind.WorkshopLike() || r != nil && r.Kind == "steamcmd") && isDigits(m.WorkshopID()) {
		return m.WorkshopID()
	}
	return ""
}

// notesCachePath is a cache file of change notes: cache/changenotes/<name>.json.
func (a *App) notesCachePath(name string) string {
	return filepath.Join(a.cacheDir("changenotes"), name+".json")
}

func (a *App) readNotesCache(name string, v any) bool {
	b, err := os.ReadFile(a.notesCachePath(name))
	return err == nil && json.Unmarshal(b, v) == nil
}

func (a *App) storeNotesCache(name string, v any) {
	if a.Home == "" {
		return
	}
	b, err := json.Marshal(v)
	if err != nil {
		return
	}
	path := a.notesCachePath(name)
	if os.MkdirAll(filepath.Dir(path), 0o755) != nil {
		return
	}
	f, err := os.CreateTemp(filepath.Dir(path), ".notes-*.tmp") // one per writer: reads run in parallel
	if err != nil {
		return
	}
	_, err = f.Write(b)
	if cerr := f.Close(); err != nil || cerr != nil || os.Rename(f.Name(), path) != nil {
		os.Remove(f.Name())
	}
}

// cacheName makes s safe as a file name (a repository's path, a commit range): letters,
// digits, '-' and '.' stay; '_' and every other byte become _xx (hex), so that two names
// never meet ("group_x/proj" and "group/x_proj").
func cacheName(s string) string {
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case c >= 'a' && c <= 'z', c >= 'A' && c <= 'Z', c >= '0' && c <= '9', c == '-', c == '.':
			b.WriteByte(c)
		default:
			fmt.Fprintf(&b, "_%02x", c)
		}
	}
	return b.String()
}

// clip shortens a note's text to notesText characters, at a line's end when one is near.
func clip(s string) string {
	s = strings.TrimSpace(s)
	if len(s) <= notesText {
		return s
	}
	cut := strings.LastIndexByte(s[:notesText], '\n')
	if cut < notesText/2 {
		cut = notesText
		for cut > 0 && s[cut]&0xC0 == 0x80 { // not inside a UTF-8 character
			cut--
		}
	}
	return strings.TrimSpace(s[:cut]) + " …"
}

// LastUpdate is the snapshots of Instance id's newest update.
func (a *App) LastUpdate(id string) (before, after int64, ok bool) { return a.Store.LastUpdate(id) }

// NotesPrefetch is how many updates PrefetchChangeNotes reads at most.
const NotesPrefetch = 5

// notesPrefetching: one prefetch at a time per RimArcho home in the process, whoever starts
// it (home → struct{}).
var notesPrefetching sync.Map

// PrefetchChangeNotes reads, in the background after a scan or a Git check, the notes of
// the newest n updates and of up to n Git updates waiting (16 §2.9), so that the Updates page
// has them offline. A source already cached is not asked again; the reads go through the
// origins' gates, skip a Mod whose source failed and stop when an origin limits requests.
// One runs at a time for a home: a call while another runs reads nothing. It returns how many were read.
func (a *App) PrefetchChangeNotes(n int) int {
	if !a.WorkshopFetch() || n <= 0 {
		return 0
	}
	if _, busy := notesPrefetching.LoadOrStore(a.Home, struct{}{}); busy {
		return 0
	}
	defer notesPrefetching.Delete(a.Home)
	read := 0
	try := func(id string, before, after int64) bool {
		x, err := a.ChangeNotesOf(id, before, after, true)
		if err != nil {
			return true
		}
		read++
		return !strings.Contains(x.State, "limiting")
	}
	us, _ := a.Store.RecentUpdates(n)
	for _, u := range us {
		if !try(u.InstanceID, u.Before, u.After) {
			return read
		}
	}
	ix, err := a.Index()
	if err != nil {
		return read
	}
	waiting := 0
	for _, m := range ix.Mods {
		if waiting >= n {
			break
		}
		if r := a.SubscriptionOf(m); r != nil && r.Kind == "git" && r.HasUpdate() {
			waiting++
			if !try(m.ID, 0, 0) {
				break
			}
		}
	}
	return read
}
