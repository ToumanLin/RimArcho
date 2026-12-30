package app_test

import (
	"bytes"
	"compress/gzip"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/testkit"
)

// steamDBWith is a synthetic steamDB: a Mod (1001) with two Chinese packs, a Japanese pack
// (a Japanese title is no Chinese pack), a pack whose language word is the Mod family's tag,
// and a Mod (1002) no pack names.
func steamDBWith(t *testing.T) []byte {
	t.Helper()
	dep := func(id, name string) map[string][]string {
		return map[string][]string{id: {name, "https://steamcommunity.com/sharedfiles/filedetails/?id=" + id}}
	}
	db := map[string]any{"version": 1, "database": map[string]any{
		"1001": map[string]any{"steamName": "Big Content", "packageId": "tester.content"},
		"1002": map[string]any{"steamName": "Lonely Mod", "packageId": "tester.lonely"},
		"1003": map[string]any{"steamName": "[CN] Family Core", "packageId": "tester.family"},
		"2001": map[string]any{"steamName": "Big Content " + hanzi, "dependencies": dep("1001", "Big Content")},
		"2002": map[string]any{"steamName": "Big Content Chinese pack", "dependencies": dep("1001", "Big Content")},
		"2003": map[string]any{"steamName": "Big Content \u65e5\u672c\u8a9e\u7ffb\u8a33", "dependencies": dep("1001", "Big Content")},
		"2004": map[string]any{"steamName": "[CN] Family Core Weapons", "dependencies": dep("1003", "[CN] Family Core")},
		"2005": map[string]any{"steamName": "Harmony patch", "dependencies": dep("1001", "Big Content")},
		// a Mod whose own name says Japanese, its pack, and an add-on's pack requiring both
		"1006": map[string]any{"steamName": "Erin Japanese Cuisine", "packageId": "tester.cuisine"},
		"2006": map[string]any{"steamName": "Erin Japanese Cuisine \u65e5\u672c\u8a9e\u7ffb\u8a33", "dependencies": dep("1006", "Erin Japanese Cuisine")},
		"2007": map[string]any{"steamName": "Erin Japanese Cuisine Extra \u65e5\u672c\u8a9e\u7ffb\u8a33", "dependencies": map[string][]string{
			"1006": {"Erin Japanese Cuisine", "u"}, "2006": {"Erin Japanese Cuisine \u65e5\u672c\u8a9e\u7ffb\u8a33", "u"}}},
	}}
	b, err := json.Marshal(db)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestBuildPackMap(t *testing.T) {
	t.Parallel()
	pm, err := app.BuildPackMap(steamDBWith(t))
	if err != nil {
		t.Fatal(err)
	}
	if got := pm.Packs("chinesesimplified", "1001"); strings.Join(got, ",") != "2001,2002" {
		t.Errorf("Chinese packs of 1001 = %v, want 2001,2002", got)
	}
	if got := pm.Packs("japanese", "1001"); strings.Join(got, ",") != "2003" {
		t.Errorf("Japanese packs of 1001 = %v, want 2003", got)
	}
	if got := pm.Packs("chinesesimplified", "1003"); len(got) != 0 {
		t.Errorf("a family tag made a pack: %v", got)
	}
	// a required item named after the language is a target unless it is itself a pack
	// (study §7.3)
	if got := pm.Packs("japanese", "1006"); strings.Join(got, ",") != "2006,2007" {
		t.Errorf("Japanese packs of a Mod named Japanese = %v, want 2006,2007", got)
	}
	if got := pm.Packs("japanese", "2006"); len(got) != 0 {
		t.Errorf("a pack required by an add-on's pack became a target: %v", got)
	}
}

// TestPackOffers: a Chinese player's Mod without Chinese is offered the map's packs, ranked by
// subscribers (one keyless details request, Workshop IDs only); a Mod the map does not know
// gets one title search when its details may fetch, kept for the next time; installed packs
// are not offered (05 §5.8).
func TestPackOffers(t *testing.T) {
	t.Parallel()
	e := setup(t, false)
	e.WriteFile(filepath.Join(e.UserData, "Config", "Prefs.xml"), "<PlayerPrefs><langFolderName>ChineseSimplified</langFolderName></PlayerPrefs>")
	e.WriteFile(filepath.Join(e.App.Home, "cache", "steamDB.json"), string(steamDBWith(t)))
	e.WriteFile(filepath.Join(e.App.Home, "cache", "steamDB.index.json"),
		`{"tester.content":["1001","Big Content"],"tester.lonely":["1002","Lonely Mod"]}`)
	mods := filepath.Join(e.Game, "Mods")
	e.WriteMod(filepath.Join(mods, "Content"), testkit.Sample("tester.content", "Big Content"))
	e.WriteMod(filepath.Join(mods, "Lonely"), testkit.Sample("tester.lonely", "Lonely Mod"))
	e.WriteModsConfig("1.6.4633 rev1261", "ludeon.rimworld", "tester.content", "tester.lonely")
	scanNow(t, e)

	var details, searches atomic.Int32
	subs := map[string]int{"2001": 50, "2002": 500, "3001": 7, "3002": 9}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api":
			details.Add(1)
			r.ParseForm()
			var items []string
			for i := 0; ; i++ {
				id := r.Form.Get(fmt.Sprintf("publishedfileids[%d]", i))
				if id == "" {
					break
				}
				items = append(items, fmt.Sprintf(`{"publishedfileid":%q,"result":1,"title":"","subscriptions":%d}`, id, subs[id]))
			}
			fmt.Fprintf(w, `{"response":{"publishedfiledetails":[%s]}}`, strings.Join(items, ","))
		case "/search/":
			searches.Add(1)
			if q := r.URL.Query().Get("searchtext"); q != "Lonely Mod chinese" {
				t.Errorf("searched %q", q)
			}
			link := func(id, title string) string {
				return `<a href="https://steamcommunity.com/sharedfiles/filedetails/?id=` + id + `&searchtext=x" class="a">` + title + `</a>`
			}
			fmt.Fprint(w, link("1002", "Lonely Mod")+link("3001", "Lonely Mod "+hanzi)+link("3002", "Lonely Moderation Tools "+hanzi)+
				link("3003", "Lonely Mod \u65e5\u672c\u8a9e\u7ffb\u8a33"))
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)
	e.App.SteamAPI, e.App.WorkshopSearch = srv.URL+"/api", srv.URL+"/search/"

	ix, err := e.App.Index()
	if err != nil {
		t.Fatal(err)
	}
	content, _ := ix.ResolveOne("pkg:tester.content")
	lonely, _ := ix.ResolveOne("pkg:tester.lonely")
	offline, err := e.App.PackOffers(ix, content, false)
	if err != nil || len(offline) != 2 || details.Load() != 0 {
		t.Fatalf("offline offers %+v, %d requests, %v", offline, details.Load(), err)
	}
	got, _ := e.App.PackOffers(ix, content, true)
	if len(got) != 2 || got[0].WorkshopID != "2002" || got[0].Subs != 500 || got[0].From != app.OfferMap {
		t.Fatalf("ranked offers %+v, want 2002 (500) first from the map", got)
	}
	if n := details.Load(); n != 1 {
		t.Errorf("%d details requests, want 1 for both packs", n)
	}
	if got, _ := e.App.PackOffers(ix, content, true); details.Load() != 1 || got[0].WorkshopID != "2002" {
		t.Errorf("counts not kept: %d requests", details.Load())
	}

	if got, _ := e.App.PackOffers(ix, lonely, false); len(got) != 0 || searches.Load() != 0 {
		t.Fatalf("searched without the network: %+v", got)
	}
	got, _ = e.App.PackOffers(ix, lonely, true)
	if len(got) != 1 || got[0].WorkshopID != "3001" || got[0].From != app.OfferSearch {
		t.Fatalf("search offers %+v, want only 3001", got)
	}
	if got, _ := e.App.PackOffers(ix, lonely, true); searches.Load() != 1 || len(got) != 1 {
		t.Errorf("search not kept: %d searches", searches.Load())
	}

	out := e.MustRun("translations", "--missing")
	if !strings.Contains(out, "workshop pack: ws:2002") {
		t.Errorf("translations --missing does not name the map's pack:\n%s", out)
	}
	out = e.MustRun("translations", "subscribe", "--dry-run")
	if !strings.Contains(out, "dry run") || !strings.Contains(out, "ws:2002") || !strings.Contains(out, "ws:3001") {
		t.Errorf("translations subscribe --dry-run:\n%s", out)
	}

	// The window keeps the stale order on first paint and requests a
	// post-rest update even if the description itself is already fresh.
	e.Advance(8 * 24 * time.Hour)
	before := details.Load()
	if old, ask := e.App.WindowPackOffers(ix, content, false); !ask || len(old) != 2 || old[0].WorkshopID != "2002" || details.Load() != before {
		t.Fatalf("cached order: %v, ask %v", old, ask)
	}
	subs["2001"] = 900
	if fresh, ask := e.App.WindowPackOffers(ix, content, true); ask || len(fresh) != 2 || fresh[0].WorkshopID != "2001" || details.Load() != before+1 {
		t.Fatalf("updated order: %v, ask %v", fresh, ask)
	}
	if _, ask := e.App.WindowPackOffers(ix, content, false); ask {
		t.Fatal("fresh pack ranking requested another refresh")
	}

	// installed, a pack is no longer offered: the local rules decide what it is
	e.AddWorkshop("2002", testkit.Mod{PackageID: "tester.content.zh", Name: "Big Content Chinese pack", LoadAfter: []string{"tester.content"},
		Files: map[string]string{"Languages/ChineseSimplified/Keyed/a.xml": "<LanguageData/>"}})
	scanNow(t, e)
	ix, _ = e.App.Index()
	content, _ = ix.ResolveOne("pkg:tester.content")
	if got, _ := e.App.PackOffers(ix, content, false); len(got) != 0 {
		t.Errorf("offers with a pack installed: %+v", got)
	}
}

