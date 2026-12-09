//go:build windows || cgo

package gui

import (
	"strings"
	"testing"
	"time"
)

// TestLagAnalyzeOneAtATime: 19 §10 and 16 §2.4: "analyse" runs `archo lag <save> --deep` as
// the window's own task, refuses a second analysis while one runs and without a save, and
// says when it ended with a "lag" event.
func TestLagAnalyzeOneAtATime(t *testing.T) {
	t.Parallel()
	_, api, events := fixture(t)
	got, release := make(chan string, 2), make(chan struct{})
	api.LagChild = func(exe, home, env, save string) error {
		got <- save
		<-release
		return nil
	}
	if err := api.LagAnalyze(""); err == nil {
		t.Fatal("an analysis without a save started")
	}
	if err := api.LagAnalyze("Colony"); err != nil {
		t.Fatal(err)
	}
	if s := <-got; s != "Colony" {
		t.Fatalf("analysed %q", s)
	}
	if err := api.LagAnalyze("Colony"); err == nil || !strings.Contains(err.Error(), "already running") {
		t.Fatalf("a second analysis: %v", err)
	}
	close(release)
	for deadline := time.After(10 * time.Second); ; {
		select {
		case ev := <-events:
			if strings.HasPrefix(ev, "lag ") {
				if !strings.Contains(ev, `"ok":true`) {
					t.Fatalf("event %s", ev)
				}
				if err := api.LagAnalyze("Colony"); err != nil {
					t.Fatalf("after the end: %v", err)
				}
				<-got
				return
			}
		case <-deadline:
			t.Fatal("no lag event")
		}
	}
}
