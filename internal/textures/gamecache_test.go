package textures

import (
	"os"
	"path/filepath"
	"testing"
)

func putSized(t *testing.T, p string, n int) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, make([]byte, n), 0o644); err != nil {
		t.Fatal(err)
	}
}

// TestRule10GameCacheVersions: a 1.7 data folder's TextureCache is measured per v<N> folder; a
// version no installs file names is old (the game no longer reads it), and without installs
// files only the newest version is the game's (10 §2).
func TestRule10GameCacheVersions(t *testing.T) {
	data := t.TempDir()
	tc := filepath.Join(data, GameCacheDir)
	putSized(t, filepath.Join(tc, "v47", "bc7fbfgnobc1k", "Core-72bc48f0b091e023.zip"), 1000)
	putSized(t, filepath.Join(tc, "v47", "bc7fbfgnobc1k", "Core-72bc48f0b091e023.zip.lock"), 0)
	putSized(t, filepath.Join(tc, "v23", "bc7f", "Core-1.zip"), 300)
	if err := os.WriteFile(filepath.Join(tc, "installs-tmp"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	c, err := ReadGameCache(data)
	if err != nil || c == nil {
		t.Fatal(c, err)
	}
	if c.Bytes != 1300 || len(c.Versions) != 2 || c.Versions[0].Name != "v47" || c.Versions[0].Old || !c.Versions[1].Old || c.OldBytes() != 300 {
		t.Fatalf("no installs: %+v", c)
	}
	// installs names v23 (another install still uses it) and v47: neither is old
	putSized(t, filepath.Join(tc, "installs", "a"), 0)
	os.WriteFile(filepath.Join(tc, "installs", "a"), []byte("v47\nD:\\Games\\RimWorld\\Data\\Core\n"), 0o644)
	os.WriteFile(filepath.Join(tc, "installs", "b"), []byte("v23\nE:\\Old\\Data\\Core\n"), 0o644)
	c, _ = ReadGameCache(data)
	if c.OldBytes() != 0 {
		t.Fatalf("both named: %+v", c.Versions)
	}
	os.Remove(filepath.Join(tc, "installs", "b"))
	c, _ = ReadGameCache(data)
	if c.OldBytes() != 300 || c.Versions[1].Name != "v23" || !c.Versions[1].Old {
		t.Fatalf("v23 unnamed: %+v", c.Versions)
	}
	if c, err := ReadGameCache(t.TempDir()); c != nil || err != nil {
		t.Fatal("no cache:", c, err)
	}
	for _, s := range []string{"v", "x47", "v-1", "installs"} {
		if _, ok := CacheVersionNumber(s); ok {
			t.Error(s)
		}
	}
}
