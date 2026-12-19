package app_test

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/subscribe"
	"github.com/ToumanLin/RimArcho/internal/testkit"
)

// A historical download uses a separate pinned subscription and leaves the
// tracking copy and its local edits alone (11 §1).
func TestRule11GitSnapshot(t *testing.T) {
	e := setup(t, false)
	g := testkit.NewGitRepo(t, "")
	head := g.Commit(t, "file.txt", "new")
	op, err := e.App.SubscribeGit(g.Bare, "branch", "main", false, "https://example.invalid/mod")
	if err != nil {
		t.Fatal(err)
	}
	it := op.Items[0]
	path := filepath.Join(it.Folder, "file.txt")
	if err := os.WriteFile(path, []byte("edited"), 0644); err != nil {
		t.Fatal(err)
	}
	if _, err := e.App.DownloadGitSnapshot(it.Ref, "HEAD", false); err == nil {
		t.Fatal("accepted symbolic ref")
	}
	plan, err := e.App.DownloadGitSnapshot(it.Ref, g.First, true)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(plan.Items[0].Folder); !os.IsNotExist(err) {
		t.Fatal("dry run wrote snapshot")
	}
	got, err := e.App.DownloadGitSnapshot(it.Ref, g.First, false)
	if err != nil {
		t.Fatal(err)
	}
	copyDir := got.Items[0].Folder
	r, err := subscribe.Read(copyDir)
	if err != nil || r.RefType != "commit" || r.Ref != g.First || r.Repo != g.Bare || r.URL != "https://example.invalid/mod" || gitHead(t, copyDir) != g.First {
		t.Fatalf("snapshot %+v: %v", r, err)
	}
	if b, err := os.ReadFile(path); err != nil || string(b) != "edited" || gitHead(t, it.Folder) != head {
		t.Fatal("original changed")
	}
}

// A retry after publication but before indexing adopts the one clean
// checkout, without modifying a dirty copy or changing the active list (11 §1).
func TestRule11GitSnapshotRetry(t *testing.T) {
	e := setup(t, false)
	g := testkit.NewGitRepo(t, "")
	g.Commit(t, "next.txt", "next")
	op, err := e.App.SubscribeGit(g.Bare, "branch", "main", false)
	if err != nil {
		t.Fatal(err)
	}
	src := op.Items[0]
	if _, err := e.App.Enable([]string{src.Ref}, app.Placement{}); err != nil {
		t.Fatal(err)
	}
	// Recreate exactly the durable state between rename and scan.
	dir := filepath.Join(e.App.SubscribedDir(), "published")
	if _, err := subscribe.Clone(context.Background(), g.Bare, "commit", g.First, dir); err != nil {
		t.Fatal(err)
	}
	rec := &subscribe.Record{Kind: "git", URL: g.Bare, RefType: "commit", Ref: g.First, Installed: g.First, InstalledAt: e.Now()}
	if err := subscribe.Write(dir, rec); err != nil {
		t.Fatal(err)
	}
	before, err := e.App.GitCopies(src.Ref)
	if err != nil || len(before.Pins) != 0 {
		t.Fatalf("expected unindexed checkout: %+v %v", before, err)
	}
	dirty := filepath.Join(dir, "extra.xml")
	e.WriteFile(dirty, "local")
	if _, err := e.App.DownloadGitSnapshot(src.Ref, g.First, false); err == nil {
		t.Fatal("adopted dirty copy")
	}
	if b, err := os.ReadFile(dirty); err != nil || string(b) != "local" {
		t.Fatalf("local file changed: %q %v", b, err)
	}
	if err := os.Remove(dirty); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		got, err := e.App.DownloadGitSnapshot(src.Ref, g.First, false)
		if err != nil {
			t.Fatal(err)
		}
		item := got.Items[0]
		copies, err := e.App.GitCopies(src.Ref)
		if err != nil || copies.ActiveID != src.ID || item.ID == "" || item.Ref == "" ||
			item.Folder != dir || copies.Pins[g.First] != item.ID || len(copies.Pins) != 1 {
			t.Fatalf("retry %+v copies %+v: %v", item, copies, err)
		}
	}
}
