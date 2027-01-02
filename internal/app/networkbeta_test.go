package app_test

import (
	"context"
	"crypto/sha256"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/cmds"
	"github.com/ToumanLin/RimArcho/internal/selfupdate"
	"github.com/ToumanLin/RimArcho/internal/store"
	"github.com/ToumanLin/RimArcho/internal/testkit"
)

// TestRule17NetworkBeta: joining is a separate player choice, research withdrawal
// clears it and only the matching stable base can roll back a test build (17 §5.1).
func TestRule17NetworkBeta(t *testing.T) {
	e := testkit.New(t)
	a := e.App
	a.SelfVersion = "1.3.3"
	if a.NetworkBetaChosen() || cmds.SetSetting(a, "network.beta", "on") == nil {
		t.Fatal("beta without research")
	}
	e.MustRun("config", "set", "network.research", "on")
	if _, code := cmds.ExecuteContext(cmds.ForMCP(context.Background()), a, []string{"config", "set", "network.beta", "on"}); code == 0 || a.NetworkBetaChosen() {
		t.Fatal("agent enrolled")
	}
	e.MustRun("config", "set", "network.beta", "on")
	if !a.NetworkBetaChosen() {
		t.Fatal("not enrolled")
	}
	release := func(v string, pre bool) string {
		name := selfupdate.ArchiveName(v, runtime.GOOS, runtime.GOARCH)
		return fmt.Sprintf(`{"tag_name":"v%s","prerelease":%t,"assets":[{"name":"%s","browser_download_url":"https://example.org/a"},{"name":"%s.sha256","browser_download_url":"https://example.org/b"}]}`, v, pre, name, name)
	}
	stable := release("1.3.3", false)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/latest") {
			fmt.Fprint(w, stable)
			return
		}
		fmt.Fprintf(w, "[%s,%s,%s,%s,%s,%s]", release("1.3.6-network.1", true), stable, release("1.3.4-network.1", true), release("1.3.4-network.2", true), release("2.0.0-rc1", true), release("1.3.4-network.3", false))
	}))
	defer srv.Close()
	a.SelfUpdateAPI = srv.URL
	a.HTTP = srv.Client()
	check := func(want string) {
		t.Helper()
		n, state, err := a.CheckSelfUpdate(context.Background())
		if err != nil || n != 1 || a.SelfUpdatePending() == nil || a.SelfUpdatePending().Version != want {
			t.Fatal(want, n, state, err, a.SelfUpdateInfo())
		}
	}
	check("1.3.4-network.2")
	if err := cmds.SetGuideNetworkChoices(a, "off", "off", "off", "off"); err != nil {
		t.Fatal(err)
	}
	if err := cmds.SaveOptIns(a, []string{"network.research"}, []string{"network.research"}); err != nil || !a.ResearchChosen() || a.NetworkBetaChosen() {
		t.Fatal("guide consent revived beta", err)
	}
	e.MustRun("config", "set", "network.beta", "on")
	e.MustRun("config", "set", "network.research", "off")
	if a.NetworkBetaChosen() || a.SelfUpdatePending() != nil {
		t.Fatal("left a cached beta pending")
	}
	e.MustRun("config", "set", "network.research", "on")
	if a.NetworkBetaChosen() {
		t.Fatal("enrollment revived")
	}
	a.SelfVersion = "1.3.4-network.2"
	app.SetStableSchema(t, store.SchemaVersion)
	check("1.3.3")
	e.MustRun("config", "set", "network.beta", "on")
	if a.SelfUpdatePending() != nil {
		t.Fatal("rollback still pending")
	}
}

