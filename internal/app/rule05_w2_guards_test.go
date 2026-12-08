package app_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/testkit"
)

// 05 §5.8 "Workshop packs": offered only for a Mod with Defs or a DLL; a pack whose Workshop ID
// is installed is not offered; Steam's subscriber counts are kept 7 days; removed or private
// items are dropped.
func TestRule05PackOfferFilters(t *testing.T) {
	t.Parallel()
	e := setup(t, false)
	e.WriteFile(filepath.Join(e.UserData, "Config", "Prefs.xml"), "<PlayerPrefs><langFolderName>ChineseSimplified</langFolderName></PlayerPrefs>")
	dep := func(id, name string) map[string][]string {
		return map[string][]string{id: {name, "https://steamcommunity.com/sharedfiles/filedetails/?id=" + id}}
	}
	db, _ := json.Marshal(map[string]any{"version": 1, "database": map[string]any{
		"1001": map[string]any{"steamName": "Big Content", "packageId": "tester.content"},
		"1004": map[string]any{"steamName": "Text Only", "packageId": "tester.textonly"},
		"2001": map[string]any{"steamName": "Big Content " + hanzi, "dependencies": dep("1001", "Big Content")},
		"2002": map[string]any{"steamName": "Big Content Chinese pack", "dependencies": dep("1001", "Big Content")},
		"2006": map[string]any{"steamName": "Text Only " + hanzi, "dependencies": dep("1004", "Text Only")},
	}})
	e.WriteFile(filepath.Join(e.App.Home, "cache", "steamDB.json"), string(db))
	e.WriteFile(filepath.Join(e.App.Home, "cache", "steamDB.index.json"),
		`{"tester.content":["1001","Big Content"],"tester.textonly":["1004","Text Only"]}`)
	mods := filepath.Join(e.Game, "Mods")
	e.WriteMod(filepath.Join(mods, "Content"), testkit.Sample("tester.content", "Big Content"))
	e.WriteMod(filepath.Join(mods, "TextOnly"), testkit.Mod{PackageID: "tester.textonly", Name: "Text Only"})
	e.WriteModsConfig("1.6.4633 rev1261", "ludeon.rimworld", "tester.content", "tester.textonly")
	scanNow(t, e)
	var details atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		details.Add(1)
		r.ParseForm()
		var items []string
		for i := 0; ; i++ {
			id := r.Form.Get(fmt.Sprintf("publishedfileids[%d]", i))
			if id == "" {
				break
			}
			result := 1
			if id == "2001" {
				result = 9 // removed
			}
			items = append(items, fmt.Sprintf(`{"publishedfileid":%q,"result":%d,"title":"","subscriptions":5}`, id, result))
		}
		fmt.Fprintf(w, `{"response":{"publishedfiledetails":[%s]}}`, strings.Join(items, ","))
	}))
	t.Cleanup(srv.Close)
	e.App.SteamAPI, e.App.WorkshopSearch = srv.URL, srv.URL+"/search/"
	offers := func(pkg string, fetch bool) []string {
		t.Helper()
		ix, err := e.App.Index()
		if err != nil {
			t.Fatal(err)
		}
		m, err := ix.ResolveOne("pkg:" + pkg)
		if err != nil {
			t.Fatal(err)
		}
		got, err := e.App.PackOffers(ix, m, fetch)
		if err != nil {
			t.Fatal(err)
		}
		var ids []string
		for _, o := range got {
			ids = append(ids, o.WorkshopID)
		}
		return ids
	}
	if got := offers("tester.textonly", false); len(got) != 0 {
		t.Errorf("a Mod without Defs or a DLL is offered %v", got)
	}
	if got := offers("tester.content", true); !slices.Equal(got, []string{"2002"}) || details.Load() != 1 {
		t.Fatalf("online: %v (%d requests), want 2002 only (2001 is removed)", got, details.Load())
	}
	e.Advance(6 * 24 * time.Hour)
	offers("tester.content", true)
	if n := details.Load(); n != 1 {
		t.Errorf("counts asked again after 6 days: %d requests", n)
	}
	e.Advance(2 * 24 * time.Hour)
	offers("tester.content", true)
	if n := details.Load(); n != 2 {
		t.Errorf("counts not asked again after 8 days: %d requests", n)
	}
	// a Mod installed under 2002's Workshop ID that is no pack: 2002 is not offered
	e.AddWorkshop("2002", testkit.Mod{PackageID: "tester.unrelated", Name: "Unrelated"})
	scanNow(t, e)
	if got := offers("tester.content", false); len(got) != 0 {
		t.Errorf("an installed Workshop ID is offered: %v", got)
	}
}

