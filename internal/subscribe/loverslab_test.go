//go:build windows

package subscribe

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/ToumanLin/RimArcho/internal/accounts"
)

type siteTransport struct {
	base      *url.URL
	transport http.RoundTripper
}

func (t siteTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	copy := r.Clone(r.Context())
	u := *r.URL
	u.Host = t.base.Host
	u.Scheme = t.base.Scheme
	copy.URL = &u
	resp, e := t.transport.RoundTrip(copy)
	if resp != nil {
		resp.Request = r
	}
	return resp, e
}
func TestLoversLabFileAgreementDownloadAndFallback(t *testing.T) {
	mode := "files"
	calls := 0
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		if r.Header.Get("Cookie") != "fixture=offline-session" {
			t.Error("missing session")
		}
		switch mode {
		case "403":
			w.WriteHeader(403)
			io.WriteString(w, "denied")
			return
		case "login":
			http.Redirect(w, r, "/login/", http.StatusFound)
			return
		case "foreign":
			http.Redirect(w, r, "https://unobserved-cdn.test/file.zip?token=offline-secret", http.StatusFound)
			return
		case "challenge-header":
			w.Header().Set("cf-mitigated", "challenge")
			io.WriteString(w, `<script src="/captcha.js"></script><a id="elUserLink">Fixture Player</a><a href="?do=logout">Sign out</a>`)
			return
		case "challenge":
			w.WriteHeader(403)
			io.WriteString(w, `<title>Just a moment</title>cf-chl-fixture`)
			return
		case "limit":
			w.Header().Set("Retry-After", "20")
			w.WriteHeader(429)
			return
		}
		if r.URL.Query().Get("confirm") == "1" {
			if r.Header.Get("Origin") != "https://www.loverslab.com" || !strings.Contains(r.Referer(), "do=download") {
				t.Error("missing browser form context")
			}
			if r.Method != "POST" {
				t.Error("agreement method")
			}
			r.ParseForm()
			if r.Form.Get("csrfKey") != "offline-csrf" || r.Form.Get("agree") != "yes" {
				t.Error("agreement values")
			}
			w.Header().Set("Content-Type", "application/zip")
			io.WriteString(w, "PK\x03\x04fixture-archive")
			return
		}
		w.Header().Set("Content-Type", "text/html")
		if r.URL.Query().Get("do") == "download" {
			io.WriteString(w, `<form method="post" action="?do=download&confirm=1"><p>I agree to the author rules.</p><input type="hidden" name="csrfKey" value="offline-csrf"><input type="checkbox" name="agree" value="yes"><button type="submit">I agree</button></form>`)
			return
		}
		if r.URL.Query().Get("controller") == "settings" {
			// Like the site: the query form redirects to the canonical page.
			http.Redirect(w, r, "/settings/", http.StatusMovedPermanently)
			return
		}
		if r.URL.Path == "/settings/" {
			io.WriteString(w, `<script src="/captcha.js"></script><a id="elUserLink">Fixture Player</a><a href="?do=logout">Sign out</a>`)
			return
		}
		io.WriteString(w, `<a href="?do=download&r=1">one.zip</a><a href="?do=download&r=2">two.zip</a><a href="https://evil.test/?do=download">evil</a>`)
	}))
	defer srv.Close()
	base, _ := url.Parse(srv.URL)
	session, err := accounts.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	u, _ := url.Parse(accounts.Site)
	session.Jar().SetCookies(u, []*http.Cookie{{Name: "fixture", Value: "offline-session", Domain: "loverslab.com", Path: "/", Secure: true, Expires: time.Now().Add(time.Hour)}})
	l := NewLoversLab(session, siteTransport{base, srv.Client().Transport})
	ctx := context.Background()
	page := accounts.Site + "files/file/123-fixture/"
	p, err := l.Files(ctx, page)
	if err != nil || len(p.Files) != 2 {
		t.Fatalf("files: %+v %v", p, err)
	}
	b, _ := json.Marshal(p)
	if strings.Contains(string(b), "offline-session") || strings.Contains(string(b), "do=download") {
		t.Fatal("secret/link exposed")
	}
	l.next = time.Time{}
	p, path, err := l.Follow(ctx, page, p.Files[1].ID, false, t.TempDir())
	if err != nil || path != "" || !strings.Contains(p.Agreement, "I agree") {
		t.Fatalf("agreement: %+v %v", p, err)
	}
	before := calls
	p, _, err = l.Follow(ctx, page, p.Files[0].ID, false, t.TempDir())
	if err != nil || calls != before {
		t.Fatal("agreement bypass")
	}
	b, _ = json.Marshal(p)
	if strings.Contains(string(b), "offline-csrf") {
		t.Fatal("CSRF exposed")
	}
	l.next = time.Time{}
	_, path, err = l.Follow(ctx, page, p.Files[0].ID, true, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	data, _ := os.ReadFile(path)
	if !strings.HasPrefix(string(data), "PK") {
		t.Fatal("not downloaded")
	}
	l.next = time.Time{}
	before = calls
	if err = l.Verify(ctx); err != nil || calls != before+1 || session.Status().Name != "Fixture Player" {
		t.Fatal("single GET verification", err, calls-before)
	}
	for _, value := range []string{"403", "login", "challenge", "challenge-header", "foreign", "limit"} {
		mode = value
		l.next = time.Time{}
		_, err = l.Files(ctx, page)
		if err == nil || !strings.Contains(err.Error(), "choose a zip downloaded in your browser") {
			t.Fatal(value, err)
		}
		if strings.Contains(err.Error(), "offline-") {
			t.Fatal("unsafe error")
		}
		if value == "foreign" && !strings.Contains(err.Error(), "outside LoversLab") {
			t.Fatal(err)
		}
		if value == "limit" {
			before := calls
			if _, err = l.Files(ctx, page); err == nil || calls != before {
				t.Fatal("Retry-After ignored")
			}
		}
		if value == "403" || value == "login" || value == "challenge" || value == "challenge-header" {
			l.next = time.Time{}
			before := calls
			if err = l.Verify(ctx); err == nil || calls != before+1 {
				t.Fatal("verification must make one GET", value, err)
			}
			if strings.Contains(err.Error(), "zip") || strings.Contains(err.Error(), "download page") {
				t.Fatal("verification suggested downloading a file", err)
			}
			want := "browser verification required"
			if value == "login" {
				want = "login required"
			}
			if session.Status().State != want {
				t.Fatal("verification misclassified access denial", value, session.Status().State)
			}
		}
	}
	mode = "files"
	l.next = time.Time{}
	before = calls
	for _, raw := range []string{"https://evil.test/files/file/1/", "https://loverslab.com.evil.test/files/file/1/", "https://.loverslab.com/files/file/1/", "https://www.loverslab.com/login/", "http://www.loverslab.com/files/file/1/"} {
		if _, err = l.Files(ctx, raw); err == nil {
			t.Fatal("domain accepted")
		}
	}
	if calls != before {
		t.Fatal("unsafe network call")
	}
	empty, _ := accounts.Open(t.TempDir())
	noSession := NewLoversLab(empty, siteTransport{base, srv.Client().Transport})
	if _, err = noSession.Files(ctx, page); err == nil || !strings.Contains(err.Error(), "Login required") {
		t.Fatal("missing session fallback")
	}
}

