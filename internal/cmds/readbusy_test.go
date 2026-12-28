package cmds_test

import (
	"strings"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/app"
)

// TestRule14ReadCommandsWhileLocked: 14 §1 "Busy": while a test run in another process holds the
// launch lock, the commands that only read answer from the stored lists (VM V1 2026-12-23:
// refused for the length of a lag analysis).
func TestRule14ReadCommandsWhileLocked(t *testing.T) {
	t.Parallel()
	e := savesFixture(t)
	e.MustRun("saves", "list")
	e.MustRun("analyze")
	l, err := e.App.ListSaves()
	if err != nil {
		t.Fatal(err)
	}
	ref := l.Saves()[0].Ref
	lock, err := app.LockWorkspace(e.App.Home, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer lock.Release()
	for _, args := range [][]string{{"saves", "list"}, {"saves", "show", ref}, {"saves", "review"},
		{"history"}, {"patches"}, {"harmony"}, {"looks"}, {"looks", "style", "list"}, {"mod-settings"}, {"mod-settings", "files"},
		{"status"}, {"list"}, {"find", "a"}, {"changes"}, {"loadout", "diff"}, {"loadout", "log"}, {"problems"},
		{"mod", "ludeon.rimworld"}, {"plan", "list"}, {"group", "list"}, {"stage", "list"}, {"rule", "list"}, {"def", "ThingDef/Nothing"}} {
		if out, code := e.Run(args...); code != 0 || strings.Contains(out, "busy:") {
			t.Errorf("archo %s while the lock is held: exit %d\n%s", strings.Join(args, " "), code, out)
		}
	}
}
