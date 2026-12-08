//go:build linux || darwin

package app

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

// Valve's bootstrap unpacks into SteamCMD's own folder and nowhere else: Linux's with
// linux32/steamcmd, macOS's with steamcmd at the top and its Breakpad framework's links, which
// may point only inside the archive's folder.
func TestExtractSteamCMDTar(t *testing.T) {
	program := "linux32/steamcmd"
	if runtime.GOOS == "darwin" {
		program = "steamcmd"
	}
	for _, bad := range []string{"", "../outside", "/absolute", "symlink", "symlink-absolute", "no-exec", "missing-native"} {
		t.Run(bad, func(t *testing.T) {
			var b bytes.Buffer
			gz := gzip.NewWriter(&b)
			tw := tar.NewWriter(gz)
			for _, name := range []string{"steamcmd.sh", program} {
				if bad == "missing-native" && name == program {
					continue
				}
				mode := int64(0o755)
				if bad == "no-exec" {
					mode = 0o644
				}
				data := "#!/bin/sh\nexit 0\n"
				if err := tw.WriteHeader(&tar.Header{Name: name, Mode: mode, Size: int64(len(data))}); err != nil {
					t.Fatal(err)
				}
				if _, err := io.WriteString(tw, data); err != nil {
					t.Fatal(err)
				}
			}
			if bad == "../outside" || bad == "/absolute" {
				tw.WriteHeader(&tar.Header{Name: bad, Mode: 0o644})
			}
			if bad == "symlink" {
				tw.WriteHeader(&tar.Header{Name: "Frameworks/B.framework/link", Typeflag: tar.TypeSymlink, Linkname: "../../../outside"})
			}
			if bad == "symlink-absolute" {
				tw.WriteHeader(&tar.Header{Name: "link", Typeflag: tar.TypeSymlink, Linkname: "/etc"})
			}
			// the framework's own links (Versions/Current -> A, Resources -> Versions/Current/Resources)
			tw.WriteHeader(&tar.Header{Name: "Frameworks/B.framework/Versions/A/Resources/", Typeflag: tar.TypeDir, Mode: 0o755})
			tw.WriteHeader(&tar.Header{Name: "Frameworks/B.framework/Versions/Current", Typeflag: tar.TypeSymlink, Linkname: "A"})
			tw.WriteHeader(&tar.Header{Name: "Frameworks/B.framework/Resources", Typeflag: tar.TypeSymlink, Linkname: "Versions/Current/Resources"})
			if err := tw.Close(); err != nil {
				t.Fatal(err)
			}
			if err := gz.Close(); err != nil {
				t.Fatal(err)
			}
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.Write(b.Bytes()) }))
			defer srv.Close()
			resp, err := srv.Client().Get(srv.URL)
			if err != nil {
				t.Fatal(err)
			}
			defer resp.Body.Close()
			data, err := readToolDownload(resp, nil)
			if err != nil {
				t.Fatal(err)
			}
			dir := filepath.Join(t.TempDir(), "tool")
			exe, err := extractSteamCMDTar(data, dir)
			if bad != "" {
				if err == nil {
					t.Fatal("unsafe or incomplete archive accepted")
				}
				return
			}
			if err != nil || exe != filepath.Join(dir, "steamcmd.sh") {
				t.Fatal(exe, err)
			}
			if st, err := os.Stat(filepath.Join(dir, "Frameworks", "B.framework", "Resources")); err != nil || !st.IsDir() {
				t.Fatal("framework link not made:", err)
			}
			for _, name := range []string{"steamcmd.sh", program} {
				st, err := os.Stat(filepath.Join(dir, name))
				if err != nil || st.Mode().Perm() != 0o755 {
					t.Fatal(st, err)
				}
			}
		})
	}
}
