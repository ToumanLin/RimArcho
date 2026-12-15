package gui

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/testkit"
	"github.com/ToumanLin/RimArcho/internal/view"
)

// modTextFixture: the API fixture (Harmony 2009463077, Alpha 1001, Beta local) with a
// modtext.json naming Harmony and Alpha in zh and zh-TW (and ja, a language no longer
// served), and Gamma 1003 with a community name, the setting on and the game's language and
// the interface Chinese. Names are ASCII stand-ins for the translations.
func modTextFixture(t *testing.T) (*testkit.Env, *API, map[string]string) {
	t.Helper()
	old := app.ModTextRecheck
	app.ModTextRecheck = 0
	t.Cleanup(func() { app.ModTextRecheck = old })
	e, api, _ := fixture(t)
	e.AddWorkshop("1003", testkit.Sample("tester.gamma", "Gamma"))
	e.MustRun("scan")
	f := app.ModTextFile{Version: 1, Model: "test-model", Date: "2026-12-11", Mods: map[string]app.ModTextFileEntry{
		"1001":       {Src: "h1", T: map[string]app.ModTextFileText{"zh": {Name: "Alfa ZH", Summary: "summary ZH"}, "zh-TW": {Name: "Alfa TW"}, "ja": {Name: "Alfa JA", Summary: "summary JA"}}},
		"1003":       {Src: "h3", T: map[string]app.ModTextFileText{"zh": {Name: "Gamma machine", Community: "Gamma pack name", Group: "Group ZH", Pack: "2001"}}},
		"2009463077": {Src: "h2", T: map[string]app.ModTextFileText{"zh": {Name: "Harmony", Explain: "Patch library ZH (Harmony)"}}},
	}}
	b, _ := json.Marshal(f)
	p := filepath.Join(e.App.Home, "data", "modtext.json")
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, b, 0o644); err != nil {
		t.Fatal(err)
	}
	e.MustRun("config", "set", app.ModTextFileSetting, p) // a local file: nothing is downloaded
	e.MustRun("config", "set", app.LangSetting, "ChineseSimplified")
	e.MustRun("config", "set", app.ModTextSetting, "on")
	t.Setenv("ARCHO_LANG", "") // it would override ui.lang
	if err := e.App.Store.SetMeta("cfg:ui.lang", "zh"); err != nil {
		t.Fatal(err)
	}
	ix, err := e.App.Index()
	if err != nil {
		t.Fatal(err)
	}
	ids := map[string]string{}
	for _, m := range ix.Mods {
		ids[m.Name] = m.ID
	}
	return e, api, ids
}

func suggestOf(t *testing.T, api *API, id string) *app.ModText {
	t.Helper()
	d, err := api.Detail(id, false, false, false)
	if err != nil {
		t.Fatal(err)
	}
	return d.Suggest
}

func aliasOf(t *testing.T, e *testkit.Env, name string) string {
	t.Helper()
	ix, err := e.App.Index()
	if err != nil {
		t.Fatal(err)
	}
	for _, m := range ix.Mods {
		if m.Name == name {
			return m.Alias
		}
	}
	t.Fatalf("no mod %q", name)
	return ""
}

