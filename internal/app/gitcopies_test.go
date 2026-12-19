package app_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/testkit"
)

// Switching a Git pin edits only the active slot, never a dirty target or
// a stale list, and leaves the original checkout untouched (11 §1).
func TestRule11GitSwitch(t *testing.T) {
	e := setup(t, false)
	g := testkit.NewGitRepo(t, "")
	head := g.Commit(t, "file.txt", "new")
	op, err := e.App.SubscribeGit(g.Bare, "branch", "main", false)
	if err != nil {
		t.Fatal(err)
	}
	src := op.Items[0]
	if _, err = e.App.Enable([]string{src.Ref}, app.Placement{}); err != nil {
		t.Fatal(err)
	}
	pin, err := e.App.DownloadGitSnapshot(src.Ref, g.First, false)
	if err != nil {
		t.Fatal(err)
	}
	copies, err := e.App.GitCopies(src.Ref)
	if err != nil || copies.ActiveID != src.ID || copies.Pins[g.First] != pin.Items[0].ID {
		t.Fatalf("%+v %v", copies, err)
	}
	run := func(c app.GitCopies) error { return e.App.SwitchGitSnapshot(src.Ref, g.First, c) }
	stale := copies
	stale.Plan++
	if run(stale) == nil {
		t.Fatal("accepted stale list")
	}
	file := filepath.Join(pin.Items[0].Folder, "extra.xml")
	if err = os.WriteFile(file, []byte("local"), 0644); err != nil {
		t.Fatal(err)
	}
	if run(copies) == nil {
		t.Fatal("accepted dirty pin")
	}
	if err = os.Remove(file); err != nil {
		t.Fatal(err)
	}
	if err = run(copies); err != nil {
		t.Fatal(err)
	}
	if run(copies) == nil {
		t.Fatal("reversed stale switch")
	}
	after, err := e.App.GitCopies(src.Ref)
	if err != nil || after.ActiveID != pin.Items[0].ID || gitHead(t, src.Folder) != head {
		t.Fatalf("%+v %v", after, err)
	}
}