func TestLoversLabRotationsPersistAfterEveryAuthenticatedRequest(t *testing.T) {
	dir := t.TempDir()
	session, err := accounts.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	u, _ := url.Parse(accounts.Site)
	session.Jar().SetCookies(u, []*http.Cookie{{Name: "ips4_login_key", Value: "offline-old", Domain: "loverslab.com", Path: "/", Secure: true, Expires: time.Now().AddDate(0, 6, 0)}})
	if err = session.Save(); err != nil {
		t.Fatal(err)
	}
	calls := 0
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		cookie, e := r.Cookie("ips4_login_key")
		if e != nil || cookie.Value != []string{"offline-old", "offline-verify", "offline-update", "offline-files"}[calls-1] {
			t.Error("rotated cookie missing", e)
		}
		value := []string{"offline-verify", "offline-update", "offline-files", "offline-download"}[calls-1]
		http.SetCookie(w, &http.Cookie{Name: "ips4_login_key", Value: value, Domain: "loverslab.com", Path: "/", Secure: true, HttpOnly: true, Expires: time.Now().AddDate(0, 7, 0)})
		switch calls {
		case 1:
			io.WriteString(w, `<a href="?do=logout">logout</a>`)
		case 2:
			io.WriteString(w, `<script type="application/ld+json">{"@type":"SoftwareApplication","name":"Offline Mod","softwareVersion":"2.0"}</script>`)
		case 3:
			io.WriteString(w, `<a href="?do=download&r=1">fixture.zip</a>`)
		case 4:
			w.Header().Set("Content-Type", "application/zip")
			io.WriteString(w, "PKfixture")
		}
	}))
	defer srv.Close()
	base, _ := url.Parse(srv.URL)
	l := NewLoversLab(session, siteTransport{base, srv.Client().Transport})
	page := accounts.Site + "files/file/123-fixture/"
	check := func(want string) {
		t.Helper()
		restored, e := accounts.Open(dir)
		if e != nil {
			t.Fatal(e)
		}
		found := false
		for _, cookie := range restored.Jar().Cookies(u) {
			if cookie.Name == "ips4_login_key" && cookie.Value == want {
				found = true
			}
		}
		if !found {
			t.Fatal("rotation not stored", want)
		}
	}
	if err = l.Verify(context.Background()); err != nil {
		t.Fatal(err)
	}
	check("offline-verify")
	l.next = time.Time{}
	if p, e := l.PageInfo(context.Background(), page); e != nil || p.Version != "2.0" {
		t.Fatal(p, e)
	}
	check("offline-update")
	l.next = time.Time{}
	files, e := l.Files(context.Background(), page)
	if e != nil {
		t.Fatal(e)
	}
	check("offline-files")
	l.next = time.Time{}
	if _, _, e = l.Follow(context.Background(), page, files.Files[0].ID, false, t.TempDir()); e != nil {
		t.Fatal(e)
	}
	check("offline-download")
}

