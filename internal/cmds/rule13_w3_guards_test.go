package cmds

import (
	"fmt"
	"strings"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/render"
)

// 13 §4.4: a publish preview's lists stop at 20 lines or 3,000 bytes, whichever comes
// first, and say how many more there are and where to see them.
func TestRule13PublishPreviewListLimits(t *testing.T) {
	cases := []struct {
		name  string
		width int
		shown int
	}{
		{"short lines stop at 20", 10, 20},
		{"long lines stop at 3,000 bytes", 200, 15},
	}
	for _, c := range cases {
		lines := make([]string, 400)
		for i := range lines {
			lines[i] = strings.Repeat("x", c.width)
		}
		_, n := render.New("preview")
		publishList(n, "files", lines, "--show files")
		sec := n.Children[0]
		if got := len(sec.Children) - 1; got != c.shown {
			t.Errorf("%s: %d lines shown, want %d", c.name, got, c.shown)
		}
		bytes := 0
		for _, l := range sec.Children[:len(sec.Children)-1] {
			bytes += len(l.Line)
		}
		if bytes > 3000 {
			t.Errorf("%s: %d bytes listed", c.name, bytes)
		}
		if last, want := sec.Children[len(sec.Children)-1].Line, fmt.Sprintf("… %d more (--show files)", 400-c.shown); last != want {
			t.Errorf("%s: last line %q, want %q", c.name, last, want)
		}
	}
}
