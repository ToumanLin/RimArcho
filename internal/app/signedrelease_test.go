package app_test

import (
	"context"
	"errors"
	"github.com/ToumanLin/RimArcho/internal/app"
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