func TestLoversLabSelectorFileMetadata(t *testing.T) {
	calls := 0
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		w.Header().Set("Content-Type", "text/html")
		if r.URL.Query().Get("do") == "" {
			// The download icon (no text) and the button go to one address: one choice, so
			// the selector is read at once (player report 2026-12-16).
			io.WriteString(w, `<a href="?do=download"><i class="fa fa-download"></i></a><a href="?do=download">Download this file</a>`)
			return
		}
		// The site's header comes first: menu toggles ("#") and a link back to this page are
		// not files once the page lists named ones (player report 2026-12-16).
		io.WriteString(w, `<ul id="elNav"><li><a href="#elContent">Jump to content</a></li><li><a href="#" data-ipsmenu>Skyrim</a></li>
  <li><a href="?do=download&amp;theme=2">Theme</a></li><li><a href="/files/file/9-other/?do=download">Account</a></li></ul>`)
		io.WriteString(w, `<ul class="ipsDataList">
  <li class="ipsDataItem"><h4 class="ipsDataItem_title">Fixture Core.zip</h4><span>12.5 MB</span><time datetime="2026-10-23">yesterday</time><a href="?do=download&amp;r=1">Download this file</a></li>
  <li class="ipsDataItem"><h4 class="ipsDataItem_title">Fixture Addon.7z</h4><span>234 KB</span><time datetime="2026-10-24">today</time><a href="?do=download&amp;r=2">Download this file</a></li>
  </ul>`)
	}))
	defer srv.Close()
	base, _ := url.Parse(srv.URL)
	session, e := accounts.Open(t.TempDir())
	if e != nil {
		t.Fatal(e)
	}
	u, _ := url.Parse(accounts.Site)
	session.Jar().SetCookies(u, []*http.Cookie{{Name: "fixture", Value: "offline", Path: "/", Secure: true, Expires: time.Now().Add(time.Hour)}})
	l := NewLoversLab(session, siteTransport{base, srv.Client().Transport})
	p, e := l.Files(context.Background(), accounts.Site+"files/file/123-fixture/")
	if e != nil {
		t.Fatal(e)
	}
	if calls != 2 || len(p.Files) != 2 {
		t.Fatal(calls, p)
	}
	if p.Files[0].Name != "Fixture Core.zip" || p.Files[0].Size != "12.5 MB" || p.Files[0].Date != "2026-10-23" {
		t.Fatal(p.Files[0])
	}
	if p.Files[1].Name != "Fixture Addon.7z" || p.Files[1].Date != "2026-10-24" {
		t.Fatal(p.Files[1])
	}
}

