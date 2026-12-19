//go:build windows || cgo

package gui

import (
	"testing"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/testkit"
)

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
