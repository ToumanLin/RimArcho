//go:build windows || cgo

package gui_test

import (
	"testing"

	"github.com/ToumanLin/RimArcho/internal/surface/gui"
	"github.com/ToumanLin/RimArcho/internal/testkit"
)

// TestShellFreshHomeIsAnAnswer: on a home with no Game Config the sidebar's read is an answer,
// no games (Envs 0, no error), so the window opens the first-run guide (16 §2.15). Only a read
// that failed carries an error, and the window then opens the start page (GitHub #87). The
// 1.2.1 Linux VM round found a fresh home answering with "no Game Config configured" from the
// packs list, which the window took for a failed read.
func TestShellFreshHomeIsAnAnswer(t *testing.T) {
	e := testkit.New(t)
	api := gui.NewAPI(e.App, nil)
	defer api.Close()
	sh := api.Shell()
	if sh.Error != "" || sh.Envs != 0 {
		t.Fatalf("a fresh home's sidebar: error %q, %d Game Configs", sh.Error, sh.Envs)
	}
}
