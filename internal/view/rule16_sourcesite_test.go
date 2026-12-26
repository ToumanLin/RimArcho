package view_test

import (
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/source"
	"github.com/ToumanLin/RimArcho/internal/store"
	"github.com/ToumanLin/RimArcho/internal/subscribe"
	"github.com/ToumanLin/RimArcho/internal/testkit"
	"github.com/ToumanLin/RimArcho/internal/view"
)

// TestRule16SourceSiteFilter: 16 §2.5, §2.9 (GitHub #113): source:loverslab, source:github and
// source:gitgud find the same Mods in the editor (the window's and the TUI's bar), in the Mod
// library and in archo list --filter (find_mods' filter), and source:git finds a Git Mod in
// all of them; a site RimArcho has no value for is found by its folder and kind only.
func TestRule16SourceSiteFilter(t *testing.T) {
	t.Parallel()
	e := testkit.New(t)
	e.AddWorkshop("1001", testkit.Sample("tester.a", "Alpha"))
	e.AddEnv(false)
	for name, r := range map[string]*subscribe.Record{
		"Lab":  {Kind: "page", URL: "https://www.loverslab.com/files/file/1-x/", Installed: "1"},
		"Hub":  {Kind: "git", URL: "https://github.com/a/hub", Installed: "1234567890"},
		"Gud":  {Kind: "git", URL: "https://gitgud.io/a/gud", Installed: "1234567890"},
		"Berg": {Kind: "git", URL: "https://codeberg.org/a/berg", Installed: "1234567890"},
	} {
		dir := filepath.Join(e.App.SubscribedDir(), name)
		e.WriteMod(dir, testkit.Sample("example."+strings.ToLower(name), name))
		r.InstalledAt = e.Now()
		if err := subscribe.Write(dir, r); err != nil {
			t.Fatal(err)
		}
	}
	if err := e.App.Store.InsertSource(&source.Source{ID: e.App.NewID(), EnvID: store.Shared, Kind: source.Extra, Label: app.SubscribedLabel, Root: e.App.SubscribedDir(), Status: source.StatusOK}); err != nil {
		t.Fatal(err)
	}
	e.MustRun("scan")
	b, err := view.BuildBoard(e.App)
	if err != nil {
		t.Fatal(err)
	}
	lib, err := e.App.Library()
	if err != nil {
		t.Fatal(err)
	}
	for value, want := range map[string]string{"loverslab": "Lab", "github": "Hub", "gitgud": "Gud", "git": "Berg Gud Hub", "subscribed": "Berg Gud Hub Lab", "workshop": "Alpha"} {
		var editor, library []string
		f := view.FilterBoard(b, "source:"+value, nil, view.MatchFacts{}, false, "1.6")
		for col := range f.Rows {
			for _, i := range f.Rows[col] {
				editor = append(editor, b.Cols[col][i].Name)
			}
		}
		p, err := view.BuildLibrary(lib, "", []string{"source:" + value}, "")
		if err != nil {
			t.Fatal(err)
		}
		for _, r := range p.Rows {
			library = append(library, r.Name)
		}
		slices.Sort(editor)
		slices.Sort(library)
		if got := strings.Join(editor, " "); got != want {
			t.Errorf("editor source:%s: %q, want %q", value, got, want)
		}
		if got := strings.Join(library, " "); got != want {
			t.Errorf("library source:%s: %q, want %q", value, got, want)
		}
		if slices.Contains(app.LibSites, value) {
			out := e.MustRun("list", "--filter", "source:"+value)
			if !strings.Contains(out, want) || !strings.Contains(out, "mods: 1 ") {
				t.Errorf("list source:%s:\n%s", value, out)
			}
		}
	}
	for v, want := range map[string]string{"loverslab": "LoversLab", "github": "GitHub", "gitgud": "GitGud"} {
		if got := view.LibSourceText(v); got != want {
			t.Errorf("%s reads %q", v, got)
		}
	}
}
