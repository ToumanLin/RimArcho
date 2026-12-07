package app_test

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/finding"
	"github.com/ToumanLin/RimArcho/internal/testkit"
)

// 10 §2 step 1: sorting findings (order.*, official.order, official.core-missing) do not
// block a build, since the build sorts the list and adds Core; version.unsupported is a
// warning naming the Mod and its declared versions, not a blocker. (Today only
// official.core-missing is an error; order findings are warnings, which never block.)
func TestRule10BuildPastSortingAndVersionFindings(t *testing.T) {
	t.Parallel()
	e := setup(t, true)
	e.AddWorkshop("2009463077", testkit.Mod{PackageID: "brrainz.harmony", Name: "Harmony", Files: map[string]string{"Assemblies/0Harmony.dll": "MZ"}})
	a := testkit.Sample("tester.a", "A")
	a.Deps = []string{"brrainz.harmony"}
	a.LoadAfter = []string{"brrainz.harmony"}
	e.AddWorkshop("1001", a)
	old := testkit.Sample("tester.old", "Old Timer")
	old.Supported = []string{"1.4", "1.5"}
	e.WriteMod(filepath.Join(e.Game, "Mods", "OldTimer"), old)
	// no Core, and A before the Harmony it loads after
	e.WriteModsConfig("1.6.4633 rev1261", "tester.a", "brrainz.harmony", "tester.old")
	scanNow(t, e)
	ps, err := e.App.Problems(false, nil)
	if err != nil {
		t.Fatal(err)
	}
	var order, core, version bool
	for _, p := range ps.List {
		switch {
		case strings.HasPrefix(p.Code, "order."):
			order = true
		case p.Code == app.CodeCoreMissing && p.Severity == finding.Error:
			core = true
		case p.Code == "version.unsupported":
			version = true
		}
	}
	if !order || !core || !version {
		t.Fatalf("fixture findings: order %v, core missing %v, version.unsupported %v", order, core, version)
	}
	r, err := e.App.BuildPack("sorted", true)
	if err != nil {
		t.Fatal(err)
	}
	if len(r.Blockers) != 0 {
		t.Fatalf("sorting findings blocked the build: %v", r.Blockers)
	}
	if !slices.ContainsFunc(r.Mismatch, func(s string) bool {
		return strings.Contains(s, "Old Timer") && strings.Contains(s, "1.4") && strings.Contains(s, "1.5")
	}) {
		t.Fatalf("version warning: %v", r.Mismatch)
	}
	if r.Pack == nil || len(r.Pack.Entries) == 0 || r.Pack.Entries[0].PackageID != "ludeon.rimworld" {
		t.Fatalf("the build's list does not start with Core: %+v", r.Pack)
	}
}

// 10 §2 step 4: a Mod folder that cannot be read refuses the build and is listed by name.
func TestRule10BuildRefusesUnreadableMod(t *testing.T) {
	t.Parallel()
	a := readyPackEnv(t)
	st, err := a.Loadout()
	if err != nil {
		t.Fatal(err)
	}
	var dir string
	for _, m := range st.Ix.Mods {
		if m.Name == "Versions" {
			dir = st.Ix.ModDir(m)
		}
	}
	if dir == "" {
		t.Fatal("no Versions Mod")
	}
	if err := os.Rename(dir, dir+"-away"); err != nil {
		t.Fatal(err)
	}
	_, err = a.BuildPack("unreadable", false)
	if err == nil || !strings.Contains(err.Error(), "cannot be read") || !strings.Contains(err.Error(), "Versions") {
		t.Fatalf("an unreadable Mod folder: %v", err)
	}
	if _, err := os.Stat(filepath.Join(a.PacksDir(), "unreadable")); err == nil {
		t.Fatal("a refused build left a pack")
	}
}

// 10 §2 "New revision": --update refuses while a game runs, before anything is copied.
func TestRule10UpdateRefusedWhileGameRuns(t *testing.T) {
	t.Parallel()
	a := readyPackEnv(t)
	if _, err := a.BuildPack("running", false); err != nil {
		t.Fatal(err)
	}
	a.GameProbe = func(string) *app.GameRun { return &app.GameRun{PID: 7} }
	copied := false
	_, err := a.BuildPackWith("running", app.BuildOptions{Update: true, Progress: func(p app.BuildProgress) {
		if p.Step == app.StepCopy {
			copied = true
		}
	}})
	var running *app.GameRunningError
	if !errors.As(err, &running) {
		t.Fatalf("update while a game runs: %v", err)
	}
	if copied {
		t.Fatal("the update copied Mods before refusing")
	}
}

// 10 §2 "New revision": a failure between moving the old mods/ and pack.json aside and the
// new ones in puts the old ones back.
func TestRule10UpdateFailureRestoresOld(t *testing.T) {
	t.Parallel()
	a := readyPackEnv(t)
	if _, err := a.BuildPack("restore", false); err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(a.PacksDir(), "restore")
	before, err := os.ReadFile(filepath.Join(dir, "pack.json"))
	if err != nil {
		t.Fatal(err)
	}
	mods, _ := os.ReadDir(filepath.Join(dir, "mods"))
	// The new pack.json cannot move in. The planted file stops the 3 s wait for a held file
	// (the target exists); the undo removes it with the new mods/.
	target := filepath.Join(dir, "pack.json")
	a.RenameFunc = func(from, to string) error {
		if to == target && strings.HasSuffix(filepath.Dir(from), app.TmpSuffix) {
			os.WriteFile(to, []byte("planted"), 0o644)
			return &os.LinkError{Op: "rename", Old: from, New: to, Err: fs.ErrInvalid}
		}
		return os.Rename(from, to)
	}
	if _, err := a.BuildPackWith("restore", app.BuildOptions{Update: true}); err == nil {
		t.Fatal("the failed update reported success")
	}
	after, err := os.ReadFile(filepath.Join(dir, "pack.json"))
	if err != nil || string(after) != string(before) {
		t.Fatalf("pack.json after the failed update: %v\n%s", err, after)
	}
	back, _ := os.ReadDir(filepath.Join(dir, "mods"))
	if len(back) != len(mods) || len(back) == 0 {
		t.Fatalf("mods/ after the failed update: %d entries, had %d", len(back), len(mods))
	}
	if _, err := os.Stat(dir + ".archo-old"); err == nil {
		t.Fatal("the aside folder stayed")
	}
}
