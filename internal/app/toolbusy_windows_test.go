package app

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"golang.org/x/sys/windows"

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

// A process that ended between the list and the look at it does not count as a tool in use,
// also while another program still holds a handle to it (17 §2.1).
func TestWindowsProcessGone(t *testing.T) {
	t.Parallel()
	exe := filepath.Join(t.TempDir(), "steamcmd.exe")
	if err := os.WriteFile(exe, sleeperProgram(t), 0o700); err != nil {
		t.Fatal(err)
	}
	cmd := testhide.Cmd(exec.Command(exe))
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	pid := uint32(cmd.Process.Pid)
	h, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, pid)
	if err != nil {
		t.Fatal(err)
	}
	if processGone(pid) {
		t.Error("a running process counts as gone")
	}
	_ = cmd.Process.Kill()
	_ = cmd.Wait()
	if !processGone(pid) {
		t.Error("an ended process with an open handle counts as running")
	}
	windows.CloseHandle(h)
	if !processGone(4_000_000_001) { // no process has an ID that is not a multiple of 4
		t.Error("an ID without a process counts as running")
	}
}
