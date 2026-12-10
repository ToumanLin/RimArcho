package app_test

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/testkit"
)

// TestRule13FolderMoveSaysHow: `archo folder move` says how the folder went: a folder that was
// never made has nothing to move, only its place is set (1.1.11 VM round V3, nit 9: the save
// backups' first move from C: to D: said "renamed (same drive)"); a made folder on the same
// drive is renamed.
func TestRule13FolderMoveSaysHow(t *testing.T) {
	t.Parallel()
	e := testkit.New(t)
	if !e.App.DirectoryUnmade(app.SaveBackupsID) {
		t.Fatal("a fresh home's save backups folder is made already: the test needs an unmade one")
	}
	first := filepath.Join(t.TempDir(), "Backups")
	if out := e.MustRun("folder", "move", app.SaveBackupsID, first); !strings.Contains(out, "how: nothing to move: the folder was not made yet") || strings.Contains(out, "renamed") {
		t.Errorf("first move of an unmade folder:\n%s", out)
	}
	if e.App.DirectoryUnmade(app.SaveBackupsID) {
		t.Fatal("the folder is still unmade after its move")
	}
	second := filepath.Join(filepath.Dir(first), "Backups2")
	if out := e.MustRun("folder", "move", app.SaveBackupsID, second); !strings.Contains(out, "how: renamed (same drive)") {
		t.Errorf("move of a made folder:\n%s", out)
	}
}
