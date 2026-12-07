//go:build windows

package app_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/deps"
	"github.com/ToumanLin/RimArcho/internal/testkit"
	rule16214hide "github.com/ToumanLin/RimArcho/internal/testkit/hide"
)

// 16 §2.14 "Tools" (17 §2.1): updating or removing a tool is refused while a program from its
// folder runs; the folder stays.
func TestRule16214ToolInUseRefused(t *testing.T) {
	e := testkit.New(t)
	e.App.SteamCMDNoPath = true
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	program, err := os.ReadFile(self)
	if err != nil {
		t.Fatal(err)
	}
	exe := filepath.Join(e.App.SteamCMDDir(), deps.SteamCMDExecutable())
	if err := os.MkdirAll(filepath.Dir(exe), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(exe, program, 0o700); err != nil {
		t.Fatal(err)
	}
	cmd := rule16214hide.Cmd(exec.Command(exe))
	cmd.Env = append(os.Environ(), "ARCHO_TEST_SLEEPER=1") // the test binary sleeps (sleeper_test.go)
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = cmd.Process.Kill(); _ = cmd.Wait() })
	if err := e.App.RemoveDep(deps.SteamCMD); err == nil || !strings.Contains(err.Error(), "in use") {
		t.Fatalf("remove while running: %v", err)
	}
	if _, err := os.Stat(exe); err != nil {
		t.Fatalf("the tool's folder changed: %v", err)
	}
	if _, err := e.App.InstallDep(deps.SteamCMD, nil); err == nil || !strings.Contains(err.Error(), "in use") {
		t.Fatalf("update while running: %v", err)
	}
}

// 16 §2.15 "download a version" (Windows): the suggested games folder is <drive>\Games on the
// first Game Config's drive, else on the system drive.
func TestRule16215GamesFolderDrive(t *testing.T) {
	if got := app.GamesFolder([]string{"", `E:\SteamLibrary\steamapps\common\RimWorld`, `F:\RW`}); got != `E:\Games` {
		t.Fatalf("first game's drive: %q", got)
	}
	t.Setenv("SystemDrive", "Q:")
	if got := app.GamesFolder(nil); got != `Q:\Games` {
		t.Fatalf("system drive: %q", got)
	}
}
