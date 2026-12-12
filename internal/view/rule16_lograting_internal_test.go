package view

import (
	"testing"

	"github.com/ToumanLin/RimArcho/internal/logs"
)

// 16 §2 (decision 2026-12-12): the game log colours every kind by Can it run's rating, so a
// save-load error and a game error without a stack trace are amber (warnings) like a failed
// patch, whatever level the game wrote; the game's own level stays on hover.
func TestRule16SaveAndGameErrorsAreAmber(t *testing.T) {
	for _, class := range []string{logs.ClassSave, logs.ClassGameError} {
		status, level, said := logRating(class, "ERROR", false)
		if status != StatusWarn || level != LevelOf("", StatusWarn) {
			t.Errorf("%s: status %d, level %q; want a warning, amber", class, status, level)
		}
		if said == "" {
			t.Errorf("%s: no hover text for the game's level", class)
		}
	}
	if status, _, _ := logRating(logs.ClassException, "ERROR", false); status != StatusErr {
		t.Errorf("an exception: status %d, want an error", status)
	}
}
