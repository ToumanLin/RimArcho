package cmds

import (
	"strings"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/savefile"
)

// TestRule12W3FAPreviousSaveIsNextOlder: the previous save is the colony's next older
// save, not an older one further back (12 §4.3).
func TestRule12W3FAPreviousSaveIsNextOlder(t *testing.T) {
	t.Parallel()
	newest, middle, oldest := &app.Save{Path: "c"}, &app.Save{Path: "b"}, &app.Save{Path: "a"}
	c := &app.Colony{Saves: []*app.Save{newest, middle, oldest}} // newest first
	for _, s := range c.Saves {
		s.Colony = c
	}
	if got := previousSave(newest); got != middle {
		t.Fatalf("previous of the newest: %+v, want the middle save", got)
	}
	if got := previousSave(oldest); got != nil {
		t.Fatalf("previous of the oldest: %+v", got)
	}
}

// TestRule12W3FAChangeNeedsWellFormedPrevious: the change since the previous save is
// computed only when that save's full read is cached and well formed (12 §4.3).
func TestRule12W3FAChangeNeedsWellFormedPrevious(t *testing.T) {
	t.Parallel()
	prev := &app.Save{Name: "Older", Ref: "sv:000001"}
	now := playCounts{alive: 3}
	for _, c := range []struct {
		facts *savefile.Facts
		want  string
	}{
		{nil, "not compared"},
		{&savefile.Facts{Malformed: &savefile.Malformed{Line: 9, Msg: "bad"}}, "not compared"},
		{&savefile.Facts{}, "colonists +3"},
	} {
		if _, got := sinceLine(&playPrev{save: prev, facts: c.facts}, now); !strings.Contains(got, c.want) {
			t.Errorf("facts %+v: %q, want %q", c.facts, got, c.want)
		}
	}
}
