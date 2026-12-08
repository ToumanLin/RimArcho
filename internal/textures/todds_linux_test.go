package textures

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// 10 §2, 17 §2.2: Linux offers the pinned todds release only where it starts: an x86-64
// system whose libstdc++ has GLIBCXX_3.4.32; the first library found decides.
func TestToddsRunsWithLibstdcxx(t *testing.T) {
	dir := t.TempDir()
	lib := func(name string, versions ...string) string {
		var b bytes.Buffer
		b.WriteString("\x7fELF")
		b.Write(bytes.Repeat([]byte{1}, 70000)) // past one read, so a name may straddle reads
		for _, v := range versions {
			b.WriteString("\x00" + v + "\x00")
		}
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, b.Bytes(), 0o644); err != nil {
			t.Fatal(err)
		}
		return p
	}
	newer := lib("new.so", "GLIBCXX_3.4.31", "GLIBCXX_3.4.32", "GLIBCXX_3.4.33")
	older := lib("old.so", "GLIBCXX_3.4.29", "GLIBCXX_3.4.30")
	prefix := lib("prefix.so", "GLIBCXX_3.4.320") // a longer name is not the version
	missing := filepath.Join(dir, "missing.so")
	for _, tc := range []struct {
		arch string
		libs []string
		want bool
	}{
		{"amd64", []string{newer}, true},
		{"amd64", []string{missing, newer}, true},
		{"amd64", []string{older, newer}, false},
		{"amd64", []string{older}, false},
		{"amd64", []string{prefix}, false},
		{"amd64", []string{missing}, false},
		{"arm64", []string{newer}, false},
	} {
		if got := toddsRunsWith(tc.arch, tc.libs); got != tc.want {
			t.Errorf("%s %v: %v, want %v", tc.arch, tc.libs, got, tc.want)
		}
	}
	// A version name split across two reads is still found.
	for cut := 1; cut < len(toddsNeeds); cut++ {
		data := append(bytes.Repeat([]byte{0}, 1<<16-cut), []byte(toddsNeeds+"\x00")...)
		if !hasVersionString(bytes.NewReader(data), toddsNeeds) {
			t.Fatal("missed at cut", cut)
		}
	}
	if !strings.Contains(ToddsMissing, "textures.todds") || ToddsZipSHA256 == "" || ToddsZipSize <= 0 {
		t.Fatal("pinned release or guidance missing")
	}
}
