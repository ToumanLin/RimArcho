//go:build windows

package subscribe

import (
	"context"
	"io"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/ToumanLin/RimArcho/internal/accounts"
)

type rule162161Transport func(*http.Request) (*http.Response, error)

func (f rule162161Transport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

// 16 §2.16.1 S11: LoversLab requests are at least 1 s apart; a 429 honours Retry-After in
// seconds or as an HTTP date, and is never retried in a loop (one request, then refusals until
// the cooldown ends).
func TestRule162161LoversLabRateAndRetryAfter(t *testing.T) {
	t.Parallel()
	session, err := accounts.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	u, _ := url.Parse(accounts.Site)
	session.Jar().SetCookies(u, []*http.Cookie{{Name: "fixture", Value: "offline-session", Domain: "loverslab.com", Path: "/", Secure: true, Expires: time.Now().Add(time.Hour)}})
	calls := 0
	retryAfter := ""
	l := NewLoversLab(session, rule162161Transport(func(r *http.Request) (*http.Response, error) {
		calls++
		resp := &http.Response{StatusCode: 200, Header: http.Header{}, Body: io.NopCloser(strings.NewReader("")), Request: r}
		if retryAfter != "" {
			resp.StatusCode = 429
			resp.Header.Set("Retry-After", retryAfter)
		}
		return resp, nil
	}))
	ctx := context.Background()
	page := siteAction{target: accounts.Site + "files/file/123-fixture/"}

	start := time.Now()
	resp, err := l.request(ctx, page)
	if err != nil {
		t.Fatal(err)
	}
	took := time.Since(start)
	resp.Body.Close()
	// measured from before the request: a loaded runner (CI's race job) spent 0.1 s in it
	if gap := l.next.Sub(start); gap < time.Second-10*time.Millisecond || gap > time.Second+took {
		t.Fatalf("next request allowed after %v, want 1 s", gap)
	}

	for _, tc := range []struct{ header string }{{"120"}, {time.Now().Add(time.Hour).UTC().Format(http.TimeFormat)}} {
		l.next, retryAfter = time.Time{}, tc.header
		before := calls
		if _, err := l.request(ctx, page); err == nil || !strings.Contains(err.Error(), "limit reached") {
			t.Fatalf("Retry-After %q: %v", tc.header, err)
		}
		if time.Until(l.next) < time.Minute {
			t.Fatalf("Retry-After %q not honoured: next in %v", tc.header, time.Until(l.next))
		}
		retryAfter = ""
		if _, err := l.request(ctx, page); err == nil || calls != before+1 {
			t.Fatalf("Retry-After %q: %d requests, an error %v; want one request and a refusal", tc.header, calls-before, err)
		}
	}
}
