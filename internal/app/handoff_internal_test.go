package app

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"github.com/ToumanLin/RimArcho/internal/store"
	testhide "github.com/ToumanLin/RimArcho/internal/testkit/hide"
)

// TestRule11HandoffProcessLock: 11 §1 a second process using the same
// database cannot reach the Steam decision until the owner checkpoints.
func TestRule11HandoffProcessLock(t *testing.T) {
	const key = "RIMARCHO_TEST_HANDOFF_DB"
	if path := os.Getenv(key); path != "" {
		a := &App{Store: &store.Store{Path: path}}
		ctx, cancel := context.WithTimeout(t.Context(), 150*time.Millisecond)
		defer cancel()
		if unlock, err := a.lockHandoff(ctx); !errors.Is(err, context.DeadlineExceeded) {
			if unlock != nil {
				unlock()
			}
			t.Fatalf("second process did not wait: %v", err)
		}
		return
	}
	path := filepath.Join(t.TempDir(), "fixture.db")
	a := &App{Store: &store.Store{Path: path}}
	unlock, err := a.lockHandoff(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	defer unlock()
	cmd := testhide.Cmd(exec.Command(os.Args[0], "-test.run=^TestRule11HandoffProcessLock$", "-test.count=1"))
	cmd.Env = append(os.Environ(), key+"="+path)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("cross-process handoff: %v\n%s", err, out)
	}
}
