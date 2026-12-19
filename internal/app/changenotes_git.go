package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/ToumanLin/RimArcho/internal/store"
	"github.com/ToumanLin/RimArcho/internal/subscribe"
)

// A Git subscription's notes (16 §2.9): the repository's releases published between the
// two versions, else the commits between them (GitHub's and GitLab's compare). Requests
// go through the gate of their origin (11 §2.1), unauthenticated: GitHub allows 60 an
// hour, so the releases list is asked again only with its ETag (a 304 costs nothing) and
// a commit range, which never changes, is read once.

const (
	defaultGitHubAPI = "https://api.github.com"
	defaultGitLabAPI = "https://gitlab.com/api/v4"
)

// gitRepo is a subscription's repository on GitHub or GitLab.
type gitRepo struct {
	host, path string // "github" / "gitlab", "owner/name"
}

func repoOf(r *subscribe.Record) (gitRepo, bool) {
	u, err := url.Parse(strings.TrimSuffix(r.GitURL(), ".git"))
	if err != nil || u.Scheme != "https" {
		return gitRepo{}, false
	}
	path := strings.Trim(u.Path, "/")
	if strings.Count(path, "/") < 1 {
		return gitRepo{}, false
	}
	switch u.Host {
	case "github.com":
		return gitRepo{"github", path}, true
	case "gitlab.com":
		return gitRepo{"gitlab", path}, true
	}
	return gitRepo{}, false
}

func (g gitRepo) name() string {
	if g.host == "gitlab" {
		return "GitLab"
	}
	return "GitHub"
}

func (g gitRepo) web() string { return "https://" + g.host + ".com/" + g.path }

func (g gitRepo) compareLink(from, to string) string {
	if g.host == "gitlab" {
		return g.web() + "/-/compare/" + from + "..." + to
	}
	return g.web() + "/compare/" + from + "..." + to
}

func (a *App) gitAPI(host string) string {
	if host == "gitlab" {
		if a.GitLabAPI != "" {
			return a.GitLabAPI
		}
		return defaultGitLabAPI
	}
	if a.GitHubAPI != "" {
		return a.GitHubAPI
	}
	return defaultGitHubAPI
}

func (g gitRepo) releasesPath() string {
	if g.host == "gitlab" {
		return "/projects/" + url.PathEscape(g.path) + "/releases?per_page=20"
	}
	return "/repos/" + g.path + "/releases?per_page=20"
}

func (g gitRepo) comparePath(from, to string) string {
	if g.host == "gitlab" {
		return "/projects/" + url.PathEscape(g.path) + "/repository/compare?from=" + url.QueryEscape(from) + "&to=" + url.QueryEscape(to)
	}
	return "/repos/" + g.path + "/compare/" + from + "..." + to
}

// releasesCache is cache/changenotes/<host>-<path>.releases.json.
type releasesCache struct {
	ETag     string       `json:"etag,omitempty"`
	Fetched  int64        `json:"fetched"`
	Releases []gitRelease `json:"releases,omitempty"`
	Failed   string       `json:"failed,omitempty"`
	// A commit range's cache (<host>-<path>.<from>-<to>.json) holds its commits instead.
	Commits []ChangeNote `json:"commits,omitempty"`
	Total   int          `json:"total,omitempty"` // the range's commits, when more than listed
}

type gitRelease struct {
	Name      string `json:"name"`
	Body      string `json:"body"` // Markdown
	Published int64  `json:"published"`
	URL       string `json:"url"`
}

// gitNotes reads the notes of subscription r's update: the one waiting (installed →
// latest), or the last one done when after is the copy's snapshot (previous → installed).
func (a *App) gitNotes(m *store.Mod, r *subscribe.Record, pending bool, after int64, fetch bool) *ChangeNotes {
	g, ok := repoOf(r)
	if !ok {
		return nil
	}
	n := &ChangeNotes{Source: g.host, Link: g.web() + "/releases"}
	var from, to string
	var lo, hi, known time.Time
	switch {
	case pending && r.HasUpdate():
		from, to, lo, known = r.Installed, r.Latest, r.InstalledAt, r.CheckedAt
	case !pending && r.Previous != "" && after == m.SnapID:
		from, to, lo, hi = r.Previous, r.Installed, r.PreviousAt, r.InstalledAt
	default:
		n.Latest = true
	}
	if from != "" {
		n.Link = g.compareLink(from, to)
	}
	rel, state := a.gitReleases(g, known, fetch)
	n.State, n.Fetched = state, rel.Fetched
	for _, x := range rel.Releases { // newest first
		t := time.Unix(x.Published, 0)
		if n.Latest || t.After(lo) && (hi.IsZero() || !t.After(hi)) {
			if len(n.Entries) >= notesShown {
				n.Older++
				continue
			}
			n.Entries = append(n.Entries, ChangeNote{Time: x.Published, Title: x.Name, Text: clip(markdownBBCode(x.Body)), URL: x.URL})
			if n.Latest {
				break
			}
		}
	}
	if len(n.Entries) > 0 {
		n.Kind = "releases"
		return n
	}
	if from == "" {
		// no release, and which commits the update brought is not known (a record from
		// before previous was kept, or not the newest update): the link opens the commits
		if n.State == "" {
			n.State = NotesNoRange
		}
		n.Link = g.web() + "/commits"
		return n
	}
	cs, state := a.gitCompare(g, from, to, fetch)
	if state != "" && n.State == "" {
		n.State = state
	}
	if cs.Fetched != 0 {
		n.Kind, n.Entries, n.Fetched = "commits", cs.Commits, cs.Fetched
		n.Older = max(0, cs.Total-len(cs.Commits))
		n.State = ""
	}
	return n
}

