package cmds_test

import (
	"fmt"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/cmds"
	"github.com/ToumanLin/RimArcho/internal/testkit"
)

func rule13w3aEnv(t *testing.T) *testkit.Env {
	t.Helper()
	e := testkit.New(t)
	populate(e)
	e.MustRun("env", "add", "main", "--detected")
	e.MustRun("scan")
	return e
}

// 13 §2: pkg:<packageId> matches the packageId ignoring case.
func TestRule13PkgRefIgnoresCase(t *testing.T) {
	t.Parallel()
	e := rule13w3aEnv(t)
	want, wantCode := e.Run("mod", "pkg:tester.alpha")
	if got, code := e.Run("mod", "pkg:TESTER.Alpha"); code != wantCode || strings.ReplaceAll(got, "pkg:TESTER.Alpha", "pkg:tester.alpha") != want {
		t.Fatalf("exit %d\n%s\nwant %d\n%s", code, got, wantCode, want)
	}
}

// 13 §2: ws:<id> matches every copy of that Workshop item (here a Steam and a SteamCMD
// copy), so a command that needs one lists both as candidates.
func TestRule13WorkshopRefMatchesEveryCopy(t *testing.T) {
	t.Parallel()
	e := testkit.New(t)
	m := testkit.Sample("tester.twice", "Twice")
	e.AddWorkshop("7200", m)
	e.WriteMod(filepath.Join(e.SteamCMD, "7200"), m)
	e.AddEnv(true)
	e.MustRun("scan")
	out, code := e.Run("mod", "ws:7200")
	if code != cmds.ExitAmbiguous || strings.Count(out, "Twice") < 2 {
		t.Fatalf("exit %d\n%s", code, out)
	}
}

// 13 §3.1: a list shows at most 30 items; the overflow line gives the count of the rest and
// the command that shows them.
func TestRule13ListShowsAtMost30Items(t *testing.T) {
	t.Parallel()
	e := testkit.New(t)
	for i := 0; i < 60; i++ {
		e.WriteMod(filepath.Join(e.Game, "Mods", fmt.Sprintf("M%02d", i)), testkit.Mod{PackageID: fmt.Sprintf("tester.m%02d", i), Name: fmt.Sprintf("Many %02d", i)})
	}
	e.WriteModsConfig("1.6.4633", "ludeon.rimworld")
	e.AddEnv(false)
	e.MustRun("scan")
	out := e.MustRun("find", "many")
	if n := strings.Count(out, "Many "); n != 30 || !strings.Contains(out, "… 30 more (") {
		t.Fatalf("%d items\n%s", n, out)
	}
}

// 13 §3.2: the default problems list is a summary (no evidence lines once more than three
// problems show); --detail expands each problem's evidence.
func TestRule13ProblemsDetailExpandsEvidence(t *testing.T) {
	t.Parallel()
	e := problemsFixture(t)
	sum := e.MustRun("problems", "--all")
	if strings.Contains(sum, "evidence: ") {
		t.Fatalf("the summary shows evidence (fixture has too few problems?):\n%s", sum)
	}
	if det := e.MustRun("problems", "--all", "--detail"); !strings.Contains(det, "evidence: ") {
		t.Fatalf("--detail shows no evidence:\n%s", det)
	}
}

// 13 §2: --cluster takes a log cluster as log:E1 or as the bare E1, and both print the
// same cluster.
func TestRule13LogClusterBareOrPrefixed(t *testing.T) {
	t.Parallel()
	e := testkit.New(t)
	e.HarmonyLogFixture()
	full, code := e.Run("log", "--cluster", "log:E1")
	if code != cmds.ExitOK {
		t.Fatalf("log:E1: exit %d\n%s", code, full)
	}
	bare, code := e.Run("log", "--cluster", "E1")
	if code != cmds.ExitOK || bare != full {
		t.Fatalf("E1: exit %d\n%s\nwant\n%s", code, bare, full)
	}
}
