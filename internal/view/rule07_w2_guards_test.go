package view_test

// Wave-2 guards for 07 rules that were kept as text (docs/prune/rules/07.tsv).

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/view"
)

// 07 §7.1: the import preview names the source and the list's own name.
func TestRule07PreviewNamesSourceAndList(t *testing.T) {
	t.Parallel()
	e := exchangeEnv(t)
	code, err := app.ShareCode("Rule07 List", "1.6", []string{"ludeon.rimworld", "tester.b"}, map[string]string{}, map[string]string{})
	if err != nil {
		t.Fatal(err)
	}
	imp, err := view.ReadImport(e.App, view.ImportText, code)
	if err != nil {
		t.Fatal(err)
	}
	p, err := view.PreviewImport(e.App, imp)
	if err != nil || p.Name != "Rule07 List" || p.Source != "share code" {
		t.Fatalf("preview: %v name %q source %q", err, p.Name, p.Source)
	}
}

// 07 §7.2: pasted text uses the network only for one line that is a Rentry link, a
// Workshop link or a number of at least 6 digits (read as a collection); several lines,
// or a shorter number, are read offline. Text with no Mods in it is refused with an error
// that names the accepted sources.
func TestRule07PastedTextNetworkAndNoMods(t *testing.T) {
	e := exchangeEnv(t)
	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		http.NotFound(w, r)
	}))
	t.Cleanup(srv.Close)
	e.App.SteamAPI, e.App.SteamCollectionAPI = srv.URL+"/api", srv.URL+"/collection"
	old := app.RentryEdit
	app.RentryEdit = srv.URL + "/rentry/%s/edit"
	t.Cleanup(func() { app.RentryEdit = old })

	for _, text := range []string{
		"12345",
		"https://rentry.co/abc\nhttps://steamcommunity.com/sharedfiles/filedetails/?id=3000000001\n2009463077",
	} {
		view.ReadImport(e.App, view.ImportText, text)
		if n := hits.Load(); n != 0 {
			t.Fatalf("%q went online (%d requests)", text, n)
		}
	}
	for _, text := range []string{"123456", "https://steamcommunity.com/workshop/filedetails/?id=3000000001", "https://rentry.co/abc"} {
		before := hits.Load()
		view.ReadImport(e.App, view.ImportText, text)
		if hits.Load() == before {
			t.Fatalf("%q was not fetched", text)
		}
	}
	_, err := view.ReadImport(e.App, view.ImportText, "hello there\nnothing here")
	if err == nil || !strings.Contains(err.Error(), "RimSort, RimCrow, RimPy, RimStack or RimWorld, a share code, packageIds or workshop links") {
		t.Fatalf("no-Mods error: %v", err)
	}
}
