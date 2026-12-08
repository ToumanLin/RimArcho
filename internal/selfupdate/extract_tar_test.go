package selfupdate

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

type tarEntry struct {
	name, body, link string
	mode             int64
	kind             byte
}

func writeTarGz(t *testing.T, entries []tarEntry) string {
	t.Helper()
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gz)
	for _, e := range entries {
		kind := e.kind
		if kind == 0 {
			kind = tar.TypeReg
		}
		h := &tar.Header{Name: e.name, Mode: e.mode, Typeflag: kind, Linkname: e.link}
		if kind == tar.TypeReg {
			h.Size = int64(len(e.body))
		}
		if err := tw.WriteHeader(h); err != nil {
			t.Fatal(err)
		}
		if kind == tar.TypeReg {
			tw.Write([]byte(e.body))
		}
	}
	tw.Close()
	gz.Close()
	path := filepath.Join(t.TempDir(), "archo-1.2.3-linux-amd64.tar.gz")
	if err := os.WriteFile(path, buf.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

// 17 §5.1: the Linux release tarball installs under the same rules as the zip: safe
// paths only, regular files and folders only, the required programs present and
// executable; a refused archive leaves no folder behind.
func TestExtractTarGz(t *testing.T) {
	good := []tarEntry{
		{name: "archo", body: "new archo", mode: 0o755},
		{name: "rimarcho", body: "new rimarcho", mode: 0o644}, // required: made executable
		{name: "monitor/", kind: tar.TypeDir, mode: 0o755},
		{name: "monitor/ArchoMonitor/About/About.xml", body: "<x/>", mode: 0o644},
		{name: "README.md", body: "readme", mode: 0o644},
	}
	dir := filepath.Join(t.TempDir(), "stage")
	if err := Extract(writeTarGz(t, good), dir, "archo", "rimarcho"); err != nil {
		t.Fatal(err)
	}
	for name, want := range map[string]string{"archo": "new archo", "rimarcho": "new rimarcho", "monitor/ArchoMonitor/About/About.xml": "<x/>", "README.md": "readme"} {
		b, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(name)))
		if err != nil || string(b) != want {
			t.Fatal(name, string(b), err)
		}
	}
	if runtime.GOOS != "windows" {
		for name, exec := range map[string]bool{"archo": true, "rimarcho": true, "README.md": false} {
			info, _ := os.Stat(filepath.Join(dir, name))
			if (info.Mode()&0o111 != 0) != exec {
				t.Fatal(name, info.Mode())
			}
		}
	}
	for _, tc := range []struct {
		name    string
		entries []tarEntry
		want    string
	}{
		{"parent path", []tarEntry{{name: "archo", body: "x"}, {name: "../evil", body: "x"}}, "unsafe"},
		{"absolute path", []tarEntry{{name: "/etc/evil", body: "x"}}, "unsafe"},
		{"symlink", []tarEntry{{name: "archo", body: "x"}, {name: "README.md", kind: tar.TypeSymlink, link: "/etc/passwd"}}, "not a regular file"},
		{"hard link", []tarEntry{{name: "archo", body: "x"}, {name: "README.md", kind: tar.TypeLink, link: "archo"}}, "not a regular file"},
		{"missing program", []tarEntry{{name: "archo", body: "x"}}, `"rimarcho"`},
		{"unsafe top-level", []tarEntry{{name: "archo", body: "x"}, {name: "CON", body: "x"}}, "unsafe"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := filepath.Join(t.TempDir(), "stage")
			err := Extract(writeTarGz(t, tc.entries), dir, "archo", "rimarcho")
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatal(err)
			}
			if _, statErr := os.Stat(dir); !os.IsNotExist(statErr) {
				t.Fatal("refused archive left", dir)
			}
		})
	}
	// A corrupt archive is refused too.
	bad := filepath.Join(t.TempDir(), "archo-1.2.3-linux-amd64.tar.gz")
	os.WriteFile(bad, []byte("not gzip"), 0o644)
	if err := Extract(bad, filepath.Join(t.TempDir(), "stage")); err == nil {
		t.Fatal("corrupt archive accepted")
	}
}

func TestArchiveName(t *testing.T) {
	if got := ArchiveName("1.2.3", "linux", "amd64"); got != "archo-1.2.3-linux-amd64.tar.gz" {
		t.Fatal(got)
	}
	if got := ArchiveName("1.2.3", "windows", "amd64"); got != "archo-1.2.3-windows-amd64.zip" {
		t.Fatal(got)
	}
}
