package app_test

import (
	"strings"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/app"
)

// TestRule11UpdateAllLatePause: even a single subscription must recheck a
// pause acquired after queue selection, before either provider runs (11 §1).
func TestRule11UpdateAllLatePause(t *testing.T) {
	e, ref, id, _ := revisionFixture(t)
	refs := []string{ref}
	var paused bool
	var failure error
	op, err := e.App.UpdateAllSubscriptions(refs, false, app.BatchCalls{
		Stopped: func() bool {
			// The first stop poll is after planning and before the root lock.
			if !paused {
				if err := e.App.Store.SetMeta("workshop:paused:"+id, "91"); err != nil {
					t.Fatal(err)
				}
				paused = true
			}
			return false
		},
		Done: func(i int, err error) { failure = err },
	})
	if !paused || err == nil || failure == nil || !strings.Contains(failure.Error(), "paused") || len(op.Items) != 1 {
		t.Fatal(op, err, failure)
	}
	if op, err := e.App.UpdateAllSubscriptions(refs, true, app.BatchCalls{}); err != nil || len(op.Items) != 0 {
		t.Fatal("paused copy in Update All", op, err)
	}
	if op, err := e.App.UpdateSubscriptions(refs, true); err != nil || len(op.Items) != 1 {
		t.Fatal("explicit Sync blocked", op, err)
	}
}
