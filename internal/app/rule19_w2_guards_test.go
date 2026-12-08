package app_test

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/deps"
	"github.com/ToumanLin/RimArcho/internal/updatechannel"
)

// 19 §6 "Anonymous download": a game that starts while SteamCMD downloads the Monitor
// defers the install: nothing is copied, the scratch folder is deleted, and the next check
// installs it.
func TestRule19MonitorFetchDefersForAGameThatStarts(t *testing.T) {
	e := loadoutEnv(t)
	scanNow(t, e)
	t.Setenv(updatechannel.MonitorItemEnv, "12345")
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `{"response":{"publishedfiledetails":[{"publishedfileid":"12345","result":1,"time_updated":1790000000}]}}`)
	}))
	defer srv.Close()
	e.App.SteamAPI, e.App.HTTP = srv.URL, srv.Client()
	e.WriteFile(filepath.Join(e.App.SteamCMDDir(), deps.SteamCMDExecutable()), "fake")
	e.App.SteamCMDNoPath = true
	running := false
	e.App.GameProbe = func(string) *app.GameRun {
		if running {
			return &app.GameRun{PID: 42}
		}
		return nil
	}
	e.App.SteamCMDRun = func(exe string, args []string) (string, error) {
		item := filepath.Join(args[slices.Index(args, "+force_install_dir")+1], "steamapps", "workshop", "content", "294100", "12345")
		if err := os.CopyFS(item, os.DirFS(monitorBundle(t, e, "0.12.0"))); err != nil {
			t.Error(err)
		}
		running = true // the game starts during the download
		return "Success. Downloaded item 12345", nil
	}
	f, err := e.App.FetchMonitorAnonymous(context.Background())
	if err != nil || !f.Downloaded || f.Copied || !strings.Contains(f.Skipped, "game started during the download") {
		t.Fatalf("fetch while a game started: %+v %v", f, err)
	}
	if ents, _ := os.ReadDir(monitorDir(e)); len(ents) != 0 {
		t.Errorf("installed while a game runs: %v", ents)
	}
	if _, err := os.Stat(filepath.Join(e.App.LocalDir(), "monitor-download")); !os.IsNotExist(err) {
		t.Errorf("scratch folder left behind: %v", err)
	}
	e.App.SteamCMDRun = func(exe string, args []string) (string, error) {
		item := filepath.Join(args[slices.Index(args, "+force_install_dir")+1], "steamapps", "workshop", "content", "294100", "12345")
		if err := os.CopyFS(item, os.DirFS(monitorBundle(t, e, "0.12.0"))); err != nil {
			t.Error(err)
		}
		return "Success. Downloaded item 12345", nil
	}
	running = false // the game was closed
	f, err = e.App.FetchMonitorAnonymous(context.Background())
	if err != nil || !f.Copied {
		t.Fatalf("the next check: %+v %v", f, err)
	}
}

// 19 §6 "Bundle": the bundled Monitor is looked for in monitor/ArchoMonitor beside the
// executable first, then, in a development build, in monitor/out/ArchoMonitor in the
// working directory or a folder above it.
func TestRule19FindMonitorSearchOrder(t *testing.T) {
	e := loadoutEnv(t)
	t.Setenv("RIMARCHO_MONITOR", "")
	e.App.MonitorBundle = ""
	src := monitorBundle(t, e, "0.9.0")
	top := filepath.Join(e.Root, "rule19-repo")
	built := filepath.Join(top, "monitor", "out", "ArchoMonitor")
	if err := os.CopyFS(built, os.DirFS(src)); err != nil {
		t.Fatal(err)
	}
	wd := filepath.Join(top, "cmd", "archo")
	if err := os.MkdirAll(wd, 0o755); err != nil {
		t.Fatal(err)
	}
	t.Chdir(wd)
	b, tried := e.App.FindMonitor()
	if b == nil || !strings.EqualFold(filepath.Clean(b.Dir), filepath.Clean(built)) || b.Version != "0.9.0" {
		t.Fatalf("found %+v, tried %v", b, tried)
	}
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	if len(tried) == 0 || tried[0] != filepath.Join(filepath.Dir(exe), "monitor", "ArchoMonitor") {
		t.Errorf("first place tried: %v; want monitor/ArchoMonitor beside the executable", tried)
	}
}

// 19 §6 "Commands": a failed Monitor step does not fail `archo scan`; the scan's output
// says `monitor: error: …`.
func TestRule19ScanGoesOnWhenTheMonitorFails(t *testing.T) {
	t.Parallel()
	e := loadoutEnv(t)
	bundle := monitorBundle(t, e, "0.9.0")
	e.App.MonitorBundle = bundle
	// a link in the bundle whose target is gone: the bundle cannot be read
	gone := filepath.Join(e.Root, "rule19-gone")
	e.MkdirAll(gone)
	e.Junction(filepath.Join(bundle, "Broken"), gone)
	if err := os.Remove(gone); err != nil {
		t.Fatal(err)
	}
	out, code := e.Run("scan")
	if code != 0 {
		t.Fatalf("archo scan exited %d:\n%s", code, out)
	}
	if !strings.Contains(out, "monitor: error: ") || !strings.Contains(out, "scan:") {
		t.Errorf("archo scan output:\n%s", out)
	}
}
