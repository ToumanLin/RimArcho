package app_test

import (
	"fmt"
	"path/filepath"
	"strings"
	"testing"
)

// Whole skipped Mods and all failures count even when the detail list is capped (10 §2).
func TestTextureTotals(t *testing.T) {
	t.Parallel()
	e, enc, dir := texSetup(t)
	for i := 0; i < 201; i++ {
		texPNG(t, filepath.Join(dir, "Textures", fmt.Sprintf("Fail%d.png", i)), 8, 8)
	}
	enc.fail = "/Fail"
	if out := e.MustRun("textures", "optimize", "--all"); !strings.Contains(out, "failed: 201 ") {
		t.Errorf("wrong failure count: %s", out)
	}
	game := e.OtherGame("Game17", "1.7.5028 rev100")
	e.MustRun("env", "add", "other", "--game", game, "--saves", "own")
	for _, extra := range [][]string{{"--dry-run"}, nil} {
		out := e.MustRun(append([]string{"textures", "optimize", "--all"}, extra...)...)
		if !strings.Contains(out, "Textured") || !strings.Contains(out, "RimWorld 1.7") {
			t.Errorf("missing skipped Mod: %s", out)
		}
	}
}
