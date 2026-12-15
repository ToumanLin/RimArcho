package app_test

import (
	"bytes"
	"compress/gzip"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/testkit"
)

// 07 §6.1 (suggested names): the data file of the interface's language is downloaded only when
// the player turned suggested names on, never for an English interface or with a local file named; a
// file that is not that language's data is refused and the copy there is stays.
func TestRule07ModTextDownload(t *testing.T) {
	var asked atomic.Int32
	body := `{"version":1,"lang":"zh","model":"m","date":"2026-12-11","mods":{"1001":{"n":"Alfa ZH","s":"summary"}}}`
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		asked.Add(1)
		if !strings.HasSuffix(r.URL.Path, "/zh.json") {
			http.NotFound(w, r)
			return
		}
		w.Write([]byte(body))
	}))
	defer srv.Close()
	old := app.ModTextURL
	app.ModTextURL = srv.URL + "/%s.json"
	defer func() { app.ModTextURL = old }()

	e := testkit.New(t)
	e.AddWorkshop("1001", testkit.Sample("tester.a", "Alpha"))
	e.AddEnv(false)
	e.MustRun("scan")
	t.Setenv("ARCHO_LANG", "")
	if err := e.App.Store.SetMeta("cfg:ui.lang", "zh"); err != nil {
		t.Fatal(err)
	}
	e.MustRun("config", "set", app.LangSetting, "ChineseSimplified")
	if err := e.App.RefreshModText(true); err != nil || asked.Load() != 0 {
		t.Fatalf("off: %v, %d requests", err, asked.Load())
	}
	e.MustRun("config", "set", app.ModTextSetting, "on")
	e.App.Store.SetMeta("cfg:ui.lang", "en")
	if err := e.App.RefreshModText(true); err != nil || asked.Load() != 0 {
		t.Fatalf("English: %v, %d requests", err, asked.Load())
	}
	e.App.Store.SetMeta("cfg:ui.lang", "zh")
	if err := e.App.RefreshModText(false); err != nil || asked.Load() != 1 {
		t.Fatalf("on, Chinese: %v, %d requests", err, asked.Load())
	}
	p := filepath.Join(e.App.Home, "cache", "modtext.zh.json")
	if b, err := os.ReadFile(p); err != nil || string(b) != body {
		t.Fatalf("stored: %v", err)
	}
	if err := e.App.RefreshModText(false); err != nil || asked.Load() != 1 {
		t.Fatalf("a fresh copy is fetched again: %d requests", asked.Load())
	}
	body = `{"version":1,"lang":"ja","mods":{"1001":{"n":"x"}}}` // another language's file
	if err := e.App.RefreshModText(true); err == nil {
		t.Fatal("a ja file stored as zh")
	}
	if b, _ := os.ReadFile(p); !strings.Contains(string(b), "Alfa ZH") {
		t.Fatal("the refused download replaced the copy")
	}
	ix, err := e.App.Index()
	if err != nil {
		t.Fatal(err)
	}
	for _, m := range ix.Mods {
		if m.Name == "Alpha" {
			if s := ix.ModText(m); s == nil || s.Name != "Alfa ZH" {
				t.Fatalf("from the download: %+v", s)
			}
		}
	}
	local := filepath.Join(t.TempDir(), "mine.json")
	os.WriteFile(local, []byte(body), 0o644)
	e.MustRun("config", "set", app.ModTextFileSetting, local)
	if err := e.App.RefreshModText(true); err != nil || asked.Load() != 2 {
		t.Fatalf("a local file named: %v, %d requests", err, asked.Load())
	}
}

// 07 §6.1 (suggested names): Archo Monitor carries every language in Corpus/modtext.<lang>.json.gz
// (maintainer, 2026-12-15: Steam reaches players GitHub does not). The newest copy of the
// interface's language is read, the download's or a Monitor's; a Monitor copy of another
// language is passed over; while a Monitor copy is fresh, nothing is downloaded.
func TestRule07ModTextMonitorCopy(t *testing.T) {
	var asked atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		asked.Add(1)
		w.Write([]byte(`{"version":1,"lang":"zh","model":"m","date":"2026-12-01","mods":{"1001":{"n":"Alfa download"}}}`))
	}))
	defer srv.Close()
	old := app.ModTextURL
	app.ModTextURL = srv.URL + "/%s.json"
	defer func() { app.ModTextURL = old }()
	oldRecheck := app.ModTextRecheck
	app.ModTextRecheck = 0 // read the files again on every look
	defer func() { app.ModTextRecheck = oldRecheck }()

	e := testkit.New(t)
	e.AddWorkshop("1001", testkit.Sample("tester.a", "Alpha"))
	e.AddEnv(false)
	e.MustRun("scan")
	t.Setenv("ARCHO_LANG", "")
	monitors := filepath.Join(e.Root, "monitor")
	e.MustRun("config", "set", "monitor.dir", monitors)
	e.MustRun("config", "set", app.ModTextSetting, "on")
	if err := e.App.Store.SetMeta("cfg:ui.lang", "zh"); err != nil {
		t.Fatal(err)
	}
	gz := func(path, s string) {
		var z bytes.Buffer
		w := gzip.NewWriter(&z)
		w.Write([]byte(s))
		w.Close()
		e.WriteFile(path, z.String())
	}
	file := func(lang, date, name string) string {
		return fmt.Sprintf(`{"version":1,"lang":%q,"model":"m","date":%q,"mods":{"1001":{"n":%q}}}`, lang, date, name)
	}
	name := func() string {
		ix, err := e.App.Index()
		if err != nil {
			t.Fatal(err)
		}
		for _, m := range ix.Mods {
			if m.Name == "Alpha" {
				if s := ix.ModText(m); s != nil {
					return s.Name
				}
			}
		}
		return ""
	}
	mon := filepath.Join(monitors, "ArchoMonitor-1.0.0", "Corpus", fmt.Sprintf(app.ModTextMonitorFile, "zh"))
	today := time.Now().Format("2006-01-02")
	gz(mon, file("zh", today, "Alfa monitor"))
	if err := e.App.RefreshModText(false); err != nil || asked.Load() != 0 {
		t.Fatalf("a fresh Monitor copy: %v, %d requests", err, asked.Load())
	}
	if got := name(); got != "Alfa monitor" {
		t.Fatalf("Monitor copy alone: %q", got)
	}
	gz(mon, file("zh", "2026-11-01", "Alfa old monitor"))
	if err := e.App.RefreshModText(false); err != nil || asked.Load() != 1 {
		t.Fatalf("an old Monitor copy: %v, %d requests", err, asked.Load())
	}
	if got := name(); got != "Alfa download" {
		t.Fatalf("the newer download: %q", got)
	}
	gz(mon, file("zh", "2026-12-08", "Alfa newer monitor"))
	if got := name(); got != "Alfa newer monitor" {
		t.Fatalf("the newer Monitor copy: %q", got)
	}
	gz(mon, file("ja", "2026-12-20", "Alfa JA"))
	if got := name(); got != "Alfa download" {
		t.Fatalf("a Monitor copy of another language: %q", got)
	}
}
