package app

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"
)

// heldPack is a freshly extracted pack folder with one file another program holds open (on
// Windows the folder cannot be renamed until it lets go).
func heldPack(t *testing.T) (from, to string, f *os.File) {
	t.Helper()
	root := t.TempDir()
	from, to = filepath.Join(root, ".archo-tmp"), filepath.Join(root, "Mine")
	if err := os.MkdirAll(filepath.Join(from, "mods"), 0o755); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(from, "pack.json")
	if err := os.WriteFile(file, []byte("{}"), 0o644); err != nil {
		t.Fatal(err)
	}
	f, err := os.Open(file)
	if err != nil {
		t.Fatal(err)
	}
	return from, to, f
}

// 10 §3: a new pack folder an antivirus or the indexer holds for a moment is moved once it
// lets go (VM round 1.1.9 V3 bug 1: an archive import failed at once); one held for good
// fails with the reason in words, not the system's English.
func TestPlacePackWaitsForAHeldFile(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("only Windows denies renaming a folder with an open file")
	}
	t.Parallel()
	from, to, f := heldPack(t)
	go func() {
		time.Sleep(300 * time.Millisecond)
		f.Close()
	}()
	if err := (&App{}).placePack(from, to); err != nil {
		t.Fatalf("not moved once the file was let go: %v", err)
	}
	if _, err := os.Stat(filepath.Join(to, "pack.json")); err != nil {
		t.Fatal(err)
	}

	from, to, f = heldPack(t)
	defer f.Close()
	err := (&App{}).placePack(from, to)
	var placed *PackPlaceError
	if !errors.As(err, &placed) || placed.Dir != to || !errors.Is(err, fs.ErrPermission) || err.Error() != "could not move the new pack into "+to+": another program (often an antivirus or the search indexer) still holds a file in it; try again in a moment" {
		t.Fatalf("held for good: %v", err)
	}
}
