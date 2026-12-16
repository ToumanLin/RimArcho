package app_test

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/selfupdate"
	"github.com/ToumanLin/RimArcho/internal/testkit"
	"github.com/ToumanLin/RimArcho/internal/view"
)

// TestRule17UpdateFromShellFolderInstallsElsewhere: on Windows a RimArcho that runs from
// the root of the player's Desktop, Downloads or Documents folder (the known folders where
// Windows keeps them now, OneDrive included, or by default) does not update in place: the
// in-place install is refused naming the folder and `archo update --to`, the window offers
// the Workshop install's folder dialog starting at %LOCALAPPDATA%\Programs\RimArcho, the
// update installs into the chosen folder, and the new copy then removes from the shell
// folder only the programs and the entries that folder's update record lists (with that
// record), never the player's own files. A folder inside a shell folder updates in place
// (17 §5.1; GitHub #89: an update spread the release over a OneDrive desktop).
func TestRule17UpdateFromShellFolderInstallsElsewhere(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("program replacement is Windows-only")
	}
	e := testkit.New(t)
	f := newSelfRelease(t)
	f.use(e.App)
	desktop, oneDrive := f.program, filepath.Join(t.TempDir(), "OneDrive", "Desktop")
	e.App.ShellFolders = func() []selfupdate.ShellFolder {
		return []selfupdate.ShellFolder{{Name: "Documents", Path: filepath.Join(t.TempDir(), "Documents")},
			{Name: "Desktop", Path: oneDrive}, {Name: "Desktop", Path: strings.ToUpper(desktop)}}
	}

	// The decision: the root of a known folder, by any of its paths and in any case; a
	// folder inside one is not.
	for dir, want := range map[string]string{desktop: "Desktop", oneDrive: "Desktop", filepath.Join(oneDrive, "archo-1.2.1"): "", t.TempDir(): ""} {
		e.App.SelfProgram = dir
		if got, _ := e.App.SelfShellFolder(); got != want {
			t.Errorf("SelfShellFolder(%s) = %q, want %q", dir, got, want)
		}
	}
	e.App.SelfProgram = desktop

	ctx := context.Background()
	if _, err := e.App.RunAutomatic(ctx, "self", nil); err != nil {
		t.Fatal(err)
	}
	mine := filepath.Join(desktop, "holiday.txt")
	if err := os.WriteFile(mine, []byte("the player's"), 0o644); err != nil {
		t.Fatal(err)
	}
	// An earlier in-place update recorded what it put on the desktop.
	if err := selfupdate.WriteManifest(desktop, selfupdate.Files); err != nil {
		t.Fatal(err)
	}

	_, err := e.App.InstallSelfUpdate(ctx, nil)
	if err == nil || !strings.Contains(err.Error(), desktop) || !strings.Contains(err.Error(), "archo update --to") {
		t.Fatalf("in-place install from the desktop: %v", err)
	}
	if f.files(t) != allWith("old") {
		t.Fatal("refused install changed the desktop")
	}

	// The window's install button opens the folder dialog; its {} is the chosen folder.
	it := view.SelfUpdateItem(e.App)
	if len(it.Actions) == 0 || it.Actions[0].Pick != "folder" || !slices.Equal(it.Actions[0].Argv, []string{"update", "--to", "{}"}) {
		t.Fatalf("install action from the desktop: %+v", it.Actions)
	}
	if view.SettingTask([]string{"update", "--to", `C:\RimArcho`}) != view.TaskSelfUpdate || view.SettingTask([]string{"update", "--from", "a.zip", "--to", `C:\RimArcho`}) != view.TaskSelfUpdate {
		t.Fatal("update --to is not the self-update task")
	}

	// The dialog's checks: not a shell folder itself; a folder inside the desktop may hold it.
	if _, err := e.App.CheckRelocationTarget(oneDrive); err == nil {
		t.Fatal("installing into another shell folder root was allowed")
	}
	if _, err := e.App.CheckRelocationTarget(filepath.Join(desktop, "RimArcho")); err != nil {
		t.Fatal("a folder inside the desktop was refused:", err)
	}

	target := filepath.Join(t.TempDir(), "Programs", "RimArcho")
	res, err := e.App.InstallSelfUpdateTo(ctx, "", target, nil)
	if err != nil {
		t.Fatal(err)
	}
	if st1, err1 := os.Stat(res.Program); err1 != nil || res.To != "0.9.1" {
		t.Fatal(res, err1)
	} else if st2, _ := os.Stat(target); !os.SameFile(st1, st2) {
		t.Fatal("installed into", res.Program)
	}
	for _, name := range selfupdate.Files {
		path := filepath.Join(target, name)
		if name == "monitor" {
			path = filepath.Join(target, "monitor", "ArchoMonitor", "About", "About.xml")
		}
		if b, err := os.ReadFile(path); err != nil || string(b) != "new "+name {
			t.Fatalf("%s in the install folder: %q %v", name, b, err)
		}
	}
	if f.files(t) != allWith("old") {
		t.Fatal("the desktop changed before the new copy started")
	}

	// The old copy starting again cleans nothing; the new one removes the release there.
	e.App.CleanSelfUpdate()
	if f.files(t) != allWith("old") {
		t.Fatal("the old copy removed its own files")
	}
	e.App.SelfProgram, e.App.SelfVersion = target, "0.9.1"
	e.App.CleanSelfUpdate()
	left, _ := os.ReadDir(desktop)
	if len(left) != 1 || left[0].Name() != "holiday.txt" {
		var names []string
		for _, d := range left {
			names = append(names, d.Name())
		}
		t.Fatal("left on the desktop:", names)
	}
	if b, _ := os.ReadFile(mine); string(b) != "the player's" {
		t.Fatal("the player's file changed")
	}

	// Without an update record only the programs are the release's.
	if err := os.WriteFile(filepath.Join(desktop, "RimArcho.exe"), []byte("old"), 0o644); err != nil {
		t.Fatal(err)
	}
	os.WriteFile(filepath.Join(desktop, "README.md"), []byte("the player's notes"), 0o644)
	if err := selfupdate.CleanShellRelease(desktop); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(desktop, "RimArcho.exe")); !os.IsNotExist(err) {
		t.Fatal("RimArcho.exe stayed")
	}
	if _, err := os.Stat(filepath.Join(desktop, "README.md")); err != nil {
		t.Fatal("an unrecorded README.md was removed")
	}

	// --to is for a shell folder only: elsewhere the update stays in place.
	e.App.SelfProgram = filepath.Join(oneDrive, "archo-1.2.1")
	if _, err := e.App.InstallSelfUpdateTo(ctx, "", t.TempDir(), nil); err == nil || !strings.Contains(err.Error(), "only for") {
		t.Fatal("--to from a folder inside the desktop:", err)
	}
}

// TestDefaultInstallDir: the suggested install folder is %LOCALAPPDATA%\Programs\RimArcho.
func TestDefaultInstallDir(t *testing.T) {
	local := t.TempDir()
	t.Setenv("LOCALAPPDATA", local)
	if got := app.DefaultInstallDir(); got != filepath.Join(local, "Programs", "RimArcho") {
		t.Fatal(got)
	}
}
