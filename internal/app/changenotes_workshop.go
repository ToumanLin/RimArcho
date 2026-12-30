package app

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"golang.org/x/net/html"
)

// The Workshop's change notes page (steamcommunity.com/sharedfiles/filedetails/changelog/<id>)
// lists ten updates a page, newest first. Each is a div.changeLogCtn whose <p id> is the
// update's time_updated in Unix seconds, which places it exactly between two copies' ACF
// times; its HTML turns back into BBCode as the description page's does (describelang.go).
// The notes are the author's, in one language: there is nothing to translate.

// workshopNotesCache is cache/changenotes/ws-<id>.json: the entries read so far.
type workshopNotesCache struct {
	ID      string         `json:"id"`
	Entries []workshopNote `json:"entries"` // newest first
	Pages   int            `json:"pages"`   // pages read
	More    bool           `json:"more,omitempty"`
	Fetched int64          `json:"fetched"`
	Failed  string         `json:"failed,omitempty"`
}

type workshopNote struct {
	Time int64  `json:"t"`
	Text string `json:"text,omitempty"` // BBCode; "" for Steam's placeholder
}

// workshopNotesPages is the most pages one update reads (30 updates back).
const workshopNotesPages = 3

// notesStale: a cache read this long ago is read again when the range has no end (the
// update waiting, or an unknown time).
const notesStale = 6 * time.Hour

// notesRecheck: an update waits but the cache has no entry newer than the copy; it is read
// again once it is this old.
const notesRecheck = 15 * time.Minute

// notesFailedFor is how long a failed read is not tried again.
const notesFailedFor = time.Hour

// autoNote: the text Steam's uploader writes when the author wrote none.
func autoNote(s string) bool {
	s = strings.TrimSpace(s)
	return s == "" || strings.HasPrefix(s, "[Auto-generated text]") || strings.HasPrefix(s, "[noparse][[/noparse]Auto-generated text]")
}

func (a *App) workshopNotesURL(id string, page int) string {
	base := workshopPage
	if a.SteamAPI != "" {
		if u, err := url.Parse(a.SteamAPI); err == nil && u.Host != "" {
			base = steamOrigin(u)
		}
	}
	u := base + "/sharedfiles/filedetails/changelog/" + id
	if page > 1 {
		u += "?p=" + strconv.Itoa(page)
	}
	return u
}

var noteReads workshopReads[*workshopNotesCache]

// Behind counts and the changelog share a fill when they need the same depth.
func (a *App) readWorkshopNotes(id string, lo int64, old workshopNotesCache, background bool) (*workshopNotesCache, error) {
	key := id + "/" + strconv.FormatInt(lo, 10)
	parent := a.subscriptionContext()
	a = a.workshopReader()
	return noteReads.one(parent, a, key, background, func(ctx context.Context) (*workshopNotesCache, error) {
		got, err := a.fetchWorkshopNotes(ctx, id, lo)
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
			return nil, err
		}
		var pe *pageError
		if err == nil || !isSteamBusy(err) && (!errors.As(err, &pe) || pe.keep) {
			a.commitWorkshopNotesContext(ctx, id, old, got, err)
		}
		return got, err
	})
}

func (a *App) commitWorkshopNotes(id string, old workshopNotesCache, got *workshopNotesCache, err error) {
	a.commitWorkshopNotesContext(context.Background(), id, old, got, err)
}

// The lower bound belongs to the flight, not the file. If another depth
// filled the file meanwhile, a failure no longer applies to that snapshot.
// Same-second successes compete on newest update, then history coverage.
func (a *App) commitWorkshopNotesContext(ctx context.Context, id string, old workshopNotesCache, got *workshopNotesCache, err error) {
	a.commitWorkshopCache(func() {
		name := "ws-" + id
		var cur workshopNotesCache
		if !a.readNotesCache(name, &cur) || cur.ID != id {
			cur = workshopNotesCache{}
		}
		changed := cur.ID != old.ID || cur.Fetched != old.Fetched || cur.Failed != old.Failed ||
			cur.Pages != old.Pages || cur.More != old.More || !slices.Equal(cur.Entries, old.Entries)
		if err != nil {
			if changed {
				return
			}
			cur.ID, cur.Failed, cur.Fetched = id, err.Error(), a.Now().Unix()
			got = &cur
		} else if changed && cur.Failed == "" {
			if cur.newestNote() > got.newestNote() {
				return
			}
			if cur.newestNote() == got.newestNote() && (len(cur.Entries) > len(got.Entries) ||
				len(cur.Entries) == len(got.Entries) && cur.Fetched >= got.Fetched) {
				return
			}
		}
		// The flight can lose its last reader while waiting for the lock.
		if got != nil && ctx.Err() == nil {
			a.storeNotesCache(name, got)
		}
	})
}

