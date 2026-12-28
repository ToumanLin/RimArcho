package app

import (
	"context"
	"errors"
	"net/url"
	"strconv"
	"strings"
	"time"
)

type workshopRSCKey struct{}
type workshopQuery = func(context.Context, warmJob, func(connectorEvent)) error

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
	err := a.workshopSession().run(q, exe, job, emit)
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

func (a *App) publicWorkshopDetails(ctx context.Context, ids []string) (out map[string]*workshopCache, failure error) {
	m := beginWorkshopRead(ctx, "details")
	defer func() {
		n := 0
		for _, d := range out {
			if d.Result == 1 && d.Title != "" {
				n++
			}
		}
		m.finish(a, n, len(ids))
	}()
	out = map[string]*workshopCache{}
	budget, cancel := context.WithTimeout(ctx, 16*time.Second)
	defer cancel()
	var interrupted []string
	for start := 0; start < len(ids); start += workshopBatchSize {
		batch := ids[start:min(start+workshopBatchSize, len(ids))]
		got, err := a.richDetails(budget, batch, "")
		if !errors.Is(err, errNoPublicReader) {
			m.rsc()
		}
		if errors.Is(err, errSessionLost) {
			interrupted = batch
		}
		if err != nil || len(got) == 0 {
			break
		}
		for id, c := range got {
			out[id] = c
		}
	}
	var missing []string
	for _, id := range ids {
		if out[id] == nil {
			missing = append(missing, id)
		}
	}
	if len(missing) == 0 || ctx.Err() != nil {
		return out, ctx.Err()
	}
	m.web()
	web, err := a.postWorkshopDetails(m.webContext(ctx), missing)
	// One reconnect after a lost pipe and a transport failure. Never retry
	// a negative item result, an HTTP refusal or a rate limit.
	var unreachable *workshopTransportError
	if len(interrupted) > 0 && errors.As(err, &unreachable) && ctx.Err() == nil {
		fresh, retryErr := a.richDetails(ctx, interrupted, "")
		if !errors.Is(retryErr, errNoPublicReader) {
			m.rsc()
		}
		if retryErr == nil {
			for id, d := range fresh {
				out[id] = d
			}
			if len(out) == len(ids) {
				return out, nil
			}
		}
	}
	for _, id := range missing {
		if d := web[id]; d != nil {
			out[id] = d
		}
	}
	return out, err
}

// The language-specific page can contain translations missing from Steam's
// default record. A transport failure must not hide an available translation.
func (a *App) localizedPage(ctx context.Context, c workshopCache, lang string) (value *workshopLangCache, failure error) {
	m := beginWorkshopRead(ctx, "language")
	m.web()
	defer func() { m.single(a, value != nil && failure == nil) }()
	web, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	page, err := a.fetchWorkshopPage(m.webContext(web), c, lang)
	var pe *pageError
	if err == nil || ctx.Err() != nil || isSteamBusy(err) || errors.As(err, &pe) && !errors.Is(err, errNoPageDescription) {
		return page, err
	}
	m.fallback()
	got, readErr := a.richDetails(ctx, []string{c.ID}, lang)
	if !errors.Is(readErr, errNoPublicReader) {
		m.rsc()
	}
	d := got[c.ID]
	if d == nil || d.TimeUpdated != c.TimeUpdated || strings.TrimSpace(d.Description) == "" {
		return nil, err
	}
	out := &workshopLangCache{ID: c.ID, Lang: lang, Title: d.Title, Description: d.Description, TimeUpdated: c.TimeUpdated, Fetched: a.Now().Unix()}
	if sameText(d.Description, c.Description) {
		out.Same = true
		out.Description = ""
	}
	return out, nil
}
