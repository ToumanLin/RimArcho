// Package opener runs the system's opener (xdg-open, open, explorer, rundll32) for a link or
// a folder and reports whether it failed.
package opener

import (
	"bytes"
	"errors"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

// grace is how long Run waits for the opener. xdg-open, gio and open hand the target to a
// running program and exit within it, with a non-zero status when nothing can open it. An
// opener still running after it has started a program in the foreground (xdg-open's generic
// mode waits for a browser it starts): that is success, and the process is reaped later.
const grace = 3 * time.Second

// Run starts cmd and returns an error when the opener cannot start or exits with a failure
// within the grace time; the surface says what could not be opened, in the player's
// language. Windows' explorer exits 1 on success, so a caller there uses Start instead.
func Run(cmd *exec.Cmd) error {
	return run(cmd, grace)
}

func run(cmd *exec.Cmd, wait time.Duration) error {
	var stderr bytes.Buffer
	if cmd.Stderr == nil {
		cmd.Stderr = &limited{b: &stderr, n: 2048}
	}
	if err := cmd.Start(); err != nil {
		return failed(cmd, err, "")
	}
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	select {
	case err := <-done:
		if err != nil {
			return failed(cmd, err, stderr.String())
		}
		return nil
	case <-time.After(wait):
		return nil // still running: it started what it opens in the foreground; reaped by the goroutine
	}
}

func failed(cmd *exec.Cmd, err error, stderr string) error {
	why := err.Error()
	var exit *exec.ExitError
	if errors.As(err, &exit) {
		why = filepath.Base(cmd.Path) + ": " + exit.String()
	}
	if line := firstLine(stderr); line != "" {
		why += ": " + line
	}
	return errors.New(why)
}

func firstLine(s string) string {
	s = strings.TrimSpace(s)
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		s = s[:i]
	}
	return strings.TrimSpace(s)
}

// limited keeps the first n bytes written to it.
type limited struct {
	b *bytes.Buffer
	n int
}

func (l *limited) Write(p []byte) (int, error) {
	if room := l.n - l.b.Len(); room > 0 {
		l.b.Write(p[:min(len(p), room)])
	}
	return len(p), nil
}
