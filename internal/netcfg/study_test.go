package netcfg

import (
	"context"
	"testing"
)

// TestRule17StudyYields: 17 §2.2 gives user downloads immediate priority over idle probes.
func TestRule17StudyYields(t *testing.T) {
	s := scheduler{files: lane{limit: 1}}
	ctx := context.Background()
	trial, stop, ok := s.idleStudy(ctx)
	if !ok {
		t.Fatal("idle")
	}
	defer stop()
	if _, _, ok := s.idleStudy(ctx); ok {
		t.Fatal("overlap")
	}
	free, e := s.acquire(ctx, true)
	if e != nil {
		t.Fatal(e)
	}
	defer free()
	if trial.Err() == nil {
		t.Fatal("still probing")
	}
	stop()
	if _, _, ok := s.idleStudy(ctx); ok {
		t.Fatal("download in progress")
	}
}
