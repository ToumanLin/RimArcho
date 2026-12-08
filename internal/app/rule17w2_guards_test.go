package app

import (
	"context"
	"database/sql"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/ToumanLin/RimArcho/internal/store"
	"github.com/ToumanLin/RimArcho/internal/testkit/hide"
)

// rule17w2App is an App over a fresh database whose managed root is a temporary folder,
// never the real %LOCALAPPDATA%\RimArcho.
func rule17w2App(t *testing.T) *App {
	t.Helper()
	root := t.TempDir()
	s, err := store.Open(filepath.Join(root, "home", "archo.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	return &App{Home: filepath.Join(root, "home"), Store: s, LockBase: filepath.Join(root, "local")}
}

// rule17w2Write creates a file and its folders.
func rule17w2Write(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o755); err != nil {
		t.Fatal(err)
	}
}

// 17 §1: ilspycmd is searched in ARCHO_ILSPYCMD, then PATH, then ~/.dotnet/tools; with none
// of them it is missing and the error says how to install it (RimArcho never installs it).
func TestRule17ILSpySearchOrder(t *testing.T) {
	root := t.TempDir()
	name := "ilspycmd"
	if runtime.GOOS == "windows" {
		name = "ilspycmd.exe"
	}
	onPath := filepath.Join(root, "path", name)
	inHome := filepath.Join(root, "home", ".dotnet", "tools", name)
	chosen := filepath.Join(root, "chosen", name)
	for _, p := range []string{onPath, inHome, chosen} {
		rule17w2Write(t, p, "MZ")
	}
	t.Setenv("USERPROFILE", filepath.Join(root, "home"))
	t.Setenv("HOME", filepath.Join(root, "home"))
	t.Setenv("PATHEXT", ".EXE")
	t.Setenv("PATH", filepath.Dir(onPath))
	t.Setenv("ARCHO_ILSPYCMD", chosen)
	if got := ILSpyPath(); got != chosen {
		t.Errorf("with ARCHO_ILSPYCMD: %s, want %s", got, chosen)
	}
	t.Setenv("ARCHO_ILSPYCMD", "")
	if got := ILSpyPath(); filepath.Clean(got) != onPath {
		t.Errorf("PATH before ~/.dotnet/tools: %s, want %s", got, onPath)
	}
	t.Setenv("PATH", filepath.Join(root, "empty"))
	if got := ILSpyPath(); got != inHome {
		t.Errorf("~/.dotnet/tools: %s, want %s", got, inHome)
	}
	os.Remove(inHome)
	if got := ILSpyPath(); got != "" {
		t.Errorf("no ilspycmd anywhere: %s", got)
	}
	if want := "dotnet tool install --global ilspycmd"; !strings.Contains(ErrNoILSpy.Error(), want) {
		t.Errorf("missing-tool message %q does not suggest %q", ErrNoILSpy, want)
	}
}

// 17 §2: SteamCMD gets the caller's console only when stdin and stdout are both a console;
// pipes (the GUI, `archo mcp`) mean a hidden SteamCMD.
func TestRule17CallerConsoleNeedsBothStreams(t *testing.T) {
	inR, inW, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	outR, outW, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer func() { inR.Close(); inW.Close(); outR.Close(); outW.Close() }()
	stdin, stdout := os.Stdin, os.Stdout
	defer func() { os.Stdin, os.Stdout = stdin, stdout }()
	os.Stdin, os.Stdout = inR, outW
	if callerConsole() {
		t.Error("pipes on stdin and stdout counted as the caller's console")
	}
	if runtime.GOOS != "windows" {
		return
	}
	conin, err1 := os.OpenFile("CONIN$", os.O_RDWR, 0)
	conout, err2 := os.OpenFile("CONOUT$", os.O_RDWR, 0)
	if err1 != nil || err2 != nil {
		return // no console attached to this test process
	}
	defer conin.Close()
	defer conout.Close()
	os.Stdin, os.Stdout = conin, outW
	if callerConsole() {
		t.Error("a console on stdin with stdout piped counted as the caller's console")
	}
	os.Stdin, os.Stdout = inR, conout
	if callerConsole() {
		t.Error("a console on stdout with stdin piped counted as the caller's console")
	}
	os.Stdin, os.Stdout = conin, conout
	if !callerConsole() {
		t.Error("a console on both streams is the caller's console")
	}
}

// 17 §3: source-library.lock stays in the data directory wherever the source library is,
// so moving the library never moves its own lock.
func TestRule17SourceLockStaysInHome(t *testing.T) {
	a := rule17w2App(t)
	moved := filepath.Join(t.TempDir(), "moved-source")
	if err := a.Store.SetMeta("cfg:source.dir", moved); err != nil {
		t.Fatal(err)
	}
	unlock, err := a.sourceAccess(context.Background(), true, false)
	if err != nil {
		t.Fatal(err)
	}
	defer unlock()
	if _, err := os.Stat(filepath.Join(a.Home, "source-library.lock")); err != nil {
		t.Errorf("the lock is not in the data directory: %v", err)
	}
	if _, err := os.Stat(filepath.Join(moved, "source-library.lock")); err == nil {
		t.Error("the lock moved with the library")
	}
}

// 17 §3: `import rimcrow` reads a rimcrow-* temporary copy of RimCrow's database in the data
// directory and deletes it afterward; RimCrow's own file is only read.
func TestRule17RimCrowCopyRemoved(t *testing.T) {
	a := rule17w2App(t)
	src := filepath.Join(t.TempDir(), "mod_manager.db")
	db, err := sql.Open("sqlite", "file:"+filepath.ToSlash(src))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`CREATE TABLE t(x); INSERT INTO t VALUES(1)`); err != nil {
		t.Fatal(err)
	}
	db.Close()
	before, _ := os.ReadFile(src)
	copyDB, done, err := a.openCopy(src)
	if err != nil {
		t.Fatal(err)
	}
	var n int
	if err := copyDB.QueryRow(`SELECT x FROM t`).Scan(&n); err != nil || n != 1 {
		t.Fatalf("read the copy: %d %v", n, err)
	}
	copies, _ := filepath.Glob(filepath.Join(a.Home, "rimcrow-*"))
	if len(copies) != 1 {
		t.Fatalf("while reading: %d rimcrow-* copies in the data directory, want 1", len(copies))
	}
	done()
	if left, _ := filepath.Glob(filepath.Join(a.Home, "rimcrow-*")); len(left) != 0 {
		t.Errorf("rimcrow-* copies left after the import: %v", left)
	}
	if after, _ := os.ReadFile(src); string(after) != string(before) {
		t.Error("RimCrow's database changed")
	}
}

