package subscribe

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"io"
	"mime"
	"net/http"
	"net/url"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/ToumanLin/RimArcho/internal/accounts"
	"github.com/ToumanLin/RimArcho/internal/netcfg"
	"golang.org/x/net/html"
)

// AuthError never includes response bodies, signed URLs, Cookie values or transport errors.
type AuthError struct {
	State, Reason string
	verification  bool
}

func (e *AuthError) Error() string {
	if e.verification {
		return e.Reason
	}
	return strings.TrimSuffix(e.Reason, ".") + "; open the download page and choose a zip downloaded in your browser"
}

func authError(state, reason string) error { return &AuthError{State: state, Reason: reason} }

// reasonUnanswered: the request failed on its way (no answer in time, the connection
// dropped), so the session's state is unknown, not wrong.
const reasonUnanswered = "Session request did not complete. Try again later."

// Unanswered reports an error that says nothing about the session: LoversLab did not
// answer. Right after a sign-in the site can take 20 s and more (player report 2026-12-15).
func Unanswered(err error) bool {
	var e *AuthError
	return errors.As(err, &e) && e.Reason == reasonUnanswered
}

type SiteFile struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Size string `json:"size,omitempty"`
	Date string `json:"date,omitempty"`
}
type FilePage struct {
	Files     []SiteFile `json:"files"`
	Agreement string     `json:"agreement,omitempty"`
	Reason    string     `json:"reason,omitempty"`
	// Text and Image: the file page's About This File (BBCode) and picture, read from the
	// body the files came from (no request of its own).
	Text  string `json:"-"`
	Image string `json:"-"`
}
type siteAction struct {
	page, target, method string
	referer              string
	values               url.Values
	agreement            string
}

// LoversLab is separate from ReadPage. Requests and file downloads are serial; only
// observed site links are followed. No external CDN host has yet been verified, so
// off-site redirects fail closed to manual download (never suffix-match cloud hosts).
type LoversLab struct {
	// One parsed public description per authenticated session; no raw HTML or action URLs.
	cachedPage string
	cachedInfo *PageInfo
	cachedAt   time.Time
	mu         sync.Mutex
	session    *accounts.Session
	client     *http.Client
	actions    map[string]siteAction
	next       time.Time
}

func NewLoversLab(s *accounts.Session, transport http.RoundTripper) *LoversLab {
	l := &LoversLab{session: s, actions: map[string]siteAction{}}
	l.client = &http.Client{Timeout: 20 * time.Minute, Transport: transport, Jar: s.Jar()}
	l.client.CheckRedirect = func(r *http.Request, via []*http.Request) error {
		if len(via) >= 5 || !fileURL(r.URL) {
			return errors.New("redirect refused")
		}
		return nil
	}
	return l
}

func fileURL(u *url.URL) bool {
	return u != nil && u.Scheme == "https" && accounts.SiteHost(u.Hostname()) && u.Port() == "" && u.User == nil && !strings.Contains(strings.ToLower(u.Path), "login") && !strings.Contains(strings.ToLower(u.Path), "register")
}
func LoversLabPage(raw string) bool {
	u, err := url.Parse(raw)
	return err == nil && fileURL(u) && strings.HasPrefix(u.Path, "/files/file/") && u.RawQuery == "" && u.Fragment == ""
}

