package tui

import (
	"fmt"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/testkit"
)

// 07 §2.6, §2.7: the terminal's Enabled list shows each group's heading above its Mods, sub-groups a
// step in, a Mod outside its group with the group's name, and keeps the cursor's row in view
// with the headings; Group by topic shows its groups first and changes the list on a yes.
func TestRule07GroupsTUI(t *testing.T) {
	t.Parallel()
	e := testkit.New(t)
	e.AddEnv(false)
	active, table := []string{"ludeon.rimworld"}, ""
	for i := range 30 {
		n := fmt.Sprintf("m%02d", i)
		mod := testkit.Sample("t."+n, n)
		if i == 20 || i == 21 { // m20 after m21 after m02: with m02 and m20 in one group, m21 stands between
			mod.LoadAfter = []string{map[int]string{20: "t.m21", 21: "t.m02"}[i]}
		}
		e.AddWorkshop(fmt.Sprint(3000000000+i), mod)
		active = append(active, "t."+n)
		if i >= 27 {
			table += fmt.Sprintf("%d:guns\n", 3000000000+i)
		}
	}
	e.WriteFile(filepath.Join(e.Home, "cache", "ember-tags.txt"), table)
	e.WriteModsConfig("1.6.4543 rev1", active...)
	e.Open()
	e.MustRun("scan")
	m := direct(t, e, 160, 30)
	if s := screen(m); strings.Contains(s, "│ ") && strings.Contains(s, "│ m") {
		t.Fatalf("a list without groups is indented:\n%s", s)
	}
	for i := range 10 {
		n := fmt.Sprintf("m%02d", i)
		e.MustRun("group", "new", "Group "+n, "pkg:t."+n)
	}
	e.MustRun("group", "new", "Inner", "pkg:t.m10", "--in", "Group m00")
	e.MustRun("group", "lock", "Inner")
	e.MustRun("group", "put", "Group m02", "pkg:t.m20")
	e.MustRun("sort")
	m = direct(t, e, 160, 30)
	s := screen(m)
	for _, want := range []string{"Group m00\n", "│ Inner · Order locked", "│ │ m10", "│ m02"} {
		if !strings.Contains(strings.ReplaceAll(s, "  ", ""), strings.TrimSuffix(want, "\n")) {
			t.Fatalf("no %q:\n%s", want, s)
		}
	}
	m.focus = cActive
	outside := false
	for i := range m.cols[cActive].view {
		m.cols[cActive].cursor = i
		name := m.cols[cActive].cur().name
		if s = screen(m); !strings.Contains(s, markSel) || !strings.Contains(s, name) {
			t.Fatalf("the cursor's row %s is not on screen:\n%s", name, s)
		}
		outside = outside || strings.Contains(s, "In “Group m02”")
	}
	if !outside {
		t.Fatalf("the Mod outside does not say its group:\n%s", s)
	}
	m.palRun("group-topics")(m)
	if m.panel == nil || !strings.Contains(strings.Join(m.panel.lines, "\n"), "Weapons & combat 3") || len(m.st.Groups) != 11 {
		t.Fatalf("no preview: %+v", m.panel)
	}
	if !strings.Contains(m.panel.lines[0], "into 1 group") || strings.Contains(m.panel.lines[0], "sub-group") {
		t.Fatalf("topic counts: %s", m.panel.lines[0])
	}
	m.panel.onPick(m, m.panel.choices[0])
	if len(m.st.Groups) != 11 {
		t.Fatal("cancel grouped the Mods")
	}
	m.panel.onPick(m, m.panel.choices[1])
	if len(m.st.Groups) != 12 {
		t.Fatalf("%d groups after a yes", len(m.st.Groups))
	}
}