// 07 §6.1 (suggested names): a Mod's suggested name and summary show only when the setting is
// on (off by default) and the game's language is one the data serves: Simplified or
// Traditional Chinese, not Japanese, Korean or Russian, whose players call Mods by their
// English names (maintainer, 2026-12-14), even where the file has an entry; the language is
// the game's (or lang.target). The interface must be in Chinese too: with ui.lang English, or
// auto on an English system, a Chinese game shows no Chinese names (maintainer, 2026-12-14).
func TestRule07ModTextLanguageGate(t *testing.T) {
	e, api, ids := modTextFixture(t)
	if s := suggestOf(t, api, ids["Alpha"]); s == nil || s.Name != "Alfa ZH" || s.Summary != "summary ZH" || s.Lang != "zh" || s.WS != "1001" {
		t.Fatalf("zh: %+v", s)
	}
	e.MustRun("config", "set", app.LangSetting, "ChineseTraditional")
	if s := suggestOf(t, api, ids["Alpha"]); s == nil || s.Name != "Alfa TW" || s.Lang != "zh-TW" {
		t.Fatalf("zh-TW: %+v", s)
	}
	for _, lang := range []string{"English", "French", "Japanese", "Korean", "Russian"} { // Japanese: the file has an entry
		e.MustRun("config", "set", app.LangSetting, lang)
		if s := suggestOf(t, api, ids["Alpha"]); s != nil {
			t.Fatalf("%s: %+v", lang, s)
		}
	}
	e.MustRun("config", "set", app.LangSetting, "ChineseSimplified")
	for _, ui := range []string{"en", "de"} {
		if err := e.App.Store.SetMeta("cfg:ui.lang", ui); err != nil {
			t.Fatal(err)
		}
		if s := suggestOf(t, api, ids["Alpha"]); s != nil {
			t.Fatalf("interface %s, Chinese game: %+v", ui, s)
		}
		if api.Init().ModTextNew {
			t.Fatalf("interface %s: the new hint offers it", ui)
		}
	}
	if err := e.App.Store.SetMeta("cfg:ui.lang", "zh-TW"); err != nil {
		t.Fatal(err)
	}
	if s := suggestOf(t, api, ids["Alpha"]); s == nil || s.Lang != "zh" {
		t.Fatalf("interface zh-TW, game zh: %+v", s)
	}
	e.MustRun("config", "set", app.ModTextSetting, "off")
	if s := suggestOf(t, api, ids["Alpha"]); s != nil {
		t.Fatalf("setting off: %+v", s)
	}
	if err := e.App.Store.SetMeta("cfg:"+app.ModTextSetting, ""); err != nil { // never set
		t.Fatal(err)
	}
	if s := suggestOf(t, api, ids["Alpha"]); s != nil {
		t.Fatalf("setting unset (the default): %+v", s)
	}
	if s := suggestOf(t, api, ids["Beta"]); s != nil {
		t.Fatalf("a local Mod: %+v", s)
	}
}

// 07 §6.1 (suggested names): nothing is adopted by itself. Showing details, the lists and the
// library leaves every alias as it was and the shown name the Mod's own; the suggested name
// only adds a way to find the Mod (search matches it).
func TestRule07ModTextNothingAutomatic(t *testing.T) {
	e, api, ids := modTextFixture(t)
	suggestOf(t, api, ids["Alpha"])
	if api.Board() == nil {
		t.Fatal("no board")
	}
	if _, err := api.Library("", nil, ""); err != nil {
		t.Fatal(err)
	}
	for _, n := range []string{"Alpha", "Harmony"} {
		if a := aliasOf(t, e, n); a != "" {
			t.Fatalf("%s got the alias %q by itself", n, a)
		}
	}
	d, _ := api.Detail(ids["Alpha"], false, false, false)
	if d.Name != "Alpha" {
		t.Fatalf("shown name %q", d.Name)
	}
	// search: the list editor's rows and the library both match the suggested name
	st, err := e.App.Loadout()
	if err != nil {
		t.Fatal(err)
	}
	q := view.ParseQuery("alfa zh")
	if it := view.ModItem(st, st.Ix.ByID[ids["Alpha"]]); !q.Match(&it, view.MatchFacts{}) {
		t.Fatal("the editor's filter does not match the suggested name")
	}
	if it := view.ModItem(st, st.Ix.ByID[ids["Beta"]]); q.Match(&it, view.MatchFacts{}) {
		t.Fatal("the filter matches a Mod without that suggested name")
	}
	lib, err := api.Library("alfa zh", nil, "")
	if err != nil {
		t.Fatal(err)
	}
	if len(lib.Rows) != 1 || lib.Rows[0].Name != "Alpha" {
		t.Fatalf("library search: %d rows", len(lib.Rows))
	}
}

