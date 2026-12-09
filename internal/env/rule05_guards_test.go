package env_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/env"
)

// 05 §5.4 "Reference directories": the game's Managed folder is RimWorldWin64_Data/Managed, or
// the game folder itself in 1.7, whichever holds Assembly-CSharp.dll; none without it. When
// Version.txt says 1.7, the game folder comes first: a 1.6 install updated to 1.7 can keep its
// old Unity folder (#61).
func TestRule05ManagedDirRootIn17(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	if d := env.ManagedDir(root); d != "" {
		t.Errorf("no Assembly-CSharp.dll: %q", d)
	}
	if err := os.WriteFile(filepath.Join(root, "Assembly-CSharp.dll"), []byte("synthetic"), 0o644); err != nil {
		t.Fatal(err)
	}
	if d := env.ManagedDir(root); d != root {
		t.Errorf("1.7 layout: %q, want the game folder", d)
	}
	win := filepath.Join(root, "RimWorldWin64_Data", "Managed")
	os.MkdirAll(win, 0o755)
	if err := os.WriteFile(filepath.Join(win, "Assembly-CSharp.dll"), []byte("synthetic"), 0o644); err != nil {
		t.Fatal(err)
	}
	if d := env.ManagedDir(root); d != win {
		t.Errorf("Windows layout: %q, want %q", d, win)
	}
	if err := os.WriteFile(filepath.Join(root, "Version.txt"), []byte("1.7.5033 rev1153\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if d := env.ManagedDir(root); d != root {
		t.Errorf("1.7 with a 1.6 Unity folder left: %q, want the game folder", d)
	}
	if err := os.WriteFile(filepath.Join(root, "Version.txt"), []byte("1.6.4871 rev590\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if d := env.ManagedDir(root); d != win {
		t.Errorf("1.6: %q, want %q", d, win)
	}
}
