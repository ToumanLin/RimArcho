package view_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/feedback"
	"github.com/ToumanLin/RimArcho/internal/testkit"
	"github.com/ToumanLin/RimArcho/internal/view"
)

// 16 §2.14 "Folders": the Workshop folder of a game downloaded through SteamCMD is listed in
// Folders and removed like a SteamCMD folder the player added (confirmed, files stay).
func TestRule16214DownloadedGameWorkshopRow(t *testing.T) {
	view.SetLang("en")
	e := testkit.New(t)
	game := e.OtherGame("downloaded", "1.6.4633 rev1261")
	ws := filepath.Join(game, "steamapps", "workshop", "content", "294100")
	e.WriteMod(filepath.Join(ws, "2001"), testkit.Sample("tester.dl", "Downloaded"))
	e.MustRun("env", "add", "dl", "--game", game)
	for _, it := range view.DirectoryGroup(e.App).Items {
		if filepath.Clean(it.Value) != filepath.Clean(ws) {
			continue
		}
		if len(it.Actions) != 1 || strings.Join(it.Actions[0].Argv[:2], " ") != "folder remove" || !strings.Contains(it.Actions[0].Confirm, "the files stay where they are") {
			t.Fatalf("row: %+v", it)
		}
		return
	}
	t.Fatalf("the downloaded game's Workshop folder is not listed: %+v", view.DirectoryGroup(e.App).Items)
}

// 16 §2.14 "Folders": the source library row shows its recorded size (opening Settings never
// walks the library), "remove unused" (confirmed) and "decompile the current list's mods";
// Storage has no decompilation cache row.
func TestRule16214SourceLibraryRow(t *testing.T) {
	view.SetLang("en")
	e := testkit.New(t)
	e.AddEnv(false)
	g := view.DirectoryGroup(e.App)
	for _, it := range g.Items {
		if it.Directory != "source" {
			continue
		}
		e.WriteFile(filepath.Join(it.Value, "x", "big.cs"), strings.Repeat("x", 1<<20))
		row := func() view.SettingItem {
			for _, x := range view.DirectoryGroup(e.App).Items {
				if x.Directory == "source" {
					return x
				}
			}
			return view.SettingItem{}
		}()
		if row.ValueNote != view.SizeText(e.App.Store.SourceLibraryBytes()) || row.ValueNote == view.SizeText(1<<20) {
			t.Fatalf("size: %q", row.ValueNote)
		}
		var got []string
		for _, a := range row.Actions {
			got = append(got, a.Label+"="+strings.Join(a.Argv, " "))
		}
		if strings.Join(got, "|") != "remove unused=source clean --yes|decompile the current list's mods=source decompile --active" || row.Actions[0].Confirm == "" {
			t.Fatalf("actions: %q %+v", got, row.Actions)
		}
		for _, s := range view.StorageGroup(e.App).Items {
			if strings.Contains(strings.ToLower(s.Label), "decompil") {
				t.Fatalf("Storage has a decompilation row: %+v", s)
			}
		}
		_ = os.RemoveAll(filepath.Join(it.Value, "x"))
		return
	}
	t.Fatal("no source library row")
}

// 16 §2.14 "Similar requests": +1 is a POST to the relay's /plus/<n>, with no account, once
// per request from this computer (feedback-plus.json); the second +1 is refused locally.
func TestRule16214PlusOncePerRequest(t *testing.T) {
	view.SetLang("en")
	var posts []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		posts = append(posts, r.Method+" "+r.URL.Path+" "+r.Header.Get("Authorization"))
		w.Write([]byte(`{"plus":3}`))
	}))
	t.Cleanup(srv.Close)
	t.Setenv("RIMARCHO_FEEDBACK_RELAY", srv.URL+"/report")
	e := testkit.New(t)
	if n, err := view.PlusFeedbackRequest(context.Background(), e.App, 5); err != nil || n != 3 {
		t.Fatalf("+1: %d %v", n, err)
	}
	if _, err := view.PlusFeedbackRequest(context.Background(), e.App, 5); err == nil {
		t.Fatal("a second +1 was allowed")
	}
	if strings.Join(posts, "|") != "POST /plus/5 " {
		t.Fatalf("posts: %q", posts)
	}
	if !feedback.LoadPlus(e.App.Home)[5] {
		t.Fatal("not recorded")
	}
}
