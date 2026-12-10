package app_test

import (
	"bytes"
	"context"
	"log"
	"os"
	"strings"
	"sync"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/testkit"
)

// lockedBuffer collects the standard log while other goroutines may write to it.
type lockedBuffer struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (l *lockedBuffer) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.b.Write(p)
}

func (l *lockedBuffer) String() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.b.String()
}

// TestRule17KnownBadArrivalLogged: 17 §5.1 "Known-bad", 05 §5.7: every download attempt of the
// signed known-bad list writes one line to the standard log (the window's logs/gui.log): that
// it was updated or already current, which list (its publication time and entry count) and
// where it came from; a failure says the list in use is kept (VM 2026-12-10 linux-vm-b bug 6).
func TestRule17KnownBadArrivalLogged(t *testing.T) {
	var buf lockedBuffer
	log.SetOutput(&buf)
	t.Cleanup(func() { log.SetOutput(os.Stderr) })
	s := newSignedList(t)
	s.publish("2026-12-09T21:08:00Z", "3849797523")
	e := testkit.New(t)
	s.use(e.App)
	if _, err := e.App.FetchKnownBad(context.Background(), true); err != nil {
		t.Fatal(err)
	}
	if _, err := e.App.FetchKnownBad(context.Background(), true); err != nil {
		t.Fatal(err)
	}
	s.down = true
	if err := e.App.Store.SetMeta("cfg:updates.source", "github"); err != nil { // no Lanzou
		t.Fatal(err)
	}
	_, _ = e.App.FetchKnownBad(context.Background(), true)
	got := buf.String()
	for _, want := range []string{
		"known-bad list: updated to the signed list of 2026-12-09T21:08:00Z, 1 entry, from GitHub",
		"known-bad list: up to date, the signed list of 2026-12-09T21:08:00Z, 1 entry, from GitHub",
		"known-bad list: download failed, the list in use is kept: GitHub:",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("log has no %q:\n%s", want, got)
		}
	}
}
