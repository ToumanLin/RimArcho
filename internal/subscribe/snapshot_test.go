package subscribe

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestRule16SnapshotCompatibility: even a commit-pinned public ZIP that
// matches trusted file digests lacks Git's tracked edit protection (16 §2.9).
// This is an offline feasibility check, not an alternate installer.
func TestRule16SnapshotCompatibility(t *testing.T) {
	sha := strings.Repeat("a", 40)
	body := "fixture mod"
	manifest := map[string][32]byte{"mod.txt": sha256.Sum256([]byte(body))}
	for _, tc := range []struct {
		name, rev, file, text string
		match                 bool
	}{
		{"complete", sha, "mod.txt", body, true},
		{"wrong revision", strings.Repeat("b", 40), "mod.txt", body, false},
		{"wrong content", sha, "mod.txt", "changed", false},
		{"LFS", sha, "mod.txt", "version https://git-lfs.github.com/spec/v1", false},
		{"submodule", sha, ".gitmodules", "[submodule]", false},
		{"traversal", sha, "../mod.txt", body, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var buf bytes.Buffer
			w := zip.NewWriter(&buf)
			if err := w.SetComment(tc.rev); err != nil {
				t.Fatal(err)
			}
			f, err := w.Create("project-" + tc.rev + "/" + tc.file)
			if err != nil {
				t.Fatal(err)
			}
			if _, err = io.WriteString(f, tc.text); err != nil {
				t.Fatal(err)
			}
			if err = w.Close(); err != nil {
				t.Fatal(err)
			}
			z, err := zip.NewReader(bytes.NewReader(buf.Bytes()), int64(buf.Len()))
			if err != nil {
				t.Fatal(err)
			}
			if matchesFixture(z, sha, manifest) != tc.match {
				t.Fatal("snapshot mismatch")
			}
			if !tc.match {
				return
			}
			dir := t.TempDir()
			if err := os.WriteFile(filepath.Join(dir, "mod.txt"), []byte(body), 0600); err != nil {
				t.Fatal(err)
			}
			if _, err := Dirty(dir); err == nil {
				t.Fatal("export mistaken for tracked tree")
			}
			if _, err := Update(context.Background(), dir, &Record{Installed: sha}); err == nil {
				t.Fatal("untracked update")
			}
		})
	}
}

func matchesFixture(z *zip.Reader, sha string, want map[string][32]byte) bool {
	if z.Comment != sha || len(z.File) != len(want) {
		return false
	}
	seen := map[string]bool{}
	for _, f := range z.File {
		name, ok := strings.CutPrefix(f.Name, "project-"+sha+"/")
		hash, known := want[name]
		if !ok || !known || seen[name] || !f.Mode().IsRegular() || name == ".gitmodules" {
			return false
		}
		seen[name] = true
		r, err := f.Open()
		if err != nil {
			return false
		}
		b, err := io.ReadAll(io.LimitReader(r, 4097))
		r.Close()
		if err != nil || len(b) > 4096 || bytes.HasPrefix(b, []byte("version https://git-lfs.")) || sha256.Sum256(b) != hash {
			return false
		}
	}
	return true
}
