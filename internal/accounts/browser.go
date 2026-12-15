package accounts

import (
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// Login starts a dedicated native host process, with no Wails runtime or services.
// The local session-directory path and translated window title cross the process boundary.
func Login(dir string, title ...string) error { return runLoginHost(dir, false, title...) }

func runLoginHost(dir string, check bool, title ...string) error {
	if err := privateDir(dir); err != nil {
		return helperFailure("session directory unavailable", 0)
	}
	log := filepath.Join(dir, "login-helper.log")
	if safePath(log) != nil {
		return helperFailure("session directory unavailable", 0)
	}
	_ = os.Remove(log)
	exe, err := os.Executable()
	if err != nil {
		return ErrSession
	}
	args := []string{"account-login-helper", dir}
	if check {
		args = append(args, "--check")
	}
	if len(title) > 0 {
		args = append(args, "--title", title[0])
	}
	cmd := exec.Command(exe, args...)
	for _, e := range os.Environ() {
		if !strings.HasPrefix(strings.ToUpper(e), "WEBVIEW2_") && !strings.HasPrefix(e, "RIMARCHO_DEVTOOLS_PORT=") {
			cmd.Env = append(cmd.Env, e)
		}
	}
	// Empty values suppress registry overrides too; removing them alone does not.
	for _, key := range []string{"WEBVIEW2_PIPE_FOR_SCRIPT_DEBUGGER", "WEBVIEW2_ADDITIONAL_BROWSER_ARGUMENTS", "WEBVIEW2_BROWSER_EXECUTABLE_FOLDER", "WEBVIEW2_USER_DATA_FOLDER"} {
		cmd.Env = append(cmd.Env, key+"=")
	}
	hideLoginHost(cmd)
	if cmd.Run() != nil {
		if reason, err := os.ReadFile(log); err == nil && len(reason) > 0 && len(reason) <= 256 {
			return errors.New(strings.TrimSpace(string(reason)))
		}
		return helperFailure("login helper did not complete", 0)
	}
	return nil
}

// Helper is handled before CLI/database initialization. It never opens player data.
func Helper(args []string) (handled bool, code int) {
	if len(args) == 0 || args[0] != "account-login-helper" {
		return false, 0
	}
	title := "LoversLab: close this window after login to save the session"
	if len(args) == 4 && args[2] == "--title" {
		title = args[3]
		args = args[:2]
	}
	if len(args) != 2 && !(len(args) == 3 && args[2] == "--check") {
		return true, 1
	}
	for _, key := range []string{"WEBVIEW2_PIPE_FOR_SCRIPT_DEBUGGER", "WEBVIEW2_ADDITIONAL_BROWSER_ARGUMENTS", "WEBVIEW2_BROWSER_EXECUTABLE_FOLDER", "WEBVIEW2_USER_DATA_FOLDER"} {
		_ = os.Setenv(key, "")
	}
	defer func() {
		if recover() != nil {
			writeHelperLog(args[1], helperFailure("login helper stopped unexpectedly", 0))
			handled, code = true, 1
		}
	}()
	s, err := Open(args[1])
	if err != nil {
		writeHelperLog(args[1], helperFailure("session directory unavailable", 0))
		return true, 1
	}
	s.title = title
	err = s.login(len(args) == 3)
	writeHelperLog(args[1], err)
	if err != nil {
		return true, 1
	}
	return true, 0
}

// Only fixed stage names and HRESULTs enter this log; never OS error strings,
// URLs, account names, cookie values, or browser response bodies.
type loginHelperError string

func (e loginHelperError) Error() string { return string(e) }
func helperFailure(stage string, code uintptr) error {
	if code != 0 {
		return loginHelperError(fmt.Sprintf("%s 0x%08X", stage, uint32(code)))
	}
	return loginHelperError(stage)
}
func writeHelperLog(dir string, err error) {
	if privateDir(dir) != nil {
		return
	}
	log := filepath.Join(dir, "login-helper.log")
	if safePath(log) != nil {
		return
	}
	reason := "login window completed"
	if err != nil {
		reason = "login window closed without a usable session"
		var failure loginHelperError
		if errors.As(err, &failure) {
			reason = failure.Error()
		}
	}
	_ = os.WriteFile(log, []byte(reason+"\n"), 0o600)
}

// LoginCheck uses a fresh session directory and saves no account cookies. It
// runs before the command surfaces open the player's database.
func LoginCheck() (string, error) {
	dir, err := os.MkdirTemp("", "RimArcho-login-check-")
	if err != nil {
		return "", helperFailure("session directory unavailable", 0)
	}
	return filepath.Join(dir, "login-helper.log"), runLoginHost(dir, true)
}

// capture is called only by the native CookieManager completion handler.
func (s *Session) capture(cookies []*http.Cookie) error {
	s.accept(cookies)
	s.status.State = "login required"
	return s.save()
}

// blockedNavigation reports whether the login window cancels a navigation to raw: anything
// but plain https to the site, and for a frame also the Cloudflare challenge and the empty
// frames it makes. Turnstile's widget builds about:blank and about:srcdoc subframes; they
// load nothing from any site and take their parent's origin, and cancelling them left the
// challenge on "Verifying…" for good (2026-12-15).
func blockedNavigation(raw string, frame bool) bool {
	if frame && (raw == "about:blank" || raw == "about:srcdoc") {
		return false
	}
	u, e := url.Parse(raw)
	if e != nil || u.Scheme != "https" || u.User != nil || u.Port() != "" {
		return true
	}
	return !SiteHost(u.Hostname()) && !(frame && u.Hostname() == "challenges.cloudflare.com")
}

// cookieSameSite maps the browser's SameSite kind (WebView2's COREWEBVIEW2_COOKIE_SAME_SITE_KIND and libsoup's SoupSameSitePolicy number them alike) to http.SameSite; unknown kinds stay unset.
func cookieSameSite(code int32) http.SameSite {
	switch code {
	case 0:
		return http.SameSiteNoneMode
	case 1:
		return http.SameSiteLaxMode
	case 2:
		return http.SameSiteStrictMode
	}
	return 0
}

// webViewSameSite maps http.SameSite to the browser's SameSite kind (WebView2's COREWEBVIEW2_COOKIE_SAME_SITE_KIND and libsoup's SoupSameSitePolicy number them alike), Lax unless None or Strict.
func webViewSameSite(mode http.SameSite) uintptr {
	sameSite := uintptr(1)
	if mode == http.SameSiteNoneMode {
		sameSite = 0
	}
	if mode == http.SameSiteStrictMode {
		sameSite = 2
	}
	return sameSite
}

// mergeCookie adds c to cs, replacing a cookie of the same name, domain and path (the Linux
// window reads the cookies of www.loverslab.com and loverslab.com, which share the domain ones).
func mergeCookie(cs []*http.Cookie, c *http.Cookie) []*http.Cookie {
	for i, old := range cs {
		if old.Name == c.Name && old.Domain == c.Domain && old.Path == c.Path {
			cs[i] = c
			return cs
		}
	}
	return append(cs, c)
}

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
