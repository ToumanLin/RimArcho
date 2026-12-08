package app

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

// fakeProc writes a synthetic /proc/<pid> with exe and cwd links, cmdline and environ.
func fakeManagerProc(t *testing.T, proc, pid, exe, cwd string, args []string, env string) {
	t.Helper()
	d := filepath.Join(proc, pid)
	if err := os.MkdirAll(d, 0o755); err != nil {
		t.Fatal(err)
	}
	if exe != "" {
		os.Symlink(exe, filepath.Join(d, "exe"))
	}
	if cwd != "" {
		os.Symlink(cwd, filepath.Join(d, "cwd"))
	}
	line := ""
	for _, a := range args {
		line += a + "\x00"
	}
	os.WriteFile(filepath.Join(d, "cmdline"), []byte(line), 0o644)
	os.WriteFile(filepath.Join(d, "environ"), []byte(env), 0o644)
}

// TestRule07LinuxManagerProcesses: on Linux a running manager's install is found from
// /proc as on Windows from its process (07 §6.2): a RimSort or RimCrow executable, an
// AppImage (its APPIMAGE path, not the temporary mount), a script in a folder named for
// the manager, or python run in such a folder; other processes are ignored.
func TestRule07LinuxManagerProcesses(t *testing.T) {
	root := t.TempDir()
	proc := filepath.Join(root, "proc")
	sortDir := filepath.Join(root, "apps", "RimSort")
	os.MkdirAll(sortDir, 0o755)
	os.WriteFile(filepath.Join(sortDir, "RimSort.bin"), nil, 0o755)
	crow := filepath.Join(root, "src", "RimCrow")
	os.MkdirAll(filepath.Join(crow, "backend"), 0o755)
	mm := filepath.Join(root, "src", "RimModManager-main")
	os.MkdirAll(mm, 0o755)
	fakeManagerProc(t, proc, "100", filepath.Join(sortDir, "RimSort.bin"), "/", []string{filepath.Join(sortDir, "RimSort.bin")}, "")
	fakeManagerProc(t, proc, "101", "/tmp/.mount_RimSorXYZ/usr/bin/python3", "/", []string{"/tmp/.mount_RimSorXYZ/AppRun"}, "HOME=/home/me\x00APPIMAGE="+filepath.Join(root, "Apps", "RimSort-x86_64.AppImage")+"\x00")
	fakeManagerProc(t, proc, "102", "/usr/bin/python3.12", "/", []string{"python3", filepath.Join(crow, "backend", "main.py")}, "")
	fakeManagerProc(t, proc, "103", "/usr/bin/python3.12", mm, []string{"python3", "-m", "app"}, "")
	fakeManagerProc(t, proc, "104", "/usr/bin/bash", "/home/me/RimSort-notes", []string{"bash"}, "")
	fakeManagerProc(t, proc, "105", "", "", nil, "")
	fakeManagerProc(t, proc, "self", "/usr/bin/x", "/", nil, "")
	got := managerProcessFoldersAt(proc)
	want := []string{sortDir, filepath.Join(root, "Apps"), crow, mm}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("process folders\n got %q\nwant %q", got, want)
	}
}

// TestRule07LinuxManagerLaunchers: .desktop launchers named for a manager lead to its
// install (07 §6.2), as Windows shortcuts do: the launcher's Path, else its program's
// folder; quoted Exec paths with spaces; other launchers are not read further.
func TestRule07LinuxManagerLaunchers(t *testing.T) {
	root := t.TempDir()
	apps := filepath.Join(root, "share", "applications")
	desk := filepath.Join(root, "Desktop")
	os.MkdirAll(apps, 0o755)
	os.MkdirAll(desk, 0o755)
	write := func(p, s string) { os.WriteFile(p, []byte(s), 0o644) }
	write(filepath.Join(apps, "io.github.rimsort.desktop"), "[Desktop Entry]\nName=RimSort\nExec=\"/opt/Rim Sort/RimSort.bin\" %U\nType=Application\n")
	write(filepath.Join(apps, "crow.desktop"), "[Desktop Entry]\nName=Crow manager\nExec=env QT_QPA_PLATFORM=xcb python3 main.py\nPath=/home/me/tools/RimCrow-1.2\n")
	write(filepath.Join(desk, "rimmodmanager.desktop"), "[Desktop Entry]\nName=Mods\nExec=/home/me/RimModManager/run.sh\n[Desktop Action x]\nPath=/elsewhere\n")
	write(filepath.Join(apps, "firefox.desktop"), "[Desktop Entry]\nName=Firefox\nExec=/usr/bin/firefox\nPath=/usr/lib/firefox\n")
	write(filepath.Join(apps, "notes.txt"), "Name=RimSort\nExec=/opt/x/RimSort\n")
	got := managerDesktopFolders([]string{apps, desk, filepath.Join(root, "missing")})
	want := []string{"/home/me/tools/RimCrow-1.2", "/opt/Rim Sort", "/home/me/RimModManager"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("launcher folders\n got %q\nwant %q", got, want)
	}
	if d := desktopFileDirs("/home/me", "", ""); !reflect.DeepEqual(d, []string{"/home/me/.local/share/applications", "/usr/local/share/applications", "/usr/share/applications", "/home/me/Desktop"}) {
		t.Fatalf("launcher dirs %q", d)
	}
}
