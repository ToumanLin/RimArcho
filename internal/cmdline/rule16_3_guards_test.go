package cmdline

import (
	"fmt"
	"slices"
	"testing"
)

// 16 §3.5 command panel: the history keeps the last 50 lines without duplicates (a line run
// again moves to the end); up/down from the newest keeps the draft; the line's words follow
// the CLI's quoting with backslashes literal, a leading "archo" is dropped, and --env applies
// to this command only.
func TestRule163PanelHistoryAndWords(t *testing.T) {
	t.Parallel()
	var h []string
	for i := range 60 {
		h = Remember(h, fmt.Sprintf("cmd %d", i))
	}
	if len(h) != 50 || h[0] != "cmd 10" || h[49] != "cmd 59" {
		t.Fatalf("the last 50: %d, first %q, last %q", len(h), h[0], h[len(h)-1])
	}
	h = Remember(h, "cmd 20")
	if len(h) != 50 || h[49] != "cmd 20" || slices.Index(h, "cmd 20") != 49 {
		t.Fatalf("a repeated line moves to the end once: %v", h)
	}
	at, text, draft := Step(h, len(h), -1, "my draft", "")
	if at != 49 || text != "cmd 20" || draft != "my draft" {
		t.Fatalf("up from the draft: %d %q %q", at, text, draft)
	}
	if at, text, _ = Step(h, at, +1, text, draft); at != 50 || text != "my draft" {
		t.Fatalf("down again restores the draft: %d %q", at, text)
	}
	if at2, _, _ := Step(h, 0, -1, "x", ""); at2 != 0 {
		t.Fatalf("up past the oldest stays: %d", at2)
	}
	if got := Argv(`archo note "Combat Extended" C:\Games\Mods #tag`); !slices.Equal(got, []string{"note", "Combat Extended", `C:\Games\Mods`, "#tag"}) {
		t.Fatalf("words: %q", got)
	}
	env, rest, msg := Env([]string{"scan", "--env", "second", "--quick"})
	if env != "second" || !slices.Equal(rest, []string{"scan", "--quick"}) || msg != "" {
		t.Fatalf("--env: %q %q %q", env, rest, msg)
	}
	if _, _, msg := Env([]string{"scan", "--env"}); msg == "" {
		t.Fatal("--env without a name is refused")
	}
}