// workshopNotes are item id's notes for the range (lo, hi]: hi 0 is open (the update
// waiting), lo 0 unknown (only the newest entry up to hi then). known is when the update
// waiting was found (0: unknown): a cache read before it does not hold its notes.
func (a *App) workshopNotes(id string, lo, hi, known int64, pending, fetch bool) *ChangeNotes {
	n := &ChangeNotes{Source: "workshop", Link: "https://steamcommunity.com/sharedfiles/filedetails/changelog/" + id}
	var c workshopNotesCache
	ok := a.readNotesCache("ws-"+id, &c) && c.ID == id
	now := a.Now()
	covered := func() bool { return ok && c.covers(lo, hi, known, pending, now) }
	failedLately := ok && c.Failed != "" && now.Sub(time.Unix(c.Fetched, 0)) < notesFailedFor
	switch {
	case covered():
	case !a.WorkshopFetch():
		n.State = "offline"
	case !fetch || failedLately:
		n.State = NotesNotCached
		if failedLately {
			n.State = c.Failed
		}
	default:
		// An update check can invalidate a readable pending range well
		// before notesStale. A newly installed snapshot still gets its
		// first read if the cached page predates that copy.
		background := ok && c.Fetched != 0 && (pending || hi <= c.Fetched || now.Sub(time.Unix(c.Fetched, 0)) >= notesStale)
		if background {
			background = slices.ContainsFunc(c.Entries, func(e workshopNote) bool {
				return e.Time > lo && (hi == 0 || e.Time <= hi) && e.Text != ""
			})
		}
		nc, err := a.readWorkshopNotes(id, lo, c, background)
		if err != nil {
			n.State = err.Error()
		} else if nc != nil {
			c, ok = *nc, true
		}
	}
	if !ok || c.Fetched == 0 {
		return n
	}
	if c.Failed == "" {
		n.Fetched = c.Fetched // a failed read says why, not when
	}
	in := func(t int64) bool { return t > lo && (hi == 0 || t <= hi) }
	if lo == 0 && !pending {
		in = func(t int64) bool { return hi == 0 || t <= hi }
		n.Latest = true
	}
	for _, e := range c.Entries {
		if !in(e.Time) {
			continue
		}
		switch {
		case e.Text == "":
			n.Silent++
		case len(n.Entries) >= notesShown:
			n.Older++
		default:
			n.Entries = append(n.Entries, ChangeNote{Time: e.Time, Text: e.Text})
		}
		if n.Latest {
			break // the newest one is all an unknown range shows
		}
	}
	return n
}

// covers: the cache holds the whole range (see workshopNotes).
func (c *workshopNotesCache) covers(lo, hi, known int64, pending bool, now time.Time) bool {
	if c.Failed != "" {
		return false
	}
	age := now.Sub(time.Unix(c.Fetched, 0))
	if hi == 0 || len(c.Entries) == 0 {
		if known != 0 && c.Fetched < known {
			return false // read before the update was found
		}
		if pending && known == 0 && (len(c.Entries) == 0 || c.Entries[0].Time <= lo) && age > notesRecheck {
			return false // an update waits, so the page has an entry newer than the copy
		}
		return age < notesStale
	}
	if c.Entries[0].Time < hi {
		if c.Fetched < hi {
			return false // the update is newer than the cache
		}
		// read after the copy's time but no entry that late: the author changed the
		// description or the preview (time_updated moves, no change note). A page read soon
		// after the upload may have been stale: read once more when that read is 6 hours
		// old; a read made 6 hours after the upload stands.
		if c.Fetched-hi < int64(notesStale/time.Second) && age > notesStale {
			return false
		}
	}
	return lo == 0 || !c.More || c.Pages >= workshopNotesPages || c.Entries[len(c.Entries)-1].Time <= lo
}

func (a *App) fetchWorkshopNotes(ctx context.Context, id string, lo int64) (*workshopNotesCache, error) {
	m := beginWorkshopRead(ctx, "notes")
	value, err := a.measuredWorkshopNotes(ctx, id, lo, m)
	m.single(a, value != nil && err == nil)
	return value, err
}

