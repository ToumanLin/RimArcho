package app

import (
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/ToumanLin/RimArcho/internal/identity"
	"github.com/ToumanLin/RimArcho/internal/scan"
	"github.com/ToumanLin/RimArcho/internal/source"
	"github.com/ToumanLin/RimArcho/internal/store"
)

// Updates behind (GitHub #80, #81-1): how many Workshop updates a copy misses, counted on the
// Workshop's change notes page (changenotes_workshop.go) as the entries newer than the
// copy's own Workshop time. Each entry's <p id> is exactly the time_updated the upload gave
// the item, so the count needs the copy's time_updated, never a time near it:
//   - a subscribed copy (Workshop client, SteamCMD): its ACF time_updated; a SteamCMD
//     download without one, the time it was installed (the item's newest version then);
//   - a local copy RimArcho made (pin, copy to Mods/, sync update): the time_updated of the
//     snapshot its origin marker names (origin_instance + origin_snapshot), followed through
//     a copy of a copy. The copy's own date (copied_at) and its files' dates are not used:
//     a copy made from a copy that was itself behind would count too few, and Steam, the
//     copy and the player's edits all move file dates.
// A copy whose time cannot be found that way (a folder copied by hand, a snapshot no longer
// kept) is unknown: it shows no mark, as a count not read yet does. 0 is not behind.

// BehindPages: more updates than the pages read (workshopNotesPages × 10) are "30+".
const BehindPages = workshopNotesPages

// Behind is a copy's count of Workshop updates it misses.
type Behind struct {
	WorkshopID string
	Since      int64 // the copy's own Workshop time (Unix seconds)
	N          int   // change-note entries newer than Since
	More       bool  // older entries beyond the pages read are newer still: "30+"
	// Known: the cache reaches back to Since, so N is the count (false: no mark).
	Known bool
	// Stale: the cache is out of date or does not reach back far enough; a read with fetch
	// would read the page again.
	Stale bool
	// Sync: how sync update brings the copy up to date: "steam" (the Steam client
	// downloads it), "steamcmd" (SteamCMD downloads it), "local" (back the copy up, then
	// replace it with the installed Workshop copy), "" (nothing here can).
	Sync string
	// State: why the page could not be read (the count, if any, is the cache's).
	State string
	// Ignored: the player ignored the mark and no newer update came since (behindignore.go).
	Ignored bool
}

// Behind sync kinds.
const (
	SyncSteam    = "steam"
	SyncSteamCMD = "steamcmd"
	SyncLocal    = "local"
)

// Shown: the copy is behind, its count is known and the player did not ignore it.
func (b *Behind) Shown() bool { return b != nil && b.Known && !b.Ignored && (b.N > 0 || b.More) }

// copyWorkshopTime is the Workshop item a copy follows and the copy's own time on it (0:
// unknown).
func (a *App) copyWorkshopTime(ix *Index, m *store.Mod) (wid string, since int64) {
	if m == nil || m.Status != identity.Live {
		return "", 0
	}
	r := a.SubscriptionOf(m)
	if wid = notesWorkshopID(m, r); wid != "" {
		since = m.ACFTimeUpdated
		if since == 0 && r != nil && r.Kind == "steamcmd" {
			if t, err := time.Parse(time.RFC3339, r.Installed); err == nil {
				since = t.Unix()
			}
		}
		return wid, since
	}
	if m.Origin == "" || !m.Kind.Managed() {
		return "", 0
	}
	origin := m.Origin
	for range 4 { // a copy of a copy of a copy…
		var og scan.Origin
		if json.Unmarshal([]byte(origin), &og) != nil || og.InstanceID == "" || og.InstanceID == m.ID {
			return "", 0
		}
		if wid == "" && isDigits(og.WorkshopID) {
			wid = og.WorkshopID
		}
		hash, err := hex.DecodeString(og.SnapshotHash)
		if err != nil || len(hash) == 0 {
			return "", 0
		}
		t, next, ok := a.Store.SnapshotWorkshopTime(og.InstanceID, hash)
		if !ok {
			return "", 0
		}
		if t > 0 {
			if wid == "" {
				if up := ix.ByID[og.InstanceID]; up != nil && isDigits(up.WorkshopID()) {
					wid = up.WorkshopID()
				}
			}
			if wid == "" {
				return "", 0
			}
			return wid, t
		}
		if next == "" {
			return "", 0
		}
		origin = next
	}
	return "", 0
}

// behindSync is how sync update brings m up to date (Behind.Sync).
func (a *App) behindSync(ix *Index, m *store.Mod, since int64) string {
	switch r := a.SubscriptionOf(m); {
	case m.Kind == source.Workshop:
		return SyncSteam
	case m.Kind == source.SteamCMD || r != nil && r.Kind == "steamcmd":
		return SyncSteamCMD
	}
	up := ix.WorkshopUpdateSource(m)
	if up == nil {
		return ""
	}
	if _, t := a.copyWorkshopTime(ix, up); t <= since {
		return "" // the installed Workshop copy is no newer: it needs its own update first
	}
	return SyncLocal
}

