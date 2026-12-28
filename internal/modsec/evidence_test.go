package modsec

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestEvidencePaths(t *testing.T) {
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "hit.dll")
	data := []byte("fixture")
	if err := os.WriteFile(path, data, 0600); err != nil {
		t.Fatal(err)
	}
	r := Report{DLLs: []FileDLL{{Rel: "hit.dll", SHA256: sha256Hex(data)}}}
	if k, n, d := r.WarningFile(dir, "hit.dll", RuleInjection); k != "dll" || n != int64(len(data)) || d != sha256Hex(data) {
		t.Fatalf("%s %d %s", k, n, d)
	}
	if err := os.WriteFile(path, []byte("changed"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, _, d := r.WarningFile(dir, "hit.dll", RuleInjection); d != "" {
		t.Fatal("accepted changed DLL")
	}
	for _, rel := range []string{"./hit.dll", "../hit.dll", "/hit.dll", "sub/../hit.dll", "sub//hit.dll", "sub\\hit.dll", "hit.dll:stream", "C:/hit.dll", "sub./hit.dll", "é.dll", strings.Repeat("a", 161)} {
		if f, err := OpenEvidence(dir, rel); err == nil {
			f.Close()
			t.Errorf("accepted %q", rel)
		}
	}
	if err := os.Link(path, filepath.Join(t.TempDir(), "alias")); err != nil {
		t.Fatal(err)
	}
	if f, err := OpenEvidence(dir, "hit.dll"); err == nil {
		f.Close()
		t.Fatal("accepted hard link")
	}
}

func TestEvidenceLinks(t *testing.T) {
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(dir, "sub"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "sub", "hit"), []byte("example"), 0600); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"sub", "sub/hit"} {
		if err := os.Symlink(filepath.FromSlash(name), filepath.Join(dir, filepath.Base(name)+"-link")); err != nil {
			t.Skip(err)
		}
	}
	for _, pair := range [][2]string{{dir, "sub-link/hit"}, {dir, "hit-link"}, {filepath.Join(dir, "sub-link"), "hit"}} {
		if f, err := OpenEvidence(pair[0], pair[1]); err == nil {
			f.Close()
			t.Errorf("accepted link %v", pair)
		}
	}
}