func (l *LoversLab) request(ctx context.Context, a siteAction) (*http.Response, error) {
	return l.requestRange(ctx, a, "", "")
}
func (l *LoversLab) requestRange(ctx context.Context, a siteAction, offset, validator string) (*http.Response, error) {
	u, err := url.Parse(a.target)
	if err != nil || !fileURL(u) {
		return nil, authError("browser verification required", "Site redirect not supported")
	}
	if !l.session.HasCookies() {
		return nil, accounts.ErrSession
	}
	if time.Now().Before(l.next) {
		wait := time.Until(l.next)
		if wait > time.Second {
			return nil, authError("rate limited", "Site request cooldown active. Try again later.")
		}
		timer := time.NewTimer(wait)
		defer timer.Stop()
		select {
		case <-ctx.Done():
			return nil, authError("login required", "Session request cancelled")
		case <-timer.C:
		}
	}
	method := a.method
	if method == "" {
		method = http.MethodGet
	}
	var body io.Reader
	if method == http.MethodPost {
		body = strings.NewReader(a.values.Encode())
	}
	req, _ := http.NewRequestWithContext(ctx, method, a.target, body)
	req.Header.Set("User-Agent", "RimArcho (player initiated download)")
	if offset != "" {
		req.Header.Set("Range", offset)
		req.Header.Set("If-Range", validator)
		req.Header.Set("Accept-Encoding", "identity")
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		origin, _ := url.Parse(a.referer)
		if fileURL(origin) {
			req.Header.Set("Origin", origin.Scheme+"://"+origin.Host)
		}
	}
	if origin, e := url.Parse(a.referer); e == nil && fileURL(origin) {
		req.Header.Set("Referer", origin.String())
	}
	resp, err := l.client.Do(req)
	l.next = time.Now().Add(time.Second)
	if e := l.session.Save(); e != nil {
		if resp != nil {
			resp.Body.Close()
		}
		return nil, e
	}
	if err != nil {
		if resp != nil {
			if target, e := resp.Location(); e == nil {
				if strings.Contains(strings.ToLower(target.Path), "login") && accounts.SiteHost(target.Hostname()) {
					_ = l.session.SetStatus("login required", "")
					return nil, authError("login required", "Site requires login again")
				}
				if target.Scheme == "https" && target.Hostname() != "" && target.Port() == "" && target.User == nil && !accounts.SiteHost(target.Hostname()) {
					if PublicGitGudZIP(target.String()) {
						return nil, &PublicArchive{target.String()}
					}
					return nil, authError("external host", "This file is hosted outside LoversLab")
				}
				if !fileURL(target) {
					return nil, authError("browser verification required", "Site redirect not supported (download host not verified)")
				}
			}
		}
		return nil, authError("browser verification required", reasonUnanswered)
	}
	if resp.StatusCode == 429 {
		if secs, e := time.ParseDuration(resp.Header.Get("Retry-After") + "s"); e == nil {
			l.next = time.Now().Add(max(secs, time.Second))
		} else if t, e := http.ParseTime(resp.Header.Get("Retry-After")); e == nil {
			l.next = t
		}
		resp.Body.Close()
		return nil, authError("rate limited", "Site request limit reached. Wait before retrying.")
	}
	return resp, nil
}

func (l *LoversLab) page(ctx context.Context, a siteAction) (*FilePage, error) {
	resp, err := l.request(ctx, a)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	return l.parsePage(resp, a)
}

func (l *LoversLab) parsePage(resp *http.Response, a siteAction) (*FilePage, error) {
	b, err := io.ReadAll(io.LimitReader(resp.Body, (4<<20)+1))
	if err != nil || len(b) > 4<<20 {
		return nil, authError("browser verification required", "Can't read the download page")
	}
	low := strings.ToLower(string(b))
	if browserChallenge(resp, low) {
		netcfg.TransferOutcome(resp, "challenge")
		l.blocked()
		return nil, authError("browser verification required", "Site requires browser verification")
	}
	if resp.StatusCode == 401 || strings.Contains(low, `name="password"`) || strings.Contains(low, `name='password'`) {
		netcfg.TransferOutcome(resp, "auth")
		_ = l.session.SetStatus("login required", "")
		return nil, authError("login required", "Session expired")
	}
	if resp.StatusCode != 200 {
		l.blocked()
		return nil, authError("browser verification required", "Site access denied (permission or browser verification)")
	}
	root, _ := html.Parse(strings.NewReader(string(b)))
	w := pageWalker{l: l, page: &FilePage{}, base: resp.Request.URL, a: a}
	w.walk(root)
	p := w.page
	if info, e := parsePageInfo(b, resp.Request.URL.String()); e == nil {
		p.Text, p.Image = info.Text, info.Image
		if signedIn(low) && a.target == a.page && LoversLabPage(a.page) {
			l.remember(a.page, info)
		}
	} else {
		p.Text, p.Image = pageDescription(root, resp.Request.URL, "", "")
	}
	// Once one entry reads as a file (an archive name, a size or a date), the page lists its
	// files, and an entry with none of these is a page link that happened to match: the site's
	// menus and toggles (player report 2026-12-16: every header link was offered as a file).
	named := func(f SiteFile) bool {
		return archiveName.MatchString(f.Name) || f.Size != "" || f.Date != ""
	}
	hasNamed := false
	for _, file := range p.Files {
		hasNamed = hasNamed || named(file)
	}
	if hasNamed {
		files := p.Files[:0]
		for _, file := range p.Files {
			if named(file) && !genericFileLabel(file.Name) {
				files = append(files, file)
			}
		}
		p.Files = files
	}
	if len(p.Files) == 0 {
		netcfg.TransferOutcome(resp, "invalid")
		return nil, authError("browser verification required", "No downloadable files recognized")
	}
	return p, nil
}

