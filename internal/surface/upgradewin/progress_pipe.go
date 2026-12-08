//go:build linux || darwin

package upgradewin

import (
	"fmt"
	"io"
	"os/exec"
	"sync"
	"time"
)

// Window is a progress dialog run by another program (zenity on Linux, osascript on macOS)
// that reads "# text" lines and percent lines on its input, as zenity does (16 §8.1). Its
// methods are safe on a nil receiver.
type Window struct {
	mu  sync.Mutex
	cmd *exec.Cmd
	in  io.WriteCloser
}

// Update sets the text and, for frac ≥ 0, the bar ("# text" and percent lines).
func (w *Window) Update(text string, frac float64) {
	if w == nil {
		return
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.in == nil {
		return
	}
	fmt.Fprintf(w.in, "# %s\n", text)
	if frac >= 0 {
		fmt.Fprintf(w.in, "%d\n", min(99, int(frac*100))) // 100 would close it
	}
}

// Close ends the dialog: at 100 % it closes itself (zenity's --auto-close); one that has not
// within two seconds is killed. Closing twice is safe.
func (w *Window) Close() {
	if w == nil {
		return
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.in == nil {
		return
	}
	fmt.Fprintln(w.in, "100")
	w.in.Close()
	w.in = nil
	done := make(chan struct{})
	go func() { w.cmd.Wait(); close(done) }()
	select {
	case <-done:
	case <-time.After(2 * time.Second): // not scheduled: a bound on waiting for the dialog to exit
		w.cmd.Process.Kill()
		<-done
	}
}
