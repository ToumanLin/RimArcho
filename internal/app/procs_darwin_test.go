package app

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"
)

// 16 §2.16: on macOS a running program inside a tool's folder blocks replacing or removing
// the tool, also after its file was deleted; a folder beside it does not. The process's
// start time identifies it exactly, and archo processes are listed by program name.
func TestMacToolIdleAndProcessStart(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	bin := filepath.Join(dir, "linux32")
	if err := os.Mkdir(bin, 0o700); err != nil {
		t.Fatal(err)
	}
	exe := filepath.Join(bin, "archo")
	if err := os.WriteFile(exe, sleeperProgram(t), 0o700); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(exe, "30")
	cmd.Env = append(os.Environ(), sleeperEnvVar)
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = cmd.Process.Kill(); _ = cmd.Wait() }()
	if err := toolIdle("steamcmd", dir); err == nil {
		t.Fatal("running executable under the tool directory was reported idle")
	}
	if err := toolIdle("steamcmd", dir+"-sibling"); err != nil {
		t.Fatal("sibling directory:", err)
	}
	start, alive := processStart(uint32(cmd.Process.Pid))
	if !alive || start == 0 {
		t.Fatalf("process start %d, alive %v", start, alive)
	}
	if again, _ := processStart(uint32(cmd.Process.Pid)); again != start {
		t.Fatalf("start time moved: %d, then %d", start, again)
	}
	found := false
	for _, r := range archoProcesses() {
		if r.PID == cmd.Process.Pid {
			found = r.Exe != "" && !r.Started.IsZero() && time.Since(r.Started) < time.Minute
		}
	}
	if !found {
		t.Fatal("the running archo was not listed")
	}
	if err := os.Remove(exe); err != nil {
		t.Fatal(err)
	}
	if err := toolIdle("steamcmd", dir); err == nil {
		t.Fatal("deleted running executable was reported idle")
	}
	_ = cmd.Process.Kill()
	_ = cmd.Wait()
	if _, alive := processStart(uint32(cmd.Process.Pid)); alive {
		t.Fatal("an ended process still runs")
	}
	if err := toolIdle("steamcmd", dir); err != nil {
		t.Fatal("ended process still blocks:", err)
	}
}
