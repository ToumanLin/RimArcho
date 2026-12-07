package cmdline

import (
	"fmt"
	"testing"
)

// 16 §9.4: the command history keeps the latest 50 commands; running a duplicate keeps only
// its latest occurrence.
func TestRule169HistoryKeepsLatestFifty(t *testing.T) {
	var h []string
	for i := 0; i < 60; i++ {
		h = Remember(h, fmt.Sprintf("cmd %d", i))
	}
	if len(h) != 50 || h[0] != "cmd 10" || h[49] != "cmd 59" {
		t.Fatalf("history of 60 runs: %d entries, %q … %q", len(h), h[0], h[len(h)-1])
	}
	h = Remember(h, "cmd 20")
	if len(h) != 50 || h[49] != "cmd 20" {
		t.Fatalf("a duplicate: %d entries, newest %q", len(h), h[49])
	}
	for _, s := range h[:49] {
		if s == "cmd 20" {
			t.Fatal("the earlier copy of a duplicate stayed")
		}
	}
}
