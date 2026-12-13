package view_test

import (
	"strings"
	"testing"
	"time"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/view"
)

// Refused moves into the lock library and partly finished deletions read in the player's
// language, with each path ending at punctuation so the status line's copy button copies
// only the path (VM round 2026-11-10: both showed in English in the Chinese window).
func TestMoveAndDeleteFailuresTranslated(t *testing.T) {
	defer view.SetLang("en")
	view.SetLang("zh")
	const dir, file = `C:\Mods\Archo Test`, `C:\Mods\Archo Test\Textures\a.txt`
	for _, msg := range []string{
		dir + ": only partly deleted (remove " + file + ": The process cannot access the file). Game links to it were removed. Delete the rest by hand.",
		"Couldn't write .rimarcho/origin.json in " + dir + ". Nothing was moved: mkdir " + dir + `\.rimarcho: denied`,
		"Copy of " + dir + " is incomplete. Nothing was moved.",
		"Copy of " + dir + " differs at About/About.xml. Nothing was moved.",
		dir + " already exists. Nothing was moved.",
	} {
		got := view.Text(msg)
		if strings.Contains(got, "Nothing was moved") || strings.Contains(got, "only partly") || !strings.Contains(got, dir) {
			t.Errorf("%q\n  -> %q", msg, got)
		}
		if strings.Contains(got, "%!") {
			t.Errorf("format arguments lost: %q", got)
		}
	}
	// A task of one item that failed says the item's reason in the status line, translated
	// as its row in Tasks is (VM round: the quick delete's line stayed English).
	why := dir + ": only partly deleted (in use). Game links to it were removed. Delete the rest by hand."
	task := app.Task{ID: "t1", Kind: view.OpSubRemoveFast, Lane: app.LaneFiles, State: app.TaskFailed, Total: 1, Items: []app.TaskItem{{Ref: "#a", Name: "A", State: app.ItemFail, Why: why}}}
	row := view.BuildTasks([]app.Task{task}, time.Now()).Rows[0]
	if row.Line != row.Items[0].Why || strings.Contains(row.Line, "only partly") || !strings.Contains(row.Line, dir) {
		t.Errorf("line %q, item %q", row.Line, row.Items[0].Why)
	}
	view.SetLang("en")
	msg := dir + " already exists. Nothing was moved."
	if got := view.Text(msg); got != msg {
		t.Errorf("English changed: %q", got)
	}
}