// 07 §6.1 (suggested names): one click adopts. The details' chip saves the suggested name as
// the alias in one call (SetModAlias), its undo clears it; "use suggested name" on a
// selection does the same for every Mod in it at once, and its undo clears exactly those.
func TestRule07ModTextOneClickAdopt(t *testing.T) {
	e, api, ids := modTextFixture(t)
	s := suggestOf(t, api, ids["Alpha"])
	if _, err := api.SetModAlias(ids["Alpha"], s.Name); err != nil { // the chip's click
		t.Fatal(err)
	}
	if a := aliasOf(t, e, "Alpha"); a != "Alfa ZH" {
		t.Fatalf("after the click: %q", a)
	}
	if _, err := api.SetModAlias(ids["Alpha"], ""); err != nil { // its undo
		t.Fatal(err)
	}
	r, err := api.SuggestNames([]string{ids["Alpha"], ids["Harmony"], ids["Beta"]})
	if err != nil {
		t.Fatal(err)
	}
	if len(r.IDs) != 2 || aliasOf(t, e, "Alpha") != "Alfa ZH" || aliasOf(t, e, "Harmony") != "Patch library ZH (Harmony)" || aliasOf(t, e, "Beta") != "" {
		t.Fatalf("use suggested names: %+v", r)
	}
	if _, err := api.UnsuggestNames(r.IDs); err != nil {
		t.Fatal(err)
	}
	if aliasOf(t, e, "Alpha") != "" || aliasOf(t, e, "Harmony") != "" {
		t.Fatal("the undo left an alias")
	}
	// the menu offers it on the rows that have one to adopt
	if ops := view.RowOps(nil, ids["Alpha"], view.Inactive); slices.Contains(ops, view.OpSuggestName) {
		t.Fatalf("without the library: %v", ops)
	}
	lib, err := e.App.Library()
	if err != nil {
		t.Fatal(err)
	}
	if ops := view.RowOps(lib, ids["Alpha"], view.Active); !slices.Contains(ops, view.OpSuggestName) {
		t.Fatalf("Alpha's row: %v", ops)
	}
	if ops := view.RowOps(lib, ids["Beta"], view.Inactive); slices.Contains(ops, view.OpSuggestName) {
		t.Fatalf("Beta's row: %v", ops)
	}
}

// 07 §6.1 (suggested names): the player's alias wins. A Mod with an alias gets no chip (its
// summary still shows), no "use suggested name" in its menu, and "use suggested names" on a
// selection leaves its alias as it was.
func TestRule07ModTextAliasWins(t *testing.T) {
	e, api, ids := modTextFixture(t)
	if _, err := api.SetModAlias(ids["Alpha"], "My Alpha"); err != nil {
		t.Fatal(err)
	}
	s := suggestOf(t, api, ids["Alpha"])
	if s == nil || s.Name != "" || s.Summary != "summary ZH" {
		t.Fatalf("aliased Mod's details: %+v", s)
	}
	if s := suggestOf(t, api, ids["Harmony"]); s == nil || s.Name != "Patch library ZH (Harmony)" {
		t.Fatalf("Harmony: %+v", s)
	}
	r, err := api.SuggestNames([]string{ids["Alpha"], ids["Harmony"]})
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(r.IDs, []string{ids["Harmony"]}) || aliasOf(t, e, "Alpha") != "My Alpha" {
		t.Fatalf("use suggested names over an alias: %+v, %q", r, aliasOf(t, e, "Alpha"))
	}
	lib, err := e.App.Library()
	if err != nil {
		t.Fatal(err)
	}
	if ops := view.RowOps(lib, ids["Alpha"], view.Active); slices.Contains(ops, view.OpSuggestName) {
		t.Fatalf("aliased row: %v", ops)
	}
	if !strings.Contains(r.Text, "suggested name") {
		t.Fatalf("status line: %q", r.Text)
	}
}

// 07 §6.1 (suggested names): where the translated title says nothing (a brand kept as it is),
// the suggested name is the explanatory one, with the translation kept as its Literal (shown
// on hover); search finds the Mod by either.
func TestRule07ModTextExplanatoryName(t *testing.T) {
	e, api, ids := modTextFixture(t)
	s := suggestOf(t, api, ids["Harmony"])
	if s == nil || s.Name != "Patch library ZH (Harmony)" || s.Literal != "Harmony" {
		t.Fatalf("explanatory name: %+v", s)
	}
	if s := suggestOf(t, api, ids["Alpha"]); s == nil || s.Literal != "" {
		t.Fatalf("a plain translation has no Literal: %+v", s)
	}
	st, err := e.App.Loadout()
	if err != nil {
		t.Fatal(err)
	}
	it := view.ModItem(st, st.Ix.ByID[ids["Harmony"]])
	if q := view.ParseQuery("patch library zh"); !q.Match(&it, view.MatchFacts{}) {
		t.Fatal("search does not match the explanatory name")
	}
}

