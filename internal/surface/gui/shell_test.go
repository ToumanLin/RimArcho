//go:build windows || cgo

package gui

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/cmds"
	"github.com/ToumanLin/RimArcho/internal/testkit"
	"github.com/ToumanLin/RimArcho/internal/view"
)

// The sidebar's badge is the board's needs count, and every page has its breadcrumb (G11).
func shellAndHome(t *testing.T, _ *testkit.Env, api *API) {
	b := api.Board()
	sh := api.Shell()
	if sh.Envs != 1 || sh.Env != "main  1.6" {
		t.Fatalf("shell %+v", sh)
	}
	items := sh.Nav[0].Items
	if items[1].ID != "needs" || items[1].Badge != b.Needs || b.Needs == 0 {
		t.Fatalf("badge %d, board %d", items[1].Badge, b.Needs)
	}
	for _, id := range []string{"home", "needs", "plan", "packs", "env", "library", "changes", "log", "settings"} {
		if len(sh.Crumbs[id]) == 0 {
			t.Errorf("no breadcrumb for %s", id)
		}
	}
	h := api.Home()
	if len(h.Rows) != 1 || h.Rows[0].Kind != view.RowPlan || h.Rows[0].Env != sh.Env {
		t.Fatalf("home %+v", h)
	}
}

// G15 in part: the guide finds the fixture's game, adds it as an environment and scans it.
func TestGuide(t *testing.T) {
	view.SetLang("en")
	e := testkit.New(t)
	events := make(chan map[string]any, 16)
	added := make(chan *EnvironmentResult, 1)
	api := NewAPI(e.App, func(name string, data any) {
		if name == "environment" {
			added <- data.(*EnvironmentResult)
		}
		if name != "guide" {
			return
		}
		b, _ := json.Marshal(data)
		var m map[string]any
		json.Unmarshal(b, &m)
		events <- m
	})
	t.Cleanup(api.Close)
	api.ScanRunner = func(env string) (string, error) {
		e.App.EnvName = env // the child gets it as --env
		out, code := cmds.Execute(e.App, []string{"scan"})
		if code != cmds.ExitOK {
			t.Errorf("scan: %s", out)
		}
		return out, nil
	}
	if sh := api.Shell(); sh.Envs != 0 {
		t.Fatalf("envs %d", sh.Envs)
	}
	found := api.GuideFind()
	if len(found) != 1 || found[0].Name != "1.6" {
		t.Fatalf("found %+v", found)
	}
	if !api.GuideAdd(1, found) {
		t.Fatal("add did not start")
	}
	var result *EnvironmentResult
	select {
	case result = <-added:
	case <-time.After(30 * time.Second):
		t.Fatal("no add result")
	}
	names := result.Names
	if result.Error != "" || strings.Join(names, ",") != "1.6" {
		t.Fatalf("added %+v", result)
	}
	current, _ := e.App.Env()
	if scan, _, err := e.App.LastScan(current.ID); err != nil || scan != nil {
		t.Fatalf("GuideAdd scanned before GuideScan: %+v %v", scan, err)
	}
	if !api.GuideScan(names) {
		t.Fatal("scan did not start")
	}
	var last map[string]any
	var texts []string
	timeout := time.After(30 * time.Second)
	for last == nil || last["done"] != true {
		select {
		case last = <-events:
			if s, ok := last["text"].(string); ok {
				texts = append(texts, s)
			}
		case <-timeout:
			t.Fatal("no end of the scan")
		}
	}
	// reading, then checking the files (the analysis' own lines), then the count
	checking := slices.ContainsFunc(texts, func(s string) bool { return strings.HasPrefix(s, "Checking the files of 1.6") })
	if last["ok"] != true || len(texts) < 3 || !strings.HasPrefix(texts[0], "Reading mods of 1.6") || !checking ||
		!strings.Contains(texts[len(texts)-1], " found") || strings.HasPrefix(texts[len(texts)-1], "1.6") { // the row names the game already
		t.Fatalf("end %v, texts %q", last, texts)
	}
	if b := api.Board(); b.Never || b.EnvName != "1.6" {
		t.Fatalf("board after the guide: never %v env %s", b.Never, b.EnvName)
	}
	if _, err := api.PackImport(e.Root); err == nil {
		t.Fatal("a folder was imported as a pack")
	}
}

