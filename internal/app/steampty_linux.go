package app

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"syscall"
	"time"

	"golang.org/x/sys/unix"
)

// SteamCMD's console on Linux (11 §3 "Password prompt"): a signed-in run that may ask for the
// password runs on a pseudo-terminal RimArcho holds, as Windows gives it a console of its own.
// RimArcho reads the terminal's output into SteamCMD's console log (Linux SteamCMD writes none,
// steamCMDConsoleLog) and keeps its last lines as the "screen" watchSteamPrompts reads; an
// answer is written to the terminal's input as the player's typing would be. The terminal
// never echoes, so a typed password never reaches the output, the log or a screen.
//
// Two kinds: the window's (the GUI, no terminal of its own), which nobody else sees, and the
// CLI's (shared), whose output also goes to archo's terminal and whose input is what the
// player types there (a Steam Guard code), so the run looks as if SteamCMD used it directly.

// ptyConsole is one SteamCMD run's terminal.
type ptyConsole struct {
	master *os.File
	slave  string // /dev/pts/N, reopened to check its settings before typing

	mu    sync.Mutex
	out   []byte // the last screenTail bytes of output
	lines int    // newlines seen in all, the cursor's row
}

// screenTail is how much output the screen keeps; screenRows how many rows a read returns.
const (
	screenTail = 16 << 10
	screenRows = 40
)

var ptys struct {
	sync.Mutex
	byPid map[uint32]*ptyConsole
}

// ansiRe matches the terminal control sequences SteamCMD writes (colours, cursor moves).
var ansiRe = regexp.MustCompile(`\x1b(\[[0-9;?]*[ -/]*[@-~]|\][^\x07]*\x07|[@-Z\\-_])`)

func (c *ptyConsole) feed(b []byte) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.lines += bytes.Count(b, []byte{'\n'})
	c.out = append(c.out, b...)
	if len(c.out) > screenTail {
		c.out = append([]byte(nil), c.out[len(c.out)-screenTail:]...)
	}
}

// screen returns the last rows up to and including the cursor's row (the text after the last
// newline, where a prompt waits), and that row's number.
func (c *ptyConsole) screen() ([]string, int) {
	c.mu.Lock()
	text := string(c.out)
	y := c.lines
	c.mu.Unlock()
	rows := strings.Split(text, "\n")
	if len(rows) > screenRows {
		rows = rows[len(rows)-screenRows:]
	}
	for i, r := range rows {
		r = ansiRe.ReplaceAllString(r, "")
		// a carriage return redraws the row: what follows the last one is on screen
		if j := strings.LastIndexByte(strings.TrimRight(r, "\r"), '\r'); j >= 0 {
			r = r[j+1:]
		}
		rows[i] = strings.TrimRight(r, "\r")
	}
	return rows, y
}

// openPTY opens a pseudo-terminal pair: the master RimArcho keeps, the slave SteamCMD gets.
func openPTY() (master, slave *os.File, name string, err error) {
	fd, err := unix.Open("/dev/ptmx", unix.O_RDWR|unix.O_NOCTTY|unix.O_CLOEXEC, 0)
	if err != nil {
		return nil, nil, "", err
	}
	master = os.NewFile(uintptr(fd), "/dev/ptmx")
	if err = unix.IoctlSetPointerInt(fd, unix.TIOCSPTLCK, 0); err != nil {
		master.Close()
		return nil, nil, "", err
	}
	n, err := unix.IoctlGetUint32(fd, unix.TIOCGPTN)
	if err != nil {
		master.Close()
		return nil, nil, "", err
	}
	name = fmt.Sprintf("/dev/pts/%d", n)
	sfd, err := unix.Open(name, unix.O_RDWR|unix.O_NOCTTY|unix.O_CLOEXEC, 0)
	if err != nil {
		master.Close()
		return nil, nil, "", err
	}
	slave = os.NewFile(uintptr(sfd), name)
	if err = quietTerminal(sfd); err != nil {
		master.Close()
		slave.Close()
		return nil, nil, "", err
	}
	_ = unix.IoctlSetWinsize(sfd, unix.TIOCSWINSZ, &unix.Winsize{Row: 40, Col: 120})
	return master, slave, name, nil
}

// quietTerminal turns echo off but for the newline (typed input never shows in the output; an
// answer's Enter does, so the next line starts on its own, as on a console) and output
// processing off (the log holds SteamCMD's own bytes, as a hidden run's file does).
func quietTerminal(fd int) error {
	t, err := unix.IoctlGetTermios(fd, unix.TCGETS)
	if err != nil {
		return err
	}
	t.Lflag &^= unix.ECHO | unix.ECHOE | unix.ECHOK
	t.Lflag |= unix.ECHONL | unix.ICANON
	t.Oflag &^= unix.OPOST
	return unix.IoctlSetTermios(fd, unix.TCSETS, t)
}

// ptyProcess is SteamCMD on a terminal of RimArcho's: the leader of its own session and
// process group (KillTree ends the group), with its terminal in the registry while it runs.
type ptyProcess struct {
	*workshopProcess
	con   *ptyConsole
	read  chan struct{} // closed when the terminal's output is all read
	relay *ptyRelay
}

func (p *ptyProcess) Pid() uint32 { return uint32(p.Process.Pid) }

// unanswerable: nobody but RimArcho can type into this terminal (the window's run); a prompt
// the player declines to answer there would wait for ever.
func (p *ptyProcess) unanswerable() bool { return p.relay == nil }