// pageWalker collects a download page's files from its links and forms.
type pageWalker struct {
	l    *LoversLab
	page *FilePage
	base *url.URL
	a    siteAction
}

// walk visits n and its children; a form whose agreement is too long to show is left out
// with everything inside it.
func (w pageWalker) walk(n *html.Node) {
	if n.Type == html.ElementNode && n.Data == "a" {
		w.link(n)
	}
	if n.Type == html.ElementNode && n.Data == "form" && !w.form(n) {
		return
	}
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		w.walk(c)
	}
}

// link adds a download link on this page or another file page.
func (w pageWalker) link(n *html.Node) {
	base := w.base
	href := strings.TrimSpace(attr(n, "href"))
	if href == "" || strings.HasPrefix(href, "#") {
		return // a fragment resolves to this page's own URL, ?do=download included: a menu toggle
	}
	u, e := base.Parse(href)
	if e == nil && PublicGitGudZIP(u.String()) && strings.Contains(strings.ToLower(nodeText(n)), "download") {
		w.page.Files = append(w.page.Files, w.l.add(siteAction{page: w.a.page, target: u.String()}, "Download ZIP from GitGud"))
		return
	}
	if e == nil && fileURL(u) && u.Query().Get("do") == "download" && (u.Path == base.Path || strings.HasPrefix(u.Path, "/files/")) {
		name := strings.TrimSpace(nodeText(n))
		if name == "" {
			name = "download file"
		}
		name, size, date := fileMetadata(n, name)
		// Links to one address are one file: a page's download icon and its "Download this
		// file" button were offered as two choices that opened the same selector (player
		// report 2026-12-16). The first link with a real name or details names it.
		for i, f := range w.page.Files {
			if prev := w.l.actions[f.ID]; prev.method == "" && prev.target == u.String() {
				if genericFileLabel(f.Name) && !genericFileLabel(name) {
					w.page.Files[i].Name = name
				}
				if f.Size == "" && f.Date == "" {
					w.page.Files[i].Size, w.page.Files[i].Date = size, date
				}
				return
			}
		}
		file := w.l.add(siteAction{page: w.a.page, target: u.String(), referer: base.String()}, name)
		file.Name, file.Size, file.Date = name, size, date
		w.page.Files = append(w.page.Files, file)
	}
}

// form adds a download form with its fields and agreement; false when the agreement is
// too long to show.
func (w pageWalker) form(n *html.Node) bool {
	base := w.base
	u, e := base.Parse(attr(n, "action"))
	method := strings.ToUpper(attr(n, "method"))
	if method == "" {
		method = "GET"
	}
	if e != nil || !fileURL(u) || (method != "GET" && method != "POST") || (u.Query().Get("do") != "download" && !strings.Contains(attr(n, "data-controller"), "download")) {
		return true
	}
	values := url.Values{}
	formValues(n, values)
	agreement := strings.TrimSpace(nodeText(n))
	if len(agreement) > 12000 {
		return false
	}
	w.page.Agreement = agreement
	if method == "GET" {
		q := u.Query()
		for k, v := range values {
			q[k] = v
		}
		u.RawQuery = q.Encode()
	}
	w.page.Files = append(w.page.Files, w.l.add(siteAction{page: w.a.page, target: u.String(), method: method, values: values, agreement: agreement, referer: base.String()}, "confirm download"))
	return true
}

