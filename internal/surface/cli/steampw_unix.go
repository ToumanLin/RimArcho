//go:build linux || darwin

package cli

import (
	"context"
	"os"
	"sync"
	"unicode/utf16"
	"unicode/utf8"

	"golang.org/x/sys/unix"

	"github.com/ToumanLin/RimArcho/internal/app"
)

// The CLI's SteamCMD password on Linux and macOS (11 §3 "Password prompt"), as on Windows: read from this
// terminal with echo off before SteamCMD starts, kept as UTF-16, typed into SteamCMD's terminal
// (steampty_unix.go, shown in this one) when it asks, then wiped. Only when stdin and stdout
// are this terminal.

type cliPrompter struct {
	mu       sync.Mutex
	password *app.SteamSecret
}

func (p *cliPrompter) Secret(_ context.Context, kind string) *app.SteamSecret {
	if kind != "password" {
		return nil // a Steam Guard code is typed in this terminal by the player
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	s := p.password
	p.password = nil
	return s
}

func (p *cliPrompter) Phone() {}

// ask reads the password before a signed-in run; Enter alone leaves it to SteamCMD's prompt.
func (p *cliPrompter) ask(prompt func()) {
	in := int(os.Stdin.Fd())
	old, err := unix.IoctlGetTermios(in, termiosGet)
	if err != nil {
		return
	}
	prompt()
	quiet := *old
	quiet.Lflag &^= unix.ECHO
	quiet.Lflag |= unix.ICANON | unix.ECHONL
	if unix.IoctlSetTermios(in, termiosSet, &quiet) != nil {
		return
	}
	buf := make([]byte, 512)
	n, err := unix.Read(in, buf)
	unix.IoctlSetTermios(in, termiosSet, old)
	defer clear(buf)
	if err != nil || n <= 0 {
		return
	}
	line := buf[:n]
	for len(line) > 0 && (line[len(line)-1] == '\n' || line[len(line)-1] == '\r') {
		line = line[:len(line)-1]
	}
	var text []uint16
	for len(line) > 0 {
		r, size := utf8.DecodeRune(line)
		text = utf16.AppendRune(text, r)
		line = line[size:]
	}
	p.mu.Lock()
	p.password.Wipe()
	p.password = app.NewSteamSecretUTF16(text)
	p.mu.Unlock()
}

// wipe drops a password SteamCMD never asked for.
func (p *cliPrompter) wipe() {
	p.mu.Lock()
	p.password.Wipe()
	p.password = nil
	p.mu.Unlock()
}

// newCLIPrompter: the CLI types the password only when stdin and stdout are a terminal.
func newCLIPrompter() *cliPrompter {
	for _, f := range []*os.File{os.Stdin, os.Stdout} {
		if _, err := unix.IoctlGetTermios(int(f.Fd()), termiosGet); err != nil {
			return nil
		}
	}
	return &cliPrompter{}
}
