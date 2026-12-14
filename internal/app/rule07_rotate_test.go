package app_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/source"
	"github.com/ToumanLin/RimArcho/internal/testkit"
)

// 07 §5.2 (GitHub #71): whether a backup puts its copy in the current list in place of the
// original is the player's preference, setting backup.swap: on (the default, as before) the
// list switches to the copy, off it keeps the version it uses and the copy is only made.
// pin --swap and --no-swap (MCP pin_mod swap=on|off) override the setting for one backup;
// both together are refused. A dry run says which will happen.
func TestRule07BackupSwapPreference(t *testing.T) {
	t.Parallel()
	e, _ := pinFixture(t)
	up := refID(t, e, "Lockable", source.Workshop)
	ref := refOf(t, e, "Lockable", source.Workshop)
	if !e.App.BackupSwapOn() {
		t.Fatal("backup.swap must be on by default")
	}

	if out, code := e.Run("pin", ref, "--swap", "--no-swap"); code == 0 {
		t.Fatalf("--swap with --no-swap must be refused:\n%s", out)
	}
	out := e.MustRun("pin", ref, "--no-swap", "--name", "kept1")
	if !strings.Contains(out, "unchanged: the current plan keeps") || !inPlan(t, e, up) || inPlan(t, e, lockedAt(t, e, "kept1")) {
		t.Fatalf("--no-swap must keep the original:\n%s", out)
	}

	e.MustRun("config", "set", app.BackupSwapSetting, "off")
	if e.App.BackupSwapOn() {
		t.Fatal("backup.swap off not read")
	}
	if out := e.MustRun("pin", ref, "--dry-run", "--name", "kept2"); !strings.Contains(out, "unchanged: the current plan keeps") {
		t.Fatalf("the dry run must say the list keeps the original:\n%s", out)
	}
	e.MustRun("pin", ref, "--name", "kept2")
	if !inPlan(t, e, up) || inPlan(t, e, lockedAt(t, e, "kept2")) {
		t.Fatal("backup.swap off: the list must keep the original")
	}

	out = e.MustRun("pin", ref, "--swap", "--name", "used")
	if !strings.Contains(out, "replaces") || inPlan(t, e, up) || !inPlan(t, e, lockedAt(t, e, "used")) {
		t.Fatalf("--swap must use the copy with the setting off:\n%s", out)
	}
}

// 07 §5.2 (GitHub #71): rotating a Mod's copies instead of one "switch every Mod to its
// backup", which cannot choose when a Mod has three or more copies. Each step puts the next
// copy (back: the previous) of each Mod named in the current list in place of the one it
// uses, in the order the Mod library lists a Mod's copies (CopyOrder), wrapping
// round; several Mods are one edit, one undo step. A Mod with a single copy, or that the
// list does not use, is passed over without an error; with nothing to switch no step is
// recorded.
func TestRule07RotateCopies(t *testing.T) {
	t.Parallel()
	e, _ := pinFixture(t)
	up := refID(t, e, "Lockable", source.Workshop)
	ref := refOf(t, e, "Lockable", source.Workshop)
	e.MustRun("pin", ref, "--no-swap", "--name", "one")
	e.MustRun("pin", ref, "--no-swap", "--name", "two")
	idle := refOf(t, e, "Idle", source.Workshop)
	e.MustRun("enable", idle)

	lib, err := e.App.Library()
	if err != nil {
		t.Fatal(err)
	}
	var order []string
	for _, l := range lib.Lineages {
		if slices.ContainsFunc(l.Instances, func(i *app.LibInstance) bool { return i.Mod != nil && i.Mod.ID == up }) {
			for _, i := range l.Instances {
				order = append(order, i.Mod.ID)
			}
		}
	}
	if len(order) != 3 || !slices.Contains(order, lockedAt(t, e, "one")) || !slices.Contains(order, lockedAt(t, e, "two")) {
		t.Fatalf("the Mod's copies: %v", order)
	}
	uses := func() string {
		t.Helper()
		for _, id := range order {
			if inPlan(t, e, id) {
				return id
			}
		}
		t.Fatal("the list uses no copy of Lockable")
		return ""
	}
	at := slices.Index(order, up)
	steps := historyLen(t, e)
	for i := 1; i <= 3; i++ {
		r, err := e.App.RotateCopies([]string{ref, idle}, false)
		if err != nil {
			t.Fatal(err)
		}
		want := order[(at+i)%3]
		if got := uses(); got != want || len(r.Switched) != 1 || r.Switched[0].To.ID != want {
			t.Fatalf("step %d: the list uses %s, want %s (%d switched)", i, got, want, len(r.Switched))
		}
		if !inPlan(t, e, refID(t, e, "Idle", source.Workshop)) {
			t.Fatal("Idle, with one copy, must stay as it is")
		}
	}
	if n := historyLen(t, e); n != steps+3 {
		t.Fatalf("three rotations made %d steps, want 3", n-steps)
	}
	if _, err := e.App.RotateCopies([]string{ref}, true); err != nil {
		t.Fatal(err)
	}
	if got := uses(); got != order[(at+2)%3] {
		t.Fatalf("back: the list uses %s, want %s", got, order[(at+2)%3])
	}
	e.MustRun("undo")
	if got := uses(); got != up {
		t.Fatalf("undo: the list uses %s, want the upstream", got)
	}

	// nothing to switch: no step
	steps = historyLen(t, e)
	if r, err := e.App.RotateCopies([]string{idle}, false); err != nil || len(r.Switched) != 0 {
		t.Fatalf("a Mod with one copy: %+v %v", r, err)
	}
	e.MustRun("disable", ref)
	if r, err := e.App.RotateCopies([]string{ref}, false); err != nil || len(r.Switched) != 0 {
		t.Fatalf("a Mod the list does not use: %+v %v", r, err)
	}
	if n := historyLen(t, e); n != steps+1 { // the disable only
		t.Fatalf("a rotation with nothing to switch recorded %d steps", n-steps-1)
	}
}

// historyLen is the number of steps in the current plan's history.
func historyLen(t *testing.T, e *testkit.Env) int {
	t.Helper()
	h, err := e.App.History()
	if err != nil {
		t.Fatal(err)
	}
	return len(h.Undo)
}
