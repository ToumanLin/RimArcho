package view_test

import (
	"testing"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/view"
)

// 16 §2.11: a save that matched another list starts its bar with a Switch line saying how it
// loads with its own game and list: loads as it is, content will be lost, or will not load cleanly.
func TestRule16211W3SwitchLineVerdicts(t *testing.T) {
	t.Parallel()
	e := savesEnv(t)
	e.MustRun("plan", "new", "other", "--from", "current")
	e.MustRun("plan", "use", "other")
	s, _, err := e.App.FindSave("Tundra")
	if err != nil {
		t.Fatal(err)
	}
	cur, err := e.App.SaveAgainstCurrent(s, "")
	if err != nil {
		t.Fatal(err)
	}
	c, err := e.App.CheckSave(cur)
	if err != nil {
		t.Fatal(err)
	}
	own, err := e.App.CheckSave(s)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ level, want string }{
		{"", "with main and list default: loads as it is"},
		{app.LevelWarning, "with main and list default: content will be lost"},
		{app.LevelError, "with main and list default: will not load cleanly"},
	} {
		own.Level = tc.level
		d := view.SaveDetailAgainst(c, false, true, s, own)
		if d.Switch == nil || d.Switch.Text != tc.want || d.Switch.Level != tc.level {
			t.Fatalf("level %q: switch line %+v, want %q", tc.level, d.Switch, tc.want)
		}
	}
}
