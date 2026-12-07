package app

import (
	"strings"
	"testing"
	"time"
)

// 03 §6.2: a new empty plan is named after the environment: control characters replaced,
// leading hyphens removed, trimmed to 56 characters, empty becomes "environment", and
// " 2", " 3" follow case-insensitive collisions.
func TestRule03NewEmptyPlanName(t *testing.T) {
	t.Parallel()
	a, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { a.Close() })
	long := strings.Repeat("x", 70)
	for in, want := range map[string]string{
		"--dash":  "dash",
		"a\tb":    "a_b",
		"---":     "environment",
		long:      strings.Repeat("x", 56),
		"Plain 1": "Plain 1",
	} {
		got, err := a.siblingPlanName(in)
		if err != nil || got != want {
			t.Errorf("siblingPlanName(%q) = %q, %v; want %q", in, got, err, want)
		}
	}
	at := time.Date(2026, 10, 1, 0, 0, 0, 0, time.UTC)
	for _, n := range []string{"MAIN", "main 2"} {
		if _, err := a.Store.CreatePlan("", n, at); err != nil {
			t.Fatal(err)
		}
	}
	if got, err := a.siblingPlanName("main"); err != nil || got != "main 3" {
		t.Fatalf("collision: %q, %v; want main 3", got, err)
	}
}
