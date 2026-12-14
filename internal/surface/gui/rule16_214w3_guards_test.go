//go:build windows || cgo

package gui

import (
	"encoding/json"
	"image"
	"image/png"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/cmds"
	"github.com/ToumanLin/RimArcho/internal/deps"
	"github.com/ToumanLin/RimArcho/internal/feedback"
	"github.com/ToumanLin/RimArcho/internal/testkit"
	"github.com/ToumanLin/RimArcho/internal/view"
)

// 16 §2.14 "Start page background": dimming defaults to 30 % (0–80), blur to 0 (0–20), the
// image to the Core planet; values outside the ranges are clamped.
func TestRule16214BackgroundDefaultsAndRanges(t *testing.T) {
	t.Parallel()
	e := testkit.New(t)
	api := newAPI(e.App)
	t.Cleanup(api.Close)
	api.mu.Lock()
	b := api.bgSettingLocked()
	api.mu.Unlock()
	if b.Key != app.BgDefault || app.BgDefault != "game:ludeon.rimworld" || b.Dim != 30 || b.Blur != 0 || b.Focus != "center" {
		t.Fatalf("defaults: %+v", b)
	}
	if err := api.SetBackground(BgSetting{Key: app.BgDefault, Dim: 95, Blur: 50}); err != nil {
		t.Fatal(err)
	}
	api.mu.Lock()
	b = api.bgSettingLocked()
	api.mu.Unlock()
	if b.Dim != 80 || b.Blur != 20 {
		t.Fatalf("ranges: %+v", b)
	}
}

// 16 §2.14 "Start page background": a custom image's × removes only the entry, never the
// file; a removed image that was in use falls back to the default.
func TestRule16214BackgroundRemoveKeepsTheFile(t *testing.T) {
	t.Parallel()
	e := testkit.New(t)
	api := newAPI(e.App)
	t.Cleanup(api.Close)
	path := filepath.Join(e.Root, "pictures", "mine.png")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := png.Encode(f, image.NewRGBA(image.Rect(0, 0, 64, 36))); err != nil {
		t.Fatal(err)
	}
	f.Close()
	key, err := api.AddBackgroundFile(path)
	if err != nil || key != "file:"+path {
		t.Fatalf("add: %q %v", key, err)
	}
	if _, err := api.AddBackgroundFile(filepath.Join(e.Root, "pictures", "mine.gif")); err == nil {
		t.Fatal("a GIF was taken: only PNG or JPG")
	}
	if err := api.RemoveBackgroundFile(key); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("removing the entry touched the file: %v", err)
	}
	api.mu.Lock()
	b := api.bgSettingLocked()
	api.mu.Unlock()
	if len(b.Files) != 0 || b.Key != app.BgDefault {
		t.Fatalf("after remove: %+v", b)
	}
}

// 16 §2.14 "Start page background": the list is kept per game installation: switching between
// Game Configs of one game (same Mods) rereads nothing and keeps the list shown.
func TestRule16214BackgroundsPerInstallation(t *testing.T) {
	t.Parallel()
	e, api, events := fixture(t)
	menuGame(t, e.Game)
	api.HomeBackground()
	awaitBackgrounds(t, events)
	api.bgRead.workers.Wait()
	before := len(api.Backgrounds().Groups[0].Items)
	jobs := len(api.bgRead.jobs)
	e.MustRun("env", "add", "sibling", "--like", "main")
	e.MustRun("env", "use", "sibling")
	api.HomeBackground()
	api.bgRead.workers.Wait()
	if len(api.bgRead.jobs) != jobs {
		t.Fatalf("a Game Config of the same game started another read: %d jobs, was %d", len(api.bgRead.jobs), jobs)
	}
	if got := len(api.Backgrounds().Groups[0].Items); got != before || got < 2 {
		t.Fatalf("the list changed on a switch: %d items, was %d", got, before)
	}
}

// rule16214FreeWhile checks that the window's lock (API.mu) is free while a call waits in
// started/release: the call does its slow part without it.
func rule16214FreeWhile(t *testing.T, api *API, what string, started <-chan struct{}, release chan<- struct{}, done <-chan struct{}) {
	t.Helper()
	select {
	case <-started:
	case <-time.After(10 * time.Second):
		t.Fatalf("%s did not start", what)
	}
	free := api.mu.TryLock()
	if free {
		api.mu.Unlock()
	}
	close(release)
	<-done
	if !free {
		t.Fatalf("%s held the window's lock while it waited", what)
	}
}