func (p *ptyProcess) Wait() error {
	err := p.workshopProcess.Wait()
	// An updater child can hold the terminal a little longer; its output still belongs here.
	select {
	case <-p.read:
	case <-time.After(2 * time.Second): // not scheduled: a bound on a child holding the terminal
	}
	p.relay.stop()
	ptys.Lock()
	if ptys.byPid[p.Pid()] == p.con {
		delete(ptys.byPid, p.Pid())
	}
	ptys.Unlock()
	p.con.master.Close()
	return err
}

// startPtySteamCMD starts SteamCMD on a terminal of its own; shared: the CLI's run, shown in
// and typed into archo's terminal too.
func startPtySteamCMD(exe string, args []string, shared bool) (SteamCMDProc, error) {
	cmd := exec.Command(exe, args...)
	cmd.Dir = filepath.Dir(exe)
	env, err := steamCMDEnv(exe)
	if err != nil {
		return nil, err
	}
	cmd.Env = append(env, "TERM=dumb")
	path := steamCMDConsoleLog(exe)
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return nil, err
	}
	log, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		return nil, err
	}
	master, slave, name, err := openPTY()
	if err != nil {
		log.Close()
		return nil, fmt.Errorf("SteamCMD terminal: %w", err)
	}
	cmd.Stdin, cmd.Stdout, cmd.Stderr = slave, slave, slave
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true, Setctty: true, Ctty: 0}
	if err := cmd.Start(); err != nil {
		slave.Close()
		master.Close()
		log.Close()
		return nil, steamCMDStartError(exe, "", err)
	}
	slave.Close()
	con := &ptyConsole{master: master, slave: name}
	p := &ptyProcess{workshopProcess: &workshopProcess{Cmd: cmd, group: true}, con: con, read: make(chan struct{})}
	ptys.Lock()
	if ptys.byPid == nil {
		ptys.byPid = map[uint32]*ptyConsole{}
	}
	ptys.byPid[p.Pid()] = con
	ptys.Unlock()
	var echo *os.File
	if shared {
		echo = os.Stdout
		p.relay = startRelay(master)
	}
	go func() {
		defer close(p.read)
		defer log.Close()
		buf := make([]byte, 4096)
		var plain ansiStrip
		for {
			n, err := master.Read(buf)
			if n > 0 {
				con.feed(buf[:n])
				log.Write(plain.strip(buf[:n]))
				if echo != nil {
					echo.Write(buf[:n])
				}
			}
			if err != nil {
				return // EIO once every process has closed the terminal
			}
		}
	}()
	return p, nil
}

// ansiStrip removes terminal control sequences from SteamCMD's output before it goes into the
// console log, which holds plain lines as a hidden run's does (on a terminal SteamCMD colours
// them: "\x1b[0mWaiting for user info...\x1b[0mOK"). A sequence split between two reads is
// held until the rest arrives.
type ansiStrip struct{ held []byte }

func (a *ansiStrip) strip(b []byte) []byte {
	b = append(a.held, b...)
	a.held = nil
	if i := bytes.LastIndexByte(b, 0x1b); i >= 0 && len(b)-i < 32 && !ansiRe.Match(b[i:]) {
		a.held = append([]byte(nil), b[i:]...)
		b = b[:i]
	}
	return ansiRe.ReplaceAll(b, nil)
}

// ptyRelay copies what the player types in archo's terminal into SteamCMD's: a whole line at
// a time (the terminal stays in its own line mode and echoes it), so a Steam Guard code typed
// there reaches SteamCMD. It polls, so that it stops without reading a line meant for archo.
type ptyRelay struct {
	quit chan struct{}
	done chan struct{}
}

func startRelay(master *os.File) *ptyRelay {
	r := &ptyRelay{quit: make(chan struct{}), done: make(chan struct{})}
	go func() {
		defer close(r.done)
		in := int(os.Stdin.Fd())
		buf := make([]byte, 1024)
		for {
			select {
			case <-r.quit:
				return
			default:
			}
			fds := []unix.PollFd{{Fd: int32(in), Events: unix.POLLIN}}
			n, err := unix.Poll(fds, 100) // not scheduled: a poll of archo's input while SteamCMD runs
			if err != nil && !errors.Is(err, unix.EINTR) {
				return
			}
			if n <= 0 {
				continue
			}
			if fds[0].Revents&unix.POLLIN == 0 {
				return // hung up
			}
			k, err := unix.Read(in, buf)
			if k > 0 {
				master.Write(buf[:k])
				clear(buf[:k])
			}
			if err != nil || k == 0 {
				return
			}
		}
	}()
	return r
}

func (r *ptyRelay) stop() {
	if r != nil {
		close(r.quit)
		<-r.done
	}
}

// terminalStart gives a console run (one that may ask for the password) a terminal of
// RimArcho's when nobody can type into this process's own and a prompter answers for the
// player: the window. Without a prompter (`archo mcp`) it runs hidden as before (11 §3).
func (a *App) terminalStart(start steamStart) steamStart {
	return func(exe string, args []string, console bool) (SteamCMDProc, error) {
		if console && a.SteamCMDPrompter != nil && !a.callerConsole() {
			return startPtySteamCMD(exe, args, false)
		}
		return start(exe, args, console)
	}
}

// startWorkshopShared runs a signed-in run on a terminal shown in and typed into archo's (the
// CLI, App.SteamCMDShareConsole), where RimArcho can also type the password the CLI read.
func startWorkshopShared(exe string, args []string, _ bool) (SteamCMDProc, error) {
	return startPtySteamCMD(exe, args, true)
}
