package app_test

import (
	"fmt"
	"html"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/store"
	"github.com/ToumanLin/RimArcho/internal/testkit"
)

// fakeWorkshop answers GetPublishedFileDetails with each item's default text and serves the
// Workshop page, translated when the item has a translation into l. It counts requests.
type fakeWorkshop struct {
	mu      sync.Mutex
	def     map[string]string            // id → default description (BBCode)
	defHTML map[string]string            // id → the default description as the page shows it
	updated int64                        // time_updated of every item
	pages   map[string]map[string]string // id → Steam language → description HTML
	limit   bool                         // the page answers 429
	broken  map[string]bool              // id → the page has no description (an age gate)
	api     int
	page    map[string]int // "id/l" → requests
}

func (f *fakeWorkshop) serve(t *testing.T) *httptest.Server {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		defer f.mu.Unlock()
		switch r.URL.Path {
		case "/api":
			f.api++
			r.ParseForm()
			id := r.Form.Get("publishedfileids[0]")
			fmt.Fprintf(w, `{"response":{"result":1,"resultcount":1,"publishedfiledetails":[{"publishedfileid":%q,"result":1,"title":"Default title","description":%q,"time_updated":%d}]}}`, id, f.def[id], f.updated)
		case "/sharedfiles/filedetails/":
			id, l := r.URL.Query().Get("id"), r.URL.Query().Get("l")
			f.page[id+"/"+l]++
			if f.limit {
				w.Header().Set("Retry-After", "60")
				w.WriteHeader(http.StatusTooManyRequests)
				return
			}
			if f.broken[id] {
				fmt.Fprint(w, `<html><body><div class="error_ctn">Please sign in to view this item.</div></body></html>`)
				return
			}
			body, title := f.pages[id][l], "Localized title"
			if body == "" { // no translation: Steam shows the default text
				body, title = f.defHTML[id], "Default title"
			}
			fmt.Fprintf(w, `<html><body><div class="workshopItemTitle">%s</div><div class="detailBox"><div class="workshopItemDescription" id="highlightContent">%s</div></div></body></html>`, title, body)
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)
	return srv
}

func (f *fakeWorkshop) counts(key string) (api, page int) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.api, f.page[key]
}

