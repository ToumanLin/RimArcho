//go:build windows || cgo

package gui

import (
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/testkit/hide"
	"github.com/ToumanLin/RimArcho/internal/view"
)

// 16 §11 P4: a command settings does not allow is refused without running: removing the Game
// Config or making a list through ApplySetting changes nothing.
func TestRule1610DisallowedSettingCommandNotRun(t *testing.T) {
	e, api, _ := fixture(t)
	before := e.MustRun("plan", "list")
	for _, argv := range [][]string{{"plan", "new", "zzz"}, {"env", "remove", "1.6", "--yes"}} {
		if out, err := api.ApplySetting(argv, ""); err == nil {
			t.Fatalf("%q was run: %v", argv, out)
		}
	}
	if after := e.MustRun("plan", "list"); after != before {
		t.Fatalf("a refused command changed the lists:\n%s\n->\n%s", before, after)
	}
}

// 16 §11 G19: every format of a list's export page is exactly what `archo loadout export
// --format` writes for that list.
func TestRule1610ExportFormatsMatchCLI(t *testing.T) {
	e, api, _ := fixture(t)
	st, err := e.App.Loadout()
	if err != nil {
		t.Fatal(err)
	}
	page, err := api.PlanExport(st.Plan.ID, "", false)
	if err != nil || len(page.Formats) < 2 {
		t.Fatalf("export page %+v %v", page, err)
	}
	for _, f := range page.Formats {
		got, err := view.ExportPlanText(e.App, st.Plan.ID, f.ID, false)
		if err != nil {
			t.Fatalf("%s: %v", f.ID, err)
		}
		if want := e.MustRun("loadout", "export", "--format", f.ID); strings.TrimRight(got, "\n") != strings.TrimRight(want, "\n") {
			t.Errorf("%s: the page's export differs from the CLI's:\n%s\n---\n%s", f.ID, got, want)
		}
	}
}

// 16 §11 G18: nothing on All lists writes the game's ModsConfig.xml: reading the page,
// changing a list's allowed versions and resetting them, exporting a list.
func TestRule1610AllListsLeaveModsConfig(t *testing.T) {
	e, api, _ := fixture(t)
	e.MustRun("plan", "new", "other", "--from", "current")
	e.MustRun("disable", "pkg:tester.a") // the list now differs from the game's file
	before := e.ReadModsConfig()
	m, err := api.PlanManage(0)
	if err != nil || len(m.Rows) < 2 {
		t.Fatalf("All lists %+v %v", m, err)
	}
	for _, r := range m.Rows {
		if _, err := api.PlanManage(r.ID); err != nil {
			t.Fatal(err)
		}
		if _, err := api.PlanVersionsSet(r.ID, []string{"1.5"}); err != nil {
			t.Fatal(err)
		}
		if _, err := api.PlanVersionsSet(r.ID, nil); err != nil {
			t.Fatal(err)
		}
		if _, err := api.PlanExportSave(r.ID, "archo", filepath.Join(t.TempDir(), "x.archo"), false, false); err != nil {
			t.Fatal(err)
		}
	}
	if after := e.ReadModsConfig(); !reflect.DeepEqual(after, before) {
		t.Fatalf("All lists wrote ModsConfig.xml: %v -> %v", before, after)
	}
}

// 16 §10 (Archo's idle stops off screen): testdata/rule16_10w2-guards.mjs, run on its own so it
// needs no entry in frontendNodeSuites.
func TestRule1610FrontendGuards(t *testing.T) {
	t.Parallel()
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node is needed for the frontend behavior tests")
	}
	if out, err := hide.Cmd(exec.Command(node, "--experimental-vm-modules", "--test", "--test-timeout=20000", "testdata/rule16_10w2-guards.mjs")).CombinedOutput(); err != nil {
		t.Fatalf("rule16_10w2-guards.mjs: %v\n%s", err, out)
	}
}
