package app_test

import (
	"archive/zip"
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/selfupdate"
	"github.com/ToumanLin/RimArcho/internal/testkit"
	"github.com/ToumanLin/RimArcho/internal/view"
)

// 17 §5.1: on macOS the release is RimArcho.app in archo-<v>-darwin-arm64.zip, checked
// against GitHub's SHA-256. The whole bundle is swapped in the folder it is in, where the
// update folder lives; other apps there are left alone, and the restart runs the
// program that was running, inside the new bundle.
func TestMacSelfUpdateInstallsBundle(t *testing.T) {
	e := testkit.New(t)
	f := newSelfRelease(t)
	f.use(e.App)
	neighbour := filepath.Join(f.program, "Other.app", "Contents", "Info.plist")
	os.MkdirAll(filepath.Dir(neighbour), 0o755)
	os.WriteFile(neighbour, []byte("other app"), 0o644)
	if !e.App.SelfUpdateInstallable() {
		t.Fatal(e.App.SelfUpdateInstructions())
	}
	if _, _, err := e.App.CheckSelfUpdate(context.Background()); err != nil {
		t.Fatal(err)
	}
	r := e.App.SelfUpdatePending()
	if r == nil || r.Zip.Name != "archo-0.9.1-darwin-arm64.zip" || r.Installable() != nil {
		t.Fatalf("release asset: %+v", r)
	}
	out := e.MustRun("update", "--check")
	if !strings.Contains(out, "replaces: "+filepath.Join(f.program, "RimArcho.app")) || !strings.Contains(out, "SHA-256 (required)") {
		t.Fatal(out)
	}
	res, err := e.App.InstallSelfUpdate(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if res.To != "0.9.1" || res.Program != f.exe || f.files(t) != allWith("new") {
		t.Fatalf("%+v %s", res, f.files(t))
	}
	if b, err := os.ReadFile(neighbour); err != nil || string(b) != "other app" {
		t.Fatal("another app changed", err)
	}
	entries, _ := os.ReadDir(f.program)
	var names []string
	for _, d := range entries {
		names = append(names, d.Name())
	}
	if strings.Join(names, ",") != app.UpdateDirName+",Other.app,RimArcho.app" {
		t.Fatal(names)
	}
	info, err := os.Stat(filepath.Join(f.exe, "archo"))
	if err != nil || info.Mode()&0o111 == 0 {
		t.Fatal("archo not executable", err)
	}
	if selfupdate.Quarantined(filepath.Join(f.program, "RimArcho.app")) {
		t.Fatal("new bundle quarantined")
	}
	if got := app.SelfRestartProgram(res.Program); filepath.Dir(got) != f.exe {
		t.Fatal("restart", got)
	}
	// The next start removes the old bundle and the download.
	e.App.CleanSelfUpdate()
	left, _ := os.ReadDir(filepath.Join(f.program, app.UpdateDirName))
	for _, d := range left {
		if strings.HasPrefix(d.Name(), "old-") || d.Name() == "download" {
			t.Fatal("left after cleanup:", d.Name())
		}
	}
}

// 17 §5.1: a bundle the player renamed is replaced under its own name; no second
// RimArcho.app appears beside it.
func TestMacSelfUpdateKeepsTheBundleName(t *testing.T) {
	e := testkit.New(t)
	f := newSelfRelease(t)
	renamed := filepath.Join(f.program, "RimArcho 2.app")
	if err := os.Rename(filepath.Join(f.program, "RimArcho.app"), renamed); err != nil {
		t.Fatal(err)
	}
	f.exe = filepath.Join(renamed, "Contents", "MacOS")
	f.use(e.App)
	if _, _, err := e.App.CheckSelfUpdate(context.Background()); err != nil {
		t.Fatal(err)
	}
	if _, err := e.App.InstallSelfUpdate(context.Background(), nil); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(filepath.Join(f.exe, "archo")); !strings.HasPrefix(string(b), "new ") {
		t.Fatal(string(b))
	}
	if _, err := os.Stat(filepath.Join(f.program, "RimArcho.app")); !os.IsNotExist(err) {
		t.Fatal("a second bundle:", err)
	}
}

// 17 §5.1: a Mac install that cannot replace its bundle says why and how, and never
// downloads or changes anything: a program outside RimArcho.app, a copy macOS
// translocated (opened where it was downloaded), and a folder this user cannot write
// (such as /Applications for a standard user).
func TestMacSelfUpdateRefusals(t *testing.T) {
	view.SetLang("en")
	for _, kind := range []string{"no bundle", "translocated", "read-only"} {
		t.Run(kind, func(t *testing.T) {
			e := testkit.New(t)
			f := newSelfRelease(t)
			want := "cannot replace RimArcho.app"
			switch kind {
			case "no bundle":
				f.exe, want = f.program, "download the new RimArcho.app"
			case "translocated":
				moved := filepath.Join(t.TempDir(), "AppTranslocation", "1A2B", "d")
				os.MkdirAll(moved, 0o755)
				if err := os.Rename(filepath.Join(f.program, "RimArcho.app"), filepath.Join(moved, "RimArcho.app")); err != nil {
					t.Fatal(err)
				}
				f.program = moved
				f.exe, want = filepath.Join(moved, "RimArcho.app", "Contents", "MacOS"), "read-only copy"
			case "read-only":
				if os.Geteuid() == 0 {
					t.Skip("root writes anywhere")
				}
				os.Chmod(f.program, 0o555)
				t.Cleanup(func() { os.Chmod(f.program, 0o755) })
			}
			f.use(e.App)
			before := f.files(t)
			if _, _, err := e.App.CheckSelfUpdate(context.Background()); err != nil {
				t.Fatal(err)
			}
			how := e.App.SelfUpdateInstructions()
			if e.App.SelfUpdateInstallable() || !strings.Contains(how, want) {
				t.Fatal(how)
			}
			for _, lang := range []string{"zh", "ja", "ko", "ru"} {
				view.SetLang(lang)
				if view.T(how) == how {
					t.Error(lang, "untranslated:", how)
				}
			}
			view.SetLang("en")
			if out := e.MustRun("update"); !strings.Contains(out, how) {
				t.Fatal(out)
			}
			if _, err := e.App.InstallSelfUpdate(context.Background(), nil); err == nil || !strings.Contains(err.Error(), how) {
				t.Fatal("self-install allowed:", err)
			}
			e.App.CleanSelfUpdate()
			if f.zipHits.Load() != 0 || f.files(t) != before {
				t.Fatal("downloaded or changed")
			}
			if _, err := os.Stat(filepath.Join(f.program, app.UpdateDirName)); !os.IsNotExist(err) {
				t.Fatal("update folder made:", err)
			}
		})
	}
}

// 17 §5.1: `archo update --from` installs a Mac zip the player downloaded, offline, against
// the checksum beside it; another platform's archive is refused by name, and a zip with
// anything beside RimArcho.app is refused before a file changes.
func TestMacSelfUpdateFromZip(t *testing.T) {
	e := testkit.New(t)
	f := newSelfRelease(t)
	f.use(e.App)
	f.githubDown, f.tagDown, f.sumDown = true, true, true // offline: only the files beside the zip
	dir := t.TempDir()
	write := func(name string, body []byte) string {
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, body, 0o644); err != nil {
			t.Fatal(err)
		}
		sumName := strings.Replace(name, " (1)", "", 1) // a browser's second copy keeps the release's checksum
		os.WriteFile(p+".sha256", []byte(sha256Line(body, sumName)), 0o644)
		return p
	}
	for _, name := range []string{"archo-0.9.1-windows-amd64.zip", "archo-0.9.1-linux-amd64.tar.gz"} {
		_, err := e.App.InstallSelfUpdateFrom(context.Background(), write(name, f.zip), nil)
		if err == nil || !strings.Contains(err.Error(), "release; choose archo-<version>-darwin-arm64.zip") {
			t.Fatal(name, "accepted:", err)
		}
	}
	var buf bytes.Buffer
	z := zip.NewWriter(&buf)
	zr, _ := zip.NewReader(bytes.NewReader(f.zip), int64(len(f.zip)))
	for _, entry := range zr.File {
		w, _ := z.Create(entry.Name)
		r, _ := entry.Open()
		buf2 := new(bytes.Buffer)
		buf2.ReadFrom(r)
		w.Write(buf2.Bytes())
	}
	w, _ := z.Create("Extra.app/Contents/Info.plist")
	w.Write([]byte("extra"))
	z.Close()
	before := f.files(t)
	if _, err := e.App.InstallSelfUpdateFrom(context.Background(), write("archo-0.9.1-darwin-arm64 (1).zip", buf.Bytes()), nil); err == nil || !strings.Contains(err.Error(), "Extra.app") {
		t.Fatal("extra entry accepted:", err)
	}
	if f.files(t) != before {
		t.Fatal("program files changed")
	}
	picked := write("archo-0.9.1-darwin-arm64.zip", f.zip)
	out := e.MustRun("update", "--from", picked)
	if !strings.Contains(out, "0.9.1") || f.files(t) != allWith("new") {
		t.Fatal(out, f.files(t))
	}
	if f.zipHits.Load() != 0 {
		t.Fatal("downloaded")
	}
}
