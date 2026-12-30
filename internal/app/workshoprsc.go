package app

import (
	"context"
	"errors"
	"maps"
	"math/rand/v2"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"
	"weak"

	"github.com/ToumanLin/RimArcho/internal/selfupdate"
)

type workshopRSCKey struct{}
type workshopQuery = func(context.Context, warmJob, func(connectorEvent)) error

const workshopConnectorBudget = 16 * time.Second

func withWorkshopRSC(ctx context.Context, f workshopQuery) context.Context {
	return context.WithValue(ctx, workshopRSCKey{}, f)
}

var errNoPublicReader = errors.New("Workshop reader unavailable")

// Only reuse an installed anonymous reader. Browsing must not provision software.
func (a *App) workshopRSC(ctx context.Context, job warmJob, emit func(connectorEvent)) error {
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if job.Op != "details" && job.Op != "history" || a.Store == nil || !a.WorkshopFetch() {
		return errNoPublicReader
	}
	if f, ok := ctx.Value(workshopRSCKey{}).(workshopQuery); ok {
		return f(ctx, job, emit)
	}
	if a.SteamAPI != "" {
		return errNoPublicReader
	}
	q, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	exe := a.cachedWorkshopConnector(q)
	if exe == "" {
		return errNoPublicReader
	}
	err := resumePublicRead(q, func() error { return a.workshopSession().run(q, exe, job, emit) })
	if q.Err() != nil && ctx.Err() == nil {
		return errSessionLost
	}
	return err
}

func workshopPreview(raw string) string {
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "https" || u.User != nil || u.Port() != "" {
		return ""
	}
	switch strings.ToLower(u.Hostname()) {
	case "images.steamusercontent.com", "steamuserimages-a.akamaihd.net", "shared.fastly.steamstatic.com":
		u.RawQuery = ""
		u.Fragment = ""
		return u.String()
	}
	return ""
}

