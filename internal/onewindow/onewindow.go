// Package onewindow lets a second start of RimArcho show the window that is open already
// (16 §8.1). The open window listens on a named pipe (Windows) or a Unix
// socket of its data folder; a new start asks it to come forward and ends only when it answers
// that it did. Without an answer (none is open, it hangs, it is closing) the new start opens
// its own window as before.
package onewindow

import (
	"crypto/sha256"
	"fmt"
	"io"
	"net"
	"path/filepath"
	"sync"
	"time"
)

const (
	shown  = "shown\n"
	refuse = "no\n"
	// answerIn is how long a start waits for the open window; showIn, less, how long the
	// window's own thread may take to come forward.
	answerIn = 3 * time.Second
	showIn   = 2 * time.Second
)

// Window is this process's claim to be the open window of its data folder. Its methods accept
// nil: no claim could be made, and every start opens a window.
type Window struct {
	l    net.Listener
	mu   sync.Mutex
	show func(done func()) // nil until the window exists
	want bool              // asked for before that
	shut bool
}

// key names home in the channel's address.
func key(home string) string {
	sum := sha256.Sum256([]byte(home))
	return fmt.Sprintf("%x", sum[:8])
}

// addressOf is the address of home, however its path is written; "" where there is none.
func addressOf(home string) string {
	if abs, err := filepath.Abs(home); err == nil {
		home = abs
	}
	if real, err := filepath.EvalSymlinks(home); err == nil {
		home = real
	}
	return address(home)
}

// Claim asks the open window of home to come forward. open: it did, and this start is done.
// Otherwise this process is the window from now on (w can be nil, see Window).
func Claim(home string) (w *Window, open bool) {
	addr := addressOf(home)
	if addr == "" {
		return nil, false
	}
	if ask(addr) {
		return nil, true
	}
	return claim(addr), false
}

// Take is Claim without asking: the window an update restarts takes over from the one that is
// closing.
func Take(home string) *Window {
	if addr := addressOf(home); addr != "" {
		return claim(addr)
	}
	return nil
}

func claim(addr string) *Window {
	l, err := listen(addr)
	if err != nil {
		return nil
	}
	w := &Window{l: l}
	go w.serve()
	return w
}

func ask(addr string) bool {
	c, err := dial(addr)
	if err != nil {
		return false
	}
	defer c.Close()
	allowForeground() // the player just started this process, so it may hand the foreground on
	c.SetDeadline(time.Now().Add(answerIn))
	b, _ := io.ReadAll(io.LimitReader(c, 16))
	return string(b) == shown
}

func (w *Window) serve() {
	for {
		c, err := w.l.Accept()
		if err != nil {
			return
		}
		go func() {
			defer c.Close()
			c.SetDeadline(time.Now().Add(answerIn))
			answer := refuse
			if w.comeForward() {
				answer = shown
			}
			io.WriteString(c, answer)
		}()
	}
}

// comeForward says whether the window came forward, or will as soon as it exists.
func (w *Window) comeForward() bool {
	w.mu.Lock()
	show := w.show
	if w.shut || show == nil {
		w.want = !w.shut
		defer w.mu.Unlock()
		return !w.shut
	}
	w.mu.Unlock()
	done := make(chan struct{})
	var once sync.Once
	go show(func() { once.Do(func() { close(done) }) })
	select {
	case <-done:
		return true
	case <-time.After(showIn): // its thread hangs: the new start opens a window
		return false
	}
}

// OnShow sets how the window comes forward; show calls done once it has. One asked for while
// the window was being made comes now.
func (w *Window) OnShow(show func(done func())) {
	if w == nil {
		return
	}
	w.mu.Lock()
	w.show = show
	want := w.want
	w.want = false
	w.mu.Unlock()
	if want {
		go show(func() {})
	}
}

// Close ends the claim: the window is closing, and the next start opens its own.
func (w *Window) Close() {
	if w == nil {
		return
	}
	w.mu.Lock()
	was := w.shut
	w.shut = true
	w.mu.Unlock()
	if !was {
		w.l.Close()
	}
}
