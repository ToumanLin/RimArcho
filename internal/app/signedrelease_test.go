package app_test

import (
	"context"
	"errors"
	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/store"
	"github.com/ToumanLin/RimArcho/internal/testkit"
	"net/http"
	"runtime"
	"testing"
)

// TestRule17SignedInstall: with GitHub offline and no Steam tools, signed
// stable payloads can replace a synthetic install only with existing consent;
// explicit GitHub-only, bad bytes and a newer installation stay put (17 §5.1).
func TestRule17SignedInstall(t *testing.T) {
	if runtime.GOOS != "windows" || runtime.GOARCH != "amd64" {
		t.Skip("Windows x64")
	}
	for _, mode := range []string{"auto", "manual", "corrupt", "github", "newer", "off"} {
		t.Run(mode, func(t *testing.T) {
			e := testkit.New(t)
			e.AddEnv(true)
			a := e.App
			a.GameProbe = func(string) *app.GameRun { return nil }
			f := newSelfRelease(t)
			f.use(a)
			a.SelfVersion = "1.3.2"
			if mode == "newer" {
				a.SelfVersion = "1.3.4"
			}
			a.SelfVersionOf = func(context.Context, string) (string, error) { return "1.3.3", nil }
			a.HTTP = &http.Client{Transport: selfTransport(func(*http.Request) (*http.Response, error) { return nil, errors.New("offline") })}
			a.SteamAPI = f.srv.URL
			app.UseSignedFixture(a, "1.3.3", f.zip, mode == "corrupt")
			ctx := context.Background()
			if mode == "manual" {
				n, _, err := a.CheckSelfUpdate(ctx)
				if err != nil || n != 1 {
					t.Fatal(n, err)
				}
				if _, err = a.InstallSelfUpdate(ctx, nil); err != nil {
					t.Fatal(err)
				}
			} else {
				if mode != "off" {
					e.MustRun("config", "set", "network.research", "on")
					e.MustRun("config", "set", "network.beta", "on")
				}
				if mode == "github" {
					if err := a.Store.SetMeta("cfg:updates.source", "github"); err != nil {
						t.Fatal(err)
					}
				}
				p, err := a.PrepareBetaUpdate(ctx, nil)
				if f.files(t) != allWith("old") {
					t.Fatal("early install")
				}
				if mode != "auto" {
					if p != nil || ((mode == "github" || mode == "corrupt") && err == nil) {
						t.Fatal(p, err)
					}
					return
				}
				if err != nil || p == nil {
					t.Fatal(err, p)
				}
				if err = a.ApplyBetaOnExit(p); err != nil {
					t.Fatal(err)
				}
			}
			if f.files(t) != allWith("new") {
				t.Fatal("not installed")
			}
		})
	}
}

// TestRule17IndependentPreview: opt-in, offline preview install on exit and
// return to the exact stable base use the normal installer, never a later
// preview without its rollback build (17 §5.1).
func TestRule17IndependentPreview(t *testing.T) {
	if runtime.GOOS != "windows" || runtime.GOARCH != "amd64" {
		t.Skip("Windows x64")
	}
	for _, mode := range []string{"join", "leave", "mismatch", "off", "revoked"} {
		t.Run(mode, func(t *testing.T) {
			e := testkit.New(t)
			e.AddEnv(true)
			a := e.App
			a.GameProbe = func(string) *app.GameRun { return nil }
			f := newSelfRelease(t)
			f.use(a)
			from, to := "1.3.3", "1.3.4-network.1"
			if mode == "leave" {
				from, to = to, from
				app.SetStableSchema(t, store.SchemaVersion) // 1.3.3 can open the data
			}
			a.SelfVersion = from
			a.SelfVersionOf = func(context.Context, string) (string, error) { return to, nil }
			a.HTTP = &http.Client{Transport: selfTransport(func(*http.Request) (*http.Response, error) { return nil, errors.New("offline") })}
			a.SteamAPI = f.srv.URL
			v := "1.3.4-network.1"
			if mode == "mismatch" {
				v = "1.3.5-network.1"
			}
			app.UsePreviewFixture(a, "1.3.3", v, f.zip)
			if mode != "off" {
				e.MustRun("config", "set", "network.research", "on")
				e.MustRun("config", "set", "network.beta", "on")
				if mode == "leave" {
					e.MustRun("config", "set", "network.research", "off")
				}
			}
			ctx := context.Background()
			p, err := a.PrepareBetaUpdate(ctx, nil)
			if err != nil || f.files(t) != allWith("old") {
				t.Fatal(err)
			}
			if mode == "off" || mode == "mismatch" {
				if p != nil {
					t.Fatal("unexpected preview")
				}
				return
			}
			if p == nil {
				t.Fatal("not prepared", a.BetaUpdateMode())
			}
			if mode == "revoked" {
				e.MustRun("config", "set", "network.research", "off")
			}
			err = a.ApplyBetaOnExit(p)
			if mode == "revoked" {
				if err == nil || f.files(t) != allWith("old") {
					t.Fatal(err)
				}
				return
			}
			if err != nil || f.files(t) != allWith("new") {
				t.Fatal(err)
			}
		})
	}
}
