package app_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/source"
)

// TestRule09SaveRemovesOtherMonitorLinks: an Archo Monitor link in Mods/ that the list
// does not use (an older version, left by an older or another home, never in this home's
// ledger) goes on the next save when the list has a Monitor; until then Can it run warns
// (mods.monitor-other, with Save) instead of calling it an unconfirmed link (09 §3, VM
// 2026-12-14: the game ran the leftover 0.15.0 instead of the list's 0.16.0).
func TestRule09SaveRemovesOtherMonitorLinks(t *testing.T) {
	t.Parallel()
	e := loadoutEnv(t)
	scanNow(t, e)
	e.App.MonitorBundle = monitorBundle(t, e, "0.11.0")
	e.MustRun("monitor", "install")
	old := filepath.Join(e.Game, "Mods", "_Archo_monitor_ArchoMonitor-0.10.0")
	if err := source.CreateLink(old, monitorBundle(t, e, "0.10.0")); err != nil {
		t.Fatal(err)
	}

	var got []string
	for _, p := range problems(t, e).List {
		got = append(got, p.Code+" "+p.Claim)
		if p.Code == app.CodeLinkForeign && strings.Contains(p.Claim, "0.10.0") || p.Code == app.CodeModsDuplicate {
			t.Errorf("the old Monitor link is reported as %s: %s", p.Code, p.Claim)
		}
	}
	warned := false
	for _, g := range got {
		warned = warned || strings.HasPrefix(g, app.CodeMonitorOther+" Mods/_Archo_monitor_ArchoMonitor-0.10.0 ")
	}
	if !warned {
		t.Fatalf("no %s warning for the old link:\n%s", app.CodeMonitorOther, strings.Join(got, "\n"))
	}
	if out := e.MustRun("problems", "--code", app.CodeMonitorOther); !strings.Contains(out, "warning "+app.CodeMonitorOther) || !strings.Contains(out, "archo save") {
		t.Fatalf("problems --code:\n%s", out)
	}

	if out := e.MustRun("save"); !strings.Contains(out, "- _Archo_monitor_ArchoMonitor-0.10.0") {
		t.Fatalf("the save kept the old Monitor link:\n%s", out)
	}
	if _, err := os.Lstat(old); err == nil {
		t.Fatal("the old Monitor link is still in Mods/")
	}
	if !source.IsLink(filepath.Join(e.Game, "Mods", monitorLink)) {
		t.Fatal("the list's Monitor is not linked")
	}
	for _, p := range problems(t, e).List {
		if p.Code == app.CodeMonitorOther {
			t.Fatalf("still warned after the save: %s", p.Claim)
		}
	}

	// A list without a Monitor leaves another home's Monitor link alone: the game does not
	// load a Mod the list does not enable.
	other := filepath.Join(e.Game, "Mods", "_Archo_monitor_ArchoMonitor-0.12.0")
	if err := source.CreateLink(other, monitorBundle(t, e, "0.12.0")); err != nil {
		t.Fatal(err)
	}
	e.MustRun("disable", "pkg:"+app.MonitorPackage)
	e.MustRun("save")
	if !source.IsLink(other) {
		t.Fatal("a list without a Monitor removed another home's Monitor link")
	}
}

