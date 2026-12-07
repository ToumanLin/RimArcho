package view

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

// 06 §7: the game log page reads a companion log once per path, size and modification
// time: an unchanged file comes from the cache, a changed size or time is read again.
func TestRule06PageCompanionCacheKey(t *testing.T) {
	p := filepath.Join(t.TempDir(), "RimArcho-Monitor.jsonl")
	line := func(msg string) string { return `{"level":"ERROR","message":"` + msg + `"}` + "\n" }
	at := time.Unix(1_800_000_000, 0)
	write := func(s string) {
		if err := os.WriteFile(p, []byte(s), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.Chtimes(p, at, at); err != nil {
			t.Fatal(err)
		}
	}
	write(line("First aaaa"))
	if c := readCompanion(p); c == nil || len(c.Entries) != 1 {
		t.Fatalf("first read: %v", c)
	}
	write(line("Other bbbb")) // same size and time: the cached read stands
	if c := readCompanion(p); c == nil || c.Entries[0].Message != "First aaaa" {
		t.Errorf("same path, size and time read again")
	}
	at = at.Add(time.Second)
	write(line("Other bbbb"))
	if c := readCompanion(p); c == nil || c.Entries[0].Message != "Other bbbb" {
		t.Errorf("a new modification time did not read the file again")
	}
	write(line("Other bbbb") + line("Third cccc"))
	if c := readCompanion(p); c == nil || len(c.Entries) != 2 {
		t.Errorf("a new size did not read the file again")
	}
}
