package app

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

// TestRenameFreshWaitsForAHeldFile: a folder just copied takes its new name although a virus
// scanner still has one of its files open for a moment. Moving the Mod folders beside the game
// once failed on that with "Access is denied" (CI 2026-12-21).
func TestRenameFreshWaitsForAHeldFile(t *testing.T) {
	t.Parallel()
	from, to := filepath.Join(t.TempDir(), "packs.archo-tmp"), filepath.Join(t.TempDir(), "packs")
	if err := os.MkdirAll(from, 0o755); err != nil {
		t.Fatal(err)
	}
	f, err := os.Create(filepath.Join(from, "pack.json"))
	if err != nil {
		t.Fatal(err)
	}
	if os.Rename(from, to) == nil {
		f.Close()
		t.Skip("this Windows renames a folder with an open file")
	}
	time.AfterFunc(300*time.Millisecond, func() { f.Close() })
	if err := renameFresh(os.Rename, from, to); err != nil {
		t.Fatal(err)
	}
}