// Plans in the window (16 §2.1, §2.5): each plan is a sidebar entry with its breadcrumb;
// opening one switches the board; new, import-as-plan, rename and delete go through view.
func TestPlansInWindow(t *testing.T) {
	t.Parallel()
	e, api, _ := fixture(t)
	b := api.Board()
	enabled := len(b.Cols[view.Active])
	d, err := api.NewPlan("Empty", "")
	if err != nil {
		t.Fatal(err)
	}
	sh := api.Shell()
	if len(sh.Plans) != 2 || sh.Plan == nil || sh.Plan.Name != "Empty" || d.Page != sh.Plan.Page {
		t.Fatalf("shell plans %+v, done %+v", sh.Plans, d)
	}
	if got := sh.Crumbs[d.Page]; len(got) != 3 || got[2].Label != "Empty" || got[1].ID != "plan" {
		t.Fatalf("crumbs %+v", got)
	}
	if len(api.Board().Cols[view.Active]) != 0 {
		t.Fatal("the board still shows the old plan")
	}
	if h := api.Home(); len(h.Rows) != 2 {
		t.Fatalf("home rows %+v", h.Rows)
	}
	def := sh.Plans[0]
	if _, err := api.UsePlan(def.ID); err != nil {
		t.Fatal(err)
	}
	// the switch's needs refresh holds the launch lock, and a busy board has no columns; wait
	// for the columns only, at most 30 s (settle also waits for the entry check, which on linux-gui never
	// went idle in 20 minutes, 2026-12-11)
	n := 0
	for end := time.Now().Add(30 * time.Second); time.Now().Before(end); time.Sleep(10 * time.Millisecond) {
		if n = len(api.Board().Cols[view.Active]); n == enabled {
			break
		}
	}
	if n != enabled {
		t.Fatalf("back on default: %d enabled, want %d", n, enabled)
	}
	// The import being previewed becomes a plan of its own.
	if _, err := api.ImportPreview("text", "tester.b\nludeon.rimworld"); err != nil {
		t.Fatal(err)
	}
	d, err = api.ImportAsPlan("Pasted")
	if err != nil || !strings.HasPrefix(d.Text, "New list Pasted · 2 mods") {
		t.Fatalf("import as plan %+v %v", d, err)
	}
	settle(api) // the import's needs refresh holds the launch lock; a busy board has no columns
	if b := api.Board(); names(b.Cols[view.Active]) != "Beta,Core" {
		t.Fatalf("imported list %s (error %q)", names(b.Cols[view.Active]), b.Error)
	}
	if _, err := api.RenamePlan(def.ID, "pasted"); err == nil {
		t.Fatal("renamed onto a taken name")
	}
	if _, err := api.RenamePlan(def.ID, "Main"); err != nil {
		t.Fatal(err)
	}
	if w, err := api.RemovePlanWarn(def.ID); err != nil || w == "" {
		t.Fatalf("warn %q %v", w, err)
	}
	if _, err := api.RemovePlan(def.ID); err != nil {
		t.Fatal(err)
	}
	if sh := api.Shell(); len(sh.Plans) != 2 || sh.Nav[1].Items[0].Kids[1].Label != "Empty" {
		t.Fatalf("after delete %+v", sh.Plans)
	}
	// The palette goes to the other plans.
	var plans []string
	for _, p := range api.Palette("", "", nil) {
		if p.Kind == view.PalPlan {
			plans = append(plans, p.Name)
		}
	}
	if strings.Join(plans, ",") != "List Empty" {
		t.Fatalf("palette plans %v", plans)
	}
	_ = e
}

// A game added after the shared folders were read is scanned alone: the guide counts its
// Data/ and Mods/ (03 §2 item 8).
func TestScanLineGameOnly(t *testing.T) {
	view.SetLang("en")
	out := "scan:3  env:1.5  1s  [game only]\n  sources:\n    src:official  1 mod\n    src:local     2 mods (1 about-disabled)\n  instances: 900 live, 0 tombstones\n"
	if got := scanLine(out); got != "3 mods in its Data and Mods" {
		t.Fatalf("game only: %q", got)
	}
	if got := scanLine(strings.Replace(out, "  [game only]", "", 1)); got != "900 mods found" {
		t.Fatalf("whole scan: %q", got)
	}
}

// Opening a list from the sidebar only shows it (07 §1.3, 16 §2.5): the current list — the
// one the launch page shows and launches — stays until the player makes another current
// or writes the open one to the game.
func TestOpenListKeepsCurrent(t *testing.T) {
	t.Parallel()
	e, api, _ := fixture(t)
	enabled := len(api.Board().Cols[view.Active])
	d, err := api.NewPlan("Empty", "")
	if err != nil {
		t.Fatal(err)
	}
	sh := api.Shell()
	def := sh.Plans[0]
	if !def.Current || def.Open || sh.Plan == nil || sh.Plan.Name != "Empty" || sh.Current == nil || sh.Current.ID != def.ID {
		t.Fatalf("a new list is open, not current: %+v", sh.Plans)
	}
	if kids := sh.Nav[1].Items[0].Kids; len(kids) != 3 || kids[0].ID != view.PagePlans || kids[1].ID != def.Page {
		t.Fatalf("All lists first, then the current list: %+v", kids)
	}
	if h := api.Home(); h.Featured < 0 || h.Rows[h.Featured].Name != def.Name {
		t.Fatalf("the launch page features the open list: %+v", h)
	}
	// Going to the current list and back opens without choosing.
	if _, err := api.OpenPlan(def.ID); err != nil {
		t.Fatal(err)
	}
	if n := len(api.Board().Cols[view.Active]); n != enabled {
		t.Fatalf("default shows %d enabled, want %d", n, enabled)
	}
	if _, err := api.OpenPlan(view.PlanOfPage(d.Page)); err != nil {
		t.Fatal(err)
	}
	if sh := api.Shell(); sh.Plan.Name != "Empty" || !sh.Plans[0].Current || sh.Plans[0].ID != def.ID {
		t.Fatalf("opening changed the current list: %+v", sh.Plans)
	}
	// Writing the open list to the game chooses it. First let the automatic check that the
	// Launch page started end: on a starved CI runner its analysis write overlapped this save
	// past busy_timeout (SQLITE_BUSY), which is not what this test is about.
	settle(api)
	before := e.ReadModsConfig()
	if o, err := api.Run(view.ListSave); err != nil || len(o.Refused) > 0 {
		t.Fatalf("save %+v %v", o, err)
	}
	if e.ReadModsConfig() == before {
		t.Fatal("nothing written")
	}
	if sh := api.Shell(); sh.Plans[0].Name != "Empty" || !sh.Plans[0].Current || !sh.Plans[0].Open || sh.Current != nil {
		t.Fatalf("the written list is not current: %+v", sh.Plans)
	}
}

// A scan's bar never goes back and moves through the scan's phases: listing the folders at
// 0, reading them up to 85 %, saving at 90 %; the rescan after Archo Monitor is installed
// fills the rest. The security read after a scan is not the scan's (readSecurity).
func TestScanMeter(t *testing.T) {
	var m scanMeter
	var got []float64
	for _, p := range []app.ScanProgress{{Listing: true}, {Total: 10}, {Done: 5, Total: 10}, {Done: 10, Total: 10}, {Saving: true, Done: 10, Total: 10},
		{Security: true, Total: 40}, {Listing: true}, {Total: 13}, {Done: 13, Total: 13}, {Saving: true, Done: 13, Total: 13}} {
		got = append(got, m.frac(p))
	}
	want := []float64{0, 0.05, 0.45, 0.85, 0.9, 0.9, 0.9, 0.9, 1, 1}
	for i := range want {
		if d := got[i] - want[i]; d > 1e-9 || d < -1e-9 {
			t.Fatalf("fractions %v, want %v", got, want)
		}
	}
}

