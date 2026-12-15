package accounts

import (
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"sync"
	"time"
)

// loginTrace: with RIMARCHO_LOGIN_TRACE=1 in its environment the login window writes
// login-trace.log in the session folder, one line per navigation: the time since the window
// opened, main or frame, the host, and whether the window let it through; and each finished
// navigation. Host names only, never paths, queries, cookies or form values. It is for one
// question: where a slow sign-in spends its time (player report 2026-12-15: about 20 s from
// Sign In to the next page, where a browser takes a moment).
type loginTrace struct {
	mu    sync.Mutex
	f     *os.File
	start time.Time
}

func openLoginTrace(dir string) *loginTrace {
	if os.Getenv("RIMARCHO_LOGIN_TRACE") != "1" || privateDir(dir) != nil {
		return nil
	}
	p := filepath.Join(dir, "login-trace.log")
	if safePath(p) != nil {
		return nil
	}
	f, err := os.OpenFile(p, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o600)
	if err != nil {
		return nil
	}
	return &loginTrace{f: f, start: time.Now()}
}

// traceHost is what a trace line may say about raw: its scheme and host, nothing after.
func traceHost(raw string) string {
	if raw == "about:blank" || raw == "about:srcdoc" {
		return raw
	}
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" {
		return "(no host)"
	}
	return u.Scheme + "://" + u.Hostname()
}

func (t *loginTrace) line(format string, args ...any) {
	if t == nil {
		return
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	fmt.Fprintf(t.f, "%8.3fs "+format+"\n", append([]any{time.Since(t.start).Seconds()}, args...)...)
}

func (t *loginTrace) nav(raw string, frame, redirect, blocked bool) {
	kind, verdict := "main ", "allowed"
	if frame {
		kind = "frame"
	}
	if blocked {
		verdict = "BLOCKED"
	}
	more := ""
	if redirect {
		more = " (redirect)"
	}
	t.line("start %s %s %s%s", kind, verdict, traceHost(raw), more)
}

func (t *loginTrace) done(raw string, ok bool, status int32) {
	t.line("done  main ok=%v status=%d %s", ok, status, traceHost(raw))
}

func (t *loginTrace) close() {
	if t != nil {
		t.line("window closed")
		_ = t.f.Close()
	}
}
