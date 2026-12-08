package app_test

import (
	"archive/zip"
	"bytes"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/deps"
	"github.com/ToumanLin/RimArcho/internal/testkit"
	"github.com/ToumanLin/RimArcho/internal/textures"
	"github.com/ToumanLin/RimArcho/internal/view"
)

// 10 §2, 17 §2.2: until the macOS todds RimArcho built is published (ToddsMacHosted),
// the Mac offers no download, makes no request and says how to provide todds.
func TestMacToddsUnhostedNeverDownloads(t *testing.T) {
	if textures.ToddsMacHosted {
		t.Skip("the macOS todds is hosted")
	}
	e := testkit.New(t)
	e.App.ToddsSystem = nil // what this build decides, not testkit's stand-in
	requests := 0
	srv := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { requests++ }))
	defer srv.Close()
	e.App.ToddsZip = srv.URL
	e.App.ToddsNoPath = true
	if offer := e.App.OfferTodds(); offer.URL != "" {
		t.Fatalf("download offered: %+v", offer)
	}
	if _, err := e.App.InstallDep(deps.Todds, nil); !errors.Is(err, app.ErrNoTodds) {
		t.Fatal(err)
	}
	if info := e.App.Deps().Status(deps.Todds); info.Installable || !strings.Contains(info.Err, "scripts/todds-mac/build.sh") {
		t.Fatalf("%+v", info)
	}
	view.SetLang("zh")
	if page := view.TexturePageInfo(e.App, app.TexPlan, 100, e.App.TextureTool(), 0); strings.Contains(page.Tool, "Texture optimisation needs") || !strings.Contains(page.Tool, "textures.todds") {
		t.Fatal("missing translation:", page.Tool)
	}
	view.SetLang("en")
	if requests != 0 {
		t.Fatal(requests, "requests")
	}
}

// 10 §2, 17 §2.2: once hosted, the Mac downloads the pinned zip like Windows and Linux: a
// file of another size or hash is refused, and the program keeps its executable bit and
// must report 0.4.1.
func TestMacToddsDownloadsThePinnedZip(t *testing.T) {
	e := testkit.New(t) // ToddsSystem: as if hosted
	var zb bytes.Buffer
	zw := zip.NewWriter(&zb)
	w, _ := zw.CreateHeader(&zip.FileHeader{Name: "todds", Method: zip.Deflate})
	w.Write([]byte("#!/bin/sh\necho 'todds 0.4.1'\n"))
	zw.Close()
	asked := ""
	e.App.HTTP = &http.Client{Transport: roundTrip(func(r *http.Request) (*http.Response, error) {
		asked = r.URL.String()
		return &http.Response{StatusCode: 200, Status: "200 OK", Body: io.NopCloser(bytes.NewReader(zb.Bytes())), ContentLength: int64(zb.Len()), Request: r}, nil
	})}
	if offer := e.App.OfferTodds(); offer.URL != textures.ToddsZipURL || offer.Bytes != textures.ToddsZipSize {
		t.Fatalf("%+v", offer)
	}
	if _, err := e.App.InstallDep(deps.Todds, nil); err == nil || !strings.Contains(err.Error(), "not the file RimArcho expects") || asked != textures.ToddsZipURL {
		t.Fatal("unpinned file accepted:", err, asked)
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.Write(zb.Bytes()) }))
	defer srv.Close()
	e.App.HTTP, e.App.ToddsZip = nil, srv.URL // a test server: no pin
	exe, err := e.App.InstallDep(deps.Todds, nil)
	if err != nil {
		t.Fatal(err)
	}
	if info, err := os.Stat(exe); err != nil || info.Mode()&0o111 == 0 {
		t.Fatal("not executable", err)
	}
	if tool := e.App.TextureTool(); tool.Err != "" || tool.Version != textures.ToddsVersion {
		t.Fatalf("%+v", tool)
	}
}

type roundTrip func(*http.Request) (*http.Response, error)

func (f roundTrip) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }
