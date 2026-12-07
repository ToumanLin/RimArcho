package view

import (
	"os"
	"path/filepath"
	"testing"
)

// 16 §2.3: Steam's "update waiting" is read only for a game in …/steamapps/common/<folder>,
// from the appmanifest next to common; a game elsewhere never shows it.
func TestRule1623SteamUpdateOnlyUnderCommon(t *testing.T) {
	root := t.TempDir()
	manifest := "\"AppState\"\n{\n\t\"StateFlags\"\t\"6\"\n\t\"buildid\"\t\"1\"\n}\n"
	for _, dir := range []string{"common", "other"} {
		game := filepath.Join(root, dir+"lib", "steamapps", dir, "RimWorld")
		if err := os.MkdirAll(game, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(filepath.Dir(filepath.Dir(game)), "appmanifest_294100.acf"), []byte(manifest), 0o644); err != nil {
			t.Fatal(err)
		}
		if got, want := steamUpdatePending(game), dir == "common"; got != want {
			t.Fatalf("%s: update pending %v, want %v", dir, got, want)
		}
	}
}