// TestEnglishPacks: an English game. A Korean race Mod with a separate English patch: the
// patch is a sure pack and the race is not in English; a Mod that only ships English text
// for another Mod, without saying English, is no pack; an ordinary Mod is its own English
// (05 §5.8).
func TestEnglishPacks(t *testing.T) {
	t.Parallel()
	e := setup(t, false)
	mods := filepath.Join(e.Game, "Mods")
	race := testkit.Sample("tester.race", "Rabbie The Moonrabbit race")
	race.Files["Languages/Korean/Keyed/a.xml"] = "<LanguageData/>"
	delete(race.Files, "Languages/English/Keyed/rabbiethemoonrabbitrace.xml") // its text is Korean
	e.WriteMod(filepath.Join(mods, "Race"), race)
	e.WriteMod(filepath.Join(mods, "Patch"), testkit.Mod{PackageID: "tester.race.en", Name: "Rabbie The Moonrabbit - English Patch", LoadAfter: []string{"tester.race"},
		Files: map[string]string{"Languages/English/Keyed/a.xml": "<LanguageData/>"}})
	e.WriteMod(filepath.Join(mods, "Rewards"), testkit.Mod{PackageID: "tester.rewards", Name: "Quest Rewards", LoadAfter: []string{"tester.race"},
		Files: map[string]string{"Languages/English/Keyed/a.xml": "<LanguageData/>"}})
	e.WriteMod(filepath.Join(mods, "Plain"), testkit.Sample("tester.plain", "Plain"))
	e.WriteModsConfig("1.6.4633 rev1261", "ludeon.rimworld", "tester.race", "tester.race.en", "tester.rewards", "tester.plain")
	scanNow(t, e)
	f, tr := langFacts(t, e)
	if tr.Lang.Key != "english" {
		t.Fatalf("language %+v", tr.Lang)
	}
	if p := f["tester.race.en"]; !p.IsPack() || strings.Join(p.Targets, ",") != "tester.race" {
		t.Errorf("English patch: %+v", p)
	}
	if f["tester.race"].Own {
		t.Error("the race counts as English although an English pack translates it")
	}
	if p := f["tester.rewards"]; p.Tier != 0 {
		t.Errorf("an English-only Mod that does not say English is a pack: %+v", p)
	}
	if !f["tester.plain"].Own {
		t.Error("an ordinary Mod is not its own English")
	}
}

