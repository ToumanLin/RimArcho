//go:build windows || cgo

package gui

import (
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/subscribe"
	"github.com/ToumanLin/RimArcho/internal/testkit"
)

// TestRule11GitTimelineCopy: Installed is the selected subscription's recorded
// commit, not the list's active checkout or the upstream page anchor (11 §1).
func TestRule11GitTimelineCopy(t *testing.T) {
	e := testkit.New(t)
	e.AddEnv(false)
	e.MustRun("scan")
	g := testkit.NewGitRepo(t, "")
	head := g.Commit(t, "readme.txt", "second")
	op, err := e.App.SubscribeGit(g.Bare, "branch", "main", false)
	if err != nil {
		t.Fatal(err)
	}
	src := op.Items[0]
	if _, err := e.App.Enable([]string{src.Ref}, app.Placement{}); err != nil {
		t.Fatal(err)
	}
	pin, err := e.App.DownloadGitSnapshot(src.Ref, g.First, false)
	if err != nil {
		t.Fatal(err)
	}
	latest := strings.Repeat("c", 40)
	for _, item := range []app.SubscribeItem{src, pin.Items[0]} {
		rec, err := subscribe.Read(item.Folder)
		if err != nil {
			t.Fatal(err)
		}
		rec.URL, rec.Latest = "https://github.com/fixture/example.git", latest
		if err := subscribe.Write(item.Folder, rec); err != nil {
			t.Fatal(err)
		}
	}
	requests := 0
	e.App.HTTP = &http.Client{Transport: accountTransport(func(*http.Request) (*http.Response, error) {
		requests++
		return &http.Response{StatusCode: 200, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(`[{"sha":"` + latest + `"}]`))}, nil
	})}
	api := newAPI(e.App)
	t.Cleanup(api.Close)
	p, err := api.GitTimeline(pin.Items[0].Ref, "", 1)
	if err != nil || p.Installed != g.First || p.Active != head || p.Anchor != latest || p.SourceID != pin.Items[0].ID {
		t.Fatalf("Git timeline: %+v %v", p, err)
	}
	if requests != 1 || len(p.Entries) != 1 || p.NextPage != 0 || p.CurrentRow == nil ||
		p.CurrentRow.SHA != g.First || p.CurrentRow.Author != "Tester" || p.CurrentRow.Message == "" || p.CurrentRow.Committed.IsZero() {
		t.Fatalf("local commit: %+v, requests %d", p.CurrentRow, requests)
	}
	p, err = api.GitTimeline(pin.Items[0].Ref, latest, 2)
	if err != nil || p.CurrentRow != nil || requests != 2 {
		t.Fatalf("later page: %+v %v", p, err)
	}
	latest = g.First
	p, err = api.GitTimeline(pin.Items[0].Ref, "", 1)
	if err != nil || p.CurrentRow != nil || requests != 3 {
		t.Fatalf("duplicate: %+v %v", p, err)
	}
	rec, err := subscribe.Read(pin.Items[0].Folder)
	if err != nil {
		t.Fatal(err)
	}
	rec.Installed = head
	if err := subscribe.Write(pin.Items[0].Folder, rec); err != nil {
		t.Fatal(err)
	}
	p, err = api.GitTimeline(pin.Items[0].Ref, "", 1)
	if err != nil || p.Installed != head || p.CurrentRow != nil || requests != 4 {
		t.Fatalf("HEAD mismatch: %+v %v", p, err)
	}
}

// A download from full details leaves the list alone. The next read finds
// the pin and a second, explicit action can switch to it (11 §1).
func TestGitDetailDownloadAndSwitch(t *testing.T) {
	e, api, _ := fixture(t)
	g := testkit.NewGitRepo(t, "")
	g.Commit(t, "file.txt", "new")
	op, err := e.App.SubscribeGit(g.Bare, "branch", "main", false)
	if err != nil {
		t.Fatal(err)
	}
	src := op.Items[0]
	if _, err = e.App.Enable([]string{src.Ref}, app.Placement{}); err != nil {
		t.Fatal(err)
	}
	cp, err := api.ModCopies(src.ID)
	if err != nil || cp.Row == nil || cp.Row.Insts[0].SubscriptionKind != "git" {
		t.Fatalf("missing Git source: %+v %v", cp, err)
	}
	before, err := e.App.GitCopies(src.Ref)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = api.SaveGitCopy(src.Ref, g.First, before, false); err != nil {
		t.Fatal(err)
	}
	r, err := api.detachedReader()
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	got, err := r.GitCopies(src.Ref)
	if err != nil || got.ActiveID != src.ID || got.Pins[g.First] == "" {
		t.Fatalf("%+v %v", got, err)
	}
	if _, err = api.SaveGitCopy(src.Ref, g.First, got, true); err != nil {
		t.Fatal(err)
	}
	if _, err = api.SaveGitCopy(src.Ref, g.First, got, true); err == nil {
		t.Fatal("accepted stale switch")
	}
}
