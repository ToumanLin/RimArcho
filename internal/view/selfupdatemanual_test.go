package view_test

import (
	"encoding/json"
	"runtime"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/lanzou"
	"github.com/ToumanLin/RimArcho/internal/selfupdate"
	"github.com/ToumanLin/RimArcho/internal/testkit"
	"github.com/ToumanLin/RimArcho/internal/updatechannel"
	"github.com/ToumanLin/RimArcho/internal/view"
)

// The RimArcho row always offers a ZIP on Windows x64; once the automatic download
// fails it also offers the Lanzou page and password (17 §5.1, 16 §2.14).
func TestSelfUpdateRowSourcesAndManual(t *testing.T) {
	e := testkit.New(t)
	e.App.SelfVersion = "1.0.10"
	record := func(s app.SelfUpdate) {
		b, _ := json.Marshal(s)
		if err := e.App.Store.SetMeta("self-update", string(b)); err != nil {
			t.Fatal(err)
		}
	}
	s := app.SelfUpdate{Checked: e.App.Now().UTC(), State: "new version available", Source: "Lanzou",
		Release: &selfupdate.Release{Version: "1.0.11", Mirror: true, Zip: selfupdate.Asset{Name: selfupdate.ZipName("1.0.11", "windows", "amd64")}},
		Sources: []updatechannel.SourceResult{
			{Source: "github", Status: "failed", Error: "GitHub release lookup failed"},
			{Source: "monitor", Status: "unconfigured"},
			{Source: "lanzou", Status: "ok", Version: "1.0.11"},
		}}
	record(s)
	if got, want := view.SelfUpdateSources(e.App.SelfUpdateInfo()), "GitHub failed  Lanzou 1.0.11"; got != want {
		t.Fatalf("sources %q, want %q", got, want)
	}
	// GitHub alone, answered by a mirror: the row names the mirror (17 §2.2).
	mirrored := app.SelfUpdate{Sources: []updatechannel.SourceResult{{Source: "github", Status: "ok", Version: "1.0.11", Via: "gh-proxy.com"}}}
	if got, want := view.SelfUpdateSources(mirrored), "Through the GitHub mirror gh-proxy.com"; got != want {
		t.Fatalf("mirrored sources %q, want %q", got, want)
	}
	if runtime.GOOS != "windows" {
		return // the install buttons are Windows-only
	}
	it := view.SelfUpdateItem(e.App)
	for _, a := range it.Actions {
		if a.URL != "" {
			t.Fatalf("manual path offered before an automatic download failed: %+v", a)
		}
	}

	if runtime.GOARCH == "amd64" && (len(it.Actions) != 2 || it.Actions[1].Pick != "zip") {
		t.Fatalf("missing direct ZIP action: %+v", it.Actions)
	}
	s.Manual = "1.0.11"
	record(s)
	it = view.SelfUpdateItem(e.App)
	var page, pick bool
	for _, a := range it.Actions {
		switch {
		case a.URL != "":
			page = a.URL == lanzou.DefaultShareURL && a.Copy == lanzou.DefaultPassword
		case a.Pick == "zip":
			pick = len(a.Argv) == 3 && a.Argv[1] == "--from" && a.Argv[2] == "{}" && a.Task == view.TaskSelfUpdate && a.Confirm != ""
		}
	}
	if !page || !pick || it.Actions[0].Label != "Try again" {
		t.Fatalf("manual actions %+v", it.Actions)
	}
	// 16 §2.14: a row that offers an install has no check button beside it
	for _, a := range it.Actions {
		if a.Task == view.TaskSelfCheck {
			t.Fatalf("check offered beside the install: %+v", it.Actions)
		}
	}

	// A newer check result is a new chance for the automatic download.
	s.Manual = "1.0.10"
	record(s)
	for _, a := range view.SelfUpdateItem(e.App).Actions {
		if a.URL != "" {
			t.Fatal("manual path offered for an older failed version")
		}
	}
}

// TestRule16214ZipBeforeCheck: a Windows x64 release can pick a manual ZIP
// before any version lookup, without replacing Check for updates (16 §2.14).
func TestRule16214ZipBeforeCheck(t *testing.T) {
	if runtime.GOOS != "windows" || runtime.GOARCH != "amd64" {
		t.Skip("Windows x64")
	}
	e := testkit.New(t)
	e.App.SelfVersion = "1.3.3"
	actions := view.SelfUpdateItem(e.App).Actions
	if len(actions) != 2 || actions[0].Argv[1] != "--check" || actions[1].Pick != "zip" || actions[1].Confirm == "" || actions[1].Argv[1] != "--from" {
		t.Fatal(actions)
	}
}