// File pages are public. An update check that reads one as a guest must not overturn
// the session check's "login required"; the member header still confirms a login.
func TestLoversLabGuestPageKeepsLoginState(t *testing.T) {
	dir := t.TempDir()
	session, err := accounts.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	u, _ := url.Parse(accounts.Site)
	session.Jar().SetCookies(u, []*http.Cookie{{Name: "ips4_device_key", Value: "guest", Domain: "loverslab.com", Path: "/", Secure: true, Expires: time.Now().AddDate(1, 0, 0)}})
	if err = session.SetStatus("login required", ""); err != nil {
		t.Fatal(err)
	}
	member := false
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		header := `<a href="/login/">Sign In</a>`
		if member {
			header = `<a href="?app=core&module=system&controller=login&do=logout&csrfKey=x">Sign Out</a>`
		}
		io.WriteString(w, header+`<script type="application/ld+json">{"@type":"SoftwareApplication","name":"Fixture","softwareVersion":"1.1"}</script>`)
	}))
	defer srv.Close()
	base, _ := url.Parse(srv.URL)
	l := NewLoversLab(session, siteTransport{base, srv.Client().Transport})
	page := accounts.Site + "files/file/123-fixture/"
	if p, e := l.PageInfo(context.Background(), page); e != nil || p.Version != "1.1" {
		t.Fatal(p, e)
	}
	if got := session.Status().State; got != "login required" {
		t.Fatalf("guest page changed the state to %q", got)
	}
	member = true
	l.next = time.Time{}
	if _, e := l.PageInfo(context.Background(), page); e != nil {
		t.Fatal(e)
	}
	if got := session.Status().State; got != "available" {
		t.Fatalf("member page state %q", got)
	}
	l.next = time.Now().Add(time.Hour)
	if p, err := l.PageInfo(context.Background(), page); err != nil || p.Version != "1.1" {
		t.Fatal("missed signed-in cache", p, err)
	}
	other := NewLoversLab(session, l.client.Transport)
	if other.cachedInfo != nil {
		t.Fatal("session cache shared")
	}
	l.remember(page, &PageInfo{Image: "https://example.invalid/p?token=fake"})
	if l.cachedInfo != nil {
		t.Fatal("retained signed media")
	}
	l.remember(page, &PageInfo{Version: "1"})
	if err := session.Forget(); err != nil {
		t.Fatal(err)
	}
	if _, err := l.PageInfo(context.Background(), page); err == nil || l.cachedInfo != nil {
		t.Fatal("logout")
	}
}

// A browser check, a refusal and a request without an answer say nothing about a login that is
// there; a guest's page (the site answers 403 with its sign-in button) ends it (GitHub #108).
func TestLoversLabVerifyKeepsTheLogin(t *testing.T) {
	for _, tc := range []struct {
		name, body, want string
		code             int
	}{
		{"challenge", "just a moment", "available", 403},
		{"refused", "no access", "available", 403},
		{"guest", `<a id="elUserSignIn" href="/login/">Sign In</a>`, "login required", 403},
	} {
		session, err := accounts.Open(t.TempDir())
		if err != nil {
			t.Fatal(err)
		}
		u, _ := url.Parse(accounts.Site)
		session.Jar().SetCookies(u, []*http.Cookie{{Name: "ips4_member_id", Value: "42", Path: "/", Secure: true, Expires: time.Now().Add(time.Hour)}})
		if err = session.SetStatus("available", ""); err != nil {
			t.Fatal(err)
		}
		srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(tc.code)
			io.WriteString(w, tc.body)
		}))
		base, _ := url.Parse(srv.URL)
		l := NewLoversLab(session, siteTransport{base, srv.Client().Transport})
		err = l.Verify(context.Background())
		if got := session.Status().State; err == nil || got != tc.want || l.LoggedIn() != (tc.want == "available") {
			t.Errorf("%s: state %q (err %v), want %q", tc.name, got, err, tc.want)
		}
		srv.Close()
		session.SetStatus("available", "")
		l.next = time.Time{}
		if err = l.Verify(context.Background()); !Unanswered(err) || !l.LoggedIn() {
			t.Errorf("no answer: err %v, state %q", err, session.Status().State)
		}
	}
}

func TestLoversLabChallengeWithAccountMenu(t *testing.T) {
	const menu = `<a id="eluserlink" href="?do=logout">player</a>`
	for _, body := range []string{`<form class="captcha"></form>`, `<script src="/captcha.js"></script><div class="g-recaptcha"></div>`, `cf-chl-fixture`} {
		if !browserChallenge(&http.Response{}, menu+body) {
			t.Fatal("missed challenge", body)
		}
	}
}
