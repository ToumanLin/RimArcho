package view

import (
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/store"
	"github.com/ToumanLin/RimArcho/internal/testkit"
)

// rule164W3AEnv is a small scanned home: Old (installed, not enabled), New (enabled, Old's
// replacement) and Needy, which requires Old.
func rule164W3AEnv(t *testing.T) (*testkit.Env, *app.LoadoutState) {
	t.Helper()
	SetLang("en")
	e := testkit.New(t)
	e.AddEnv(false)
	e.WriteMod(filepath.Join(e.Game, "Mods", "Old"), testkit.Sample("tester.old", "Old"))
	e.WriteMod(filepath.Join(e.Game, "Mods", "New"), testkit.Sample("tester.new", "New"))
	needy := testkit.Sample("tester.needy", "Needy")
	needy.Deps = []string{"tester.old"}
	e.WriteMod(filepath.Join(e.Game, "Mods", "Needy"), needy)
	e.WriteFile(filepath.Join(e.Home, "cache", "replacements.json.gz"), `{"rules":[{"oldPackageId":"tester.old","newPackageId":"tester.new","newName":"New","newVersions":["1.6"]}]}`)
	e.WriteModsConfig("1.6.4633 rev1261", "ludeon.rimworld", "tester.needy", "tester.new")
	e.MustRun("scan")
	st, err := e.App.Loadout()
	if err != nil {
		t.Fatal(err)
	}
	return e, st
}

func rule164W3AMod(t *testing.T, st *app.LoadoutState, name string) *store.Mod {
	t.Helper()
	for _, m := range st.Ix.Mods {
		if m.Name == name {
			return m
		}
	}
	t.Fatalf("no Mod %s", name)
	return nil
}

// rule164W3AInOrder fails unless the kinds of fs that appear in order keep that order.
func rule164W3AInOrder(t *testing.T, what string, fs []Field, order []string) {
	t.Helper()
	last, lastKind := -1, ""
	for _, f := range fs {
		i := slices.Index(order, f.Kind)
		if i < 0 {
			continue
		}
		if i < last {
			t.Errorf("%s: %s comes after %s: %v", what, f.Kind, lastKind, rule164W3AKinds(fs))
		}
		last, lastKind = i, f.Kind
	}
}

func rule164W3AKinds(fs []Field) []string {
	var out []string
	for _, f := range fs {
		out = append(out, f.Kind)
	}
	return out
}

// 16 §4.1 "The field list": the editor's rows run Archo ID, package ID, location, Workshop,
// size, can do, tags, alias, note, Mod settings, languages, dependencies, conflicts; Mod
// library's add state, used in, versions, update date and last played in the middle, after
// the head rows and before Mod settings, languages and dependencies; a dependency met by a
// stand-in shows the stand-in, enabled, "(in place of <original>)"; a Mod never scanned has
// no can do row.
func TestRule164W3AFieldsOrderStandInAndCanDo(t *testing.T) {
	t.Parallel()
	e, st := rule164W3AEnv(t)
	needy := rule164W3AMod(t, st, "Needy")
	d := LoadDetail(e.App, st.Ix, needy, false, false)

	editor := ModFields(e.App, st, needy, d)
	if !slices.ContainsFunc(editor, func(f Field) bool { return f.Kind == FieldSecurity && f.Label == T("Capability") }) {
		t.Fatal("missing Capability label")
	}
	for _, k := range []string{FieldID, FieldPackage, FieldPath, FieldSize, FieldSecurity, FieldTags, FieldDeps} {
		if !slices.ContainsFunc(editor, func(f Field) bool { return f.Kind == k }) {
			t.Fatalf("editor fields lack %s: %v", k, rule164W3AKinds(editor))
		}
	}
	rule164W3AInOrder(t, "editor", editor, []string{FieldID, FieldPackage, FieldPath, FieldWorkshop, FieldSize, FieldSecurity,
		FieldTags, FieldAlias, FieldNote, FieldSettings, FieldLanguages, FieldDeps, FieldConflicts})

	// the stand-in
	i := slices.IndexFunc(editor, func(f Field) bool { return f.Kind == FieldDeps })
	if items := editor[i].Items; len(items) != 1 || items[0].Name != "New" || items[0].State != DepEnabled || items[0].For != "Old" {
		t.Errorf("a dependency met by a stand-in: %+v, want New enabled in place of Old", editor[i].Items)
	}

	// Mod library: its rows in the middle
	lib, err := e.App.Library()
	if err != nil {
		t.Fatal(err)
	}
	var inst *app.LibInstance
	for _, l := range lib.Lineages {
		for _, x := range l.All() {
			if x.Mod != nil && x.Mod.ID == needy.ID {
				inst = x
			}
		}
	}
	if inst == nil {
		t.Fatal("Needy is not in Mod library")
	}
	inst.Played, inst.Updated, inst.Versions = time.Now(), time.Now(), []string{"1.6"}
	libFs := LibFields(e.App, lib, inst, d)
	for _, k := range []string{FieldUsed, FieldVersions, FieldUpdated, FieldPlayed, FieldDeps} {
		if !slices.ContainsFunc(libFs, func(f Field) bool { return f.Kind == k }) {
			t.Fatalf("library fields lack %s: %v", k, rule164W3AKinds(libFs))
		}
	}
	rule164W3AInOrder(t, "library", libFs, []string{FieldID, FieldPackage, FieldPath, FieldWorkshop, FieldTags,
		FieldState, FieldUsed, FieldSize, FieldSecurity, FieldVersions, FieldUpdated, FieldPlayed, FieldSettings, FieldLanguages, FieldDeps, FieldConflicts})

	// never scanned: no can do row
	fresh := &store.Mod{ID: "unscanned", PackageID: "tester.fresh", Name: "Fresh"}
	if slices.ContainsFunc(ModFields(e.App, nil, fresh, nil), func(f Field) bool { return f.Kind == FieldSecurity }) {
		t.Error("a Mod never scanned has a can do row")
	}
}
