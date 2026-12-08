package app

import (
	"encoding/binary"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"
)

// 09 §4 on macOS: the game counts as running while a process runs a program inside the game
// folder (RimWorld.app/Contents/MacOS/RimWorld), with its -savedatafolder; Steam counts as
// running while steam_osx does. Programs are sleepers named like the real ones.
func TestMacGameProcesses(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	game := filepath.Join(dir, "Game With Spaces")
	macos := filepath.Join(game, "RimWorld.app", "Contents", "MacOS")
	if err := os.MkdirAll(macos, 0o700); err != nil {
		t.Fatal(err)
	}
	exe := filepath.Join(macos, "RimWorld")
	if err := os.WriteFile(exe, sleeperProgram(t), 0o700); err != nil {
		t.Fatal(err)
	}
	data := filepath.Join(dir, "own data")
	cmd := exec.Command(exe, "30", "-savedatafolder="+data)
	cmd.Env = append(os.Environ(), sleeperEnvVar)
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = cmd.Process.Kill(); _ = cmd.Wait() }()
	run := processIn(gameProcesses(), game)
	for deadline := time.Now().Add(2 * time.Second); run == nil && time.Now().Before(deadline); {
		time.Sleep(10 * time.Millisecond)
		run = processIn(gameProcesses(), game)
	}
	if run == nil || run.PID != cmd.Process.Pid || resolvedPath(run.Exe) != resolvedPath(exe) || !run.ArgsKnown || run.SaveData != data ||
		run.Started.IsZero() || time.Since(run.Started) > 5*time.Second {
		t.Fatalf("live process: %+v", run)
	}
	if running, known := gameSeen(); !running || !known {
		t.Fatalf("gameSeen %v %v", running, known)
	}
	if processIn(gameProcesses(), game+"-sibling") != nil {
		t.Fatal("matched a sibling game folder")
	}

	steam := filepath.Join(dir, "Steam.app", "Contents", "MacOS", "steam_osx")
	if err := os.MkdirAll(filepath.Dir(steam), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(steam, sleeperProgram(t), 0o700); err != nil {
		t.Fatal(err)
	}
	s := exec.Command(steam, "30")
	s.Env = append(os.Environ(), sleeperEnvVar)
	if err := s.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = s.Process.Kill(); _ = s.Wait() }()
	seen := steamClientRunning()
	for deadline := time.Now().Add(2 * time.Second); !seen && time.Now().Before(deadline); {
		time.Sleep(10 * time.Millisecond)
		seen = steamClientRunning()
	}
	if !seen {
		t.Fatal("steam_osx runs, Steam counted as closed")
	}
}

// kern.procargs2: argc, the program path, padding, the arguments, the environment.
func TestMacParseProcArgs(t *testing.T) {
	t.Parallel()
	b := binary.LittleEndian.AppendUint32(nil, 3)
	b = append(b, "/G/RimWorld.app/Contents/MacOS/RimWorld\x00\x00\x00\x00RimWorld\x00-quicktest\x00-savedatafolder=/a b\x00HOME=/x\x00"...)
	exe, args, ok := parseProcArgs(b)
	if !ok || exe != "/G/RimWorld.app/Contents/MacOS/RimWorld" || len(args) != 3 || saveDataArgv(args) != "/a b" {
		t.Fatalf("%q %q %v", exe, args, ok)
	}
	if _, _, ok := parseProcArgs(b[:20]); ok {
		t.Fatal("cut arguments read as whole")
	}
	if _, _, ok := parseProcArgs([]byte{1, 0}); ok {
		t.Fatal("short buffer")
	}
}

// 06 §1: APFS records a file's birth time; the log's start falls back to it.
func TestMacLogCreationTime(t *testing.T) {
	t.Parallel()
	p := filepath.Join(t.TempDir(), "Player.log")
	before := time.Now().Add(-time.Second)
	if err := os.WriteFile(p, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	fi, err := os.Stat(p)
	if err != nil {
		t.Fatal(err)
	}
	if got := logCreationTime(p, fi); got.Before(before) || time.Since(got) > time.Minute {
		t.Fatalf("birth time %v", got)
	}
}