// TestRule09SaveRemovesEnvLinkedMonitor: a _Archo_env_ link to an older Archo Monitor, made
// when a list used the copy in another game's Mods/, is one the list does not use as well:
// Can it run warns and the next save removes it (09 §3, pre-release run of 2026-12-23: the
// game ran that 0.16.0 instead of the list's 0.19.0). The list's own Monitor stays when it
// is the one behind such a link, and other Mods' links stay as they are.
func TestRule09SaveRemovesEnvLinkedMonitor(t *testing.T) {
	t.Parallel()
	e := loadoutEnv(t)
	mods := filepath.Join(e.Game, "Mods")
	old, other := filepath.Join(mods, "_Archo_env_oldmonitor"), filepath.Join(mods, "_Archo_env_othermod")
	if err := source.CreateLink(old, monitorBundle(t, e, "0.10.0")); err != nil {
		t.Fatal(err)
	}
	e.WriteFile(filepath.Join(e.Root, "OtherGame", "Mods", "Plain", "About", "About.xml"), `<ModMetaData><name>Plain</name><packageId>tester.plain</packageId></ModMetaData>`)
	if err := source.CreateLink(other, filepath.Join(e.Root, "OtherGame", "Mods", "Plain")); err != nil {
		t.Fatal(err)
	}
	scanNow(t, e)
	e.App.MonitorBundle = monitorBundle(t, e, "0.11.0")
	e.MustRun("monitor", "install")

	if out := e.MustRun("problems", "--code", app.CodeMonitorOther); !strings.Contains(out, "_Archo_env_oldmonitor") {
		t.Fatalf("no warning for the old Monitor:\n%s", out)
	}
	if out := e.MustRun("save"); !strings.Contains(out, "- _Archo_env_oldmonitor") {
		t.Fatalf("the save kept the old Monitor's link:\n%s", out)
	}
	if source.IsLink(old) || !source.IsLink(other) || !source.IsLink(filepath.Join(mods, monitorLink)) {
		t.Fatalf("links after the save: old %v, another Mod's %v, the list's Monitor %v", source.IsLink(old), source.IsLink(other), source.IsLink(filepath.Join(mods, monitorLink)))
	}

	// The list's own Monitor, seen through such a link, stays.
	mine := filepath.Join(mods, "_Archo_env_mymonitor")
	if err := source.CreateLink(mine, monitorBundle(t, e, "0.12.0")); err != nil {
		t.Fatal(err)
	}
	e.MustRun("disable", "pkg:"+app.MonitorPackage)
	scanNow(t, e)
	ix, err := e.App.Index()
	if err != nil {
		t.Fatal(err)
	}
	for _, m := range ix.Mods {
		if m.Rel == filepath.Base(mine) {
			e.MustRun("enable", ix.Ref(m.ID))
		}
	}
	if !strings.Contains(e.MustRun("status"), "ArchoMonitor 0.12.0 in the plan") {
		t.Fatalf("the list does not use the linked Monitor:\n%s", e.MustRun("status"))
	}
	e.MustRun("save")
	if !source.IsLink(mine) {
		t.Fatal("the save removed the link of the list's own Monitor")
	}
}

// TestRule09SaveLeavesSameMonitorOfAnotherHome: two homes on one game, each with the same
// Monitor version, make the same link name to their own copies. A save leaves the other
// home's link when its target holds the same files, the link check calls it healthy, and
// an uninstall leaves it; before, the two homes took the link from each other on every save
// (VM 2026-12-14).
func TestRule09SaveLeavesSameMonitorOfAnotherHome(t *testing.T) {
	t.Parallel()
	e := loadoutEnv(t)
	scanNow(t, e)
	e.App.MonitorBundle = monitorBundle(t, e, "0.11.0")
	e.MustRun("monitor", "install")
	e.MustRun("save")
	link := filepath.Join(e.Game, "Mods", monitorLink)
	ownTarget, err := source.RealPath(link)
	if err != nil {
		t.Fatal(err)
	}
	// The other home's save took the link to its own copy.
	theirs := filepath.Join(e.Root, "OtherHome", "Local", "monitor", "ArchoMonitor-0.11.0")
	copyAsExplorer(t, ownTarget, theirs)
	if err := source.RemoveLink(link); err != nil {
		t.Fatal(err)
	}
	if err := source.CreateLink(link, theirs); err != nil {
		t.Fatal(err)
	}

	if out := e.MustRun("save", "--dry-run"); strings.Contains(out, monitorLink) {
		t.Fatalf("the save would replace the other home's link:\n%s", out)
	}
	e.MustRun("disable", "pkg:tester.a")
	e.MustRun("save")
	if got, _ := source.RealPath(link); !strings.EqualFold(got, mustReal(t, theirs)) {
		t.Fatalf("the save took the link back: %s", got)
	}
	if out := e.MustRun("links", "check", "--all"); strings.Contains(out, monitorLink) && strings.Contains(out, "target differs") {
		t.Fatalf("links check calls the other home's link foreign:\n%s", out)
	}
	p, err := e.App.PlanUninstall(app.UninstallOptions{})
	if err != nil {
		t.Fatal(err)
	}
	for _, it := range p.Step(app.UnLinks).Items {
		if filepath.Base(it.Path) == monitorLink && it.Do != app.DoLeave {
			t.Fatalf("uninstall would %s the other home's link", it.Do)
		}
	}

	// A copy with other files under the name is no other home's same Monitor: replaced.
	e.WriteFile(filepath.Join(theirs, "1.6", "Assemblies", "Extra.dll"), "MZ other")
	e.MustRun("enable", "pkg:tester.a")
	if out := e.MustRun("save"); !strings.Contains(out, "+ "+monitorLink) {
		t.Fatalf("a different copy under the name stayed:\n%s", out)
	}
}
