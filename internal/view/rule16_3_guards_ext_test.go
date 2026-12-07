package view_test

import (
	"fmt"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/testkit"
	"github.com/ToumanLin/RimArcho/internal/view"
)

func rule163PosEnv(t *testing.T) *testkit.Env {
	view.SetLang("en")
	e := testkit.New(t)
	active := []string{"ludeon.rimworld"}
	for i, name := range []string{"Harmony", "Alpha", "Harmony Patches", "Beta", "Old Harmony Fix", "Gamma", "Harmonica", "Harmless", "HarmonyX"} {
		pkg := fmt.Sprintf("tester.p%02d", i)
		e.WriteMod(filepath.Join(e.Game, "Mods", fmt.Sprintf("P%02d", i)), testkit.Sample(pkg, name))
		active = append(active, pkg)
	}
	e.WriteMod(filepath.Join(e.Game, "Mods", "Off"), testkit.Sample("tester.off", "Off"))
	e.WriteModsConfig("1.6.4633 rev1261", active...)
	e.AddEnv(false)
	e.MustRun("scan")
	return e
}

// 16 §3.6: in the position input a number is that position (at most one past the end); a
// name gives at most 5 matches, prefix before substring, "after X" at X's place + 1 or, with
// Tab, "before X" at X's place, beside X's current number; then the suggested position, then
// first and last. Positions count the list without the Mods being moved.
func TestRule163PositionInput(t *testing.T) {
	t.Parallel()
	e := rule163PosEnv(t)
	st, err := e.App.Loadout()
	if err != nil {
		t.Fatal(err)
	}
	ix, err := e.App.Index()
	if err != nil {
		t.Fatal(err)
	}
	ref := func(pkg string) string {
		m, err := ix.ResolveOne("pkg:" + pkg)
		if err != nil {
			t.Fatal(err)
		}
		return m.ID
	}
	show := func(opts []view.PosOpt) string {
		var out []string
		for _, o := range opts {
			out = append(out, fmt.Sprintf("%s=%d", strings.Join(strings.Fields(o.Label+" "+o.Note), " "), o.At))
		}
		return strings.Join(out, " | ")
	}
	// moving Alpha (position 3): the others' places close up behind it
	moving := []string{ref("tester.p01")}
	opts := view.PosOptions(e.App, st, moving, "harm", false)
	got := show(opts)
	// 7 names contain "harm"; 5 are offered, the 5 prefix matches before "Old Harmony Fix"
	want := "after Harmony (position 2)=3 | after Harmony Patches (position 4)=4 | after Harmonica (position 8)=8 | after Harmless (position 9)=9 | after HarmonyX (position 10)=10"
	if !strings.HasPrefix(got, want) {
		t.Fatalf("harm:\n got %s\nwant %s…", got, want)
	}
	if strings.Contains(got, "Old Harmony Fix") {
		t.Fatalf("harm: more than 5 matches, or a substring before a prefix: %s", got)
	}
	if n := len(opts); n != 5+3 || opts[5].Note != "(suggested)" || opts[6].Label != "first" || opts[6].At != 1 || opts[7].Label != "last" || opts[7].At != 10 {
		t.Fatalf("after the matches, the suggestion, first and last: %s", got)
	}
	if !opts[6].Edge || !opts[7].Edge {
		t.Fatalf("first and last share a row: %+v %+v", opts[6], opts[7])
	}
	before := view.PosOptions(e.App, st, moving, "gamma", true)
	if b := show(before); !strings.HasPrefix(b, "before Gamma (position 7)=6 |") {
		t.Fatalf("before: %s", b)
	}
	if n := show(view.PosOptions(e.App, st, moving, "99", false)); !strings.HasPrefix(n, "position 10=10 |") {
		t.Fatalf("a number past the end: %s", n)
	}
	if n := show(view.PosOptions(e.App, st, moving, "4", false)); !strings.HasPrefix(n, "position 4=4 |") {
		t.Fatalf("a number: %s", n)
	}
	// a Mod not enabled: the list keeps its length; empty input offers the suggestion first
	if n := view.PosOptions(e.App, st, []string{ref("tester.off")}, "", false); n[0].Note != "(suggested)" || n[len(n)-1].At != 11 {
		t.Fatalf("empty, a disabled Mod: %s", show(n))
	}
}
