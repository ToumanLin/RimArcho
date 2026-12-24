package app_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/deps"
	"github.com/ToumanLin/RimArcho/internal/subscribe"
	"github.com/ToumanLin/RimArcho/internal/testkit"
	testhide "github.com/ToumanLin/RimArcho/internal/testkit/hide"
	"github.com/ToumanLin/RimArcho/internal/textures"
)

func TestAutomaticLoopStartupIntervalAndCancellation(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ctx, cancel := context.WithCancel(context.Background())
		var n atomic.Int32
		calls := func() int32 { return n.Load() }
		go app.AutomaticLoop(ctx, func(context.Context) { n.Add(1) })
		time.Sleep(19 * time.Second)
		synctest.Wait()
		if calls() != 0 {
			t.Fatal("startup check blocked first paint")
		}
		time.Sleep(time.Second)
		synctest.Wait()
		if calls() != 1 {
			t.Fatal(calls())
		}
		time.Sleep(time.Minute)
		synctest.Wait()
		if calls() != 2 {
			t.Fatal(calls())
		}
		cancel()
		synctest.Wait()
		time.Sleep(time.Hour)
		synctest.Wait()
		if calls() != 2 {
			t.Fatal("resident checks after close", calls())
		}
	})
}

func TestAutomaticSchedulePersistsFailuresAndCoalescesWindows(t *testing.T) {
	t.Parallel()
	e := testkit.New(t)
	ctx := context.Background()
	calls := 0
	check := func(context.Context) (int, string, error) {
		calls++
		return 2, "check unavailable offline", errors.New("offline fixture")
	}
	ran, err := e.App.RunAutomatic(ctx, "mods", check)
	if !ran || err == nil || calls != 1 {
		t.Fatal(ran, err, calls)
	}
	other, err := e.App.ReadSession()
	if err != nil {
		t.Fatal(err)
	}
	defer other.Close()
	if ran, err := other.RunAutomatic(ctx, "mods", check); ran || err != nil {
		t.Fatal("restart retried failure", ran, err)
	}
	if got := other.AutomaticStatus("mods"); got.Pending != 2 || !got.Checked.Equal(e.Now()) || got.Completed.IsZero() {
		t.Fatal(got)
	}
	e.Advance(24*time.Hour - time.Second)
	if e.App.AutomaticDue("mods") {
		t.Fatal("early check")
	}
	e.Advance(time.Second)
	// A nested second window must see the committed claim before the first starts I/O.
	ran, err = e.App.RunAutomatic(ctx, "mods", func(context.Context) (int, string, error) {
		if ran, err := other.RunAutomatic(ctx, "mods", check); ran || err != nil {
			t.Fatal("duplicate check", ran, err)
		}
		return 0, "check complete", nil
	})
	if !ran || err != nil || calls != 1 {
		t.Fatal(ran, err, calls)
	}
	e.MustRun("config", "set", "updates.auto", "off")
	e.Advance(30 * 24 * time.Hour)
	for _, kind := range app.AutomaticKinds {
		if e.App.AutomaticDue(kind) {
			t.Fatal("disabled", kind)
		}
	}
	e.MustRun("config", "set", "updates.auto", "on")
	e.MustRun("config", "set", "updates.interval", "frequent")
	if got := e.App.AutomaticInterval("tools"); got != 84*time.Hour {
		t.Fatal(got)
	}
	cancelled, cancel := context.WithCancel(ctx)
	cancel()
	if ran, err := e.App.RunAutomatic(cancelled, "tools", check); ran || !errors.Is(err, context.Canceled) {
		t.Fatal(ran, err)
	}
}

