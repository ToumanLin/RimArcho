//go:build windows || cgo

package gui

import (
	"bytes"
	"context"
	"encoding/json"
	"image"
	"image/png"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/imgtext"
)

// 16 §4.3: looking at a description reads nothing; the reading the player asks for sends one
// event a picture and an end, and a stop ends it.
func TestRule164ImageTextEvents(t *testing.T) {
	t.Parallel()
	var pic bytes.Buffer
	png.Encode(&pic, image.NewRGBA(image.Rect(0, 0, 40, 20)))
	hits := make(chan string, 9)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits <- r.URL.Path
		if r.URL.Path != "/a.png" {
			http.NotFound(w, r)
			return
		}
		w.Write(pic.Bytes())
	}))
	t.Cleanup(srv.Close)
	e, api, _ := fixture(t)
	e.App.HTTP = srv.Client()
	file := imgtext.File{Name: "reader", URLs: []string{srv.URL}, Size: 3}
	e.App.ImageTextFiles = []imgtext.File{file}
	urls := []string{srv.URL + "/a.png", srv.URL + "/gone.png"}
	k, err := api.ImageTexts(urls)
	if err != nil || k.Ready || !k.Available || len(k.Offer) == 0 || len(k.Texts) != 0 || len(hits) != 0 {
		t.Fatalf("%+v %v, %d requests", k, err, len(hits))
	}
	dir := e.App.OfferImageText().Dir
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	e.WriteFile(dir+"/reader", "123")
	hold := make(chan struct{})
	e.App.ImageTextRunner = func(ctx context.Context, args []string, line func(string)) error {
		select {
		case <-hold:
		case <-ctx.Done():
			return ctx.Err()
		}
		for _, n := range args {
			line(n + " " + app.ImageTextFailed)
		}
		return nil
	}
	events := make(chan map[string]any, 9)
	api.setEmit(func(name string, data any) {
		if name != "image-text" {
			return
		}
		b, _ := json.Marshal(data)
		m := map[string]any{}
		json.Unmarshal(b, &m)
		events <- m
	})
	next := func() map[string]any {
		select {
		case m := <-events:
			return m
		case <-time.After(20 * time.Second):
			t.Fatal("no event")
			return nil
		}
	}
	id, err := api.ReadImageTexts(urls)
	if err != nil {
		t.Fatal(err)
	}
	close(hold)
	states := map[string]any{}
	for range 2 {
		m := next()
		x := m["text"].(map[string]any)
		states[x["url"].(string)] = x["state"]
		if m["id"] != float64(id) {
			t.Fatalf("event %v of reading %d", m, id)
		}
	}
	if states[urls[0]] != "failed" || states[urls[1]] != "noimage" {
		t.Fatalf("%v", states)
	}
	if m := next(); m["end"] != true || m["error"] != nil {
		t.Fatalf("end: %v", m)
	}
	hold = make(chan struct{})
	if _, err := api.ReadImageTexts(urls[:1]); err != nil {
		t.Fatal(err)
	}
	api.StopImageTexts()
	if m := next(); m["end"] != true || m["error"] != nil {
		t.Fatalf("after the stop: %v", m)
	}
}

// 16 §4.3: the click opens Bing Translator with the text, one part a click, and says which;
// without a text nothing opens.
func TestRule164TranslateTextOpensBing(t *testing.T) {
	_, api, _ := fixture(t)
	var opened []string
	api.open = func(u string) error { opened = append(opened, u); return nil }
	if _, err := api.TranslateText("  ", 0); err == nil || len(opened) != 0 {
		t.Fatalf("no text: %v, opened %v", err, opened)
	}
	r, err := api.TranslateText("Tomb maker\nNeeds stone", 0)
	if err != nil || r.Parts != 1 || r.Said != "" || len(opened) != 1 {
		t.Fatalf("%+v %v, opened %v", r, err, opened)
	}
	if u, _ := url.Parse(opened[0]); u.Scheme != "https" || u.Host != "www.bing.com" || u.Query().Get("text") != "Tomb maker\nNeeds stone" {
		t.Fatalf("opened %s", opened[0])
	}
	long := strings.Repeat("The keepers carry stone. ", 90)
	for i := range 3 {
		if r, err = api.TranslateText(long, i); err != nil || r.Part != i || r.Parts != 3 || r.Said == "" {
			t.Fatalf("part %d: %+v %v", i, r, err)
		}
	}
	if len(opened) != 4 {
		t.Fatalf("%d pages for 4 clicks", len(opened))
	}
}