// A list switch made outside the window (`archo plan use`, MCP) moves the window when its
// open list was the current one, however it became current; a list the player opened while
// another is current stays (07 §1.3, 16 §2.5). Can it run checks the open list.
func TestOpenListFollowsOutsideSwitch(t *testing.T) {
	t.Parallel()
	e, api, _ := fixture(t)
	d, err := api.NewPlan("r11", "")
	if err != nil {
		t.Fatal(err)
	}
	r11 := view.PlanOfPage(d.Page)
	def := api.Shell().Plans[0]
	if !def.Current || def.ID == r11 {
		t.Fatalf("default is current: %+v", api.Shell().Plans)
	}
	use := func(name string) {
		t.Helper()
		child, err := e.ChildApp()
		if err != nil {
			t.Fatal(err)
		}
		defer child.Store.Close()
		if out, code := cmds.Execute(child, []string{"plan", "use", name}); code != 0 {
			t.Fatalf("plan use %s: %s", name, out)
		}
	}
	checks := func(want int64, current bool) {
		t.Helper()
		sh := api.Shell()
		if n := api.Needs(); n.Plan != want || sh.Plan == nil || sh.Plan.ID != want || (sh.Current == nil) != current {
			t.Fatalf("Can it run checks %d, the window shows %+v (current %+v); want %d, current %v", n.Plan, sh.Plan, sh.Current, want, current)
		}
	}
	// Followed: the window shows the current list (opened from the sidebar or not).
	if _, err := api.OpenPlan(def.ID); err != nil {
		t.Fatal(err)
	}
	checks(def.ID, true)
	use("r11")
	checks(r11, true)
	// The player opens default while r11 is current: it stays open over a switch.
	if _, err := api.OpenPlan(def.ID); err != nil {
		t.Fatal(err)
	}
	checks(def.ID, false)
	use("r11")
	checks(def.ID, false)
	// Once the open list becomes current outside the window, the window follows from then on.
	use("default")
	checks(def.ID, true)
	use("r11")
	checks(r11, true)
}

// A pack the CLI or an agent builds or removes changes the stamp the window compares when it
// gets the focus, so the sidebar and Start read their packs again (G8; pre-release VM round
// 2026-12-23: a pack built in a terminal was missing until a restart).
func TestStampFollowsPacksFolder(t *testing.T) {
	t.Parallel()
	e, api, _ := fixture(t)
	dir := e.App.PacksDir()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	old := time.Now().Add(-time.Hour)
	if err := os.Chtimes(dir, old, old); err != nil {
		t.Fatal(err)
	}
	was := api.Stamp()
	if b := api.Board(); b.Stamp != was {
		t.Fatalf("the board's stamp %v differs from %q", b.Stamp, was)
	}
	if err := os.Mkdir(filepath.Join(dir, "from-cli"), 0o755); err != nil {
		t.Fatal(err)
	}
	if api.Stamp() == was {
		t.Fatal("a new pack folder left the stamp as it was")
	}
}

// 16 §2.1: the workspace's kept snapshot is not served once a pack was built or removed, so
// the sidebar lists the packs there are (a build of this window's changes no list).
func TestWorkspaceSidebarFollowsPacks(t *testing.T) {
	t.Parallel()
	e, s, events := fixture(t)
	s.needsClosed = true
	has := func(request uint64, name string) bool {
		t.Helper()
		if !s.Workspace(request) {
			t.Fatal("workspace rejected")
		}
		r := environmentResult(t, events, request)
		if r.Error != "" || r.Stale || r.Shell == nil {
			t.Fatalf("workspace: %+v", r)
		}
		for _, g := range r.Shell.Nav {
			for _, it := range g.Items {
				for _, k := range it.Kids {
					if k.ID == "pack:"+name {
						return true
					}
				}
			}
		}
		return false
	}
	if has(1, "side") || has(2, "side") {
		t.Fatal("a pack before it was built")
	}
	game, err := e.App.Env()
	if err != nil {
		t.Fatal(err)
	}
	e.WriteFile(filepath.Join(e.App.PacksDir(), "side", "pack.json"), `{"format":2,"name":"side","game":"`+game.GameVersion+`","env":"`+game.Name+`","entries":[{"packageId":"ludeon.rimworld","name":"Core","official":true}]}`)
	if !has(3, "side") {
		t.Fatal("the sidebar does not list the new pack")
	}
	if err := os.RemoveAll(filepath.Join(e.App.PacksDir(), "side")); err != nil {
		t.Fatal(err)
	}
	if has(4, "side") {
		t.Fatal("the sidebar still lists the removed pack")
	}
}
