package app

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	testhide "github.com/ToumanLin/RimArcho/internal/testkit/hide"
)

// A SteamCMD running from another folder, such as a player's own copy or
// another test's stub, does not block RimArcho's copy; one running from the
// tool's folder, under any name and in any subfolder, does (17 §2.1).
func TestWindowsToolIdle(t *testing.T) {
	t.Parallel()
	dir := filepath.Join(t.TempDir(), "steamcmd")
	other := filepath.Join(filepath.Dir(dir), "other-steamcmd")
	nested := filepath.Join(dir, "bin")
	for _, d := range []string{nested, other} {
		if err := os.MkdirAll(d, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	program := sleeperProgram(t)
	start := func(exe string) {
		t.Helper()
		if err := os.WriteFile(exe, program, 0o700); err != nil {
			t.Fatal(err)
		}
		cmd := testhide.Cmd(exec.Command(exe))
		cmd.Env = append(os.Environ(), sleeperEnvVar)
		if err := cmd.Start(); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = cmd.Process.Kill(); _ = cmd.Wait() })
	}
	start(filepath.Join(other, "steamcmd.exe"))
	if err := toolIdle("steamcmd", dir); err != nil {
		t.Fatal("a same-named executable in another folder blocked the tool:", err)
	}
	start(filepath.Join(nested, "arbitrary-name.exe"))
	if err := toolIdle("steamcmd", dir); err == nil {
		t.Fatal("running executable under the tool directory was reported idle")
	}
}
