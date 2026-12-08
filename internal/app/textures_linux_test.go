package app_test

import (
	"archive/zip"
	"bytes"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/deps"
	"github.com/ToumanLin/RimArcho/internal/testkit"
	"github.com/ToumanLin/RimArcho/internal/textures"
	"github.com/ToumanLin/RimArcho/internal/view"
)

// 10 §2, 17 §2.2: where the system's libstdc++ is too old for the pinned todds release,
// Linux offers no download and says how to provide todds instead.
func TestLinuxToddsOldSystemNeverDownloads(t *testing.T) {
	e := testkit.New(t)
	e.App.ToddsSystem = func() bool { return false }
	requests := 0
	srv := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { requests++ }))
	defer srv.Close()
	e.App.ToddsZip = srv.URL
	e.App.ToddsNoPath = true
	if offer := e.App.OfferTodds(); offer.URL != "" || offer.Bytes != 0 {
		t.Fatalf("download offered: %+v", offer)
	}
	if _, err := e.App.InstallTodds(); !errors.Is(err, app.ErrNoTodds) {
		t.Fatalf("install: %v", err)
	}
	if _, err := e.App.InstallDep(deps.Todds, nil); !errors.Is(err, app.ErrNoTodds) {
		t.Fatalf("dependency install: %v", err)
	}
	if _, err := e.App.OfferDep(deps.Todds); !errors.Is(err, app.ErrNoTodds) {
		t.Fatalf("dependency offer: %v", err)
	}
	if requests != 0 {
		t.Fatalf("made %d network requests", requests)
	}
	if info := e.App.Deps().Status(deps.Todds); info.Installable || info.OK || !strings.Contains(info.Err, "PATH") {
		t.Fatalf("missing guidance: %+v", info)
	}
	for _, lang := range []string{"en", "zh"} {
		view.SetLang(lang)
		page := view.TexturePageInfo(e.App, app.TexPlan, 100, e.App.TextureTool(), 0)
		if page.Offer != "" || page.ToolOK || page.Tool == "" || !strings.Contains(page.Tool, "textures.todds") {
			t.Fatalf("%s: %+v", lang, page)
		}
		if lang == "en" && !strings.Contains(page.Tool, textures.ToddsMissing) {
			t.Fatal(page.Tool)
		}
		if lang == "zh" && strings.Contains(page.Tool, "Texture optimisation needs") {
			t.Fatal("missing translation")
		}
	}
	view.SetLang("en")
	output := e.MustRun("textures", "tool")
	if strings.Contains(output, "--install") || strings.Contains(output, "download:") || !strings.Contains(output, "PATH") {
		t.Fatal(output)
	}
}

// 10 §2, 17 §2.2: where the pinned release runs, Linux downloads it like Windows: the
// program keeps its executable bit, must report 0.4.1, and a copy that does not start
// is removed and explained.
func TestLinuxToddsDownloads(t *testing.T) {
	for _, tc := range []struct {
		name, script, want string
	}{
		{"runs", "#!/bin/sh\necho 'todds 0.4.1'\n", ""},
		{"too old a system", "#!/bin/sh\necho \"version GLIBCXX_3.4.32 not found\" >&2\nexit 1\n", "does not start on this system"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e := testkit.New(t)
			var zb bytes.Buffer
			zw := zip.NewWriter(&zb)
			w, _ := zw.CreateHeader(&zip.FileHeader{Name: "todds", Method: zip.Deflate})
			w.Write([]byte(tc.script))
			zw.Close()
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.Write(zb.Bytes()) }))
			defer srv.Close()
			e.App.ToddsZip = srv.URL
			if offer := e.App.OfferTodds(); offer.URL == "" || offer.Bytes != textures.ToddsZipSize {
				t.Fatalf("no download offered: %+v", offer)
			}
			if tool := e.App.TextureTool(); tool.Err != textures.ToddsNotInstalled {
				t.Fatal(tool.Err)
			}
			exe, err := e.App.InstallDep(deps.Todds, nil)
			if tc.want != "" {
				if err == nil || !strings.Contains(err.Error(), tc.want) || !strings.Contains(err.Error(), "textures.todds") {
					t.Fatal(err)
				}
				if _, statErr := os.Stat(filepath.Join(e.App.ToddsDir(), "todds")); !os.IsNotExist(statErr) {
					t.Fatal("a todds that does not start was kept")
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			info, err := os.Stat(exe)
			if err != nil || info.Mode()&0o111 == 0 {
				t.Fatal("not executable", err)
			}
			if tool := e.App.TextureTool(); tool.Err != "" || tool.Version != textures.ToddsVersion {
				t.Fatalf("%+v", tool)
			}
		})
	}
}
