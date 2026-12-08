package render

import (
	"strings"
	"testing"
)

// 13 §3.1 rule 9: columns are padded to at most 40 cells, and –, … and · count as one cell.
func TestRule13ColumnsCapAndOneCellMarks(t *testing.T) {
	long := strings.Repeat("x", 60)
	got := Columns([][]string{{long, "a"}, {"y", "b"}})
	if want := "y" + strings.Repeat(" ", 40-1+2) + "b"; got[1] != want {
		t.Errorf("short row under a 60-cell name:\n%q\nwant\n%q", got[1], want)
	}
	got = Columns([][]string{{"–…·", "a"}, {"abc", "b"}})
	if got[0] != "–…·  a" || got[1] != "abc  b" {
		t.Errorf("–…· is not 3 cells wide: %q", got)
	}
}