func (a *App) measuredWorkshopNotes(ctx context.Context, id string, lo int64, m *workshopMeter) (*workshopNotesCache, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	// Limit a detail preview as a whole, not separately for the page,
	// Steam and a reconnect. Deeper historical scans keep their own budget.
	if lo == 0 {
		var stop context.CancelFunc
		ctx, stop = context.WithTimeout(ctx, 18*time.Second)
		defer stop()
	}
	ws, err := revisionNumber(id)
	if err != nil {
		return nil, errors.New("invalid Workshop item")
	}
	type result struct {
		notes *workshopNotesCache
		tried bool
	}
	history := func(ctx context.Context, leg *workshopMeter) (result, error) {
		notes, tried, err := a.rscWorkshopNotes(ctx, id, ws, leg)
		if errors.Is(err, errSessionLost) && ctx.Err() == nil {
			// A dead parked pipe has produced no rows. Reconnect once now,
			// while the web request can still win, not after its timeout.
			notes, _, err = a.rscWorkshopNotes(ctx, id, ws, leg)
			tried = true
			if errors.Is(err, errSessionLost) {
				err = nil
			}
		}
		return result{notes, tried}, err
	}
	page := func(ctx context.Context, leg *workshopMeter) (result, error) {
		web, cancel := leg.pageContext(ctx)
		defer cancel()
		notes, err := a.webWorkshopNotes(web, id, lo, leg)
		if err != nil && web.Err() != nil {
			err = web.Err() // a local deadline is not a cacheable page refusal
		}
		return result{notes: notes}, err
	}
	resolve := func(r, w result, re, we error) (result, error) {
		if re != nil {
			return result{}, re
		}
		// Keep partial pages. Only retry a connector that was unavailable
		// before a failed page, never replay a started history stream.
		if we != nil && !r.tried && ctx.Err() == nil {
			m.fallback()
			if late, tried, err := a.rscWorkshopNotes(ctx, id, ws, m); late != nil || err != nil && !errors.Is(err, errSessionLost) {
				return result{late, tried}, err
			}
		}
		return w, we
	}
	m.preview = lo == 0
	got, err := hedgeWorkshop(ctx, a, m, history, page, func(v result) bool { return v.notes != nil }, resolve)
	return got.notes, err
}

// One anonymous history request covers three web pages. Older connectors
// omitted total (and sometimes notes); never cache their rows as complete.
func (a *App) rscWorkshopNotes(ctx context.Context, id string, ws uint64, m *workshopMeter) (*workshopNotesCache, bool, error) {
	out := &workshopNotesCache{ID: id, Fetched: a.Now().Unix()}
	job := warmJob{Op: "history", Items: []uint64{ws}}
	var started, done, ended, bad bool
	err := a.workshopRSC(ctx, job, func(e connectorEvent) {
		started = true
		if e.Stage == "login" && !done && e.Code == 0 {
			return
		}
		if bad || ended || e.ID != ws || e.Code != 0 {
			bad = true
			return
		}
		n := len(out.Entries)
		switch e.Stage {
		case "revision":
			if done || n >= historySize || e.Version == 0 || e.Version > 1<<32-1 || n > 0 && int64(e.Version) > out.Entries[n-1].Time {
				bad = true
				return
			}
			out.Entries = append(out.Entries, newWorkshopNote(int64(e.Version), e.Notes))
		case "history":
			bad = done || uint32(n) != min(e.Total, historySize)
			done = true
			out.More = e.Total > uint32(n)
			out.Pages = max(1, (n+9)/10)
		case "end":
			ended, bad = true, !done
		default:
			bad = true
		}
	})
	if !errors.Is(err, errNoPublicReader) {
		m.rsc()
	}
	if ctx.Err() != nil {
		return nil, started, ctx.Err()
	}
	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return nil, started, err
	}
	if !started && errors.Is(err, errSessionLost) {
		return nil, false, errSessionLost
	}
	if err != nil || bad || !done {
		return nil, started || err == nil, nil
	}
	return out, true, nil
}