// 16 §2.14 "Accounts": account actions go through their own player API with an allowlist
// of services and actions, never the CLI or setting commands, and do their work (SteamCMD,
// the network) without the window's lock (UI mutex).
func TestRule16214AccountActionsBoundary(t *testing.T) {
	t.Parallel()
	e := testkit.New(t)
	e.App.SteamCMDNoPath = true
	e.WriteFile(filepath.Join(e.App.SteamCMDDir(), deps.SteamCMDExecutable()), "fake")
	if err := e.App.Store.SetMeta("cfg:steamcmd.account", "player"); err != nil {
		t.Fatal(err)
	}
	started, release, done := make(chan struct{}), make(chan struct{}), make(chan struct{})
	var once atomic.Bool
	e.App.SteamCMDRun = func(string, []string) (string, error) {
		if once.CompareAndSwap(false, true) {
			close(started)
			<-release
		}
		return "", nil
	}
	e.App.SteamCMDStart = func(string, []string, bool) (app.SteamCMDProc, error) {
		if once.CompareAndSwap(false, true) {
			close(started)
			<-release
		}
		return anonymousProc{}, nil
	}
	api := newAPI(e.App)
	t.Cleanup(api.Close)
	for _, sa := range [][2]string{{"steamcmd", "delete"}, {"github", "login"}, {"loverslab", "logout"}, {"", ""}} {
		if _, err := api.AccountAction(sa[0], sa[1]); err == nil || !strings.Contains(err.Error(), "Unknown account action") {
			t.Errorf("%v allowed: %v", sa, err)
		}
	}
	for _, argv := range [][]string{{"account", "steamcmd", "login"}, {"account", "loverslab", "forget"}} {
		if view.SettingCommand(argv) == nil || cmds.Check(argv) == nil {
			t.Errorf("%v is a setting or CLI command", argv)
		}
	}
	go func() { defer close(done); _, err := api.AccountAction("steamcmd", "logout"); t.Log("logout:", err) }()
	rule16214FreeWhile(t, api, "an account action", started, release, done)
}

// 16 §2.14 "Privacy": the ID row's actions (usage held / forget / reset-id) run on a session
// of their own, so the window keeps answering while the relay is asked (up to 15 s).
func TestRule16214UsageActionsOwnSession(t *testing.T) {
	started, release, done := make(chan struct{}), make(chan struct{}), make(chan struct{})
	var once atomic.Bool
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if once.CompareAndSwap(false, true) {
			close(started)
			<-release
		}
		w.Write([]byte(`{"days":0,"rows":[]}`))
	}))
	t.Cleanup(srv.Close)
	t.Setenv("RIMARCHO_FEEDBACK_RELAY", srv.URL+"/report")
	t.Setenv("RIMARCHO_USAGE_PING", "")
	e := testkit.New(t)
	api := newAPI(e.App)
	t.Cleanup(api.Close)
	go func() { defer close(done); api.ApplySetting([]string{"usage", "held"}, "") }()
	rule16214FreeWhile(t, api, "usage held", started, release, done)
}

// 16 §2.14 "Similar requests": the open feature requests are read through the relay once a
// visit and again only after 10 minutes; an unreachable relay shows none, quietly.
func TestRule16214SimilarRequestsReadOnce(t *testing.T) {
	var asked atomic.Int32
	var down atomic.Bool
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		asked.Add(1)
		if down.Load() {
			w.WriteHeader(502)
			return
		}
		w.Write([]byte(`{"requests":[{"number":5,"title":"dark theme for the mod list","plus":2}]}`))
	}))
	t.Cleanup(srv.Close)
	t.Setenv("RIMARCHO_FEEDBACK_RELAY", srv.URL+"/report")
	e := testkit.New(t)
	api := newAPI(e.App)
	t.Cleanup(api.Close)
	if got := api.FeedbackSimilar("dark theme"); len(got) != 1 || asked.Load() != 1 {
		t.Fatalf("first: %+v, asked %d", got, asked.Load())
	}
	api.FeedbackSimilar("dark theme list")
	if asked.Load() != 1 {
		t.Fatalf("asked again within 10 minutes: %d", asked.Load())
	}
	api.feedback.mu.Lock()
	api.feedback.readAt = time.Now().Add(-feedbackRequestsAgain - time.Second)
	api.feedback.mu.Unlock()
	down.Store(true)
	if got := api.FeedbackSimilar("dark theme"); len(got) != 0 || asked.Load() != 2 || feedbackRequestsAgain != 10*time.Minute {
		t.Fatalf("after 10 minutes, relay down: %+v, asked %d", got, asked.Load())
	}
}