func TestAutomaticCommunityDataConditionalChecksAndFailure(t *testing.T) {
	t.Parallel()
	e := testkit.New(t)
	conditional := false
	fail := false
	calls := 0
	modified := "Wed, 21 Oct 2026 07:28:00 GMT"
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		if fail {
			http.Error(w, "offline", http.StatusServiceUnavailable)
			return
		}
		if conditional {
			if r.Header.Get("If-None-Match") != `"fixture"` || r.Header.Get("If-Modified-Since") != modified {
				t.Error("conditional headers missing", r.Header)
			}
			w.WriteHeader(304)
			return
		}
		w.Header().Set("ETag", `"fixture"`)
		w.Header().Set("Last-Modified", modified)
		switch r.URL.Path {
		case "/rules":
			io.WriteString(w, `{"timestamp":1,"rules":{}}`)
		case "/steamdb":
			io.WriteString(w, `{"version":1,"database":{}}`)
		case "/replacements":
			io.WriteString(w, `{"version":"one","rules":[]}`)
		case "/noversionwarning":
			io.WriteString(w, `<ModIdsToFix><li>tester.a</li></ModIdsToFix>`)
		}
	}))
	defer srv.Close()
	for _, ds := range app.Datasets {
		e.MustRun("config", "set", "data."+ds.Key+".url", srv.URL+"/"+ds.Key)
	}
	if ran, err := e.App.RunAutomatic(context.Background(), "data", nil); !ran || err != nil {
		t.Fatal(ran, err)
	}
	first := e.App.DataStatus()["rules"]
	original, err := os.ReadFile(filepath.Join(e.Home, "cache", "communityRules.json"))
	if err != nil {
		t.Fatal(err)
	}
	e.Advance(24 * time.Hour)
	conditional = true
	if ran, err := e.App.RunAutomatic(context.Background(), "data", nil); !ran || err != nil {
		t.Fatal(ran, err)
	}
	second := e.App.DataStatus()["rules"]
	if !second.Checked.After(first.Checked) || !second.Fetched.Equal(first.Fetched) || calls != 8 {
		t.Fatal("304 sidecar", first, second, calls)
	}
	if e.App.AutomaticDue("data") {
		t.Fatal("304 remains due")
	}
	e.Advance(24 * time.Hour)
	fail = true
	if _, err := e.App.RunAutomatic(context.Background(), "data", nil); err == nil {
		t.Fatal("failure hidden")
	}
	got, _ := os.ReadFile(filepath.Join(e.Home, "cache", "communityRules.json"))
	if string(got) != string(original) || !e.App.DataStatus()["rules"].Checked.Equal(second.Checked) {
		t.Fatal("failure changed stored data")
	}
	if e.App.AutomaticDue("data") {
		t.Fatal("failed fetch retried immediately")
	}
	if s := e.App.AutomaticStatus("data"); s.State != "stored data kept" || s.Pending != 0 {
		t.Fatal(s)
	}
}

func TestAutomaticSteamCMDModsCheckOnlyAndKeepsPendingOffline(t *testing.T) {
	t.Parallel()
	e := testkit.New(t)
	e.AddEnv(true)
	folder := filepath.Join(e.SteamCMD, "1002")
	e.WriteMod(folder, testkit.Sample("tester.cmd", "CMD fixture"))
	if err := subscribe.Write(folder, &subscribe.Record{Kind: "steamcmd", WorkshopID: "1002", InstalledAt: e.Now()}); err != nil {
		t.Fatal(err)
	}
	e.MustRun("scan")
	calls := 0
	fail := false
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		if fail {
			http.Error(w, "offline", http.StatusServiceUnavailable)
			return
		}
		fmt.Fprintf(w, `{"response":{"publishedfiledetails":[{"publishedfileid":"1002","result":1,"time_updated":%d}]}}`, e.Now().Add(time.Hour).Unix())
	}))
	defer server.Close()
	e.App.SteamAPI = server.URL
	downloads := 0
	e.App.SteamCMDRun = func(string, []string) (string, error) { downloads++; return "", errors.New("must not download") }
	// A game running must not prevent a metadata-only check.
	e.App.GameProbe = func(string) *app.GameRun { return &app.GameRun{PID: 42} }
	if ran, err := e.App.RunAutomatic(context.Background(), "mods", nil); !ran || err != nil {
		t.Fatal(ran, err)
	}
	if s := e.App.AutomaticStatus("mods"); s.Pending != 1 {
		t.Fatal(s)
	}
	e.Advance(24 * time.Hour)
	fail = true
	if _, err := e.App.RunAutomatic(context.Background(), "mods", nil); err == nil {
		t.Fatal("offline check succeeded")
	}
	// The failed request is sent once more.
	if s := e.App.AutomaticStatus("mods"); s.Pending != 1 || calls != 3 || downloads != 0 {
		t.Fatal(s, calls, downloads)
	}
	if _, err := e.App.UpdateSubscriptions(nil, false); err == nil || !strings.Contains(err.Error(), "Game running (pid") {
		t.Fatal("update allowed while game runs", err)
	}
}

type automaticTestTransport func(*http.Request) (*http.Response, error)