// Old connectors emit a title and manifest but no complete description.
func (a *App) richDetails(ctx context.Context, ids []string, lang string) (map[string]*workshopCache, error) {
	job := warmJob{Op: "details", Language: lang}
	wanted := map[string]bool{}
	for _, id := range ids {
		if n, err := revisionNumber(id); err == nil {
			job.Items = append(job.Items, n)
			wanted[id] = true
		}
	}
	if len(job.Items) == 0 {
		return nil, errNoPublicReader
	}
	out := map[string]*workshopCache{}
	err := a.workshopRSC(ctx, job, func(ev connectorEvent) {
		id := strconv.FormatUint(ev.ID, 10)
		if ev.Stage != "details" || !ev.Rich || !wanted[id] || ev.Code != 0 || ev.Manifest == 0 || ev.Version == 0 || ev.Version > 1<<32-1 || strings.TrimSpace(ev.Title) == "" || !isDigits(ev.Creator) || ev.Subs < 0 {
			return
		}
		out[id] = &workshopCache{ID: id, Title: ev.Title, AuthorID: ev.Creator, Description: ev.Description, Manifest: strconv.FormatUint(ev.Manifest, 10), TimeUpdated: int64(ev.Version), Fetched: a.Now().Unix(), Result: 1, Children: workshopChildren(id, ev.Children), Tags: ev.Tags, Subs: ev.Subs, Preview: workshopPreview(ev.Preview)}
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

func workshopChildren(id string, raw []string) []string {
	seen := map[string]bool{id: true}
	var ids []string
	for _, child := range raw {
		if isDigits(child) && !seen[child] {
			ids = append(ids, child)
			seen[child] = true
		}
	}
	return ids
}

// Detached readers share a session. Keep a bounded, short-lived history without
// retaining apps, item IDs or addresses. A missing reader isn't a route loss.
type workshopWin struct {
	session weak.Pointer[warmSteam]
	role    string
	at      time.Time
	web     bool
}

var workshopWins struct {
	sync.Mutex
	recent [32]workshopWin
	next   int
}

func workshopWindow(a *App, role string) (time.Duration, bool) {
	session := weak.Make(a.workshopSession())
	workshopWins.Lock()
	defer workshopWins.Unlock()
	now := time.Now()
	score, count, streak := 0, 0, 0
	for i := 1; i <= len(workshopWins.recent) && count < 4; i++ {
		win := workshopWins.recent[(workshopWins.next+len(workshopWins.recent)-i)%len(workshopWins.recent)]
		if win.session != session || win.role != role || now.Sub(win.at) > 2*time.Minute {
			continue
		}
		if !win.web && streak == count {
			streak++
		}
		count++
		if win.web {
			score--
		} else {
			score++
		}
	}
	// A recent native streak earns a longer head start. A failure still
	// starts the page immediately; a web win resets the streak.
	if streak >= 2 {
		return 1800 * time.Millisecond, false
	}
	if streak == 1 && score > 0 {
		return 950 * time.Millisecond, false
	}
	// Always give native receipts a head start, but shorten it after web wins.
	return time.Duration(max(75, 350+score*150)) * time.Millisecond, count == 0
}

// Only challenge the neutral first-read delay on an idle, recently confirmed
// pipe. Never queue behind a download just to choose a timer.
func notesPolicy(a *App, role string, delay time.Duration) (time.Duration, string) {
	if role != "notes" || delay != 350*time.Millisecond || !selfupdate.NetworkBuild(a.SelfVersionNow()) || !a.NetworkBetaChosen() {
		return delay, ""
	}
	w := a.workshopSession()
	w.init()
	select {
	case w.gate <- struct{}{}:
		defer func() { <-w.gate }()
	default:
		return delay, ""
	}
	now := time.Now()
	if w.life.Err() != nil || w.idle == nil || now.Sub(w.readyAt) > 2*time.Minute || now.Before(w.limits.read) || now.Before(w.limits.login) || w.limits.failures != 0 {
		return delay, ""
	}
	// Independent assignment per eligible read, not per installation.
	if rand.IntN(5) == 0 {
		return delay, "warm350"
	}
	return 950 * time.Millisecond, "warm950"
}

func rememberWorkshopWin(a *App, role string, web bool) {
	workshopWins.Lock()
	defer workshopWins.Unlock()
	workshopWins.recent[workshopWins.next] = workshopWin{weak.Make(a.workshopSession()), role, time.Now(), web}
	workshopWins.next = (workshopWins.next + 1) % len(workshopWins.recent)
}

// Each leg owns its meter until publication. A canceled loser may still be
// closing its body; it can neither mutate the caller's meter nor emit a sample.
func hedgeWorkshop[T any](ctx context.Context, a *App, m *workshopMeter,
	rsc, web func(context.Context, *workshopMeter) (T, error),
	complete func(T) bool,
	resolve func(r, w T, re, we error) (T, error),
) (T, error) {
	type result struct {
		value T
		err   error
		meter *workshopMeter
		web   bool
	}
	var zero T
	if ctx.Err() != nil {
		return zero, ctx.Err()
	}
	facts := new(readFacts)
	defer func() { m.flags |= facts.flags.Load() }()
	ctx = context.WithValue(ctx, readKey{}, facts)
	work, cancel := context.WithCancelCause(ctx)
	defer cancel(nil)
	done := make(chan result, 2)
	start := func(isWeb bool, read func(context.Context, *workshopMeter) (T, error)) {
		leg := beginWorkshopRead(work, m.role)
		go func() {
			if work.Err() != nil {
				return
			}
			v, err := read(work, leg)
			done <- result{v, err, leg, isWeb}
		}()
	}
	delay, neutral := workshopWindow(a, m.role)
	if neutral && m.preview {
		delay, m.policy = notesPolicy(a, m.role, delay)
	}
	start(false, rsc)
	timer := time.NewTimer(delay) // not scheduled: one speculative read
	defer timer.Stop()
	var r, w result
	var split time.Time
	launchWeb := func() {
		split = time.Now()
		start(true, web)
	}
	for {
		select {
		case <-ctx.Done():
			return zero, ctx.Err()
		case <-timer.C:
			if split.IsZero() {
				launchWeb()
			}
		case got := <-done:
			if ctx.Err() != nil {
				return zero, ctx.Err()
			}
			if got.web {
				w = got
			} else {
				r = got
				if errors.Is(r.err, context.Canceled) || errors.Is(r.err, context.DeadlineExceeded) {
					return zero, r.err
				}
			}
			won := got.err == nil && !got.meter.partial && complete(got.value)
			if !won && (r.meter == nil || w.meter == nil) {
				if split.IsZero() {
					launchWeb()
				}
				continue
			}
			// Publish just once. While the native leg is still pending, a
			// winning page records the hedge, not a second page observation.
			if r.meter == nil || r.meter.route != "" {
				m.rsc()
			}
			// A speculative page is not a recovery if Steam supplied
			// the complete answer. Keep the winning route's timing.
			if !split.IsZero() && (!won || got.web) {
				if m.route == "rsc" {
					m.split = split
				}
				m.web()
			}
			if w.meter != nil {
				m.page = w.meter.page
			}
			if won {
				if got.web {
					cancel(errWorkshopWebWon)
				}
				if m.route != "web" && facts.flags.Load()&readHeld == 0 {
					rememberWorkshopWin(a, m.role, got.web)
				}
				return got.value, nil
			}
			m.partial = w.meter.partial
			v, err := resolve(r.value, w.value, r.err, w.err)
			if ctx.Err() != nil {
				return zero, ctx.Err()
			}
			return v, err
		}
	}
}

type workshopDetailLeg struct {
	items       map[string]*workshopCache
	interrupted []string
}

func (a *App) publicWorkshopDetails(ctx context.Context, ids []string) (out map[string]*workshopCache, failure error) {
	m := beginWorkshopRead(ctx, "details")
	defer func() {
		if series, ok := ctx.Value(detailSeriesKey{}).(*detailSeries); ok {
			series.record(ids, m, out)
			return
		}
		n := 0
		for _, d := range out {
			if d.Result == 1 && d.Title != "" {
				n++
			}
		}
		m.finish(a, n, len(ids))
	}()
	if len(ids) == 0 {
		return map[string]*workshopCache{}, ctx.Err()
	}
	ids = append([]string(nil), ids...)
	// Publish only finished native batches. A hedge asks for the outstanding
	// IDs, not the entire flight, and may finish while a later batch is stuck.
	var mu sync.Mutex
	ready := map[string]*workshopCache{}
	rsc := func(q context.Context, leg *workshopMeter) (workshopDetailLeg, error) {
		budget, cancel := context.WithTimeout(q, workshopConnectorBudget)
		defer cancel()
		var r workshopDetailLeg
		for start := 0; start < len(ids); start += workshopBatchSize {
			batch := ids[start:min(start+workshopBatchSize, len(ids))]
			got, err := a.richDetails(budget, batch, "")
			if !errors.Is(err, errNoPublicReader) {
				leg.rsc()
			}
			if errors.Is(err, errSessionLost) {
				r.interrupted = batch
			}
			if err != nil || len(got) == 0 {
				break
			}
			mu.Lock()
			maps.Copy(ready, got)
			mu.Unlock()
		}
		// A losing page may still be reading ready after publication.
		r.items = maps.Clone(ready)
		return r, nil
	}
	web := func(q context.Context, leg *workshopMeter) (workshopDetailLeg, error) {
		mu.Lock()
		items := maps.Clone(ready)
		mu.Unlock()
		var missing []string
		for _, id := range ids {
			if items[id] == nil {
				missing = append(missing, id)
			}
		}
		if len(missing) == 0 {
			return workshopDetailLeg{items: items}, nil
		}
		leg.web()
		got, err := a.postWorkshopDetails(leg.webContext(q), missing)
		for _, id := range missing {
			if d := got[id]; d != nil {
				items[id] = d
			}
		}
		mu.Lock()
		maps.Copy(items, ready)
		mu.Unlock()
		return workshopDetailLeg{items: items}, err
	}
	complete := func(v workshopDetailLeg) bool {
		for _, id := range ids {
			if d := v.items[id]; d == nil || d.Result != 1 || d.Title == "" {
				return false
			}
		}
		return true
	}
	resolve := func(r, w workshopDetailLeg, _, err error) (workshopDetailLeg, error) {
		// Never throw away a web-only row (including an item error). Prefer
		// validated native metadata where the two responses overlap.
		maps.Copy(w.items, r.items)
		var unreachable *workshopTransportError
		if len(r.interrupted) > 0 && errors.As(err, &unreachable) && ctx.Err() == nil {
			fresh, retryErr := a.richDetails(ctx, r.interrupted, "")
			if !errors.Is(retryErr, errNoPublicReader) {
				m.rsc()
			}
			if retryErr == nil {
				maps.Copy(w.items, fresh)
			}
		}
		if complete(w) {
			err = nil
		}
		return w, err
	}
	got, err := hedgeWorkshop(ctx, a, m, rsc, web, complete, resolve)
	return got.items, err
}

// Prefer native BBCode for the exact default revision. A legacy receipt,
// empty description or different revision still needs the localized page.
func (a *App) localizedPage(ctx context.Context, c workshopCache, lang string) (value *workshopLangCache, failure error) {
	m := beginWorkshopRead(ctx, "language")
	defer func() { m.single(a, value != nil && failure == nil) }()
	rsc := func(q context.Context, leg *workshopMeter) (*workshopLangCache, error) {
		got, err := a.richDetails(q, []string{c.ID}, lang)
		if !errors.Is(err, errNoPublicReader) {
			leg.rsc()
		}
		if d := got[c.ID]; d != nil && d.TimeUpdated == c.TimeUpdated && strings.TrimSpace(d.Description) != "" {
			return a.localizedText(c, lang, d.Title, d.Description), nil
		}
		return nil, err
	}
	web := func(q context.Context, leg *workshopMeter) (*workshopLangCache, error) {
		page, cancel := leg.pageContext(q)
		defer cancel()
		return a.fetchWorkshopPage(page, c, lang)
	}
	return hedgeWorkshop(ctx, a, m, rsc, web, func(v *workshopLangCache) bool { return v != nil },
		func(_, w *workshopLangCache, _, err error) (*workshopLangCache, error) { return w, err })
}
