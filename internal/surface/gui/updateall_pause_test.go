//go:build windows || cgo

package gui

import (
	"path/filepath"
	"sync/atomic"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/testkit"
	"github.com/ToumanLin/RimArcho/internal/view"
)

// TestRule16UpdateAllSinglePause: a confirmation opened before a downgrade
// must not turn Update All into an explicit one-copy Sync (16 §2.9).
func TestRule16UpdateAllSinglePause(t *testing.T) {
	e := testkit.New(t)
	e.WriteMod(filepath.Join(e.SteamCMD, "8101"), testkit.Sample("tester.paused", "Paused"))
	e.AddEnv(true)
	e.MustRun("scan")
	ss, err := e.App.Subscriptions()
	if err != nil || len(ss) != 1 {
		t.Fatal(ss, err)
	}
	var ran atomic.Bool
	e.App.FindTool = func(string) (string, bool) { return filepath.Join(e.Root, "steamcmd.exe"), true }
	e.App.SteamCMDRun = func(string, []string) (string, error) { ran.Store(true); return "", nil }
	api := NewAPI(e.App, func(string, any) {})
	t.Cleanup(api.Close)
	refs := []string{ss[0].Ref}
	if p, err := api.SubscriptionUpdateAllPreview(refs); err != nil || !p.Apply {
		t.Fatal(p, err)
	}
	if err := e.App.Store.SetMeta("workshop:paused:"+ss[0].Mod.ID, "87"); err != nil {
		t.Fatal(err)
	}
	if _, err := api.LibraryDo(view.TaskSubUpdateAll, refs); err != nil {
		t.Fatal(err)
	}
	if task := endedTask(t, api, view.TaskSubUpdateAll); task.State != app.TaskFailed || ran.Load() {
		t.Fatal(task, ran.Load())
	}
	if p, err := api.SubscriptionUpdateAllPreview(refs); err != nil || p.Apply {
		t.Fatal(p, err)
	}
	if p, err := api.SubscriptionUpdatePreview(refs); err != nil || !p.Apply {
		t.Fatal(p, err)
	}
}
