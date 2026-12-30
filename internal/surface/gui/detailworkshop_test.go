//go:build windows || cgo

package gui

import (
	"io"
	"net/http"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/bbcode"
)

// The post-rest reply is the refresh notification, not another stale
// snapshot. Both the stale default and its translation refresh in one
// round trip to the window, with no network on cursor movement (16 §4.3).
func TestDetailWorkshopRevalidation(t *testing.T) {
	e, api, _ := fixture(t)
	ix, err := e.App.Index()
	if err != nil {
		t.Fatal(err)
	}
	m, err := ix.ResolveOne("ws:1001")
	if err != nil {
		t.Fatal(err)
	}
	if err := e.App.Store.SetMeta("cfg:ui.lang", "zh"); err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(e.App.Home, "cache", "workshop")
	e.WriteFile(filepath.Join(dir, "1001.json"), `{"id":"1001","result":1,"title":"Alpha","description":"This is the old description for your game.","time_updated":1}`)
	lang := filepath.Join(dir, "1001.schinese.json")
	old := `{"id":"1001","lang":"schinese","description":"old translation","time_updated":1}`
	e.WriteFile(lang, old)
	var details, pages atomic.Int32
	e.App.SteamAPI = "https://example.invalid/api"
	e.App.WorkshopSearch = "https://example.invalid/search"
	e.App.HTTP.Transport = accountTransport(func(r *http.Request) (*http.Response, error) {
		var body string
		switch r.URL.Path {
		case "/api":
			details.Add(1)
			body = `{"response":{"publishedfiledetails":[{"publishedfileid":"1001","result":1,"title":"Alpha","description":"This is the new description for your game.","time_updated":2000000000}]}}`
		case "/sharedfiles/filedetails/":
			pages.Add(1)
			body = `<div class="workshopItemDescription">new translation</div>`
		case "/search":
		default:
			t.Errorf("unexpected request: %s", r.URL.Path)
		}
		return &http.Response{StatusCode: 200, Request: r, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(body))}, nil
	})
	check := func(fetch, pending bool, text string, n, p int32) {
		t.Helper()
		d, err := api.Detail(m.ID, false, fetch, false)
		if err != nil {
			t.Fatal(err)
		}
		if got := strings.TrimSpace(bbcode.Plain(d.Workshop)); got != text || d.Fetch != pending || details.Load() != n || pages.Load() != p {
			t.Fatalf("text %q pending %v details %d pages %d", got, d.Fetch, details.Load(), pages.Load())
		}
	}
	check(false, true, "old translation", 0, 0)
	check(true, false, "new translation", 1, 1)
	check(false, false, "new translation", 1, 1)
	e.WriteFile(lang, old)
	check(false, true, "old translation", 1, 1)
	check(true, false, "new translation", 1, 2)
}