func (f automaticTestTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestAutomaticToolVersionsAndOfflineRetention(t *testing.T) {
	t.Parallel()
	e := testkit.New(t)
	e.App.SteamCMDNoPath, e.App.ToddsNoPath = true, true
	e.App.TextureEncoder = &texEnc{}
	steam := filepath.Join(e.App.LocalDir(), "steamcmd")
	e.WriteFile(filepath.Join(steam, deps.SteamCMDExecutable()), "fixture executable")
	e.WriteFile(filepath.Join(steam, "package", func() string {
		switch runtime.GOOS {
		case "linux":
			return "steam_cmd_linux.installed"
		case "darwin":
			return "steam_cmd_osx.installed"
		}
		return "steam_cmd_win32.installed"
	}()), `"steam_cmd_win32" { "version" "100" }`)
	e.WriteFile(filepath.Join(e.App.LocalDir(), "todds", textures.ToddsExecutable), "fixture encoder")
	failed := false
	calls := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		if failed {
			http.Error(w, "offline", http.StatusServiceUnavailable)
			return
		}
		switch r.URL.Path {
		case "/steam_cmd_win32", "/steam_cmd_linux", "/steam_cmd_osx":
			io.WriteString(w, `"steam_cmd_win32" { "version" "101" }`)
		case "/repos/todds-encoder/todds/releases/latest":
			io.WriteString(w, `{"tag_name":"0.5.0"}`)
		default:
			t.Error("unexpected tool download", r.URL)
			http.Error(w, "unexpected", 500)
		}
	}))
	defer srv.Close()
	base := e.App.HTTP.Transport
	e.App.HTTP.Transport = automaticTestTransport(func(r *http.Request) (*http.Response, error) {
		if strings.Contains(r.URL.Host, "steamstatic.com") || r.URL.Host == "api.github.com" {
			req, err := http.NewRequestWithContext(r.Context(), r.Method, srv.URL+r.URL.Path, nil)
			if err != nil {
				return nil, err
			}
			return base.RoundTrip(req)
		}
		return base.RoundTrip(r)
	})
	if ran, err := e.App.RunAutomatic(context.Background(), "tools", nil); !ran || err != nil {
		t.Fatal(ran, err)
	}
	if s := e.App.ToolUpdate("steamcmd"); !s.Pending || s.Installed != "100" || s.Latest != "101" || !s.Compatible {
		t.Fatal(s)
	}
	if s := e.App.ToolUpdate("todds"); !s.Pending || s.Compatible || s.Latest != "0.5.0" {
		t.Fatal(s)
	}
	if s := e.App.AutomaticStatus("tools"); s.Pending != 2 || calls != 2 {
		t.Fatal(s, calls)
	}
	failed = true
	e.Advance(7 * 24 * time.Hour)
	if _, err := e.App.RunAutomatic(context.Background(), "tools", nil); err == nil {
		t.Fatal("offline success")
	}
	if s := e.App.ToolUpdate("steamcmd"); !s.Pending || s.Latest != "101" {
		t.Fatal("discarded pending update", s)
	}
	if s := e.App.ToolUpdate("todds"); !s.Pending || s.Compatible {
		t.Fatal("offline check discarded compatibility restriction", s)
	}
	b, _ := os.ReadFile(filepath.Join(steam, deps.SteamCMDExecutable()))
	if string(b) != "fixture executable" {
		t.Fatal("check changed tool")
	}
}

// A check whose window was killed leaves only its lease: the record still shows the last
// finished check, says the check was interrupted once the lease is stale, and the check is
// due again then instead of a whole interval later. Another writer of the record during a
// check (the pending count after an update) no longer drops the check's result (16 §2.16).
func TestAutomaticLeaseSurvivesKillAndOtherWriters(t *testing.T) {
	t.Parallel()
	e := testkit.New(t)
	ctx := context.Background()
	if ran, err := e.App.RunAutomatic(ctx, "mods", func(context.Context) (int, string, error) { return 1, "check complete", nil }); !ran || err != nil {
		t.Fatal(ran, err)
	}
	finished := e.App.AutomaticStatus("mods").Checked
	e.Advance(24 * time.Hour)

	done := make(chan struct{})
	go func() {
		defer close(done)
		e.App.RunAutomatic(ctx, "mods", func(context.Context) (int, string, error) {
			runtime.Goexit() // the window is killed mid-check
			return 0, "", nil
		})
	}()
	<-done
	s := e.App.AutomaticStatus("mods")
	if s.State != "checking" || !s.Checked.Equal(finished) || s.Lease == "" {
		t.Fatalf("claimed record: %+v", s)
	}
	if e.App.AutomaticDue("mods") {
		t.Fatal("due while another window holds the check")
	}
	e.Advance(31 * time.Minute)
	if s := e.App.AutomaticStatus("mods"); s.State != "check interrupted" {
		t.Fatal("stale lease shown as", s.State)
	}
	if !e.App.AutomaticDue("mods") {
		t.Fatal("a killed check delays the next one")
	}

	// A subscription update records its pending count while the check runs.
	ran, err := e.App.RunAutomatic(ctx, "mods", func(context.Context) (int, string, error) {
		st := e.App.AutomaticStatus("mods")
		st.Pending = 7
		b, _ := json.Marshal(st)
		if err := e.App.Store.SetMeta("automatic:mods", string(b)); err != nil {
			t.Fatal(err)
		}
		return 3, "check complete", nil
	})
	if !ran || err != nil {
		t.Fatal(ran, err)
	}
	if s := e.App.AutomaticStatus("mods"); s.State != "check complete" || s.Pending != 3 || s.Lease != "" || !s.Checked.After(finished) {
		t.Fatalf("result dropped: %+v", s)
	}
}