// 05 §5.8 "Workshop packs": for English the title search runs only for a Mod named in another
// script (every Mod counts as its own English).
func TestRule05EnglishSearchOnlyForeignNames(t *testing.T) {
	t.Parallel()
	e := setup(t, false)
	e.AddWorkshop("1101", testkit.Sample("tester.latin", "Big Content"))
	e.AddWorkshop("1102", testkit.Sample("tester.cyrillic", "Большой мод"))
	e.WriteModsConfig("1.6.4633 rev1261", "ludeon.rimworld", "tester.latin", "tester.cyrillic")
	scanNow(t, e)
	var searches atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.Contains(r.URL.Path, "search") {
			searches.Add(1)
		}
		fmt.Fprint(w, `{"response":{"publishedfiledetails":[]}}`)
	}))
	t.Cleanup(srv.Close)
	e.App.SteamAPI, e.App.WorkshopSearch = srv.URL, srv.URL+"/search/"
	ix, err := e.App.Index()
	if err != nil {
		t.Fatal(err)
	}
	for pkg, want := range map[string]int32{"tester.latin": 0, "tester.cyrillic": 1} {
		before := searches.Load()
		m, err := ix.ResolveOne("pkg:" + pkg)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := e.App.PackOffers(ix, m, true); err != nil {
			t.Fatal(err)
		}
		if n := searches.Load() - before; n != want {
			t.Errorf("%s: %d title searches, want %d", pkg, n, want)
		}
	}
}

// rule05Decompiler records each call's DLL and reference folders and writes one .cs file.
type rule05Decompiler struct {
	mu    sync.Mutex
	calls []string
	refs  [][]string
}

func (f *rule05Decompiler) run(_ context.Context, dll, outDir, typ string, refs []string) error {
	f.mu.Lock()
	f.calls = append(f.calls, filepath.Base(dll)+"|"+typ)
	f.refs = append(f.refs, refs)
	f.mu.Unlock()
	if strings.HasPrefix(typ, "Other.") {
		return os.ErrNotExist // the type is not in this DLL
	}
	if typ != "" {
		return os.WriteFile(filepath.Join(outDir, typ+".cs"), []byte("class X {}\n"), 0o644)
	}
	os.MkdirAll(filepath.Join(outDir, "ModA"), 0o755)
	return os.WriteFile(filepath.Join(outDir, "ModA", "CompBroken.cs"), []byte("namespace ModA { public class CompBroken {} }\n"), 0o644)
}

// 05 §5.4: nothing decompiles without a request (scan, check, problems); the library is
// durable local data in <local>/source; a project counts as done only when its completion
// marker names the DLL's hash; references are the game Managed folder, the DLL's folder and
// the folder holding 0Harmony.dll; a type no copy declares answers "not found" with the
// same-name types; the first search of the game's code decompiles Assembly-CSharp.dll as one
// project in one run.
func TestRule05SourceLibraryRules(t *testing.T) {
	e := testkit.New(t)
	e.HarmonyLogFixture()
	f := &rule05Decompiler{}
	e.App.Decompile = f.run
	e.MustRun("problems")
	e.MustRun("status")
	if len(f.calls) != 0 {
		t.Fatalf("decompiled without a request: %v", f.calls)
	}
	if want := filepath.Join(e.App.LocalDir(), "source"); e.App.SourceDir() != want {
		t.Errorf("source library %s, want %s", e.App.SourceDir(), want)
	}
	modA := ""
	ix, err := e.App.Index()
	if err != nil {
		t.Fatal(err)
	}
	for _, m := range ix.Mods {
		if m.Name == "Mod A" {
			modA = ix.Ref(m.ID)
		}
	}
	if out, _ := e.Run("source", modA, "--type", "Other.CompBroken"); !strings.Contains(out, "not found") || !strings.Contains(out, "ModA.CompBroken") {
		t.Errorf("a type no copy declares:\n%s", out)
	}
	e.WriteFile(filepath.Join(e.Game, "RimWorldWin64_Data", "Managed", "Assembly-CSharp.dll"), "synthetic game assembly")
	f.calls, f.refs = nil, nil
	if out := e.MustRun("source", modA); !strings.Contains(out, "decompiled now") || len(f.calls) != 1 {
		t.Fatalf("first request (calls %v):\n%s", f.calls, out)
	}
	refs := f.refs[0]
	dllDir := filepath.Join("Mods", "ModA", "Assemblies")
	harmonyDir := filepath.Join("Mods", "Harmony", "Assemblies")
	if !slices.ContainsFunc(refs, func(r string) bool {
		return strings.HasSuffix(filepath.Clean(r), filepath.Join("RimWorldWin64_Data", "Managed"))
	}) {
		t.Errorf("reference folders %v lack the game Managed folder", refs)
	}
	if !slices.ContainsFunc(refs, func(r string) bool { return strings.HasSuffix(filepath.Clean(r), dllDir) }) ||
		!slices.ContainsFunc(refs, func(r string) bool { return strings.HasSuffix(filepath.Clean(r), harmonyDir) }) {
		t.Errorf("reference folders %v lack %s or %s", refs, dllDir, harmonyDir)
	}
	// a completion marker that names another hash is not a finished project
	var done []string
	filepath.WalkDir(e.App.SourceDir(), func(p string, d os.DirEntry, err error) error {
		if err == nil && d.Name() == ".done" {
			done = append(done, p)
		}
		return nil
	})
	if len(done) != 1 {
		t.Fatalf("completion markers: %v", done)
	}
	os.WriteFile(done[0], []byte("0000"), 0o644)
	if out := e.MustRun("source", modA); !strings.Contains(out, "decompiled now") || len(f.calls) != 2 {
		t.Errorf("a marker of another hash counted as done (calls %v):\n%s", f.calls, out)
	}
	// the game's code: the first search decompiles Assembly-CSharp.dll whole, in one run
	f.calls = nil
	e.MustRun("source", "search", "CompBroken", "--game")
	var game []string
	for _, c := range f.calls {
		if strings.HasPrefix(c, "Assembly-CSharp.dll|") {
			game = append(game, c)
		}
	}
	if !slices.Equal(game, []string{"Assembly-CSharp.dll|"}) {
		t.Errorf("game code runs: %v, want one whole-project run", game)
	}
}

