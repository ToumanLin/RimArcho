//go:build windows || cgo

package gui

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/bbcode"
	"github.com/ToumanLin/RimArcho/internal/subscribe"
	"github.com/ToumanLin/RimArcho/internal/testkit"
	"github.com/ToumanLin/RimArcho/internal/view"
)

// TestRule16PageDescription: the add a subscription card previews a download page from the
// one read it already makes (its picture and text as blocks, its pictures out of the text);
// subscribing keeps the page's text beside the record, and the details show it under
// "Description / Mod page" after About.xml; a subscription made before the text was kept gets
// it at its next update check; a Mod that is no subscription shows none (16 §2.9, 16 §4.3).
func TestRule16PageDescription(t *testing.T) {
	t.Parallel()
	e, api, events := fixture(t)
	reads := 0
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		reads++
		fmt.Fprint(w, `<meta property="og:image" content="/cover.png"><script type="application/ld+json">{"name":"Example Colony Tweaks","softwareVersion":"1","dateModified":"2026-10-24T15:00:00+0000"}</script>
<h2>About This File</h2><div><p>Makes colonies <b>better</b>.</p><img src="/shot.png"><ul><li>One</li></ul></div>`)
	}))
	t.Cleanup(srv.Close)
	e.App.HTTP = srv.Client()

	p, err := api.SubscriptionPage(srv.URL)
	if err != nil || reads != 1 || p.Preview == nil || p.Preview.Image != srv.URL+"/cover.png" {
		t.Fatalf("page: %+v %v (reads %d)", p, err, reads)
	}
	for _, b := range p.Preview.Blocks {
		if b.Kind == bbcode.Image {
			t.Fatalf("preview text has a picture: %+v", p.Preview.Blocks)
		}
	}
	if len(p.Preview.Blocks) == 0 || p.Preview.Blocks[0].Text() != "Makes colonies better." {
		t.Fatalf("preview blocks: %+v", p.Preview.Blocks)
	}
	if pagePreview("", "") != nil {
		t.Fatal("a page with nothing has a preview")
	}

	files := filepath.Join(t.TempDir(), "downloaded")
	e.WriteMod(files, testkit.Sample("example.colony", "Example Colony Tweaks"))
	if _, err := api.Subscribe(SubscriptionRequest{Kind: "page", URL: srv.URL, From: files}); err != nil {
		t.Fatal(err)
	}
	install := endedTask(t, api, view.TaskSubscribe)
	waitSettingEnd(t, events, install.ID)
	if install.State != app.TaskDone {
		t.Fatalf("install: %+v", install)
	}
	ss, err := e.App.Subscriptions()
	if err != nil || len(ss) != 1 {
		t.Fatalf("subs: %+v %v", ss, err)
	}
	sub := ss[0]
	kept := subscribe.ReadPageText(sub.Folder)
	if kept == nil || kept.From != "page" || kept.Image != srv.URL+"/cover.png" || !strings.Contains(kept.Text, "[b]better[/b]") {
		t.Fatalf("kept: %+v", kept)
	}
	detail := func() *Detail {
		t.Helper()
		d, err := api.Detail(sub.Mod.ID, false, false, true)
		if err != nil {
			t.Fatal(err)
		}
		return d
	}
	d := detail()
	if d.PageTitle != view.T("Description / Mod page") || len(d.Page) == 0 || d.Page[0].Kind != bbcode.Image || d.Page[0].URL != srv.URL+"/cover.png" {
		t.Fatalf("detail page: %q %+v", d.PageTitle, d.Page)
	}

	// made before the text was kept: the update check brings it
	if err := os.Remove(filepath.Join(sub.Folder, subscribe.PageTextFile)); err != nil {
		t.Fatal(err)
	}
	if d := detail(); len(d.Page) != 0 {
		t.Fatalf("page without its text: %+v", d.Page)
	}
	if _, err := api.LibraryDo(view.OpSubCheck, []string{sub.Ref}); err != nil {
		t.Fatal(err)
	}
	check := endedTask(t, api, view.OpSubCheck)
	waitSettingEnd(t, events, check.ID)
	if check.State != app.TaskDone || subscribe.ReadPageText(sub.Folder) == nil {
		t.Fatalf("check: %+v", check)
	}
	if d := detail(); len(d.Page) == 0 {
		t.Fatal("no page after the check")
	}

	// not a subscription: no page
	ix, err := e.App.Index()
	if err != nil {
		t.Fatal(err)
	}
	for _, m := range ix.Mods {
		if m.ID == sub.Mod.ID {
			continue
		}
		if d, err := api.Detail(m.ID, false, false, false); err != nil || len(d.Page) != 0 || d.PageTitle != "" {
			t.Fatalf("%s: %+v %v", m.ID, d, err)
		}
		break
	}
}
