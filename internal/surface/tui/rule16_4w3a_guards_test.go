package tui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"
)

// 16 §4.1 "The Workshop vote": the TUI has no vote (archo workshop vote in its command panel
// does it): no TUI source casts or reads one.
func TestRule164W3ATUIHasNoVote(t *testing.T) {
	t.Parallel()
	files, _ := filepath.Glob("*.go")
	for _, f := range files {
		if strings.HasSuffix(f, "_test.go") {
			continue
		}
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		if s := string(b); strings.Contains(s, ".WorkshopVote(") || strings.Contains(s, "thumbUp") || strings.Contains(s, "thumbDown") {
			t.Errorf("%s draws or casts a Workshop vote; the TUI has none", f)
		}
	}
}

// 16 §4.1 "Focused details" (and the §3.3 ruling on area 4): focused details show the whole
// description (no 12-line cap); once scrolled the first line is ▲ <name>; i expands the
// technical information and g opens the tags of the shown Mod, both keeping the focus; esc
// goes back to the list. Technical information is absent until i expands it, and only then is
// the mod command run. CONFLICT: spec stale, test follows code: §4.1 says other keys return
// the focus to the list, the code (detailKey) and §3.3 keep it in the details.
func TestRule164W3AFocusedDetailsAndLazyTechnical(t *testing.T) {
	t.Parallel()
	e, _ := fixture(t)
	m := direct(t, e, 160, 40)
	press(m, "home")
	press(m, "down")
	name := m.current().name
	// technical information: folded, nothing loaded
	if m.detailTech || m.loadDetail() != nil {
		t.Fatal("the mod command runs before i")
	}
	if got := plainLines(m.detailLayout(detailOpts{width: 60})); !strings.Contains(got, "Technical information (i)") {
		t.Fatalf("no folded technical line:\n%s", got)
	}
	if m.descMax() != 12 {
		t.Fatalf("unfocused details show %d description lines, want 12", m.descMax())
	}
	m.goArea(4)
	if !m.detailFocus || m.descMax() != 0 {
		t.Fatalf("focused details: focus %v, description cap %d", m.detailFocus, m.descMax())
	}
	m.detailOff = 2
	if head := ansi.Strip(m.detailLines(60, 5)[0]); !strings.Contains(head, "▲ "+name) {
		t.Fatalf("scrolled details start %q, want ▲ %s", head, name)
	}
	press(m, "i")
	if !m.detailTech || !m.detailFocus {
		t.Fatalf("i: technical %v, focus kept %v", m.detailTech, m.detailFocus)
	}
	m.detailRef = ""
	if m.loadDetail() == nil {
		t.Fatal("expanded technical information does not run the mod command")
	}
	press(m, "g")
	if m.tags == nil || !m.detailFocus {
		t.Fatalf("g: tag bar %v, focus kept %v", m.tags != nil, m.detailFocus)
	}
	press(m, "esc")
	press(m, "esc")
	if m.detailFocus {
		t.Fatal("esc does not go back to the list")
	}
}
