//go:build windows || cgo

package gui_test

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/ToumanLin/RimArcho/internal/surface/gui"
	"github.com/ToumanLin/RimArcho/internal/testkit"
)

// Backup the game installation proposes the folder of the name the copy gets (03 §3.5): with a
// "main-copy" Game Config already there, "RimWorld main-copy-2", not the first copy's folder,
// which the plan refused with nothing on the page (VM round 2A 2026-11-23).
func TestGuideCopyPlanFollowsTheFreeName(t *testing.T) {
	t.Parallel()
	e := testkit.New(t)
	e.WriteModsConfig("1.6.4633", "ludeon.rimworld")
	e.AddEnv(false)
	e.MustRun("env", "add", "main-copy", "--like", "main", "--saves", "own")
	api := gui.NewAPI(e.App, nil)
	defer api.Close()
	p, err := api.GuideCopyPlan("main", "", "", false)
	if err != nil {
		t.Fatal(err)
	}
	if p.Name != "main-copy-2" || filepath.Base(p.Dir) != "RimWorld main-copy-2" {
		t.Fatalf("name %q dir %q", p.Name, p.Dir)
	}
}

// A backup is added beside the game config in use, which stays the one in use (03 §3.5):
// launching afterwards plays the same game as before, not the backup.
func TestRule03BackupKeepsTheCurrentConfig(t *testing.T) {
	t.Parallel()
	e := testkit.New(t)
	e.WriteModsConfig("1.6.4633", "ludeon.rimworld")
	e.AddEnv(false)
	ended := make(chan map[string]any, 1)
	api := gui.NewAPI(e.App, func(name string, data any) {
		if m, ok := data.(map[string]any); ok && name == "copy" && m["end"] == true {
			ended <- m
		}
	})
	defer api.Close()
	if ok, err := api.GuideCopy("main", filepath.Join(e.Root, "backup"), "", false, false); !ok || err != nil {
		t.Fatal(ok, err)
	}
	select {
	case m := <-ended:
		if m["ok"] != true || m["env"] != "main-copy" {
			t.Fatalf("backup: %v", m)
		}
	case <-time.After(time.Minute):
		t.Fatal("the backup did not end")
	}
	if cur, err := e.App.Store.CurrentEnv(); err != nil || cur == nil || cur.Name != "main" {
		t.Fatalf("config in use after a backup: %+v %v", cur, err)
	}
}
