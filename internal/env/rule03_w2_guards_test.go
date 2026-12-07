package env

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

// 03 §3.2: a games folder is listed at most 500 entries deep, so a huge folder cannot stall
// detection.
func TestRule03GamesFolderListsAtMost500(t *testing.T) {
	t.Parallel()
	games := filepath.Join(t.TempDir(), "Games")
	for i := 0; i < 510; i++ {
		dir := filepath.Join(games, fmt.Sprintf("RimWorld %03d", i))
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "RimWorldWin64.exe"), nil, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if got := GameFoldersIn([]string{games}); len(got) != 500 {
		t.Fatalf("%d games found, want the first 500 entries only", len(got))
	}
}
