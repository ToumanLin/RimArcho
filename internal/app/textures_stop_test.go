package app_test

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/app"
)

// A stop during initial checks must reach the worker before any conversion (10 §2).
func TestTextureStopBeforePlanning(t *testing.T) {
	t.Parallel()
	e, enc, _ := texSetup(t)
	e.App.GameProbe = func(string) *app.GameRun {
		if err := e.App.StopTextures(); err != nil {
			t.Fatal(err)
		}
		return nil
	}
	r, err := e.App.OptimizeTextures(app.TextureRun{Scope: app.TexAll})
	if err != nil || !r.Stopped || enc.files != 0 {
		t.Fatalf("early stop: %+v %v files %d", r, err, enc.files)
	}
}

func TestTextureStopBeforeChildStart(t *testing.T) {
	t.Parallel()
	e, enc, _ := texSetup(t)
	ctx, stop := context.WithCancel(context.Background())
	stop()
	r, err := e.App.OptimizeTextures(app.TextureRun{Ctx: ctx, Scope: app.TexAll})
	if err != nil || !r.Stopped || len(r.Mods) > 0 || enc.files != 0 {
		t.Fatalf("cancelled before planning: %+v %v", r, err)
	}
	next, err := e.App.OptimizeTextures(app.TextureRun{Scope: app.TexAll})
	if err != nil || next.Stopped || enc.files == 0 {
		t.Fatalf("next run: %+v %v", next, err)
	}
}

// The child may only start listening after Stop. Its pipe must already be closed.
func TestTextureStopPipe(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "kept")
	t.Setenv("ARCHO_CHILD_STOP_FILE", file)
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	// TestChildStopHelper exits nonzero after recording a graceful stop.
	_, err = app.ChildArcho(ctx, exe, dir, []string{"-test.run=^TestChildStopHelper$"}, nil)
	if b, readErr := os.ReadFile(file); err == nil || readErr != nil || string(b) != "kept" {
		t.Fatalf("stop pipe: %v %v", err, readErr)
	}
}
