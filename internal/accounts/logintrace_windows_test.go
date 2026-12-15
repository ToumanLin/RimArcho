package accounts

import "testing"

// The login trace (RIMARCHO_LOGIN_TRACE=1) names hosts only: a path, a query or a user
// part never reaches the file.
func TestLoginTraceNamesHostsOnly(t *testing.T) {
	for raw, want := range map[string]string{
		"https://www.loverslab.com/login/?ref=abc&csrfKey=123": "https://www.loverslab.com",
		"https://user:pw@challenges.cloudflare.com/cdn-cgi/x":  "https://challenges.cloudflare.com",
		"about:srcdoc":          "about:srcdoc",
		"data:text/html,secret": "(no host)",
	} {
		if got := traceHost(raw); got != want {
			t.Errorf("traceHost(%q) = %q, want %q", raw, got, want)
		}
	}
	t.Setenv("RIMARCHO_LOGIN_TRACE", "")
	if openLoginTrace(t.TempDir()) != nil {
		t.Fatal("no trace without RIMARCHO_LOGIN_TRACE=1")
	}
}