// behindIn counts the cache's entries newer than since; deep: the cache reaches back to
// since (or holds every entry there is, or the pages BehindOf reads).
func (c *workshopNotesCache) behindIn(since int64) (n int, more, deep bool) {
	for _, e := range c.Entries {
		if e.Time > since {
			n++
		}
	}
	if len(c.Entries) == 0 {
		return 0, false, true
	}
	last := c.Entries[len(c.Entries)-1].Time
	deep = !c.More || last <= since || c.Pages >= workshopNotesPages
	return n, c.More && last > since, deep
}

// BehindOf is Instance id's count of Workshop updates it misses (nil: not a copy of a
// Workshop item, or its time is unknown). Without fetch only the cache is read; with
// fetch a cache that is missing, out of date or not deep enough is read again (unless
// workshop.fetch is off or a read failed lately).
func (a *App) BehindOf(id string, fetch bool) (*Behind, error) {
	ix, err := a.Index()
	if err != nil {
		return nil, err
	}
	m := ix.ByID[id]
	if m == nil {
		return nil, fmt.Errorf("no such mod: %s", id)
	}
	return a.behindOf(ix, m, nil, a.behindIgnores(), fetch), nil
}

// behindOf: caches, when given, holds the Workshop note caches already read (a library
// build reads each once), keyed by Workshop ID; a missing key is read from disk. ignored
// are the player's ignores (behindIgnores).
func (a *App) behindOf(ix *Index, m *store.Mod, caches map[string]*workshopNotesCache, ignored []BehindIgnore, fetch bool) *Behind {
	wid, since := a.copyWorkshopTime(ix, m)
	if wid == "" || since == 0 {
		return nil
	}
	b := &Behind{WorkshopID: wid, Since: since}
	c, cached := caches[wid]
	if !cached {
		var x workshopNotesCache
		if a.readNotesCache("ws-"+wid, &x) && x.ID == wid {
			c = &x
		}
		if caches != nil {
			caches[wid] = c
		}
	}
	now := a.Now()
	fresh := func() bool {
		if c == nil || c.Fetched == 0 || c.Failed != "" || now.Sub(time.Unix(c.Fetched, 0)) >= notesStale {
			return false
		}
		_, _, deep := c.behindIn(since)
		if !deep {
			return false
		}
		// the update check found a newer upload than the page read holds
		if m.Kind.WorkshopLike() {
			kind := LibWorkshop
			if m.Kind == source.SteamCMD {
				kind = LibSteamCMD
			}
			if t := a.SubscriptionSourceCheck(kind).Latest[m.ID]; t > since && c.Fetched < t && (len(c.Entries) == 0 || c.Entries[0].Time < t) {
				return false
			}
		}
		return true
	}
	if !fresh() {
		b.Stale = true
		failedLately := c != nil && c.Failed != "" && now.Sub(time.Unix(c.Fetched, 0)) < notesFailedFor
		switch {
		case !fetch:
		case !a.WorkshopFetch():
			b.State = "offline"
		case failedLately:
			b.State = c.Failed
		default:
			nc, err := a.fetchWorkshopNotes(wid, since)
			if err != nil {
				b.State = err.Error()
				var pe *pageError
				if !isSteamBusy(err) && (!errors.As(err, &pe) || pe.keep) {
					keep := workshopNotesCache{ID: wid}
					if c != nil {
						keep = *c
					}
					keep.Failed, keep.Fetched = err.Error(), now.Unix()
					a.storeNotesCache("ws-"+wid, &keep) // its entries stay
				}
			} else {
				c = nc
				a.storeNotesCache("ws-"+wid, c)
				b.Stale = false
				if caches != nil {
					caches[wid] = c
				}
			}
		}
	}
	if c != nil && (c.Fetched != 0 || len(c.Entries) > 0) {
		n, more, deep := c.behindIn(since)
		b.N, b.More, b.Known = n, more, deep
		if up := behindIgnoredUpTo(ignored, m.ID, wid); up > 0 && c.newestNote() <= up {
			b.Ignored = true
		}
	}
	b.Sync = a.behindSync(ix, m, since)
	return b
}

// libraryBehind fills each library copy's Behind from the Workshop note caches only
// (cache/changenotes/ws-<id>.json): no page is read, and only the copies of an item with a
// cache file cost more than a map lookup (one directory read in all).
func (a *App) libraryBehind(ix *Index, insts []*LibInstance) {
	if a.Home == "" {
		return
	}
	ents, err := os.ReadDir(a.cacheDir("changenotes"))
	if err != nil {
		return
	}
	have := map[string]bool{}
	for _, e := range ents {
		if n := e.Name(); strings.HasPrefix(n, "ws-") && strings.HasSuffix(n, ".json") {
			have[strings.TrimSuffix(strings.TrimPrefix(n, "ws-"), ".json")] = true
		}
	}
	if len(have) == 0 {
		return
	}
	caches := map[string]*workshopNotesCache{}
	ignored := a.behindIgnores()
	for _, i := range insts {
		m := i.Mod
		if m == nil || m.Status != identity.Live {
			continue
		}
		if wid := m.WorkshopID(); wid != "" && !have[wid] && m.Origin == "" {
			continue // the cheap no: a copy with no origin follows its own Workshop ID
		}
		if b := a.behindOf(ix, m, caches, ignored, false); b.Shown() {
			i.Behind = b
		}
	}
}

