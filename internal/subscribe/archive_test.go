package subscribe_test

import (
	"archive/zip"
	"os"
	"path/filepath"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/source"
	"github.com/ToumanLin/RimArcho/internal/subscribe"
)

func TestImportArchivePaths(t *testing.T) {
	for _, name := range []string{"../outside", `..\outside`, "/absolute", `C:\absolute`, "//server/share", "link"} {
		t.Run(name, func(t *testing.T) {
			archive := filepath.Join(t.TempDir(), "mod.zip")
			f, err := os.Create(archive)
			if err != nil {
				t.Fatal(err)
			}
			z := zip.NewWriter(f)
			h := &zip.FileHeader{Name: name}
			if name == "link" {
				h.SetMode(os.ModeSymlink | 0o777)
			}
			w, err := z.CreateHeader(h)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := w.Write([]byte("outside")); err != nil {
				t.Fatal(err)
			}
			if err := z.Close(); err != nil {
				t.Fatal(err)
			}
			f.Close()
			if _, err := subscribe.Import(archive, t.TempDir()); err == nil {
				t.Fatal("unsafe archive accepted")
			}
		})
	}
}

func TestImportFolder(t *testing.T) {
	for _, wrapper := range []string{"", "Release"} {
		t.Run(wrapper, func(t *testing.T) {
			from, dest := t.TempDir(), t.TempDir()
			about := filepath.Join(from, wrapper, "About", "About.xml")
			if err := os.MkdirAll(filepath.Dir(about), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(about, []byte("<ModMetaData/>"), 0o644); err != nil {
				t.Fatal(err)
			}
			mod, err := subscribe.Import(from, dest)
			if err != nil || source.AboutState(mod) != source.AboutPresent {
				t.Fatalf("folder import: %s %v", mod, err)
			}
			if _, err := subscribe.Import(from, filepath.Join(from, "recursive")); err == nil {
				t.Fatal("recursive folder import accepted")
			}
		})
	}
	if _, err := subscribe.Import(t.TempDir(), t.TempDir()); err == nil {
		t.Fatal("non-mod folder accepted")
	}
}

// A zip made by Windows PowerShell 5.1's Compress-Archive names its entries with `\`, and a
// folder entry is a name ending in `\` without the directory attribute (VM round
// 2026-12-02, V3 #9: the dry run passed and the install failed on `mkdir …\Languages`).
func TestImportBackslashZip(t *testing.T) {
	archive := filepath.Join(t.TempDir(), "mod.zip")
	f, err := os.Create(archive)
	if err != nil {
		t.Fatal(err)
	}
	z := zip.NewWriter(f)
	for _, e := range []struct{ name, body string }{
		{`PSMod\`, ""},
		{`PSMod\About\`, ""},
		{`PSMod\About\About.xml`, "<ModMetaData><packageId>tester.ps</packageId><name>PS</name></ModMetaData>"},
		{`PSMod\Languages\`, ""},
		{`PSMod\Languages\English\Keyed\Keys.xml`, "<LanguageData />"},
	} {
		w, err := z.CreateHeader(&zip.FileHeader{Name: e.name, Method: zip.Deflate})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write([]byte(e.body)); err != nil {
			t.Fatal(err)
		}
	}
	if err := z.Close(); err != nil {
		t.Fatal(err)
	}
	f.Close()
	if err := subscribe.Probe(archive); err != nil {
		t.Fatalf("check: %v", err)
	}
	root, err := subscribe.Import(archive, filepath.Join(t.TempDir(), "dest"))
	if err != nil {
		t.Fatalf("import: %v", err)
	}
	if filepath.Base(root) != "PSMod" || source.AboutState(root) != source.AboutPresent {
		t.Fatalf("root %q", root)
	}
	if st, err := os.Stat(filepath.Join(root, "Languages", "English", "Keyed", "Keys.xml")); err != nil || st.IsDir() {
		t.Fatalf("keyed file: %v", err)
	}
}
