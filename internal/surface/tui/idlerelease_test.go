package tui

import "testing"

// While the TUI stays idle it returns freed memory to the OS at the start of the quiet spell
// and then every idleAgain, not once only: the live poll keeps allocating (release VM round
// 2026-12-14, V2 S9: 88 MB after nine quiet minutes, target 80 MB, 16 §3.5 T5). Input ends
// the cycle: a tick from before it releases nothing and arms nothing.
func TestTUIIdleReleasesAgainWhileIdle(t *testing.T) {
	calls := 0
	was := freeOSMemory
	freeOSMemory = func() { calls++ }
	defer func() { freeOSMemory = was }()
	m := &model{idleSeq: 3}
	_, next := m.Update(idleTick{seq: 3})
	if calls != 1 || next == nil {
		t.Fatalf("idle tick: %d releases, next tick %v", calls, next != nil)
	}
	_, next = m.Update(idleTick{seq: 3})
	if calls != 2 || next == nil {
		t.Fatalf("still idle: %d releases, next tick %v", calls, next != nil)
	}
	m.idleSeq++ // input
	if _, next = m.Update(idleTick{seq: 3}); calls != 2 || next != nil {
		t.Fatalf("after input: %d releases, next tick %v", calls, next != nil)
	}
}