// formValues sets in values the named hidden, submit and checkbox inputs and submit
// buttons under x, "1" for one without a value.
func formValues(x *html.Node, values url.Values) {
	if x.Type == html.ElementNode && (x.Data == "input" && (attr(x, "type") == "hidden" || attr(x, "type") == "submit" || attr(x, "type") == "checkbox") || x.Data == "button" && attr(x, "type") == "submit") && attr(x, "name") != "" {
		value := attr(x, "value")
		if value == "" {
			value = "1"
		}
		values.Set(attr(x, "name"), value)
	}
	for c := x.FirstChild; c != nil; c = c.NextSibling {
		formValues(c, values)
	}
}

func (l *LoversLab) add(a siteAction, name string) SiteFile {
	var b [16]byte
	_, _ = rand.Read(b[:])
	id := hex.EncodeToString(b[:])
	l.actions[id] = a
	return SiteFile{ID: id, Name: name}
}
func attr(n *html.Node, key string) string {
	for _, a := range n.Attr {
		if a.Key == key {
			return a.Val
		}
	}
	return ""
}
func nodeText(n *html.Node) string {
	if n.Type == html.TextNode {
		return n.Data
	}
	if n.Data == "input" && attr(n, "type") == "submit" {
		return attr(n, "value")
	}
	if n.Data == "script" || n.Data == "style" || n.Data == "input" {
		return ""
	}
	var s strings.Builder
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		s.WriteString(nodeText(c))
		s.WriteByte(' ')
	}
	return s.String()
}

func (l *LoversLab) Files(ctx context.Context, page string) (*FilePage, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if !LoversLabPage(page) {
		return nil, authError("login required", "Choose a LoversLab file page")
	}
	l.actions = map[string]siteAction{}
	p, err := l.page(ctx, siteAction{page: page, target: page})
	if err != nil {
		var external *PublicArchive
		if errors.As(err, &external) {
			return l.gitGudOffer(page, external.target), nil
		}
		return nil, err
	}
	// A single generic link often opens Invision's selector rather than a file.
	// Read that GET page once; agreements and downloads still require a choice.
	if len(p.Files) == 1 && genericFileLabel(p.Files[0].Name) && p.Agreement == "" {
		action := l.actions[p.Files[0].ID]
		resp, e := l.request(ctx, action)
		var external *PublicArchive
		if errors.As(e, &external) {
			return l.gitGudOffer(page, external.target), nil
		}
		if e != nil {
			return nil, e
		}
		defer resp.Body.Close()
		if strings.Contains(strings.ToLower(resp.Header.Get("Content-Type")), "html") {
			files, err := l.parsePage(resp, action)
			if files != nil {
				files.Text, files.Image = p.Text, p.Image // the file page's, not the selector's
			}
			return files, err
		}
	}
	return p, nil
}

// Follow returns another selection/agree page or a temporary zip. Opaque IDs are
// memory-only, bound to this page; signed links and CSRF values never enter tasks.
func (l *LoversLab) Follow(ctx context.Context, page, id string, agreed bool, dir string) (*FilePage, string, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	a, ok := l.actions[id]
	if !ok || a.page != page {
		return nil, "", authError("login required", "File selection expired. Read the page again.")
	}
	if a.agreement != "" && !agreed {
		return &FilePage{Agreement: a.agreement, Files: []SiteFile{{ID: id, Name: "confirm download"}}}, "", nil
	}
	if PublicGitGudZIP(a.target) {
		path, e := l.hostedZIP(ctx, a.target, dir)
		return nil, path, e
	}
	resp, err := l.request(netcfg.WithOperation(ctx, "file"), a)
	var external *PublicArchive
	if errors.As(err, &external) {
		return l.gitGudOffer(page, external.target), "", nil
	}
	if err != nil {
		return nil, "", err
	}
	defer resp.Body.Close()
	typ, _, _ := mime.ParseMediaType(resp.Header.Get("Content-Type"))
	if strings.Contains(typ, "html") || resp.StatusCode != 200 {
		// Parse this response without making a second request.
		p, e := l.parsePage(resp, a)
		return p, "", e
	}
	if err := os.MkdirAll(dir, 0700); err != nil {
		return nil, "", errors.New("Can't create the temporary download folder")
	}
	f, err := os.CreateTemp(dir, "loverslab-*.zip")
	if err != nil {
		return nil, "", errors.New("Can't create the temporary download file")
	}
	name := f.Name()
	success := false
	defer func() {
		f.Close()
		if !success {
			os.Remove(name)
		}
	}()
	// The archive installer performs the actual zip/folder and About.xml validation.
	err = receiveFile(ctx, f, resp, a, func(offset, tag string) (*http.Response, error) {
		n := 1
		if offset == "" {
			n = 2
		}
		return l.requestRange(netcfg.WithRetries(netcfg.WithOperation(ctx, "file"), n), a, offset, tag)
	})
	if err != nil {
		return nil, "", errors.New("Download interrupted. Retry or download manually.")
	}
	if err = f.Close(); err != nil {
		return nil, "", errors.New("Can't write the downloaded file")
	}
	if err := l.session.SetStatus("available", ""); err != nil {
		return nil, "", err
	}
	success = true
	return nil, name, nil
}

