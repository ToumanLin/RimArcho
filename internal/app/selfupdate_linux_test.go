//go:build linux

package app_test

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/testkit"
	"github.com/ToumanLin/RimArcho/internal/view"
)

// 17 §5.1: a Linux package belongs to its package manager (Nix too), an AppImage is replaced
// as a file (17 §5), and a folder this user cannot write cannot be replaced: each only says
// where the release is and how to update, and never downloads, installs or cleans the
// program folder.
func TestLinuxSelfUpdateRefusesPackagesAndReadOnlyFolders(t *testing.T) {
	e := testkit.New(t)
	f := newSelfRelease(t)
	f.use(e.App)
	view.SetLang("en")
	before := f.files(t)
	stale := filepath.Join(f.program, app.UpdateDirName, "old-test", "archo")
	if err := os.MkdirAll(filepath.Dir(stale), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(stale, []byte("keep stale state"), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, kind := range []string{"deb", "rpm", "aur", "appimage", "nix", "read-only"} {
		marker := filepath.Join(f.program, app.InstallKindFile)
		os.Remove(marker)
		if kind == "read-only" {
			if os.Geteuid() == 0 {
				continue // root writes anywhere
			}
			if err := os.Chmod(f.program, 0o555); err != nil {
				t.Fatal(err)
			}
		} else if err := os.WriteFile(marker, []byte(kind+"\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		out := e.MustRun("update")
		r := e.App.SelfUpdatePending()
		if r == nil || e.App.SelfUpdateInstallable() {
			t.Fatal(kind, r)
		}
		instructions := e.App.SelfUpdateInstructions()
		want := "package manager"
		switch kind {
		case "read-only":
			want = "cannot write"
		case "appimage":
			want = "replace this AppImage file"
		case "nix":
			want = "through Nix"
		}
		if !strings.Contains(instructions, want) {
			t.Fatal(kind, instructions)
		}
		if !strings.Contains(out, r.Version) || !strings.Contains(out, r.Page) || !strings.Contains(out, instructions) {
			t.Fatal(out)
		}
		it := view.SelfUpdateItem(e.App)
		if !strings.Contains(it.ValueNote, instructions) || it.Details.Link != r.Page {
			t.Fatal(it)
		}
		for _, action := range it.Actions {
			if action.Task == view.TaskSelfUpdate {
				t.Fatal("install action for", kind)
			}
		}
		notice := view.AutomaticNotice(e.App, app.AutomaticStatus{}, e.App.AutomaticStatus("self"))
		if !strings.Contains(notice, r.Version) || !strings.Contains(notice, instructions) {
			t.Fatal(notice)
		}
		if _, err := e.App.InstallSelfUpdate(context.Background(), nil); err == nil || !strings.Contains(err.Error(), instructions) {
			t.Fatal("self-install allowed:", err)
		}
		e.App.CleanSelfUpdate()
		os.Chmod(f.program, 0o755)
		if data, err := os.ReadFile(stale); err != nil || string(data) != "keep stale state" || f.files(t) != before {
			t.Fatal("program folder modified", err)
		}
	}
	if f.zipHits.Load() != 0 || f.workshopHits.Load() != 0 {
		t.Fatal("downloaded or used Workshop")
	}
}

// 17 §5.1: a tarball install updates itself from the Linux tarball: GitHub's checksum,
// the programs keep their executable bit, the window (rimarcho) is required when it is
// installed, and the restart runs the program that was running.
func TestLinuxSelfUpdateInstallsTarball(t *testing.T) {
	e := testkit.New(t)
	f := newSelfRelease(t)
	f.use(e.App)
	if !e.App.SelfUpdateInstallable() {
		t.Fatal(e.App.SelfUpdateInstructions())
	}
	if _, _, err := e.App.CheckSelfUpdate(context.Background()); err != nil {
		t.Fatal(err)
	}
	r := e.App.SelfUpdatePending()
	if r == nil || r.Zip.Name != "archo-0.9.1-linux-"+runtime.GOARCH+".tar.gz" {
		t.Fatalf("release asset: %+v", r)
	}
	if err := r.Installable(); err != nil {
		t.Fatal(err)
	}
	res, err := e.App.InstallSelfUpdate(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if res.To != "0.9.1" || f.files(t) != allWith("new") {
		t.Fatalf("%+v %s", res, f.files(t))
	}
	for name, exec := range map[string]bool{"archo": true, "rimarcho": true, "README.md": false} {
		info, err := os.Stat(filepath.Join(f.program, name))
		if err != nil || (info.Mode()&0o111 != 0) != exec {
			t.Fatalf("%s: %v %v", name, info.Mode(), err)
		}
	}
	if got := filepath.Base(app.SelfRestartProgram(f.program)); got != "archo" && got != "rimarcho" {
		t.Fatal("restart", got)
	}
}

// 17 §5.1: an installed window (rimarcho) is not dropped by a tarball built without it:
// the install refuses before any file changes.
func TestLinuxSelfUpdateKeepsTheWindow(t *testing.T) {
	e := testkit.New(t)
	f := newSelfRelease(t)
	f.use(e.App)
	f.zip = linuxArchiveWithout(t, "rimarcho")
	f.sum = sha256Line(f.zip, "archo-0.9.1-linux-amd64.tar.gz")
	if _, _, err := e.App.CheckSelfUpdate(context.Background()); err != nil {
		t.Fatal(err)
	}
	before := f.files(t)
	_, err := e.App.InstallSelfUpdate(context.Background(), nil)
	if err == nil || !strings.Contains(err.Error(), `"rimarcho"`) || !strings.Contains(err.Error(), "nothing was changed") {
		t.Fatal(err)
	}
	if f.files(t) != before {
		t.Fatal("program files changed")
	}
	// Without an installed window, archo alone is enough.
	os.Remove(filepath.Join(f.program, "rimarcho"))
	if _, err := e.App.InstallSelfUpdate(context.Background(), nil); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(filepath.Join(f.program, "archo")); string(b) != "new archo" {
		t.Fatal(string(b))
	}
}

// 17 §5.1: --from on Linux takes the tarball the player downloaded, named for its
// version, and checks it against a checksum beside it; a Windows ZIP is refused.
func TestLinuxSelfUpdateFromTarball(t *testing.T) {
	e := testkit.New(t)
	f := newSelfRelease(t)
	f.use(e.App)
	dir := t.TempDir()
	tarball := filepath.Join(dir, "archo-0.9.1-linux-amd64.tar.gz")
	if err := os.WriteFile(tarball, f.zip, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(tarball+".sha256", []byte(sha256Line(f.zip, "archo-0.9.1-linux-amd64.tar.gz")), 0o644); err != nil {
		t.Fatal(err)
	}
	// Named as the Windows release, it is refused even when a check found the version
	// and the bytes would match.
	if _, _, err := e.App.CheckSelfUpdate(context.Background()); err != nil {
		t.Fatal(err)
	}
	windows := filepath.Join(dir, "archo-0.9.1-windows-amd64.zip")
	os.WriteFile(windows, f.zip, 0o644)
	if _, err := e.App.InstallSelfUpdateFrom(context.Background(), windows, nil); err == nil || !strings.Contains(err.Error(), "Windows release") {
		t.Fatal("a Windows ZIP was accepted:", err)
	}
	out := e.MustRun("update", "--from", tarball)
	if !strings.Contains(out, "0.9.1") || f.files(t) != allWith("new") {
		t.Fatal(out, f.files(t))
	}
	if b, err := os.ReadFile(tarball); err != nil || len(b) != len(f.zip) {
		t.Fatal("the picked tarball changed")
	}
}

// linuxArchiveWithout is the fake release tarball without the entry skip.
func linuxArchiveWithout(t *testing.T, skip string) []byte {
	t.Helper()
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gz)
	for _, name := range []string{"archo", "README.md", "rimarcho"} {
		if name == skip {
			continue
		}
		body := "new " + name
		tw.WriteHeader(&tar.Header{Name: name, Mode: 0o755, Size: int64(len(body)), Typeflag: tar.TypeReg})
		tw.Write([]byte(body))
	}
	tw.Close()
	gz.Close()
	return buf.Bytes()
}
