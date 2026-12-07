package app

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// 06 §5: growing logs keep parser state for at most 4 files, and a file not written for
// 2 minutes keeps none.
func TestRule06W3DGrowStateLimits(t *testing.T) {
	// Not parallel: the kept states are process-wide.
	DropGrowingLogs()
	defer DropGrowingLogs()
	dir := t.TempDir()
	write := func(name string, at time.Time) (string, os.FileInfo) {
		t.Helper()
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, []byte("RimWorld 1.6.4633 rev1261\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.Chtimes(p, at, at); err != nil {
			t.Fatal(err)
		}
		fi, err := os.Stat(p)
		if err != nil {
			t.Fatal(err)
		}
		return p, fi
	}
	p, fi := write("old.log", time.Now().Add(-3*time.Minute))
	if g := growState(p, fi, false); g != nil {
		g.mu.Unlock()
		t.Fatal("a log not written for 3 minutes kept state")
	}
	for i := range 6 {
		p, fi := write(fmt.Sprintf("run%d.log", i), time.Now())
		g := growState(p, fi, false)
		if g == nil {
			t.Fatalf("a log being written kept no state: %s", p)
		}
		g.mu.Unlock()
	}
	if n, _ := growingLogs(); n > 4 {
		t.Fatalf("%d growing logs keep state, want at most 4", n)
	}
}

// 06 §5: the reference index directory keeps the 8 newest indexes.
func TestRule06W3DRefIndexKeepsEight(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	base := time.Now().Add(-time.Hour)
	for i := range 12 {
		p := filepath.Join(dir, fmt.Sprintf("%02d.idx", i))
		if err := os.WriteFile(p, []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
		at := base.Add(time.Duration(i) * time.Second)
		if err := os.Chtimes(p, at, at); err != nil {
			t.Fatal(err)
		}
	}
	keep := filepath.Join(dir, "keep.idx")
	if err := os.WriteFile(keep, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	(&App{}).pruneRefIndexes(keep)
	es, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	var left []string
	for _, e := range es {
		if strings.HasSuffix(e.Name(), ".idx") {
			left = append(left, e.Name())
		}
	}
	if len(left) != 8 || !strings.Contains(strings.Join(left, " "), "keep.idx") || strings.Contains(strings.Join(left, " "), "04.idx") {
		t.Fatalf("indexes left: %v", left)
	}
}