// 05 §3 "AnalysisKey": the first 24 hex digits of a hash over the analyzer versions, the game
// major.minor and each included Instance's ID, snapshot and position: it changes when the
// enabled order changes, when an included disabled Mod's snapshot changes and for another
// game version, and stays the same when nothing changed.
func TestRule05AnalysisKeyInputs(t *testing.T) {
	e := testkit.New(t)
	def := func(n string) map[string]string {
		return map[string]string{"Defs/A.xml": `<Defs><ThingDef><defName>` + n + `</defName></ThingDef></Defs>`}
	}
	e.AddWorkshop("9201", testkit.Mod{PackageID: "test.r05a", Name: "R05 A", Files: def("A")})
	e.AddWorkshop("9202", testkit.Mod{PackageID: "test.r05b", Name: "R05 B", Files: def("B")})
	off := e.AddWorkshop("9203", testkit.Mod{PackageID: "test.r05c", Name: "R05 C", Files: def("C")})
	e.WriteModsConfig("1.6", "ludeon.rimworld", "test.r05a", "test.r05b")
	e.AddEnv(false)
	e.MustRun("scan")
	key := func(mm string) string {
		t.Helper()
		st, err := e.App.Loadout()
		if err != nil {
			t.Fatal(err)
		}
		return e.App.AnalysisKey(st, mm)
	}
	k1 := key("")
	if !regexp.MustCompile(`^[0-9a-f]{24}$`).MatchString(k1) {
		t.Fatalf("key %q is not 24 hex digits", k1)
	}
	if key("") != k1 {
		t.Fatal("the key changed with nothing changed")
	}
	if key("1.5") == k1 {
		t.Error("another game version gives the same key")
	}
	e.WriteFile(filepath.Join(off, "Defs", "A.xml"), `<Defs><ThingDef><defName>C2</defName></ThingDef></Defs>`)
	e.MustRun("scan")
	k2 := key("")
	if k2 == k1 {
		t.Error("a changed snapshot of an included disabled Mod gives the same key")
	}
	e.WriteModsConfig("1.6", "ludeon.rimworld", "test.r05b", "test.r05a")
	e.MustRun("scan")
	if key("") == k2 {
		t.Error("another enabled order gives the same key")
	}
}

// 05 §4.3.1: harmony.multi-transpiler is never a pre-launch finding (app.LaunchChecks).
func TestRule05MultiTranspilerNotAtLaunch(t *testing.T) {
	t.Parallel()
	for _, c := range app.LaunchChecks {
		if c.Code == "harmony.multi-transpiler" {
			t.Errorf("LaunchChecks holds %s", c.Code)
		}
	}
}