// 17 §5.1 step 6: closing the window or leaving the TUI waits for a running swap
// (WaitSelfSwap), at most the given limit, and returns at once when none runs.
func TestRule17WaitSelfSwap(t *testing.T) {
	start := time.Now()
	WaitSelfSwap(5 * time.Second)
	if d := time.Since(start); d > time.Second {
		t.Errorf("no swap running, but WaitSelfSwap took %v", d)
	}
	swapping.Add(1)
	var released atomic.Bool
	go func() {
		time.Sleep(80 * time.Millisecond)
		released.Store(true)
		swapping.Done()
	}()
	WaitSelfSwap(5 * time.Second)
	if !released.Load() {
		t.Error("WaitSelfSwap returned while a swap was running")
	}
	swapping.Add(1)
	defer swapping.Done()
	start = time.Now()
	WaitSelfSwap(50 * time.Millisecond)
	if d := time.Since(start); d < 40*time.Millisecond || d > 2*time.Second {
		t.Errorf("a swap that does not end: WaitSelfSwap took %v, want about the 50 ms limit", d)
	}
}

// 17 §7.4: a check's file-open budget is 16 on an SSD and one per worker on a hard disk.
func TestRule17AnalyzeReaders(t *testing.T) {
	if got := AnalyzeReaders("ssd", 4); got != 16 {
		t.Errorf("ssd: %d readers, want 16", got)
	}
	if got := AnalyzeReaders("hdd", 6); got != 6 {
		t.Errorf("hdd: %d readers, want one per worker (6)", got)
	}
}

