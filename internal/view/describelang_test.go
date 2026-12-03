package view_test

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/testkit"
	"github.com/ToumanLin/RimArcho/internal/view"
)

// The windows (GUI and TUI) read the details without the network first, then fetch once the
// cursor has rested when view.WantsFetch says so (16 §4.3 items 3, 7). With the default text
// already cached, a missing translation must still ask for that fetch.
func TestDetailFetchesTranslation(t *testing.T) {
	t.Setenv("ARCHO_LANG", "")
	t.Cleanup(func() { view.SetLang("en") })
	e := testkit.New(t)
	e.AddWorkshop("3101", testkit.Sample("tester.ws3101", "Weapon Station"))
	e.SetTimeUpdated("3101", 1790000000)
	e.AddEnv(false)
	e.MustRun("scan")
	def := "[h1]Weapon Station[/h1]\n" + strings.Repeat("A lightweight platform for the weapons that you have. ", 10)
	var api, pages int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api":
			atomic.AddInt32(&api, 1)
			fmt.Fprintf(w, `{"response":{"publishedfiledetails":[{"publishedfileid":"3101","result":1,"title":"Weapon Station","description":%q,"time_updated":1790000000}]}}`, def)
		case "/sharedfiles/filedetails/":
			atomic.AddInt32(&pages, 1)
			fmt.Fprint(w, `<div class="workshopItemTitle">武器基站</div><div class="workshopItemDescription"><div class="bb_h1">武器基站</div>`+strings.Repeat("轻量级通用无人武器平台解决方案。", 10)+`</div>`)
		}
	}))
	t.Cleanup(srv.Close)
	e.App.SteamAPI = srv.URL + "/api"
	ix, err := e.App.Index()
	if err != nil {
		t.Fatal(err)
	}
	mod, err := ix.ResolveOne("ws:3101")
	if err != nil {
		t.Fatal(err)
	}
	// The update check has cached the default text.
	if d := view.LoadDetail(e.App, ix, mod, true, false); view.WantsFetch(d) || api != 1 {
		t.Fatalf("en: %+v, api %d", d.Desc, api)
	}

	e.MustRun("config", "set", "ui.lang", "zh")
	view.SetLang("zh")
	d := view.LoadDetail(e.App, ix, mod, false, false) // the window's first read
	if !view.WantsFetch(d) || d.Desc.WorkshopState != app.TranslationNotCached || view.DescNote(d) == "" || pages != 0 {
		t.Fatalf("zh first read: %+v, note %q, pages %d", d.Desc, view.DescNote(d), pages)
	}
	d.Fetching = true
	if view.DescNote(d) == "" {
		t.Fatal("no note while fetching")
	}
	d = view.LoadDetail(e.App, ix, mod, true, false) // the rest-then-fetch read
	if view.WantsFetch(d) || d.Desc.WorkshopLang != "schinese" || len(d.Workshop) == 0 || pages != 1 || api != 1 {
		t.Fatalf("zh fetched: %+v, pages %d api %d", d.Desc, pages, api)
	}
	if d = view.LoadDetail(e.App, ix, mod, false, false); view.WantsFetch(d) || d.Desc.WorkshopLang != "schinese" || view.DescNote(d) != "" {
		t.Fatalf("zh cached: %+v note %q", d.Desc, view.DescNote(d))
	}
}