// Verify makes exactly one GET; it never follows login redirects or fetches resources. It
// asks the canonical /settings/: the query URL redirects there with 301, which would read a
// signed-in session as needing verification (11 §4).
// Verification is not a download. Keep the typed cause for retry policy without
// sending players to a ZIP picker when sign-in needs attention (#108).
func (l *LoversLab) Verify(ctx context.Context) error {
	err := l.verifySession(ctx)
	var auth *AuthError
	if errors.As(err, &auth) {
		return &AuthError{State: auth.State, Reason: auth.Reason, verification: true}
	}
	return err
}

func (l *LoversLab) verifySession(ctx context.Context) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	old := l.client.CheckRedirect
	l.client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	defer func() { l.client.CheckRedirect = old }()
	// The canonical page: the query form (?app=core&module=system&controller=settings)
	// answers 301 → /settings/, and this single GET does not follow redirects, so a
	// signed-in session read as needing verification (2026-10-28 VM).
	resp, err := l.request(netcfg.WithOperation(ctx, ""), siteAction{target: accounts.Site + "settings/"})
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	b, err := io.ReadAll(io.LimitReader(resp.Body, (4<<20)+1))
	if err != nil || len(b) > 4<<20 {
		return authError("browser verification required", "Can't read the verification page")
	}
	low := strings.ToLower(string(b))
	state := "login required"
	if resp.StatusCode != 200 {
		state = "browser verification required"
		if target, e := resp.Location(); e == nil && accounts.SiteHost(target.Hostname()) && strings.Contains(strings.ToLower(target.Path), "login") {
			state = "login required"
		}
	}
	// A guest's settings page is a 403 with the site's sign-in button (2027-01-01).
	if !signedIn(low) && strings.Contains(low, "elusersignin") {
		state = "login required"
	}
	if browserChallenge(resp, low) {
		state = "browser verification required"
	} else if resp.StatusCode == 200 && signedIn(low) {
		state = "available"
	}
	name := ""
	root, _ := html.Parse(strings.NewReader(string(b)))
	var walk func(*html.Node)
	walk = func(n *html.Node) {
		if attr(n, "id") == "elUserLink" {
			name = strings.TrimSpace(nodeText(n))
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			walk(c)
		}
	}
	walk(root)
	if len(name) > 120 {
		name = ""
	}
	if state == "browser verification required" {
		l.blocked()
	} else if err := l.session.SetStatus(state, name); err != nil {
		return err
	}
	if state != "available" {
		if state == "login required" {
			if l.session.SignedIn() {
				return authError(state, "You are signed in in the login window, but LoversLab did not accept that login from RimArcho.")
			}
			return authError(state, "Sign in to LoversLab, then close the login window.")
		}
		return authError(state, "LoversLab could not confirm your session. Finish browser verification and try again.")
	}
	return nil
}

// LoggedIn reports whether the session stands as signed in.
func (l *LoversLab) LoggedIn() bool {
	return l.session.SignedIn() && l.session.Status().State == "available"
}

// blocked notes that the site turned RimArcho's request away (a browser check, no access).
// That says nothing about the login: one that is there stays.
func (l *LoversLab) blocked() {
	if l.session.SignedIn() && l.session.Status().State == "available" {
		return
	}
	_ = l.session.SetStatus("browser verification required", "")
}