// #57 for SteamCMD copies: a newer Workshop time with the manifest the copy's ACF already
// names is a page edit, not an update; a new manifest is one.
func TestSteamCMDPageEditIsNotPending(t *testing.T) {
	t.Parallel()
	e := testkit.New(t)
	e.AddEnv(true)
	folder := filepath.Join(e.SteamCMD, "1002")
	e.WriteMod(folder, testkit.Sample("tester.cmdpage", "CMD page edit"))
	e.WriteFile(filepath.Join(filepath.Dir(filepath.Dir(e.SteamCMD)), "appworkshop_294100.acf"), fmt.Sprintf(
		"\"AppWorkshop\"\n{\n\t\"appid\"\t\t\"294100\"\n\t\"WorkshopItemsInstalled\"\n\t{\n\t\t\"1002\"\n\t\t{\n\t\t\t\"size\"\t\t\"100\"\n\t\t\t\"timeupdated\"\t\t\"%d\"\n\t\t\t\"manifest\"\t\t\"777\"\n\t\t}\n\t}\n}\n", e.Now().Unix()))
	if err := subscribe.Write(folder, &subscribe.Record{Kind: "steamcmd", WorkshopID: "1002", InstalledAt: e.Now()}); err != nil {
		t.Fatal(err)
	}
	e.MustRun("scan")
	manifest := "777"
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprintf(w, `{"response":{"publishedfiledetails":[{"publishedfileid":"1002","result":1,"time_updated":%d,"hcontent_file":"%s"}]}}`, e.Now().Add(time.Hour).Unix(), manifest)
	}))
	defer server.Close()
	e.App.SteamAPI = server.URL
	for _, tc := range []struct {
		manifest string
		want     int
	}{{"777", 0}, {"778", 1}} {
		manifest = tc.manifest
		if err := e.App.CheckSubscriptionSource(app.LibSteamCMD); err != nil {
			t.Fatal(err)
		}
		if n, err := e.App.PendingSubscriptionUpdates(); err != nil || n != tc.want {
			t.Fatalf("manifest %s: %d pending (%v), want %d", tc.manifest, n, err, tc.want)
		}
	}
}

// A check whose window was killed says so at once and is due again, not when its lease runs
// out half an hour later: by then the next window had run it and nothing told of it (16
// §2.16; VM round 13, finding 3). A lease of a process that still runs, or one an earlier
// release wrote without its process, holds as before.
func TestRule16KilledCheckIsInterruptedAtOnce(t *testing.T) {
	t.Parallel()
	e := testkit.New(t)
	dead := testhide.Cmd(exec.Command(os.Args[0], "-test.run=^$"))
	if err := dead.Run(); err != nil {
		t.Fatal(err)
	}
	set := func(by string) app.AutomaticStatus {
		t.Helper()
		b, _ := json.Marshal(app.AutomaticStatus{Kind: "mods", State: "checking", Lease: e.Now().UTC().Format(time.RFC3339Nano), LeaseBy: by})
		if err := e.App.Store.SetMeta("automatic:mods", string(b)); err != nil {
			t.Fatal(err)
		}
		return e.App.AutomaticStatus("mods")
	}
	for by, state := range map[string]string{
		fmt.Sprintf("%d.123", dead.Process.Pid): "check interrupted",
		fmt.Sprintf("%d.0", os.Getpid()):        "checking",
		"":                                      "checking",
	} {
		if s := set(by); s.State != state || s.Started().IsZero() {
			t.Errorf("claimed by %q: %+v, want %s", by, s, state)
		}
		if due := e.App.AutomaticDue("mods"); due != (state == "check interrupted") {
			t.Errorf("claimed by %q: due %v", by, due)
		}
	}
	set("")
	e.Advance(31 * time.Minute)
	ran, err := e.App.RunAutomatic(context.Background(), "mods", func(context.Context) (int, string, error) {
		if s := e.App.AutomaticStatus("mods"); s.State != "checking" || !strings.HasPrefix(s.LeaseBy, fmt.Sprintf("%d.", os.Getpid())) {
			t.Errorf("a running check: %+v", s)
		}
		return 0, "check complete", nil
	})
	if s := e.App.AutomaticStatus("mods"); !ran || err != nil || s.State != "check complete" || s.LeaseBy != "" {
		t.Errorf("after the check: %v %v %+v", ran, err, s)
	}
}
