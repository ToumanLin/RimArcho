package app_test

import (
	"os"
	"path/filepath"
	"testing"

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