func (l *LoversLab) remember(page string, p *PageInfo) {
	// Retain descriptive fields only, not form tokens or signed media links.
	l.cachedInfo = nil
	if strings.Contains(p.Text, "?") || strings.Contains(p.Image, "?") || strings.Contains(p.Main, "?") {
		return
	}
	for _, repo := range p.Repos {
		if strings.Contains(repo, "?") {
			return
		}
	}
	c := *p
	c.Repos = append([]string(nil), p.Repos...)
	l.cachedInfo = &c
	l.cachedPage = page
	l.cachedAt = time.Now()
}

// PageInfo checks authenticated metadata with one GET, sharing the same cookie
// jar and persistence path as verification and downloads.
func (l *LoversLab) PageInfo(ctx context.Context, page string) (*PageInfo, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if !LoversLabPage(page) {
		return nil, authError("login required", "Choose a LoversLab file page")
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if !l.session.HasCookies() {
		l.cachedInfo = nil
		return nil, accounts.ErrSession
	}
	if l.session.Status().State == "available" && l.cachedInfo != nil && l.cachedPage == page && time.Since(l.cachedAt) < time.Minute {
		c := *l.cachedInfo
		c.Repos = append([]string(nil), c.Repos...)
		if t, ok := l.client.Transport.(netcfg.TransferTransport); ok {
			netcfg.Work(page, "page", "local", t.Emit)(nil)
		}
		return &c, nil
	}
	old := l.client.CheckRedirect
	l.client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	defer func() { l.client.CheckRedirect = old }()
	resp, err := l.request(ctx, siteAction{page: page, target: page})
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	b, err := io.ReadAll(io.LimitReader(resp.Body, (4<<20)+1))
	if err != nil || len(b) > 4<<20 {
		return nil, authError("browser verification required", "Can't read the download page")
	}
	low := strings.ToLower(string(b))
	if resp.StatusCode != 200 || browserChallenge(resp, low) {
		return nil, authError("browser verification required", "Site requires browser verification")
	}
	if strings.Contains(low, `name="password"`) || strings.Contains(low, `name='password'`) {
		_ = l.session.SetStatus("login required", "")
		return nil, accounts.ErrSession
	}
	p, err := parsePageInfo(b, page)
	if err != nil {
		return nil, authError("browser verification required", "Can't read the download page")
	}
	// File pages are public: a readable page proves the login only when it carries the
	// signed-in menu, as in Verify. A guest view leaves the state to the session check.
	if signedIn(low) {
		if err = l.session.SetStatus("available", ""); err != nil {
			return nil, err
		}
		if !strings.Contains(strings.ToLower(resp.Header.Get("Cache-Control")), "no-store") {
			l.remember(page, p)
		} else {
			l.cachedInfo = nil
		}
	} else {
		l.cachedInfo = nil
	}
	return p, nil
}

// A signed-in page may include a captcha library in the shared site template.
// A challenge header or active challenge still wins over account markup.
func browserChallenge(resp *http.Response, low string) bool {
	if strings.EqualFold(resp.Header.Get("cf-mitigated"), "challenge") ||
		strings.Contains(low, "cf-chl-") || strings.Contains(low, "just a moment") {
		return true
	}
	if !strings.Contains(low, "captcha") {
		return false
	}
	if !signedIn(low) || !strings.Contains(low, "eluserlink") {
		return true
	}
	// Ignore only imported scripts. A widget, field or inline challenge still counts.
	z := html.NewTokenizer(strings.NewReader(low))
	for {
		kind := z.Next()
		if kind == html.ErrorToken {
			return z.Err() != io.EOF
		}
		if !strings.Contains(string(z.Raw()), "captcha") {
			continue
		}
		if kind != html.StartTagToken {
			return true
		}
		token := z.Token()
		if token.Data != "script" {
			return true
		}
		for _, a := range token.Attr {
			if a.Key != "src" && strings.Contains(a.Key+a.Val, "captcha") {
				return true
			}
		}
	}
}

// signedIn reports the site's sign-out link, present only in a member's page header.
func signedIn(lowerHTML string) bool { return strings.Contains(lowerHTML, "do=logout") }