// 16 §2.15 install dialog: the default destination is %LOCALAPPDATA%\Programs\RimArcho; it
// says the space needed and free and whether a RimArcho there is replaced; an invalid
// destination is an error, which disables confirming.
func TestRule16215InstallOffer(t *testing.T) {
	if runtime.GOOS == "darwin" {
		t.Skip("the Workshop item carries the Windows release; the Mac release is RimArcho.app (selfupdate.Files)")
	}
	e := testkit.New(t)
	item := filepath.Join(e.Workshop, "3835688284")
	for _, name := range []string{"archo.exe", "RimArcho.exe", "CHANGELOG.md", "About/About.xml"} {
		e.WriteFile(filepath.Join(item, filepath.FromSlash(name)), "release "+name)
	}
	e.App.SelfProgram = item
	local := filepath.Join(e.Root, "LocalAppDataX")
	t.Setenv("LOCALAPPDATA", local)
	api := newAPI(e.App)
	t.Cleanup(api.Close)
	info, err := api.WorkshopFolder("")
	if err != nil || !info.Workshop || info.Error != "" || !strings.HasSuffix(info.Path, filepath.Join("LocalAppDataX", "Programs", "RimArcho")) || info.Bytes <= 0 || info.Replace {
		t.Fatalf("default: %+v %v", info, err)
	}
	if info.Low != (info.Free >= 0 && info.Free < 10<<30) {
		t.Fatalf("low-space warning: %+v", info)
	}
	e.WriteFile(filepath.Join(local, "Programs", "RimArcho", "RimArcho.exe"), "old")
	if info, err := api.WorkshopFolder(""); err != nil || !info.Replace {
		t.Fatalf("replacement not named: %+v %v", info, err)
	}
	if info, err := api.WorkshopFolder("relative"); err != nil || info.Error == "" {
		t.Fatalf("invalid destination: %+v %v", info, err)
	}
}

// 16 §2.14 "My reports": a newer unseen reply puts the dot on the sidebar's Feedback (the
// "feedback-replies" event with the unseen count, drawn by shell.js); opening the page marks
// the replies seen and the dot goes.
func TestRule16214ReplyDotEvents(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/status/7" {
			w.WriteHeader(404)
			return
		}
		w.Write([]byte(`{"state":"open","closed_at":null,"replies":[{"body":"fixed","created_at":"2026-11-10T00:00:00Z"}]}`))
	}))
	t.Cleanup(srv.Close)
	t.Setenv("RIMARCHO_FEEDBACK_RELAY", srv.URL+"/report")
	e := testkit.New(t)
	var dots []float64
	api := NewAPI(e.App, func(name string, data any) {
		if name == "feedback-replies" {
			b, _ := json.Marshal(data)
			var m map[string]float64
			_ = json.Unmarshal(b, &m)
			dots = append(dots, m["unseen"])
		}
	})
	t.Cleanup(api.Close)
	view.RecordFeedbackSent(e.App, feedback.Sent{Number: 7, Token: "tok7"}, "Crash")
	if r := api.FeedbackCheck(); r.Unseen != 1 || len(dots) != 1 || dots[0] != 1 {
		t.Fatalf("a new reply: %+v, events %v", r, dots)
	}
	api.FeedbackSeen()
	if len(dots) != 2 || dots[1] != 0 || view.ReadFeedbackReports(e.App).Unseen != 0 {
		t.Fatalf("seen: events %v", dots)
	}
}

// 16 §2.14 "My reports", 16 §2.16.1 A20 (GitHub #82): the window asks for replies at start and
// again every replyEvery while it stays open, so a reply that comes later still puts the dot
// on the sidebar's Feedback; with Settings › network › check for replies off it asks nothing.
func TestRule16214RepliesCheckedWhileOpen(t *testing.T) {
	var asked atomic.Int32
	var answered atomic.Bool
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		asked.Add(1)
		if !answered.Load() {
			w.Write([]byte(`{"state":"open","closed_at":null,"replies":[]}`))
			return
		}
		w.Write([]byte(`{"state":"open","closed_at":null,"replies":[{"body":"done","created_at":"2026-12-13T00:00:00Z"}]}`))
	}))
	t.Cleanup(srv.Close)
	t.Setenv("RIMARCHO_FEEDBACK_RELAY", srv.URL+"/report")
	old := replyEvery
	replyEvery = 40 * time.Millisecond
	t.Cleanup(func() { replyEvery = old })
	e := testkit.New(t)
	dots := make(chan float64, 16)
	api := NewAPI(e.App, func(name string, data any) {
		if name == "feedback-replies" {
			b, _ := json.Marshal(data)
			var m map[string]float64
			_ = json.Unmarshal(b, &m)
			select {
			case dots <- m["unseen"]:
			default:
			}
		}
	})
	view.RecordFeedbackSent(e.App, feedback.Sent{Number: 7, Token: "tok7"}, "Sort by update date")
	api.checkFeedbackReplies()
	deadline := time.Now().Add(5 * time.Second)
	for asked.Load() < 2 && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	if asked.Load() < 2 {
		t.Fatalf("asked the relay %d times, want the start and a later check", asked.Load())
	}
	select {
	case d := <-dots:
		t.Fatalf("a dot without a reply: %v", d)
	default:
	}
	answered.Store(true)
	select {
	case d := <-dots:
		if d != 1 {
			t.Fatalf("dot %v, want 1", d)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("a later reply put no dot on Feedback")
	}
	api.Close()

	// off: nothing asked, at start or later
	e.MustRun("config", "set", "feedback.replies", "off")
	asked.Store(0)
	quiet := NewAPI(e.App, func(string, any) {})
	quiet.checkFeedbackReplies()
	time.Sleep(200 * time.Millisecond)
	quiet.Close()
	if n := asked.Load(); n != 0 {
		t.Fatalf("checking for replies is off, but the relay was asked %d times", n)
	}
}