// BehindPrefetch reads, after an update check, the counts of up to n copies the check found
// an upload newer than (16 §2.9): only those, never every Mod. It returns how many were read.
func (a *App) BehindPrefetch(n int) int {
	if !a.WorkshopFetch() || n <= 0 {
		return 0
	}
	ix, err := a.Index()
	if err != nil {
		return 0
	}
	checks := map[source.Kind]SourceCheck{source.Workshop: a.SubscriptionSourceCheck(LibWorkshop), source.SteamCMD: a.SubscriptionSourceCheck(LibSteamCMD)}
	paused, err := a.Store.MetaWithPrefix(pausePrefix)
	if err != nil {
		return 0
	}
	read := 0
	for _, m := range ix.Mods {
		if read >= n {
			break
		}
		c, ok := checks[m.Kind]
		if !ok || m.Status != identity.Live || c.Current(m) || paused[pausePrefix+m.ID] != "" {
			continue
		}
		if _, since := a.copyWorkshopTime(ix, m); since == 0 || c.Latest[m.ID] <= since {
			continue
		}
		b := a.behindOf(ix, m, nil, nil, true)
		read++
		if b != nil && strings.Contains(b.State, "limiting") {
			break
		}
	}
	return read
}

// BehindNotes are the change notes of the updates Instance id misses (View change notes):
// the Workshop entries newer than the copy's own time, as the notes of an update waiting.
func (a *App) BehindNotes(id string, fetch bool) (*ChangeNotes, error) {
	ix, err := a.Index()
	if err != nil {
		return nil, err
	}
	m := ix.ByID[id]
	if m == nil {
		return nil, fmt.Errorf("no such mod: %s", id)
	}
	wid, since := a.copyWorkshopTime(ix, m)
	if wid == "" || since == 0 {
		return &ChangeNotes{}, nil
	}
	return a.workshopNotes(wid, since, 0, 0, true, fetch), nil
}

// SyncUpdateResult is what SyncUpdate did.
type SyncUpdateResult struct {
	Sync string // Behind.Sync
	// Backup: local, the copy of the old version made first (the copy switch goes back to it).
	Backup *PinResult
	Update *WorkshopCopyUpdate // local
	Sub    *SubscribeOp        // steamcmd
}

// SyncUpdate brings copy ref up to the Workshop's version (GitHub #80): a Workshop client
// copy through the Steam client (steam-worker), a SteamCMD copy through SteamCMD, a local
// copy taken from the Workshop by backing it up (a copy of the old version beside it, the
// current list keeps the copy it uses) and then replacing its files with the installed
// Workshop copy's, so the copy switch can go back. The local replacement never runs when
// the backup failed.
func (a *App) SyncUpdate(ref string, dryRun bool) (*SyncUpdateResult, error) {
	ix, err := a.Index()
	if err != nil {
		return nil, err
	}
	m, err := ix.ResolveOne(ref)
	if err != nil {
		return nil, err
	}
	_, since := a.copyWorkshopTime(ix, m)
	if since == 0 {
		return nil, fmt.Errorf("%s: its Workshop version is not known", ix.Ref(m.ID))
	}
	res := &SyncUpdateResult{Sync: a.behindSync(ix, m, since)}
	switch res.Sync {
	case SyncSteam:
		return res, a.UpdateWorkshopClients([]string{ix.Ref(m.ID)}, dryRun)
	case SyncSteamCMD:
		res.Sub, err = a.UpdateSubscriptions([]string{ix.Ref(m.ID)}, dryRun)
		return res, err
	case SyncLocal:
	default:
		if ix.WorkshopUpdateSource(m) == nil {
			return nil, fmt.Errorf("%s: no installed Workshop or SteamCMD copy to update this local copy from", ix.Ref(m.ID))
		}
		return nil, fmt.Errorf("%s: the installed Workshop copy is no newer; update it first", ix.Ref(m.ID))
	}
	id := m.ID
	keep := false
	if res.Backup, err = a.PinWith(ix.Ref(id), PinOpts{DryRun: dryRun, Swap: &keep}); err != nil {
		return res, fmt.Errorf("backup before sync update: %w", err)
	}
	if !dryRun && res.Backup.CopyMod == nil {
		return res, errors.New("backup before sync update: the scan did not find the backup")
	}
	ix, err = a.Index()
	if err != nil {
		return res, err
	}
	if ix.ByID[id] == nil {
		return res, fmt.Errorf("%s is gone after the backup", ref)
	}
	res.Update, err = a.UpdateToWorkshop(ix.Ref(id), dryRun)
	return res, err
}
