//go:build linux || darwin

package app

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"golang.org/x/sys/unix"
)

// fakeSteamCMD is a synthetic steamcmd.sh: it signs "testuser" in by asking for the password and
// a Steam Guard code on its terminal (no newline after a prompt, as SteamCMD), writes what it
// read to got, and says it signed in.
func fakeSteamCMD(t *testing.T) (exe, got string) {
	t.Helper()
	dir := t.TempDir()
	exe, got = filepath.Join(dir, "steamcmd.sh"), filepath.Join(dir, "got")
	script := `#!/bin/sh
echo "Logging in user 'testuser' [U:1:0] to Steam Public..."
printf 'password: '
read pw
printf 'Steam Guard code: '
read code
printf '%s|%s' "$pw" "$code" > "` + got + `"
echo "OK"
echo "Waiting for user info...OK"
`
	if err := os.WriteFile(exe, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	return exe, got
}

// fixedPrompter answers each prompt kind with a fixed synthetic value and counts the asks.
type fixedPrompter struct {
	mu      sync.Mutex
	answers map[string]string
	asked   []string
}

func (p *fixedPrompter) Secret(_ context.Context, kind string) *SteamSecret {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.asked = append(p.asked, kind)
	return NewSteamSecret(p.answers[kind])
}
func (p *fixedPrompter) Phone() {}

func waitFile(t *testing.T, path string) string {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for {
		if b, err := os.ReadFile(path); err == nil && len(b) > 0 {
			return string(b)
		}
		if time.Now().After(deadline) {
			t.Fatalf("%s was not written", path)
		}
		time.Sleep(20 * time.Millisecond)
	}
}

// 11 §3 "Password prompt" on Linux and macOS: the window's signed-in run gets a terminal of RimArcho's;
// when SteamCMD asks for the password and then a Steam Guard code, the window's prompter is
// asked and its answers are typed in. Neither answer reaches SteamCMD's log (the terminal
// does not echo), and the watch reports the typed password.
func TestRule11LinuxWindowTypesIntoSteamCMDTerminal(t *testing.T) {
	exe, got := fakeSteamCMD(t)
	p := &fixedPrompter{answers: map[string]string{"password": "synthetic-pässwort", "guard": "K7Q2D"}}
	a := &App{SteamCMDPrompter: p, SteamCMDPoll: 20 * time.Millisecond, SteamCMDCallerConsole: func() bool { return false }}
	proc, err := a.terminalStart(startWorkshopCMD)(exe, []string{"+login", "testuser", "+quit"}, true)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := proc.(*ptyProcess); !ok {
		t.Fatalf("a window's console run started as %T, want SteamCMD on a terminal of RimArcho's", proc)
	}
	stop := a.watchSteamPrompts(proc, false)
	if err := proc.Wait(); err != nil {
		t.Fatal(err)
	}
	w := stop()
	if s := waitFile(t, got); s != "synthetic-pässwort|K7Q2D" {
		t.Fatalf("SteamCMD read %q", s)
	}
	if !w.typed || !w.looked || !w.prompted {
		t.Fatalf("watch = %+v, want looked, prompted and typed", w)
	}
	if strings.Join(p.asked, ",") != "password,guard" {
		t.Fatalf("prompter asked for %v", p.asked)
	}
	// the terminal's copy: the console log on Linux, beside it on macOS (steamCMDOutputLog)
	log, _ := os.ReadFile(steamCMDOutputLog(exe))
	if strings.Contains(string(log), "pässwort") || strings.Contains(string(log), "K7Q2D") {
		t.Fatalf("an answer reached the console log: %q", log)
	}
	// each answer's Enter shows, so SteamCMD's result starts its own line, as on a console
	tail := &logTail{path: steamCMDOutputLog(exe)}
	login := steamLogin{account: "testuser"}
	for _, l := range tail.lines() {
		login.read(l)
	}
	if !login.ready {
		t.Fatalf("the sign-in is not read from the log: %q", log)
	}
	if !strings.Contains(string(log), "Waiting for user info...OK") {
		t.Fatalf("the log misses SteamCMD's output: %q", log)
	}
	if ptyConsoleOf(proc.(*ptyProcess).Pid()) != nil {
		t.Fatal("the terminal stayed registered after the run")
	}
}

// On Linux and macOS nobody can type into the window's terminal: a prompt the player declines to
// answer ends the run instead of leaving SteamCMD waiting for ever.
func TestLinuxDeclinedPromptEndsTheRun(t *testing.T) {
	exe, got := fakeSteamCMD(t)
	p := &fixedPrompter{answers: map[string]string{}}
	a := &App{SteamCMDPrompter: p, SteamCMDPoll: 20 * time.Millisecond, SteamCMDCallerConsole: func() bool { return false }}
	proc, err := a.terminalStart(startWorkshopCMD)(exe, []string{"+login", "testuser", "+quit"}, true)
	if err != nil {
		t.Fatal(err)
	}
	stop := a.watchSteamPrompts(proc, false)
	done := make(chan error, 1)
	go func() { done <- proc.Wait() }()
	select {
	case <-done:
	case <-time.After(10 * time.Second):
		steamKill(proc)
		t.Fatal("SteamCMD kept waiting at a prompt nobody can answer")
	}
	if w := stop(); !w.declined {
		t.Fatalf("watch = %+v, want declined", w)
	}
	if _, err := os.Stat(got); err == nil {
		t.Fatal("SteamCMD read an answer")
	}
}

// Without a prompter (`archo mcp`) a console run still runs hidden, never on a terminal that
// would wait for an answer nobody gives (11 §3).
func TestLinuxConsoleRunWithoutPrompterStaysHidden(t *testing.T) {
	dir := t.TempDir()
	exe := filepath.Join(dir, "steamcmd.sh")
	if err := os.WriteFile(exe, []byte("#!/bin/sh\necho hi\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	a := &App{SteamCMDCallerConsole: func() bool { return false }}
	proc, err := a.terminalStart(func(string, []string, bool) (SteamCMDProc, error) { return nil, nil })(exe, nil, true)
	if err != nil || proc != nil {
		t.Fatalf("started %T, %v; want the hidden start", proc, err)
	}
}

// The screen is the terminal's last rows up to the cursor row, without colours, and with what
// a carriage return redrew.
func TestPtyScreen(t *testing.T) {
	c := &ptyConsole{}
	c.feed([]byte("\x1b[0mUpdate state (0x3) running, progress: 10.00\rUpdate state (0x3) running, progress: 50.00\r\n"))
	c.feed([]byte("Logging in user 'testuser'\n\x1b[1mpassword: "))
	rows, y := c.screen()
	if y != 2 || len(rows) != 3 {
		t.Fatalf("rows %q, y %d", rows, y)
	}
	if rows[0] != "Update state (0x3) running, progress: 50.00" || rows[2] != "password: " {
		t.Fatalf("rows %q", rows)
	}
	if steamPromptKind(rows[len(rows)-1]) != "password" {
		t.Fatal("the cursor row's prompt was not seen")
	}
}

// SteamCMD colours its lines on a terminal; the console log gets them plain, also when a
// sequence is split between two reads.
func TestPtyLogIsPlain(t *testing.T) {
	var a ansiStrip
	got := string(a.strip([]byte("\x1b[0mWaiting for user info...\x1b"))) + string(a.strip([]byte("[0mOK\n")))
	if got != "Waiting for user info...OK\n" {
		t.Fatalf("log got %q", got)
	}
}

// testTerminal opens a pseudo-terminal pair standing in for the player's terminal (archo's
// stdin and stdout); the test types into and reads from its master.
func testTerminal(t *testing.T) (master, slave *os.File) {
	t.Helper()
	m, s, _, err := openPTY()
	if err != nil {
		t.Skip("no pseudo-terminals:", err)
	}
	// a player's terminal echoes and keeps its line mode
	tm, _ := unix.IoctlGetTermios(int(s.Fd()), termiosGet)
	tm.Lflag |= unix.ECHO | unix.ICANON
	tm.Oflag |= unix.OPOST
	unix.IoctlSetTermios(int(s.Fd()), termiosSet, tm)
	t.Cleanup(func() { m.Close(); s.Close() })
	return m, s
}

// The CLI's run on Linux and macOS (App.SteamCMDShareConsole): SteamCMD's terminal shows in archo's and
// what the player types there reaches SteamCMD; the prompter types the password it read
// before, and the player types the Steam Guard code.
func TestLinuxSharedTerminalRelaysTheGuardCode(t *testing.T) {
	m, s := testTerminal(t)
	oldIn, oldOut := os.Stdin, os.Stdout
	os.Stdin, os.Stdout = s, s
	t.Cleanup(func() { os.Stdin, os.Stdout = oldIn, oldOut })
	var shown strings.Builder
	var mu sync.Mutex
	drained := make(chan struct{})
	go func() {
		defer close(drained)
		buf := make([]byte, 1024)
		for {
			n, err := m.Read(buf)
			mu.Lock()
			shown.Write(buf[:n])
			mu.Unlock()
			if err != nil {
				return
			}
		}
	}()
	exe, got := fakeSteamCMD(t)
	p := &fixedPrompter{answers: map[string]string{"password": "cli-read-secret"}}
	a := &App{SteamCMDPrompter: p, SteamCMDPoll: 20 * time.Millisecond}
	proc, err := startWorkshopShared(exe, []string{"+login", "testuser", "+quit"}, true)
	if err != nil {
		t.Fatal(err)
	}
	stop := a.watchSteamPrompts(proc, true)
	deadline := time.Now().Add(10 * time.Second)
	for {
		mu.Lock()
		asked := strings.Contains(shown.String(), "Steam Guard code: ")
		mu.Unlock()
		if asked {
			break
		}
		if time.Now().After(deadline) {
			mu.Lock()
			msg := shown.String()
			mu.Unlock()
			t.Fatalf("archo's terminal never showed the Guard prompt: %q", msg)
		}
		time.Sleep(20 * time.Millisecond)
	}
	m.Write([]byte("ZX9Y8\n")) // the player types the code in archo's terminal
	if err := proc.Wait(); err != nil {
		t.Fatal(err)
	}
	stop()
	// Wait drains the child PTY, not the separate simulated player's terminal.
	// Closing its last writer lets the reader consume the final buffered output.
	s.Close()
	select {
	case <-drained:
	case <-time.After(5 * time.Second):
		t.Fatal("terminal did not drain")
	}
	if s := waitFile(t, got); s != "cli-read-secret|ZX9Y8" {
		t.Fatalf("SteamCMD read %q", s)
	}
	mu.Lock()
	defer mu.Unlock()
	if strings.Contains(shown.String(), "cli-read-secret") {
		t.Fatalf("the password showed in archo's terminal: %q", shown.String())
	}
	if !strings.Contains(shown.String(), "Waiting for user info...OK") {
		t.Fatalf("archo's terminal misses SteamCMD's output: %q", shown.String())
	}
}

// A real SteamCMD, only where RIMARCHO_REAL_STEAMCMD names one (the Linux test VM, the Mac): an
// anonymous sign-in on a terminal of RimArcho's signs in without a prompt, and its output
// reaches the console log (written by RimArcho on Linux, by SteamCMD itself on macOS). Anonymous
// only: a SteamCMD sign-in with the account would sign the guest's Steam client out.
func TestRealSteamCMDAnonymousOnTerminal(t *testing.T) {
	exe := os.Getenv("RIMARCHO_REAL_STEAMCMD")
	if exe == "" {
		t.Skip("set RIMARCHO_REAL_STEAMCMD to a steamcmd.sh")
	}
	p := &fixedPrompter{answers: map[string]string{}}
	a := &App{SteamCMDPrompter: p, SteamCMDPoll: 100 * time.Millisecond, SteamCMDCallerConsole: func() bool { return false }}
	log := steamCMDConsoleLog(exe)
	var off int64
	if st, err := os.Stat(log); err == nil {
		off = st.Size()
	}
	proc, err := a.terminalStart(startSteamCMD)(exe, []string{"+login", "anonymous", "+quit"}, true)
	if err != nil {
		t.Fatal(err)
	}
	stop := a.watchSteamPrompts(proc, false)
	werr := proc.Wait()
	w := stop()
	tail := &logTail{path: log, off: off}
	lines := append(tail.lines(), tail.partial)
	login := steamLogin{account: "anonymous"}
	for _, l := range lines {
		login.read(l)
	}
	t.Logf("exit %v, watch %+v, %d log lines, last %q", werr, w, len(lines), lines[max(0, len(lines)-3):])
	if !login.ready {
		t.Fatalf("the log does not show the anonymous sign-in: %q", lines)
	}
	for _, l := range lines {
		if strings.ContainsRune(l, 0x1b) {
			t.Fatalf("a control sequence reached the log: %q", l)
		}
	}
	if len(p.asked) != 0 {
		t.Fatalf("an anonymous sign-in asked for %v", p.asked)
	}
}
