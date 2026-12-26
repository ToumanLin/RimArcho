package subscribe_test

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/subscribe"
	"github.com/ToumanLin/RimArcho/internal/testkit"
	git "github.com/go-git/go-git/v5"
	"github.com/go-git/go-git/v5/plumbing/filemode"
	"github.com/go-git/go-git/v5/plumbing/object"
)

// GitHub #109: a file with an executable mark in the repository is no local edit where the
// disk keeps no such mark (Windows): the Mod updates, whether the update changes, keeps or
// deletes that file. An edit of its content still refuses the update.
func TestGitExecutableMarkIsNoEdit(t *testing.T) {
	g := testkit.NewGitRepo(t, "")
	ctx := context.Background()
	mark := func(paths ...string) string {
		t.Helper()
		idx, err := g.Repo.Storer.Index()
		if err != nil {
			t.Fatal(err)
		}
		for _, p := range paths {
			e, err := idx.Entry(p)
			if err != nil {
				t.Fatal(err)
			}
			e.Mode = filemode.Executable
		}
		if err := g.Repo.Storer.SetIndex(idx); err != nil {
			t.Fatal(err)
		}
		w, err := g.Repo.Worktree()
		if err != nil {
			t.Fatal(err)
		}
		h, err := w.Commit("mark", &git.CommitOptions{Author: &object.Signature{Name: "Tester", Email: "test@example.invalid", When: testkit.Start}})
		if err != nil {
			t.Fatal(err)
		}
		if err := g.Repo.Push(&git.PushOptions{}); err != nil {
			t.Fatal(err)
		}
		return h.String()
	}
	g.Commit(t, "Patches/kept.xml", "<Patch>kept</Patch>")
	g.Commit(t, "Patches/changed.xml", "<Patch>1</Patch>")
	g.Commit(t, "Patches/deleted.xml", "<Patch/>")
	mark("Patches/kept.xml", "Patches/changed.xml", "Patches/deleted.xml")

	clone := func() (string, *subscribe.Record) {
		t.Helper()
		dir := filepath.Join(t.TempDir(), "clone")
		if _, err := subscribe.Clone(ctx, g.Bare, "branch", "main", dir); err != nil {
			t.Fatal(err)
		}
		if runtime.GOOS != "windows" { // as a disk without the mark shows it
			for _, n := range []string{"kept", "changed", "deleted"} {
				if err := os.Chmod(filepath.Join(dir, "Patches", n+".xml"), 0o644); err != nil {
					t.Fatal(err)
				}
			}
		}
		return dir, &subscribe.Record{Kind: "git", URL: g.Bare, RefType: "branch", Ref: "main"}
	}
	dir, rec := clone()
	edited, editedRec := clone()
	if dirty, err := subscribe.Dirty(dir); err != nil || dirty {
		t.Fatalf("an untouched clone is dirty: %v %v", dirty, err)
	}
	if err := os.WriteFile(filepath.Join(edited, "Patches", "kept.xml"), []byte("mine"), 0o644); err != nil {
		t.Fatal(err)
	}
	untracked := filepath.Join(dir, "Textures", "made.dds")
	if err := os.MkdirAll(filepath.Dir(untracked), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(untracked, []byte("dds"), 0o644); err != nil {
		t.Fatal(err)
	}

	w, err := g.Repo.Worktree()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := w.Remove("Patches/deleted.xml"); err != nil {
		t.Fatal(err)
	}
	g.Commit(t, "Patches/changed.xml", "<Patch>2</Patch>")
	want := mark("Patches/changed.xml")

	if got, err := subscribe.Update(ctx, dir, rec); err != nil || got != want {
		t.Fatalf("update: %q %v, want %q", got, err, want)
	}
	for name, text := range map[string]string{"kept": "<Patch>kept</Patch>", "changed": "<Patch>2</Patch>"} {
		if b, err := os.ReadFile(filepath.Join(dir, "Patches", name+".xml")); err != nil || string(b) != text {
			t.Errorf("%s.xml after the update: %q %v", name, b, err)
		}
	}
	if _, err := os.Stat(filepath.Join(dir, "Patches", "deleted.xml")); !os.IsNotExist(err) {
		t.Errorf("deleted.xml is still there: %v", err)
	}
	if _, err := os.Stat(untracked); err != nil {
		t.Errorf("an untracked file went: %v", err)
	}
	if dirty, err := subscribe.Dirty(dir); err != nil || dirty {
		t.Errorf("dirty after the update: %v %v", dirty, err)
	}

	if dirty, err := subscribe.Dirty(edited); err != nil || !dirty {
		t.Errorf("an edited file is no edit: %v %v", dirty, err)
	}
	if _, err := subscribe.Update(ctx, edited, editedRec); err == nil {
		t.Error("the update replaced an edited file")
	}
}
