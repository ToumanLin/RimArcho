package accounts

import (
	"net/http"
	"testing"
	"time"
)

// The login window lets the top frame reach only the site over plain https; frames may
// also reach the Cloudflare challenge and the empty about:blank / about:srcdoc frames its
// widget builds (cancelling those left it on "Verifying…", 2026-12-15). Other about: and
// data:/blob:/javascript: addresses stay blocked.
func TestLoginNavigationFilter(t *testing.T) {
	for _, tc := range []struct {
		raw          string
		page, iframe bool // blocked
	}{
		{"https://www.loverslab.com/login/", false, false},
		{"https://LoversLab.com/files", false, false},
		{"https://challenges.cloudflare.com/turnstile", true, false},
		{"http://www.loverslab.com/", true, true},
		{"https://user@www.loverslab.com/", true, true},
		{"https://www.loverslab.com:443/", true, true},
		{"https://example.com/", true, true},
		{"https://evil.loverslab.com.example/", true, true},
		{"about:blank", true, false},
		{"about:srcdoc", true, false},
		{"about:blank#x", true, true},
		{"about:settings", true, true},
		{"data:text/html,hi", true, true},
		{"javascript:alert(1)", true, true},
		{"blob:https://www.loverslab.com/x", true, true},
		{"%zz", true, true},
		{"", true, true},
	} {
		if got := blockedNavigation(tc.raw, false); got != tc.page {
			t.Errorf("page %q blocked %v, want %v", tc.raw, got, tc.page)
		}
		if got := blockedNavigation(tc.raw, true); got != tc.iframe {
			t.Errorf("frame %q blocked %v, want %v", tc.raw, got, tc.iframe)
		}
	}
}

// WebView2's COREWEBVIEW2_COOKIE_SAME_SITE_KIND: 0 None, 1 Lax, 2 Strict.
func TestWebViewSameSite(t *testing.T) {
	for code, want := range map[int32]http.SameSite{0: http.SameSiteNoneMode, 1: http.SameSiteLaxMode, 2: http.SameSiteStrictMode, 3: 0, -1: 0} {
		if got := cookieSameSite(code); got != want {
			t.Errorf("code %d: %v, want %v", code, got, want)
		}
	}
	for mode, want := range map[http.SameSite]uintptr{http.SameSiteNoneMode: 0, http.SameSiteLaxMode: 1, http.SameSiteStrictMode: 2, http.SameSiteDefaultMode: 1, 0: 1} {
		if got := webViewSameSite(mode); got != want {
			t.Errorf("mode %v: %d, want %d", mode, got, want)
		}
	}
}

// The Linux window reads two addresses' cookies; a cookie both return is kept once, the later copy.
func TestMergeCookie(t *testing.T) {
	a := &http.Cookie{Name: "ips4_member_id", Value: "1", Domain: ".loverslab.com", Path: "/"}
	b := &http.Cookie{Name: "ips4_member_id", Value: "2", Domain: ".loverslab.com", Path: "/"}
	c := &http.Cookie{Name: "ips4_member_id", Value: "3", Domain: "www.loverslab.com", Path: "/"}
	got := mergeCookie(mergeCookie(mergeCookie(nil, a), b), c)
	if len(got) != 2 || got[0].Value != "2" || got[1].Value != "3" {
		t.Fatalf("merged = %v", got)
	}
}

// The login window's cookies say whether the player signed in there: a member ID cookie that
// lives. A guest's session cookie, an emptied or an expired one is no sign-in (GitHub #108).
func TestSignedInFromCookies(t *testing.T) {
	later, past := time.Now().Add(time.Hour), time.Now().Add(-time.Hour)
	guest := &http.Cookie{Name: "ips4_IPSSessionFront", Value: "x", Domain: "www.loverslab.com", Path: "/"}
	for name, tc := range map[string]struct {
		c    *http.Cookie
		want bool
	}{
		"guest":          {guest, false},
		"member":         {&http.Cookie{Name: "ips4_member_id", Value: "42", Domain: "www.loverslab.com", Path: "/", Expires: later}, true},
		"session only":   {&http.Cookie{Name: "ips4_member_id", Value: "42", Domain: "www.loverslab.com", Path: "/"}, true},
		"signed out":     {&http.Cookie{Name: "ips4_member_id", Value: "0", Domain: "www.loverslab.com", Path: "/", Expires: later}, false},
		"expired":        {&http.Cookie{Name: "ips4_member_id", Value: "42", Domain: "www.loverslab.com", Path: "/", Expires: past}, false},
		"another site's": {&http.Cookie{Name: "ips4_member_id", Value: "42", Domain: "example.com", Path: "/", Expires: later}, false},
	} {
		s := &Session{}
		s.accept([]*http.Cookie{guest, tc.c})
		if got := s.SignedIn(); got != tc.want {
			t.Errorf("%s: signed in %v, want %v", name, got, tc.want)
		}
	}
}