// gitReleases is the repository's releases, from the cache or (with fetch) asked again with
// the cache's ETag when the cache is older than notesStale or than known (when the update
// waiting was found).
func (a *App) gitReleases(g gitRepo, known time.Time, fetch bool) (releasesCache, string) {
	name := cacheName(g.host + "-" + g.path + ".releases")
	var c releasesCache
	ok := a.readNotesCache(name, &c)
	age := a.Now().Sub(time.Unix(c.Fetched, 0))
	switch {
	case ok && c.Failed == "" && age < notesStale && !time.Unix(c.Fetched, 0).Before(known.Truncate(time.Second)):
		return c, ""
	case ok && c.Failed != "" && age < notesFailedFor:
		return c, c.Failed
	case !a.WorkshopFetch():
		return c, "offline"
	case !fetch:
		return c, NotesNotCached
	}
	body, etag, err := a.gitGet(g.name(), a.gitAPI(g.host)+g.releasesPath(), c.ETag)
	now := a.Now().Unix()
	switch {
	case errors.Is(err, errNotModified):
		c.Fetched, c.Failed = now, ""
	case err != nil:
		if !isSteamBusy(err) {
			c.Failed, c.Fetched = err.Error(), now
			a.storeNotesCache(name, &c)
		}
		return c, err.Error()
	default:
		rs, err := parseReleases(g.host, body)
		if err != nil {
			return c, err.Error()
		}
		c = releasesCache{ETag: etag, Fetched: now, Releases: rs}
	}
	a.storeNotesCache(name, &c)
	return c, ""
}

// gitCompare is the commits from → to, read once and kept.
func (a *App) gitCompare(g gitRepo, from, to string, fetch bool) (releasesCache, string) {
	name := cacheName(g.host + "-" + g.path + "." + short7(from) + "-" + short7(to))
	var c releasesCache
	if a.readNotesCache(name, &c) && c.Failed == "" && c.Fetched != 0 {
		return c, ""
	}
	switch {
	case !a.WorkshopFetch():
		return c, "offline"
	case !fetch:
		return c, NotesNotCached
	case c.Failed != "" && a.Now().Sub(time.Unix(c.Fetched, 0)) < notesFailedFor:
		return releasesCache{}, c.Failed
	}
	body, _, err := a.gitGet(g.name(), a.gitAPI(g.host)+g.comparePath(from, to), "")
	if err != nil {
		if !isSteamBusy(err) {
			a.storeNotesCache(name, &releasesCache{Failed: err.Error(), Fetched: a.Now().Unix()})
		}
		return releasesCache{}, err.Error()
	}
	cs, total, err := parseCompare(g, body)
	if err != nil {
		return releasesCache{}, err.Error()
	}
	c = releasesCache{Fetched: a.Now().Unix(), Commits: cs, Total: total}
	a.storeNotesCache(name, &c)
	return c, ""
}

func short7(s string) string {
	if len(s) > 7 {
		return s[:7]
	}
	return s
}

var errNotModified = errors.New("not modified")

// gitBusy: the origin's gate is cooling down. Its text names the host and no time, so the
// windows can translate it; it still counts as a cooldown (isSteamBusy).
type gitBusy struct {
	name string // "GitHub", "GitLab"
	err  error
}

func (e *gitBusy) Error() string { return e.name + " is limiting requests; RimArcho asks again later" }
func (e *gitBusy) Unwrap() error { return e.err }

// gitGet sends one API request through its origin's gate. GitHub's limit also shows as
// X-RateLimit-Remaining 0: the gate then waits until X-RateLimit-Reset, however far.
func (a *App) gitGet(name, u, etag string) ([]byte, string, error) {
	return a.gitGetContext(a.subscriptionContext(), name, u, etag)
}