// Both directions run the real installer on a disposable release and fake programs.
func TestNetworkBetaRoundTrip(t *testing.T) {
	app.SetStableSchema(t, store.SchemaVersion)
	if !app.SelfUpdateSupported() {
		t.Skip("no installer")
	}
	const stable = "1.3.3"
	const preview = "1.3.4-network.1"
	for _, tc := range []struct{ from, to, mode string }{
		{stable, preview, "join"}, {preview, stable, "leave"}, {stable, preview, "checksum"}, {stable, preview, "withdraw"},
		{stable, preview, "auto"}, {preview, stable, "auto-return"}, {stable, preview, "auto-cancel"},
		{stable, preview, "auto-game"}, {stable, preview, "auto-busy"}, {stable, preview, "auto-tamper"}, {stable, preview, "auto-rollback"},
		{stable, preview, "auto-invalid"}, {stable, preview, "auto-disabled"},
	} {
		t.Run(tc.mode, func(t *testing.T) {
			e := testkit.New(t)
			e.AddEnv(true)
			a := e.App
			a.GameProbe = func(string) *app.GameRun { return nil }
			f := newSelfRelease(t)
			f.use(a)
			a.SelfVersion = tc.from
			e.MustRun("config", "set", "usage.ping", "on")
			a.SelfVersionOf = func(context.Context, string) (string, error) { return tc.to, nil }
			e.MustRun("config", "set", "network.research", "on")
			if tc.mode != "leave" {
				e.MustRun("config", "set", "network.beta", "on")
			}
			name := selfupdate.ArchiveName(tc.to, runtime.GOOS, runtime.GOARCH)
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				host := "http://" + r.Host
				meta := fmt.Sprintf(`{"tag_name":"v%s","prerelease":%t,"assets":[{"name":"%s","browser_download_url":"%s/blob","size":%d},{"name":"%s.sha256","browser_download_url":"%s/hash"}]}`, tc.to, tc.to == preview, name, host, len(f.zip), name, host)
				switch r.URL.Path {
				case "/releases":
					fmt.Fprintf(w, "[%s,%s]", meta, strings.ReplaceAll(strings.ReplaceAll(meta, preview, stable), "\"prerelease\":true", "\"prerelease\":false"))
				case "/releases/latest", "/releases/tags/v" + tc.to:
					fmt.Fprint(w, meta)
				case "/blob":
					w.Write(f.zip)
				case "/hash":
					sum := sha256.Sum256(f.zip)
					if tc.mode == "checksum" || tc.mode == "auto-invalid" {
						sum[0] ^= 1
					}
					fmt.Fprintf(w, "%x  %s\n", sum, name)
				default:
					http.NotFound(w, r)
				}
			}))
			defer srv.Close()
			a.SelfUpdateAPI = srv.URL
			a.HTTP = srv.Client()
			ctx := context.Background()
			if strings.HasPrefix(tc.mode, "auto") {
				e.MustRun("config", "set", "updates.auto", "on")
				if tc.mode == "auto-return" {
					e.MustRun("config", "set", "network.research", "off")
				}
				if tc.mode == "auto-disabled" {
					e.MustRun("config", "set", "updates.auto", "off")
				}
				p, err := a.PrepareBetaUpdate(ctx, nil)
				if f.files(t) != allWith("old") {
					t.Fatal("installed before exit")
				}
				if tc.mode == "auto-disabled" || tc.mode == "auto-invalid" {
					if p != nil || (tc.mode == "auto-invalid" && err == nil) {
						t.Fatal(p, err)
					}
					return
				}
				if err != nil || p == nil {
					t.Fatal(p, err, a.BetaUpdateMode())
				}
				srv.Close()
				switch tc.mode {
				case "auto-cancel":
					e.MustRun("config", "set", "network.beta", "off")
				case "auto-game":
					a.GameProbe = func(string) *app.GameRun { return &app.GameRun{PID: 42} }
				case "auto-busy":
					a.SelfOthers = func(string) []*app.GameRun { return []*app.GameRun{{}} }
				case "auto-tamper":
					paths, _ := filepath.Glob(filepath.Join(f.program, app.UpdateDirName, "download", "beta-*", name))
					if len(paths) != 1 || os.WriteFile(paths[0], []byte("changed"), 0600) != nil {
						t.Fatal(paths)
					}
				case "auto-rollback":
					a.SelfVersionOf = func(context.Context, string) (string, error) { return "wrong", nil }
				}
				err = a.ApplyBetaOnExit(p)
				if tc.mode == "auto" {
					if q := a.BuildUsagePing("gui"); q.Beta == nil || q.Beta.OK != 0 {
						t.Fatal("counted before relaunch")
					}
					a.SelfVersion = tc.to
					if q := a.BuildUsagePing("gui"); q.Beta == nil || q.Beta.OK != 1 {
						t.Fatal("target not acknowledged", q.Beta)
					}
				}
				if tc.mode == "auto-rollback" {
					if q := a.BuildUsagePing("gui"); q.Beta == nil || q.Beta.Failed != 1 {
						t.Fatal("rollback not counted", q.Beta)
					}
				}
				if tc.mode == "auto" || tc.mode == "auto-return" {
					if err != nil || f.files(t) != allWith("new") {
						t.Fatal(err)
					}
				} else if err == nil || f.files(t) != allWith("old") {
					t.Fatal(tc.mode, err)
				}
				return
			}
			if n, _, err := a.CheckSelfUpdate(ctx); err != nil || n != 1 {
				t.Fatal(n, err, a.SelfUpdateInfo())
			}
			result, err := a.InstallSelfUpdate(ctx, func(step app.SelfUpdateStep) {
				if tc.mode == "withdraw" && step.Phase == "unpack" {
					e.MustRun("config", "set", "network.research", "off")
				}
			})
			if tc.mode == "withdraw" || tc.mode == "checksum" {
				if err == nil || f.files(t) != allWith("old") {
					t.Fatal("invalid swap", err)
				}
				if tc.mode == "withdraw" && !strings.Contains(err.Error(), "channel changed") {
					t.Fatal(err)
				}
				return
			}
			if err != nil || result.To != tc.to || f.files(t) != allWith("new") {
				t.Fatal(result, err)
			}
		})
	}
}