func TestDescribeLanguage(t *testing.T) {
	t.Parallel()
	if os.Getenv("ARCHO_LANG") != "" {
		t.Skip("ARCHO_LANG overrides ui.lang")
	}
	e := testkit.New(t)
	for _, id := range []string{"3001", "3002", "3003", "3004"} {
		e.AddWorkshop(id, testkit.Sample("tester.m"+id, "Mod "+id))
		e.SetTimeUpdated(id, 1790000000)
	}
	e.AddEnv(false)
	e.MustRun("scan")
	english := "[h1]Weapon Station[/h1]\n" + strings.Repeat("A lightweight platform for the weapons that you have. ", 10)
	chinese := `<div class="bb_h2">武器基站</div>轻量级通用无人武器平台解决方案：<b>武器基站</b>。<br><br>` + strings.Repeat("凡是能被小人装备的，都能被武器基站安装。", 5) +
		`<ul class="bb_ul"><li>支持模组武器</li><li>支持 <a class="bb_link" href="https://steamcommunity.com/linkfilter/?u=https%3A%2F%2Fexample.invalid%2Fce">CE</a></li></ul>`
	f := &fakeWorkshop{
		def:     map[string]string{"3001": english, "3002": english + " No translation.", "3003": "[h1]武器基站[/h1]\n" + strings.Repeat("轻量级通用无人武器平台解决方案。", 10), "3004": english},
		broken:  map[string]bool{"3004": true},
		defHTML: map[string]string{"3002": `<div class="bb_h1">Weapon Station</div>` + html.EscapeString(strings.Repeat("A lightweight platform for the weapons that you have. ", 10)+" No translation.")},
		updated: 1790000000,
		pages:   map[string]map[string]string{"3001": {"schinese": chinese}, "3003": {"english": "<b>Weapon Station</b><br>" + strings.Repeat("An English translation. ", 10)}},
		page:    map[string]int{},
	}
	srv := f.serve(t)
	e.App.SteamAPI = srv.URL + "/api"
	ix, err := e.App.Index()
	if err != nil {
		t.Fatal(err)
	}
	mod := func(id string) *store.Mod {
		m, err := ix.ResolveOne("ws:" + id)
		if err != nil {
			t.Fatal(err)
		}
		return m
	}

	// English interface, English default: the details alone, no page.
	e.MustRun("config", "set", "ui.lang", "en")
	d := e.App.Describe(ix, mod("3001"), true, false)
	if api, page := f.counts("3001/english"); d.WorkshopLang != "" || !strings.Contains(d.Workshop, "lightweight") || api != 1 || page != 0 {
		t.Fatalf("en: %+v api %d page %d", d, api, page)
	}

	// Chinese interface: without fetch (the window's first read) the default text and a
	// state asking for the fetch; then the page's translation, once; then from the cache.
	e.MustRun("config", "set", "ui.lang", "zh")
	d = e.App.Describe(ix, mod("3001"), false, false)
	if _, page := f.counts("3001/schinese"); d.WorkshopState != app.TranslationNotCached || d.WorkshopLang != "" || !strings.Contains(d.Workshop, "lightweight") || page != 0 {
		t.Fatalf("zh before the fetch: %+v page %d", d, page)
	}
	for range 2 {
		d = e.App.Describe(ix, mod("3001"), true, false)
		api, page := f.counts("3001/schinese")
		if d.WorkshopLang != "schinese" || d.WorkshopState != "cached" || api != 1 || page != 1 {
			t.Fatalf("zh: %+v api %d page %d", d, api, page)
		}
	}
	for _, want := range []string{"[h2]武器基站[/h2]", "[b]武器基站[/b]", "[list]", "[*]支持模组武器", "[url=https://example.invalid/ce]CE[/url]"} {
		if !strings.Contains(d.Workshop, want) {
			t.Fatalf("zh text lacks %q:\n%s", want, d.Workshop)
		}
	}
	if _, err := os.Stat(filepath.Join(e.App.Home, "cache", "workshop", "3001.schinese.json")); err != nil {
		t.Fatal(err)
	}
	// The English cache is untouched: switching back needs no request.
	e.MustRun("config", "set", "ui.lang", "en")
	if d = e.App.Describe(ix, mod("3001"), true, false); d.WorkshopLang != "" || !strings.Contains(d.Workshop, "lightweight") {
		t.Fatalf("back to en: %+v", d)
	}
	if api, _ := f.counts(""); api != 1 {
		t.Fatalf("back to en: api %d", api)
	}

	// No translation: the default BBCode is kept, and the answer is remembered.
	e.MustRun("config", "set", "ui.lang", "zh")
	for range 2 {
		d = e.App.Describe(ix, mod("3002"), true, false)
		if _, page := f.counts("3002/schinese"); d.WorkshopLang != "" || !strings.HasPrefix(d.Workshop, "[h1]Weapon Station[/h1]") || page != 1 {
			t.Fatalf("no translation: %+v page %d", d, page)
		}
	}

	// A page without a description (an age gate, a sign-in page) is kept for a day.
	for range 2 {
		d = e.App.Describe(ix, mod("3004"), true, false)
		if d.WorkshopLang != "" || !strings.Contains(d.Workshop, "lightweight") || pageCount(f, "3004/schinese") != 1 {
			t.Fatalf("no description: %+v pages %d", d, pageCount(f, "3004/schinese"))
		}
	}
	if d = e.App.Describe(ix, mod("3004"), false, false); d.WorkshopState != "cached" {
		t.Fatalf("a kept failure asks for a fetch: %+v", d)
	}
	e.Advance(25 * time.Hour)
	if d = e.App.Describe(ix, mod("3004"), false, false); d.WorkshopState != app.TranslationNotCached {
		t.Fatalf("a day later: %+v", d)
	}
	if e.App.Describe(ix, mod("3004"), true, false); pageCount(f, "3004/schinese") != 2 {
		t.Fatalf("a day later: pages %d", pageCount(f, "3004/schinese"))
	}

	// A Chinese default in the Chinese interface: no page.
	if d = e.App.Describe(ix, mod("3003"), true, false); d.WorkshopLang != "" || pageCount(f, "3003/schinese") != 0 {
		t.Fatalf("zh default: %+v", d)
	}
	// ...and in the English interface, its English translation.
	e.MustRun("config", "set", "ui.lang", "en")
	if d = e.App.Describe(ix, mod("3003"), true, false); d.WorkshopLang != "english" || !strings.Contains(d.Workshop, "[b]Weapon Station[/b]") {
		t.Fatalf("en translation: %+v", d)
	}

	// Refresh reads the page again; offline reads only the cache.
	e.MustRun("config", "set", "ui.lang", "zh")
	e.App.Describe(ix, mod("3001"), true, true)
	if _, page := f.counts("3001/schinese"); page != 2 {
		t.Fatalf("refresh: page %d", page)
	}
	e.MustRun("config", "set", "workshop.fetch", "off")
	if d = e.App.Describe(ix, mod("3001"), true, true); d.WorkshopLang != "schinese" {
		t.Fatalf("offline with the translation cached: %+v", d)
	}
	e.MustRun("config", "set", "ui.lang", "ja") // only the default is cached
	if d = e.App.Describe(ix, mod("3001"), true, false); d.WorkshopLang != "" || !strings.Contains(d.Workshop, "lightweight") || pageCount(f, "3001/japanese") != 0 {
		t.Fatalf("offline, other language: %+v", d)
	}
	e.MustRun("config", "set", "workshop.fetch", "on")

	// Steam limits the page: the default text stays, the reason is given, a cooldown starts.
	f.mu.Lock()
	f.limit = true
	f.mu.Unlock()
	d = e.App.Describe(ix, mod("3001"), true, false)
	if d.WorkshopLang != "" || d.WorkshopLangState == "" || !strings.Contains(d.Workshop, "lightweight") {
		t.Fatalf("limited: %+v", d)
	}
	d = e.App.Describe(ix, mod("3001"), true, false)
	if !strings.Contains(d.WorkshopLangState, "limiting") || pageCount(f, "3001/japanese") != 1 {
		t.Fatalf("cooldown: %+v, pages %d", d, pageCount(f, "3001/japanese"))
	}

	// The CLI names the translation.
	f.mu.Lock()
	f.limit = false
	f.mu.Unlock()
	e.MustRun("config", "set", "ui.lang", "zh")
	if out := e.MustRun("describe", "ws:3001", "--offline"); !strings.Contains(out, "language: schinese") || !strings.Contains(out, "轻量级通用无人武器平台解决方案") {
		t.Fatalf("describe:\n%s", out)
	}
}

func pageCount(f *fakeWorkshop, key string) int {
	_, n := f.counts(key)
	return n
}
