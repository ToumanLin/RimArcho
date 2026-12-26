//go:build windows || cgo

package gui

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/selfupdate"
	"github.com/ToumanLin/RimArcho/internal/testkit"
)

// TestRule17NetworkBetaGUI: a setting change immediately schedules a check,
// while withdrawal and shutdown cancel pending work without awaiting the site (17 §5.1).
func TestRule17NetworkBetaGUI(t *testing.T) {
	if runtime.GOOS == "darwin" {
		t.Skip("fixture is not an application bundle")
	}
	e := testkit.New(t)
	a := e.App
	a.SelfProgram = t.TempDir()
	if err := os.WriteFile(filepath.Join(a.SelfProgram, selfupdate.Files[0]), []byte("old"), 0755); err != nil {
		t.Fatal(err)
	}
	a.SelfVersion = "1.3.3"
	a.GameProbe = func(string) *app.GameRun { return nil }
	entered := make(chan struct{}, 2)
	canceled := make(chan struct{}, 2)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		entered <- struct{}{}
		select {
		case <-r.Context().Done():
			canceled <- struct{}{}
		case <-time.After(8 * time.Second):
			t.Error("request not canceled")
		}
	}))
	defer srv.Close()
	a.SelfUpdateAPI = srv.URL
	a.HTTP = srv.Client()
	api := newAPI(a)
	defer api.Close()
	set := func(k, v string) {
		t.Helper()
		if _, err := api.ApplySetting([]string{"config", "set", k, "{}"}, v); err != nil {
			t.Fatal(k, err)
		}
	}
	wait := func(ch chan struct{}) {
		t.Helper()
		select {
		case <-ch:
		case <-time.After(5 * time.Second):
			t.Fatal("expected a beta lifecycle event")
		}
	}
	set("updates.auto", "on")
	set("network.research", "on")
	if api.beta.mode != "" {
		t.Fatal("research alone started the beta")
	}
	set("network.beta", "on")
	wait(entered)
	set("network.beta", "off")
	wait(canceled)
	set("network.beta", "on")
	wait(entered)
	api.finishBeta()
	wait(canceled)
	api.autoWG.Wait()
	if api.beta.ready != nil || !api.beta.closed {
		t.Fatal("pending update survived close")
	}
}

func TestNetworkBetaManualConsent(t *testing.T) {
	e := testkit.New(t)
	a := e.App
	a.SelfVersion = "1.3.4-network.1"
	e.MustRun("config", "set", "updates.auto", "on")
	e.MustRun("config", "set", "network.research", "on")
	if err := a.Store.SetMeta("cfg:network.beta", "on:1"); err != nil {
		t.Fatal(err)
	}
	if a.NetworkBetaChosen() || a.BetaUpdateMode() != "" {
		t.Fatal("silent installation from old terms")
	}
	if p, err := a.PrepareBetaUpdate(context.Background(), nil); p != nil || err != nil {
		t.Fatal(p, err)
	}
}
