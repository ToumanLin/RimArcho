package textures

import (
	"archive/zip"
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

// TestRule10GameZipNames: a zip of the game's texture cache is named after its content folder,
// spaces as _, and the SHA-256 of the folder's path; the path is its comment (names read from
// caches of 1.7.5028 and 1.7.5041, 10 §2). A copy is the same zip for another path; a file
// whose name and comment disagree, or that is cut off, is none.
func TestRule10GameZipNames(t *testing.T) {
	if n := GameZipName(`D:\RimWorld17\Data\Core`); filepath.Separator == '\\' && n != "Core-c65478271c5f17e5.zip" {
		t.Errorf("Core's zip is %s", n)
	}
	dir := t.TempDir()
	from, to := filepath.Join(dir, "Mods", "Odd (a) & b"), filepath.Join(dir, "test", "a longer path", "_Archo_x_1")
	var b bytes.Buffer
	w := zip.NewWriter(&b)
	f, _ := w.Create("Textures/a.lz4")
	f.Write([]byte("texture"))
	w.SetComment(from)
	w.Close()
	src := filepath.Join(dir, GameZipName(from))
	if filepath.Base(src)[:12] != "Odd_(a)_&_b-" {
		t.Errorf("name %s", src)
	}
	os.WriteFile(src, b.Bytes(), 0o644)
	if p, err := GameZipPath(src); err != nil || p != from {
		t.Fatalf("path %q %v", p, err)
	}
	dst := filepath.Join(dir, GameZipName(to))
	n, err := CopyGameZip(context.Background(), src, dst, to)
	if fi, e := os.Stat(dst); err != nil || e != nil || fi.Size() != n {
		t.Fatal(n, err, e)
	}
	if p, err := GameZipPath(dst); err != nil || p != to {
		t.Fatalf("the copy's path %q %v", p, err)
	}
	r, err := zip.OpenReader(dst)
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	if g, err := r.Open("Textures/a.lz4"); err != nil {
		t.Error(err)
	} else {
		var got bytes.Buffer
		got.ReadFrom(g)
		if got.String() != "texture" {
			t.Errorf("content %q", got.String())
		}
	}
	other := filepath.Join(dir, "Other-0000000000000000.zip")
	os.WriteFile(other, b.Bytes(), 0o644)
	cut := filepath.Join(dir, "cut", GameZipName(from))
	os.MkdirAll(filepath.Dir(cut), 0o755)
	os.WriteFile(cut, b.Bytes()[:b.Len()/2], 0o644)
	for _, p := range []string{other, cut} {
		if _, err := GameZipPath(p); !errors.Is(err, ErrNotGameZip) {
			t.Errorf("%s: %v", p, err)
		}
	}
	if _, err := CopyGameZip(context.Background(), cut, dst+"2", to); err == nil {
		t.Error("a cut zip was copied")
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := CopyGameZip(ctx, src, dst+"3", to); !errors.Is(err, context.Canceled) {
		t.Error("a stopped copy:", err)
	}
	if left, _ := filepath.Glob(filepath.Join(dir, "*"+GameZipTemp)); len(left) > 0 {
		t.Error("partial copies left:", left)
	}
}
