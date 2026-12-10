//go:build windows || cgo

package gui

import (
	"io/fs"
	"strings"
	"testing"
)

// The Enabled column's undo button is the list's undo step, as u and ctrl+z are; and
// ctrl+shift+z is redo. The head's buttons went to run(), which knows only sort, save and
// launch, so undo answered "no action undo" (Linux VM round 2026-12-10, also on Windows), and
// ctrl+shift+z (key "Z") undid instead of redoing.
func TestEditorHeadUndoIsUndoStep(t *testing.T) {
	b, err := fs.ReadFile(assets, "assets/js/main.js")
	if err != nil {
		t.Fatal(err)
	}
	src := string(b)
	if strings.Contains(src, `: run(b.dataset.cmd)`) || !strings.Contains(src, `: cmd(b.dataset.cmd)`) {
		t.Error("the list head's buttons must go through cmd(), which sends undo to verb")
	}
	cmdCase := `case "undo": case "redo": case "restore-all": case "stage-all": return verb(id);`
	verbCase := `case "undo": return undoStep(false);`
	if !strings.Contains(src, cmdCase) || !strings.Contains(src, verbCase) {
		t.Error("cmd(\"undo\") must reach undoStep through verb")
	}
	if !strings.Contains(src, `z: () => verb(e.shiftKey ? "redo" : "undo")`) {
		t.Error("ctrl+shift+z must redo")
	}
}
