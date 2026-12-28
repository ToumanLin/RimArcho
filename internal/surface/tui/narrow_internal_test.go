package tui

import (
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/mattn/go-runewidth"
)

// TestRule16NarrowSigns: 16 §9: in a console whose font draws ambiguous characters two cells
// wide, the TUI uses one-cell signs for them and leaves every other text alone; every icon
// and mark of the compatibility set has one.
func TestRule16NarrowSigns(t *testing.T) {
	old := runewidth.DefaultCondition.EastAsianWidth
	defer func() { runewidth.DefaultCondition.EastAsianWidth = old; narrowed = nil }()
	setNarrow(func(rs []rune) map[rune]bool { return map[rune]bool{'◉': true, '…': true} })
	if got := narrowed.Replace("◉ \u5de5\u4e1a\u98ce\u683c Industria… ▸"); got != "o \u5de5\u4e1a\u98ce\u683c Industria~ >" {
		t.Errorf("got %q", got)
	}
	// signs its font has no glyph for would all be one empty box
	if got := narrowed.Replace("⨯ ◷ ⬤ ► ▢ │"); got != "x t * > # │" {
		t.Errorf("signs without a glyph: %q", got)
	}
	for _, r := range fontless {
		if narrowSigns[r] == "" {
			t.Errorf("%q has no sign to stand in", r)
		}
	}
	setNarrow(func([]rune) map[rune]bool { return nil })
	if narrowed != nil {
		t.Error("a console that draws them narrow loses its signs")
	}
	for r, s := range narrowSigns {
		if utf8.RuneCountInString(s) != 1 || s[0] >= 0x80 {
			t.Errorf("%q becomes %q, want one ASCII sign", r, s)
		}
	}
	c := compatIcons
	for _, s := range []string{c.official, c.workshop, c.local, c.localCopy, c.git, c.err, c.logErr, c.unloadable, c.hint, c.ver,
		c.unsaved, c.update, c.dep, c.staging, c.play, c.save, c.sort, c.fail, c.evDeclared, c.evInferred, c.evLog, c.evCommunity,
		c.evRule, c.evCorpus, markSel, markOK, markPrompt, markBusy} {
		for _, r := range strings.TrimSpace(s) {
			if _, ok := narrowSigns[r]; !ok {
				t.Errorf("%q has no narrow sign", r)
			}
		}
	}
}