func (a *App) gitGetContext(ctx context.Context, name, u, etag string) ([]byte, string, error) {
	req, err := http.NewRequestWithContext(ctx, "GET", u, nil)
	if err != nil {
		return nil, "", err
	}
	req.Header.Set("User-Agent", UserAgent)
	req.Header.Set("Accept", "application/json")
	if etag != "" {
		req.Header.Set("If-None-Match", etag)
	}
	resp, err := a.steamDo(req)
	if isSteamBusy(err) {
		return nil, "", &gitBusy{name, err}
	}
	if err != nil {
		return nil, "", fmt.Errorf("%s unreachable: %v", req.URL.Host, shortErr(err))
	}
	defer resp.Body.Close()
	if resp.Header.Get("X-RateLimit-Remaining") == "0" {
		if reset, err := strconv.ParseInt(resp.Header.Get("X-RateLimit-Reset"), 10, 64); err == nil && reset > time.Now().Unix() {
			a.storeCooldown(steamOrigin(req.URL), a.steamGateFor(req.URL).hold(time.Unix(reset, 0)))
		}
	}
	switch resp.StatusCode {
	case http.StatusOK:
	case http.StatusNotModified:
		return nil, etag, errNotModified
	default:
		return nil, "", fmt.Errorf("%s answered %s", req.URL.Host, resp.Status)
	}
	b, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return nil, "", fmt.Errorf("%s unreachable: %v", req.URL.Host, shortErr(err))
	}
	return b, resp.Header.Get("ETag"), nil
}

// parseReleases reads GitHub's or GitLab's release list, leaving out drafts.
func parseReleases(host string, b []byte) ([]gitRelease, error) {
	var out []gitRelease
	if host == "gitlab" {
		var xs []struct {
			Name        string    `json:"name"`
			TagName     string    `json:"tag_name"`
			Description string    `json:"description"`
			ReleasedAt  time.Time `json:"released_at"`
			Links       struct {
				Self string `json:"self"`
			} `json:"_links"`
		}
		if err := json.Unmarshal(b, &xs); err != nil {
			return nil, fmt.Errorf("unexpected answer from GitLab: %v", err)
		}
		for _, x := range xs {
			out = append(out, gitRelease{Name: firstOf(x.Name, x.TagName), Body: x.Description, Published: x.ReleasedAt.Unix(), URL: x.Links.Self})
		}
		return out, nil
	}
	var xs []struct {
		Name        string    `json:"name"`
		TagName     string    `json:"tag_name"`
		Body        string    `json:"body"`
		PublishedAt time.Time `json:"published_at"`
		HTMLURL     string    `json:"html_url"`
		Draft       bool      `json:"draft"`
	}
	if err := json.Unmarshal(b, &xs); err != nil {
		return nil, fmt.Errorf("unexpected answer from GitHub: %v", err)
	}
	for _, x := range xs {
		if !x.Draft && !x.PublishedAt.IsZero() {
			out = append(out, gitRelease{Name: firstOf(x.Name, x.TagName), Body: x.Body, Published: x.PublishedAt.Unix(), URL: x.HTMLURL})
		}
	}
	return out, nil
}

// parseCompare reads a compare's commits, newest first, each as its message's first line.
func parseCompare(g gitRepo, b []byte) ([]ChangeNote, int, error) {
	type commit struct {
		SHA     string `json:"sha"`
		ID      string `json:"id"`
		Message string `json:"message"`
		Date    time.Time
		URL     string
	}
	var cs []commit
	total := 0
	if g.host == "gitlab" {
		var x struct {
			Commits []struct {
				ID            string    `json:"id"`
				Message       string    `json:"message"`
				CommittedDate time.Time `json:"committed_date"`
				WebURL        string    `json:"web_url"`
			} `json:"commits"`
		}
		if err := json.Unmarshal(b, &x); err != nil {
			return nil, 0, fmt.Errorf("unexpected answer from GitLab: %v", err)
		}
		for _, c := range x.Commits {
			cs = append(cs, commit{SHA: c.ID, Message: c.Message, Date: c.CommittedDate, URL: c.WebURL})
		}
		total = len(cs)
	} else {
		var x struct {
			TotalCommits int `json:"total_commits"`
			Commits      []struct {
				SHA    string `json:"sha"`
				Commit struct {
					Message string `json:"message"`
					Author  struct {
						Date time.Time `json:"date"`
					} `json:"author"`
				} `json:"commit"`
				HTMLURL string `json:"html_url"`
			} `json:"commits"`
		}
		if err := json.Unmarshal(b, &x); err != nil {
			return nil, 0, fmt.Errorf("unexpected answer from GitHub: %v", err)
		}
		for _, c := range x.Commits {
			cs = append(cs, commit{SHA: c.SHA, Message: c.Commit.Message, Date: c.Commit.Author.Date, URL: c.HTMLURL})
		}
		total = max(x.TotalCommits, len(cs))
	}
	var out []ChangeNote
	for i := len(cs) - 1; i >= 0 && len(out) < 30; i-- { // the API lists oldest first
		c := cs[i]
		line, _, _ := strings.Cut(strings.TrimSpace(c.Message), "\n")
		if strings.HasPrefix(line, "Merge ") || line == "" {
			total--
			continue
		}
		out = append(out, ChangeNote{Time: c.Date.Unix(), Title: strings.TrimSpace(line), URL: c.URL})
	}
	return out, total, nil
}

func firstOf(xs ...string) string {
	for _, x := range xs {
		if strings.TrimSpace(x) != "" {
			return strings.TrimSpace(x)
		}
	}
	return ""
}
