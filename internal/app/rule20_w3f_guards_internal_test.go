package app

import (
	"testing"

	"github.com/ToumanLin/RimArcho/internal/logs"
)

// 20 §2: the not-deep-saved note goes only on a save-load cluster of a run with ticks; a run
// without ticks gets no note for it.
func TestRule20DeepSavedNoteOnlyWithTicks(t *testing.T) {
	lc := &LogCluster{Cluster: &logs.Cluster{Class: logs.ClassSave, First: &logs.Entry{Message: "Object Pawn123 is referenced but is not deep-saved"}}}
	for ticks, want := range map[int]string{0: "", 4000: deepSavedNote} {
		if got := testRunNote(&TestRunReport{Ticks: ticks}, lc); got != want {
			t.Errorf("ticks %d: note %q, want %q", ticks, got, want)
		}
	}
}
