package cmds_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/cmds"
	"github.com/ToumanLin/RimArcho/internal/testkit"
)

// TestRule07ModTextShellDownload: 07 §6.1: from a terminal, `config set modtext.show on`
// downloads the interface language's data file, and so does `config set ui.lang` to another
// language while suggested names are on (VM 2026-12-15 Windows bug D: neither downloaded).
// Inside the window the command fetches nothing itself: the window does it in the background.
func TestRule07ModTextShellDownload(t *testing.T) {
	var mu sync.Mutex
	var got []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		lang := strings.TrimSuffix(strings.TrimPrefix(r.URL.Path, "/"), ".json")
		mu.Lock()
		got = append(got, lang)
		mu.Unlock()
		w.Write([]byte(`{"version":1,"lang":"` + lang + `","model":"m","date":"2026-12-15","mods":{"1001":{"n":"Alfa ` + lang + `"}}}`))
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
	shell := func(args ...string) {
		t.Helper()
		if out, code := cmds.ExecuteContext(cmds.FromShell(context.Background()), e.App, args); code != cmds.ExitOK {
			t.Fatalf("%v: %d %s", args, code, out)
		}
	}
	e.MustRun("config", "set", "ui.lang", "ja")
	e.MustRun("config", "set", app.ModTextSetting, "on") // as the window runs it: no download here
	if len(got) != 0 {
		t.Fatalf("the window's command downloaded %v", got)
	}
	shell("config", "set", app.ModTextSetting, "on")
	shell("config", "set", "ui.lang", "ko")
	shell("config", "set", "ui.lang", "ko") // fresh copy: nothing again
	if strings.Join(got, ",") != "ja,ko" {
		t.Fatalf("downloads %v, want ja then ko", got)
	}
}
