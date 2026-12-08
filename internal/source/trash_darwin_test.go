package source

import (
	"os"
	"path/filepath"
	"testing"
)

// 02 §3: macOS recycles into ~/.Trash, creating it (private) when the home has none, and
// numbers a name that is already there. Nothing inside the trash is recycled again.
func TestMacTrash(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	root := filepath.Join(home, ".Trash")
	for i, name := range []string{"a #save.rws", "a #save.rws.2"} {
		file := filepath.Join(home, "a #save.rws")
		if err := os.WriteFile(file, []byte{byte('0' + i)}, 0o600); err != nil {
			t.Fatal(err)
		}
		if err := Trash(file); err != nil {
			t.Fatal(err)
		}
		if _, err := os.Stat(file); !os.IsNotExist(err) {
			t.Fatal("original remains:", err)
		}
		if b, err := os.ReadFile(filepath.Join(root, name)); err != nil || b[0] != byte('0'+i) {
			t.Fatalf("trashed %s: %q %v", name, b, err)
		}
	}
	if info, err := os.Stat(root); err != nil || info.Mode().Perm() != 0o700 {
		t.Fatalf("~/.Trash: %v %v", info, err)
	}
	if err := Trash(filepath.Join(root, "a #save.rws")); err == nil {
		t.Fatal("recycled an entry of the trash again")
	}
}