// 05 §5.8: the translation map is the newest of its copies. The cache's (built here from
// steamDB, or the published one) against Archo Monitor's Corpus/translationmap.json.gz: a
// newer steamDB wins; from the same steamDB a published copy beats one built here; a Monitor
// copy that is not a version 1 map is passed over.
func TestTranslationMapNewestCopy(t *testing.T) {
	t.Parallel()
	e := testkit.New(t)
	monitors := filepath.Join(e.Root, "monitor")
	e.MustRun("config", "set", "monitor.dir", monitors)
	cache := filepath.Join(e.App.Home, "cache", "steamDB.translations.json")
	monitor := filepath.Join(monitors, "ArchoMonitor-1.0.0", "Corpus", app.PackMapFile)
	mapOf := func(pack string, steamdb int64, generated string) string {
		v := map[string]any{"langs": map[string]any{"japanese": map[string][]string{"1001": {pack}}}, "steamdb": steamdb}
		if generated != "" {
			v["version"], v["generated"] = 1, generated
		}
		b, _ := json.Marshal(v)
		return string(b)
	}
	writeGz := func(path, s string) {
		var z bytes.Buffer
		w := gzip.NewWriter(&z)
		w.Write([]byte(s))
		w.Close()
		e.WriteFile(path, z.String())
	}
	packOf := func() string {
		pm := e.App.TranslationMap()
		if pm == nil {
			return ""
		}
		return strings.Join(pm.Packs("japanese", "1001"), ",")
	}

	e.WriteFile(cache, mapOf("2001", 100, "")) // built here from steamDB 100
	if got := packOf(); got != "2001" {
		t.Fatalf("cache alone: %q", got)
	}
	writeGz(monitor, mapOf("2002", 100, "2026-12-06T00:00:00Z")) // published, same steamDB
	if got := packOf(); got != "2002" {
		t.Fatalf("a published Monitor copy of the same steamDB lost to a local build: %q", got)
	}
	e.WriteFile(cache, mapOf("2003", 101, "")) // a newer steamDB built here
	if got := packOf(); got != "2003" {
		t.Fatalf("an older steamDB won: %q", got)
	}
	writeGz(monitor, `{"version":2,"steamdb":200,"langs":{"japanese":{"1001":["2004"]}}}`)
	if got := packOf(); got != "2003" {
		t.Fatalf("an unusable Monitor copy was taken: %q", got)
	}
}
