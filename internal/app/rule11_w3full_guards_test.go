package app_test

import (
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/subscribe"
	"github.com/ToumanLin/RimArcho/internal/testkit"
)

// 11 §1: a Git update that changes the commit writes previous and previous_at (the commit it
// replaced and when that had been installed) into the subscription's record.
func TestRule11GitUpdateRecordsPrevious(t *testing.T) {
	e := setup(t, false)
	g := testkit.NewGitRepo(t, "")
	op, err := e.App.SubscribeGit(g.Bare, "branch", "main", false)
	if err != nil {
		t.Fatal(err)
	}
	it := op.Items[0]
	first, err := subscribe.Read(it.Folder)
	if err != nil {
		t.Fatal(err)
	}
	second := g.Commit(t, "Defs/Test.xml", "<Defs><ThingDef><defName>Second</defName></ThingDef></Defs>")
	e.Advance(time.Minute)
	if _, err := e.App.UpdateSubscriptions([]string{it.Ref}, false); err != nil {
		t.Fatal(err)
	}
	r, err := subscribe.Read(it.Folder)
	if err != nil {
		t.Fatal(err)
	}
	if r.Installed != second || r.Previous != g.First || !r.PreviousAt.Equal(first.InstalledAt) {
		t.Fatalf("record after update: %+v (first installed %v)", r, first.InstalledAt)
	}
}

// 11 §3: a game's download folder may not hold RimArcho's data folder.
func TestRule11GameFolderMayNotHoldDataFolder(t *testing.T) {
	e := testkit.New(t)
	if _, err := e.App.CheckDownloadDir(filepath.Dir(e.App.Home)); err == nil || !strings.Contains(err.Error(), "data folder") {
		t.Fatalf("a folder holding the data folder: %v", err)
	}
}

// 11 §2: Steam's result 3 (k_EResultNoConnection) says the Steam client is offline.
func TestRule11Result3SaysOffline(t *testing.T) {
	if got := app.WorkshopResultText(3); !strings.Contains(got, "offline") {
		t.Fatalf("result 3: %q", got)
	}
}
