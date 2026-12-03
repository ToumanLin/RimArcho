package tui

import (
	"strings"
	"testing"
)

// VM round 2026-12-02 (V2 #5): after `:plan use r2` Start kept the previous list for minutes.
// A Start read was dropped when the database changed while it ran (pageKey moved); on a
// 427-Mod list a read takes about 1 s, and with the game running something writes every few
// seconds, so every read was dropped and the old list stayed with no loading mark. A read
// is about the list that was current when it began: it is shown, and the next visit reads
// again (16 §2.3).
func TestStartShowsReadDespiteWriteDuringIt(t *testing.T) {
	t.Parallel()
	e, _ := fixture(t)
	m := direct(t, e, 160, 40)
	runCmd(m, m.openHome())
	if s := screen(m); !strings.Contains(s, "default") {
		t.Fatalf("start:\n%s", s)
	}
	e.MustRun("plan", "new", "r2")
	e.MustRun("plan", "use", "r2")
	m.reload()
	c := m.openHome()
	if c == nil {
		t.Fatal("no read after the list changed")
	}
	msg := c() // the read runs …
	if err := e.App.Store.SetColonyName("probe", "write during the read"); err != nil {
		t.Fatal(err) // … while something else writes
	}
	m.update(msg)
	if m.home.loading || m.homeRow() == nil || !strings.Contains(m.homeRow().Name, "r2") {
		t.Fatalf("Start kept the old list (loading %v):\n%s", m.home.loading, screen(m))
	}
	// the next visit reads again, since the database changed after the read began
	if m.openHome() == nil {
		t.Fatal("a later visit trusts the read although the database changed during it")
	}
}
