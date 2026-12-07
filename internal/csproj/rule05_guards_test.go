package csproj

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

// rule05Write writes an empty file at rel under root.
func rule05Write(t *testing.T, root, rel string) {
	t.Helper()
	p := filepath.Join(root, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte("<Project></Project>"), 0o644); err != nil {
		t.Fatal(err)
	}
}

// 05 §5.6: the source search goes 6 folders deep, skips asset folders, reads at most 12
// projects, and says when it stopped at a limit; without a project it lists the folders of .cs
// files.
func TestRule05SourceSearchLimits(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	rule05Write(t, root, "a/b/c/d/e/f/Deep.cs")   // 6 folders down: searched
	rule05Write(t, root, "a/b/c/d/e/f/g/Too.cs")  // 7: not
	rule05Write(t, root, "Defs/Code/InAssets.cs") // an asset folder: not
	rule05Write(t, root, "Languages/Code/InAssets.cs")
	s := Find(root)
	if s == nil || len(s.Loose) != 1 || s.Loose[0].Dir != "a/b/c/d/e/f" {
		t.Fatalf("loose .cs folders: %+v", s)
	}
	for i := range 13 {
		rule05Write(t, root, fmt.Sprintf("P%02d/P%02d.csproj", i, i))
	}
	if s := Find(root); len(s.Projects) != 12 || !s.Truncated || len(s.Loose) != 0 {
		t.Errorf("13 projects: read %d, truncated %v, loose %v", len(s.Projects), s.Truncated, s.Loose)
	}
}
