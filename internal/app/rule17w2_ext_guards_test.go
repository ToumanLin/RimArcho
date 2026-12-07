package app_test

import (
	"archive/zip"
	"bytes"
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/deps"
	"github.com/ToumanLin/RimArcho/internal/testkit"
	"github.com/ToumanLin/RimArcho/internal/textures"
)

// 17 §2.1: installing a tool does not change settings: a todds the player chose stays
// selected after RimArcho installs its own copy.
func TestRule17InstallKeepsChosenTool(t *testing.T) {
	if textures.ToddsZipURL == "" {
		t.Skip("automatic installation is Windows-only")
	}
	e := testkit.New(t)
	e.App.TextureEncoder = &texEnc{}
	chosen := filepath.Join(e.Root, "external", "todds", textures.ToddsExecutable)
	e.WriteFile(chosen, "tool")
	e.MustRun("config", "set", "textures.todds", chosen)
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	w, _ := zw.Create("release/" + textures.ToddsExecutable)
	w.Write([]byte("own"))
	zw.Close()
	z := buf.Bytes()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.Write(z) }))
	defer srv.Close()
	e.App.ToddsZip = srv.URL
	if _, err := e.App.InstallDep(deps.Todds, nil); err != nil {
		t.Fatal(err)
	}
	if got := e.App.Store.Meta("cfg:textures.todds"); got != chosen {
		t.Errorf("textures.todds after install: %q, want %q", got, chosen)
	}
	if i := e.App.Deps().Status(deps.Todds); filepath.Clean(i.Path) != filepath.Clean(chosen) || i.Own {
		t.Errorf("selected todds after install: %+v, want the chosen %s", i, chosen)
	}
}

// 17 §2.1: tool update checks look only at RimArcho's own (managed) copies, and a todds
// prerelease or draft is no new version.
func TestRule17ToolChecksOnlyManagedStable(t *testing.T) {
	e := testkit.New(t)
	e.App.SteamCMDNoPath, e.App.ToddsNoPath = true, true
	e.App.TextureEncoder = &texEnc{}
	external := filepath.Join(e.Root, "external", "steamcmd", deps.SteamCMDExecutable())
	e.WriteFile(external, "player's own SteamCMD")
	e.MustRun("config", "set", "steamcmd.path", external)
	e.WriteFile(filepath.Join(e.App.LocalDir(), "todds", textures.ToddsExecutable), "fixture encoder")
	var asked []string
	base := e.App.HTTP.Transport
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		asked = append(asked, r.URL.Path)
		io.WriteString(w, `{"tag_name":"9.9.9","prerelease":true}`)
	}))
	defer srv.Close()
	e.App.HTTP.Transport = automaticTestTransport(func(r *http.Request) (*http.Response, error) {
		req, err := http.NewRequestWithContext(r.Context(), r.Method, srv.URL+r.URL.Path, nil)
		if err != nil {
			return nil, err
		}
		return base.RoundTrip(req)
	})
	if _, _, err := e.App.CheckToolUpdates(context.Background()); err == nil {
		t.Error("a prerelease counted as a stable todds release")
	}
	for _, p := range asked {
		if strings.Contains(p, "steam_cmd") {
			t.Errorf("checked the player's own SteamCMD: %s", p)
		}
	}
	if len(asked) != 1 {
		t.Errorf("requests %v, want only todds' latest release", asked)
	}
	if s := e.App.ToolUpdate(deps.Todds); s.Pending || s.Latest == "9.9.9" {
		t.Errorf("prerelease recorded as an update: %+v", s)
	}
}