// 17 §7.3 "Loaded state": texture statistics use at most 8 workers, fewer where
// fsscan.Workers says the disk is slow (2 on a hard disk).
func TestRule17TextureWorkersAtMostEight(t *testing.T) {
	b, err := os.ReadFile("texturecache.go")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(b), "workers = min(8, fsscan.Workers(targets[0].Dir))") {
		t.Error("texturecache.go: texture statistics no longer use min(8, fsscan.Workers(...)) workers")
	}
}

// 17 §2.2 "Trust", not covered: the daily usage count goes through the default transport
// (netcfg's, so it follows the proxy setting), not a transport of its own.
func TestRule17UsageCountUsesDefaultTransport(t *testing.T) {
	if c := (&App{}).httpClient(); c.Transport != nil {
		t.Errorf("App.httpClient has its own transport %T: requests would bypass netcfg", c.Transport)
	}
	b, err := os.ReadFile("usageping.go")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(b), "feedback.SendPing(sendCtx, a.httpClient(),") {
		t.Error("usageping.go: the usage count no longer goes through App.httpClient")
	}
}

// TestRule17SleepHelper is the old process of TestRule17CleanSelfUpdateWaitsForOldProcess.
func TestRule17SleepHelper(t *testing.T) {
	d, err := time.ParseDuration(os.Getenv("RULE17_SLEEP"))
	if err != nil {
		t.Skip("helper only")
	}
	time.Sleep(d)
}

// 17 §5.1 step 8: on start after an update, cleanup first waits for the process named by
// RIMARCHO_UPDATED_FROM to exit, then deletes old-*, new-* and download/ and unsets the
// variable for its children.
func TestRule17CleanSelfUpdateWaitsForOldProcess(t *testing.T) {
	if !SelfUpdateSupported() {
		t.Skip("self-update is Windows-only")
	}
	a := rule17w2App(t)
	program := t.TempDir()
	a.SelfProgram = program
	if runtime.GOOS == "darwin" { // the update folder is beside RimArcho.app
		a.SelfProgram = filepath.Join(program, "RimArcho.app", "Contents", "MacOS")
		os.MkdirAll(a.SelfProgram, 0o755)
	}
	dir := filepath.Join(program, UpdateDirName)
	for _, n := range []string{"old-archo.exe", "new-archo.exe", filepath.Join("download", "x.zip")} {
		rule17w2Write(t, filepath.Join(dir, n), "x")
	}
	cmd := hide.Cmd(exec.Command(os.Args[0], "-test.run=^TestRule17SleepHelper$", "-test.count=1"))
	cmd.Env = append(os.Environ(), "RULE17_SLEEP=600ms")
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	exited := make(chan time.Time, 1)
	go func() { cmd.Wait(); exited <- time.Now() }()
	t.Setenv(UpdatedFromEnv, strconv.Itoa(cmd.Process.Pid))
	a.CleanSelfUpdate()
	cleaned := time.Now()
	var end time.Time
	select {
	case end = <-exited:
	case <-time.After(10 * time.Second):
		cmd.Process.Kill()
		t.Fatal("helper did not exit")
	}
	if cleaned.Before(end.Add(-100 * time.Millisecond)) {
		t.Errorf("cleanup finished %v before the old process exited", end.Sub(cleaned))
	}
	if os.Getenv(UpdatedFromEnv) != "" {
		t.Errorf("%s still set for this process's children", UpdatedFromEnv)
	}
	entries, _ := os.ReadDir(dir)
	for _, e := range entries {
		if e.Name() != "lock" {
			t.Errorf("left after cleanup: %s", e.Name())
		}
	}
}
