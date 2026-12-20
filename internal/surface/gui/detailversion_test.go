//go:build windows || cgo

package gui

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/source"
	"github.com/ToumanLin/RimArcho/internal/store"
	"github.com/ToumanLin/RimArcho/internal/subscribe"
	"github.com/ToumanLin/RimArcho/internal/testkit"
	"github.com/ToumanLin/RimArcho/internal/view"
)

// Editor and library show the selected copy's About.xml modVersion once,
// falling back only to its own subscription, never a sibling or a supported
// game version (16 §4.1, §2.9).
func TestRule16DetailInstalledVersion(t *testing.T) {
	e, api, _ := fixture(t)
	root := e.App.SubscribedDir()
	if err := e.App.Store.InsertSource(&source.Source{ID: e.App.NewID(), EnvID: store.Shared, Kind: source.Extra, Label: app.SubscribedLabel, Root: root, Status: source.StatusOK}); err != nil {
		t.Fatal(err)
	}
	m := testkit.Sample("tester.copies", "Same name")
	m.Supported = []string{"1.6", "1.7"}
	write := func(dir, version string) {
		e.WriteMod(dir, m)
		xml := strings.Replace(m.AboutXML(), "</ModMetaData>", "<modVersion> "+version+" </modVersion></ModMetaData>", 1)
		e.WriteFile(filepath.Join(dir, "About", "About.xml"), xml)
	}
	write(e.AddWorkshop("5601", m), "2.3.1")
	e.WriteMod(filepath.Join(e.Game, "Mods", "Plain"), m)
	for name, version := range map[string]string{"Tagged": "4.0-beta", "Fallback": ""} {
		dir := filepath.Join(root, name)
		write(dir, version)
		if err := subscribe.Write(dir, &subscribe.Record{Kind: "git", URL: "https://example.invalid/" + name, RefType: "branch", Ref: "main", Installed: strings.Repeat("a", 40)}); err != nil {
			t.Fatal(err)
		}
	}
	e.MustRun("scan")
	ix, err := e.App.Index()
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]string{"5601": "2.3.1", "Plain": "", "Tagged": "4.0-beta", "Fallback": "aaaaaaa"}
	for _, mod := range ix.Mods {
		if mod.PackageID != m.PackageID {
			continue
		}
		version, ok := want[mod.Rel]
		if !ok {
			t.Fatalf("unexpected copy %q", mod.Rel)
		}
		delete(want, mod.Rel)
		d, err := api.Detail(mod.ID, false, false, false)
		if err != nil {
			t.Fatal(err)
		}
		fields, err := api.LibraryFields(ix.Ref(mod.ID))
		if err != nil {
			t.Fatal(err)
		}
		for page, fs := range map[string][]view.Field{"editor": d.Fields, "library": fields} {
			found := false
			for _, f := range fs {
				if f.Kind != "subscription-installed" {
					continue
				}
				if found || version == "" || f.Value != version || f.Label != view.T("Installed version") {
					t.Errorf("%s %s: unexpected installed field %+v, want %q once", page, mod.Rel, f, version)
				}
				found = true
			}
			if !found && version != "" {
				t.Errorf("%s %s: missing installed version %q", page, mod.Rel, version)
			}
		}
	}
	if len(want) != 0 {
		t.Fatalf("missing copies: %v", want)
	}
}