// webWorkshopNotes reads pages until one reaches back to lo (or workshopNotesPages).
func (a *App) webWorkshopNotes(ctx context.Context, id string, lo int64, m *workshopMeter) (*workshopNotesCache, error) {
	out := &workshopNotesCache{ID: id, Fetched: a.Now().Unix()}
	for page := 1; page <= workshopNotesPages; page++ {
		es, more, err := a.fetchWorkshopNotesPage(ctx, id, page)
		if err != nil {
			if page > 1 {
				m.partial = true
				break // what the first pages said stands
			}
			return nil, err
		}
		left := historySize - len(out.Entries)
		out.Entries, out.Pages, out.More = append(out.Entries, es[:min(left, len(es))]...), page, more || len(es) > left
		if len(out.Entries) == historySize {
			out.Pages = workshopNotesPages
			break
		}
		if !more || len(es) == 0 || lo == 0 || es[len(es)-1].Time <= lo {
			break
		}
	}
	return out, nil
}

func (a *App) fetchWorkshopNotesPage(ctx context.Context, id string, page int) ([]workshopNote, bool, error) {
	req, err := http.NewRequestWithContext(ctx, "GET", a.workshopNotesURL(id, page), nil)
	if err != nil {
		return nil, false, err
	}
	req.Header.Set("User-Agent", UserAgent)
	resp, err := a.steamDo(req)
	if isSteamBusy(err) {
		return nil, false, err
	}
	if err != nil {
		return nil, false, fmt.Errorf("Steam unreachable: %v", shortErr(err))
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		limit := resp.StatusCode == http.StatusTooManyRequests || resp.StatusCode == http.StatusForbidden || resp.StatusCode >= 500
		return nil, false, &pageError{fmt.Errorf("Steam answered %s", resp.Status), !limit}
	}
	return parseWorkshopNotes(io.LimitReader(resp.Body, 8<<20), id, page)
}

var errNoChangeNotes = errors.New("the Workshop page has no change notes")

// parseWorkshopNotes reads one change notes page: its entries, newest first, and whether
// a next page exists.
func parseWorkshopNotes(r io.Reader, id string, page int) ([]workshopNote, bool, error) {
	doc, err := html.Parse(r)
	if err != nil {
		return nil, false, fmt.Errorf("unexpected answer from Steam: %v", err)
	}
	var out []workshopNote
	more, found := false, false
	next := "/changelog/" + id + "?p=" + strconv.Itoa(page+1)
	var walk func(n *html.Node)
	walk = func(n *html.Node) {
		if n.Type == html.ElementNode {
			switch {
			case n.Data == "div" && hasClass(n, "changeLogCtn"):
				found = true
				if e, ok := changeLogEntry(n); ok {
					out = append(out, e)
				}
				return
			case n.Data == "div" && hasClass(n, "workshopBrowsePaging"):
				found = true
			case n.Data == "a" && strings.Contains(htmlAttr(n, "href"), next):
				more = true
			}
		}
		for ch := n.FirstChild; ch != nil; ch = ch.NextSibling {
			walk(ch)
		}
	}
	walk(doc)
	if !found {
		return nil, false, &pageError{errNoChangeNotes, true}
	}
	return out, more, nil
}

// changeLogEntry is one div.changeLogCtn: the <p> whose id is the update's time.
func changeLogEntry(box *html.Node) (workshopNote, bool) {
	var p *html.Node
	var find func(n *html.Node)
	find = func(n *html.Node) {
		for ch := n.FirstChild; ch != nil && p == nil; ch = ch.NextSibling {
			if ch.Type == html.ElementNode && ch.Data == "p" && isDigits(htmlAttr(ch, "id")) {
				p = ch
				return
			}
			find(ch)
		}
	}
	find(box)
	if p == nil {
		return workshopNote{}, false
	}
	t, err := strconv.ParseInt(htmlAttr(p, "id"), 10, 64)
	if err != nil || t <= 0 {
		return workshopNote{}, false
	}
	var b strings.Builder
	toBBCode(&b, p)
	// a list or a quote in the notes closes the <p> in an HTML parser: what follows it up to
	// the discussion link is the entry's too
	for x := p.NextSibling; x != nil && !(x.Type == html.ElementNode && hasClass(x, "commentsLink")); x = x.NextSibling {
		nodeBBCode(&b, x)
	}
	return newWorkshopNote(t, b.String()), true
}

func newWorkshopNote(t int64, raw string) workshopNote {
	text := clip(raw)
	if autoNote(text) {
		text = ""
	}
	return workshopNote{Time: t, Text: text}
}
