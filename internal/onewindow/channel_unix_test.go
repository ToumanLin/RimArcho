//go:build !windows

package onewindow

import (
	"net"
	"os"
	"runtime"
	"testing"
)

// TestOneWindowAfterACrash: the socket a killed RimArcho leaves is taken over, one in use is not.
func TestOneWindowAfterACrash(t *testing.T) {
	h := home(t)
	l, err := net.Listen("unix", addressOf(h))
	if err != nil {
		t.Fatal(err)
	}
	l.(*net.UnixListener).SetUnlinkOnClose(false)
	l.Close()
	if _, err := os.Lstat(addressOf(h)); err != nil {
		t.Fatal("no socket left behind:", err)
	}
	w, open := Claim(h)
	if open || w == nil {
		t.Fatalf("after a crash: %v, open %v", w, open)
	}
	defer w.Close()
	if Take(h) != nil {
		t.Error("the socket of a running window was taken")
	}
	if _, open := Claim(h); !open {
		t.Error("the running window no longer answers")
	}
}

// Without a folder for the socket every start opens a window, as before.
func TestOneWindowWithoutAFolder(t *testing.T) {
	if runtime.GOOS == "darwin" {
		t.Skip("the temporary folder is always there")
	}
	t.Setenv("XDG_RUNTIME_DIR", "")
	w, open := Claim(t.TempDir())
	if w != nil || open {
		t.Fatalf("%v, open %v", w, open)
	}
	w.OnShow(func(func()) {})
	w.Close()
}
