package cmds_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/cmds"
	"github.com/ToumanLin/RimArcho/internal/testkit"
)

// TestRefPrefersLive (13 §2): ws:, pkg: and L# name the one live copy when the others were
// removed (tombstones), as after a Mod was pinned and its copies went away (V1 1.1.10 bug 1);
// tombstones count only when nothing live matches, and several live copies stay candidates.
func TestRefPrefersLive(t *testing.T) {
	t.Parallel()
	e := testkit.New(t)
	e.AddWorkshop("1742151109", testkit.Mod{PackageID: "tester.pinned", Name: "Pinned Mod"})
	for _, d := range []string{"CopyA", "CopyB", "CopyC"} {
		e.WriteMod(filepath.Join(e.Game, "Mods", d), testkit.Mod{PackageID: "tester.pinned", Name: "Pinned Mod", Workshop: "1742151109"})
	}
	e.AddEnv(false)
	e.MustRun("scan")
	if out, code := e.Run("security", "ws:1742151109"); code != cmds.ExitAmbiguous || !strings.Contains(out, "matches 4 instances") {
		t.Fatalf("four live copies are candidates: exit %d\n%s", code, out)
	}
	for _, d := range []string{"CopyA", "CopyB", "CopyC"} {
		if err := os.RemoveAll(filepath.Join(e.Game, "Mods", d)); err != nil {
			t.Fatal(err)
		}
	}
	e.MustRun("scan")
	if out := e.MustRun("find", "pinned"); !strings.Contains(out, "+3 removed copies") {
		t.Fatalf("setup: three tombstones:\n%s", out)
	}
	for _, ref := range []string{"ws:1742151109", "pkg:tester.pinned", "tester.pinned"} {
		for _, argv := range [][]string{{"security", ref}, {"mod", ref}, {"security", "report", ref}} {
			if out, code := e.Run(argv...); code != 0 || !strings.Contains(out, "Pinned Mod") {
				t.Errorf("archo %s: exit %d\n%s", strings.Join(argv, " "), code, out)
			}
		}
	}
	lin := lineageRef(t, e.MustRun("mod", "ws:1742151109"))
	if out, code := e.Run("mod", lin); code != 0 || !strings.Contains(out, "Pinned Mod") {
		t.Errorf("archo mod %s: exit %d\n%s", lin, code, out)
	}

	// Nothing live: the tombstones are the candidates again.
	e.Unsubscribe("1742151109")
	if err := os.RemoveAll(filepath.Join(e.Workshop, "1742151109")); err != nil {
		t.Fatal(err)
	}
	e.MustRun("scan")
	if out, code := e.Run("mod", "ws:1742151109"); code != cmds.ExitAmbiguous || !strings.Contains(out, "matches 4 instances") {
		t.Fatalf("only tombstones: all are candidates, exit %d\n%s", code, out)
	}
}

// TestRefTwoLivePlusTombstone: two live copies and a removed one list only the two live ones.
func TestRefTwoLivePlusTombstone(t *testing.T) {
	t.Parallel()
	e := testkit.New(t)
	e.AddWorkshop("555", testkit.Mod{PackageID: "tester.two", Name: "Two Copies"})
	for _, d := range []string{"Local", "Gone"} {
		e.WriteMod(filepath.Join(e.Game, "Mods", d), testkit.Mod{PackageID: "tester.two", Name: "Two Copies", Workshop: "555"})
	}
	e.AddEnv(false)
	e.MustRun("scan")
	if err := os.RemoveAll(filepath.Join(e.Game, "Mods", "Gone")); err != nil {
		t.Fatal(err)
	}
	e.MustRun("scan")
	if out, code := e.Run("mod", "ws:555"); code != cmds.ExitAmbiguous || !strings.Contains(out, "matches 2 instances") {
		t.Fatalf("two live copies are the candidates: exit %d\n%s", code, out)
	}
}

// lineageRef is the first L#… word of a mod detail.
func lineageRef(t *testing.T, out string) string {
	t.Helper()
	for _, w := range strings.Fields(out) {
		if strings.HasPrefix(w, "L#") {
			return strings.Trim(w, ",;()[]")
		}
	}
	t.Fatalf("no lineage reference in:\n%s", out)
	return ""
}
