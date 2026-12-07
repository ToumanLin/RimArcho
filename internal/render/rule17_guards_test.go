package render

import "testing"

// 17 §7.2: outline text measures East Asian ambiguous-width characters (– … ·) as 1 cell,
// as Windows Terminal draws them, whatever the locale or RUNEWIDTH_EASTASIAN says.
func TestRule17AmbiguousWidthIsOneCell(t *testing.T) {
	t.Setenv("RUNEWIDTH_EASTASIAN", "1")
	if got := width.StringWidth("–…·"); got != 3 {
		t.Fatalf("width of – … · = %d, want 3", got)
	}
	if got := width.StringWidth(string([]rune{0x4e2d, 0x6587})); got != 4 {
		t.Fatalf("width of two Han characters = %d, want 4", got)
	}
}
