package loadout

import (
	"os"
	"path/filepath"
	"testing"
)

// 17 §3: the ModsConfig.xml backup is ModsConfig.xml.rimarcho.bak beside it (the literal
// name, not just whatever BackupSuffix says: players and other tools look for that file).
func TestRule17W3ModsConfigBackupName(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "ModsConfig.xml")
	if err := os.WriteFile(p, []byte("old"), 0o644); err != nil {
		t.Fatal(err)
	}
	bak, err := WriteFile(p, []byte("new"))
	if err != nil {
		t.Fatal(err)
	}
	want := filepath.Join(dir, "ModsConfig.xml.rimarcho.bak")
	if bak != want {
		t.Fatalf("backup %s, want %s", bak, want)
	}
	if b, err := os.ReadFile(want); err != nil || string(b) != "old" {
		t.Fatalf("backup content %q %v", b, err)
	}
}
