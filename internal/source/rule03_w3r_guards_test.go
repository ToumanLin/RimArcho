package source_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/source"
)

// 03 §4.3: listing a Mod folder yields directories only; a plain file or a dangling link
// creates no entry (no Instance).
func TestRule03ListOnlyDirectories(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "ModA"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "readme.txt"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := source.CreateLink(filepath.Join(root, "Dangling"), filepath.Join(t.TempDir(), "gone")); err != nil {
		t.Fatal(err)
	}
	es, _, err := source.List(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(es) != 1 || es[0].Name != "ModA" {
		t.Fatalf("entries %+v, want only ModA", es)
	}
}