// 07 §6.1 (suggested names): the launch page announces the feature (the "new" hint) only
// while it is off, the game's language is one it serves, and the player has not dismissed it.
func TestRule07ModTextNewHint(t *testing.T) {
	e, api, _ := modTextFixture(t)
	e.MustRun("config", "set", app.ModTextSetting, "off")
	if !api.Init().ModTextNew {
		t.Fatal("off, Chinese: no hint")
	}
	e.MustRun("config", "set", app.LangSetting, "English")
	if api.Init().ModTextNew {
		t.Fatal("English game: a hint")
	}
	e.MustRun("config", "set", app.LangSetting, "ChineseSimplified")
	e.MustRun("config", "set", app.ModTextSetting, "on")
	if api.Init().ModTextNew {
		t.Fatal("already on: a hint")
	}
	e.MustRun("config", "set", app.ModTextSetting, "off")
	if err := api.SetSetting("ui.gui.new.modtext", "1"); err != nil {
		t.Fatal(err)
	}
	if api.Init().ModTextNew {
		t.Fatal("dismissed: a hint")
	}
}

// 07 §6.1 (suggested names): turning them on from Settings or the first-run guide (the window's
// ApplySetting) answers at once; the language's file is fetched in the background. It once
// deadlocked: the fetch's session took the lock the setting call held.
func TestModTextSettingAnswers(t *testing.T) {
	e, api, _ := modTextFixture(t)
	asked := make(chan struct{}, 4)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { // never the real data URL
		asked <- struct{}{}
		http.NotFound(w, r)
	}))
	t.Cleanup(srv.Close)
	old := app.ModTextURL
	app.ModTextURL = srv.URL + "/%s.json"
	t.Cleanup(func() { app.ModTextURL = old })
	e.MustRun("config", "set", app.ModTextFileSetting, "") // the download path
	e.MustRun("config", "set", app.ModTextSetting, "off")
	done := make(chan error, 1)
	go func() {
		_, err := api.ApplySetting([]string{"config", "set", app.ModTextSetting, "{}"}, "on")
		done <- err
	}()
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("ApplySetting modtext.show on did not answer in 10 s")
	}
	select { // the background fetch asked for the file (and is done with the test's URL)
	case <-asked:
	case <-time.After(10 * time.Second):
		t.Fatal("turning it on fetched nothing")
	}
}

// 07 §6.1 (suggested names, maintainer 2026-12-14): where a Chinese translation pack names the
// Mod, that community name is the suggested name, credited to the pack (its Workshop ID) and
// its group; the machine name is its Literal and search still finds the Mod by it; adopting
// takes the community name.
func TestRule07ModTextCommunityName(t *testing.T) {
	e, api, ids := modTextFixture(t)
	s := suggestOf(t, api, ids["Gamma"])
	if s == nil || s.Name != "Gamma pack name" || s.Source != "community" || s.Group != "Group ZH" || s.Pack != "2001" || s.Literal != "Gamma machine" {
		t.Fatalf("community name: %+v", s)
	}
	if s := suggestOf(t, api, ids["Alpha"]); s == nil || s.Source != "machine" || s.Pack != "" {
		t.Fatalf("a machine name: %+v", s)
	}
	st, err := e.App.Loadout()
	if err != nil {
		t.Fatal(err)
	}
	it := view.ModItem(st, st.Ix.ByID[ids["Gamma"]])
	for _, q := range []string{"gamma pack name", "gamma machine"} {
		if !view.ParseQuery(q).Match(&it, view.MatchFacts{}) {
			t.Fatalf("search %q does not find the Mod", q)
		}
	}
	if r, err := api.SuggestNames([]string{ids["Gamma"]}); err != nil || len(r.IDs) != 1 {
		t.Fatalf("adopt: %+v %v", r, err)
	}
	if a := aliasOf(t, e, "Gamma"); a != "Gamma pack name" {
		t.Fatalf("adopted %q", a)
	}
}
