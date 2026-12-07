package app_test

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/testkit"
)

// 05 §5.7: the security layer of a check reads one report per enabled Mod and compares
// DLLs only for a Mod that meets a rule. On 2026-11-28 a 425-Mod list among 1,312 installed
// took minutes to open the window: every enabled Mod's DLLs were compared against every
// installed Mod's before its level was looked at (18.9 s per check on 1,300 synthetic Mods).
// The level index then spares reading the reports of Mods that meet no rule. Not parallel:
// the counters are the package's.
func TestSecurityFindingsBounded(t *testing.T) {
	installed, enabled := 200, 80
	if os.Getenv("RIMARCHO_SCALE_TESTS") != "" {
		installed, enabled = 1300, 450
	}
	e := testkit.New(t)
	base, err := os.ReadFile(filepath.Join(testkit.DotnetBin(), "sec", "SecCopybase.dll"))
	if err != nil {
		t.Fatal(err)
	}
	active := []string{"ludeon.rimworld"}
	for i := 0; i < installed; i++ {
		pkg := fmt.Sprintf("tester.m%04d", i)
		// distinct SHA-256 and the same method names: every pair is a near copy
		dll := string(base) + fmt.Sprintf("%08d", i)
		e.AddWorkshop(fmt.Sprint(3000000+i), testkit.Mod{PackageID: pkg, Name: pkg, Files: map[string]string{"Assemblies/M.dll": dll}})
		if i < enabled {
			active = append(active, pkg)
		}
	}
	e.WriteModsConfig("1.6.4633 rev1261", active...)
	e.AddEnv(false)
	e.MustRun("scan")
	if _, left, err := e.App.SecurityScanLibrary(10 * time.Minute); err != nil || left != 0 {
		t.Fatal(left, err)
	}
	check := func(what string, flagged int, maxReads int64) time.Duration {
		e.Open() // a new process: nothing remembered
		st, err := e.App.Loadout()
		if err != nil {
			t.Fatal(err)
		}
		r0, c0 := app.SecurityCounts()
		t0 := time.Now()
		fs := e.App.SecurityFindings(st)
		took := time.Since(t0)
		r1, c1 := app.SecurityCounts()
		reads, compares := r1-r0, c1-c0
		t.Logf("%s: %d findings, %d files read, %d DLL pairs, %v", what, len(fs), reads, compares, took)
		if reads > maxReads {
			t.Errorf("%s: %d report files read, want at most %d", what, reads, maxReads)
		}
		if max := int64(flagged * installed); compares > max {
			t.Errorf("%s: %d DLL pairs compared, want at most %d", what, compares, max)
		}
		return took
	}
	with := check("reports", 0, 1) // the level index only
	// reports from before the index: the next scan indexes them without reading the Mods
	matches, _ := filepath.Glob(filepath.Join(e.Home, "cache", "security", "levels-v*.json"))
	if len(matches) != 1 || os.Remove(matches[0]) != nil {
		t.Fatalf("level index %v", matches)
	}
	check("no index", 0, int64(enabled+2))
	if n, _, err := e.App.SecurityScanLibrary(time.Minute); err != nil || n != 0 {
		t.Fatal(n, err)
	}
	check("indexed again", 0, 1)
	// one enabled Mod's update adds a download-and-start: its copy is compared, once
	bad, err := os.ReadFile(filepath.Join(testkit.DotnetBin(), "sec", "SecCopyextra.dll"))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(e.Workshop, "3000001", "Assemblies", "M.dll"), bad, 0o644); err != nil {
		t.Fatal(err)
	}
	e.MustRun("scan")
	if _, _, err := e.App.SecurityScanLibrary(10 * time.Minute); err != nil {
		t.Fatal(err)
	}
	// the index, the flagged report and its previous one, every installed report and DLL
	check("one flagged", 1, int64(3+2*installed))
	if err := os.RemoveAll(filepath.Join(e.Home, "cache", "security")); err != nil {
		t.Fatal(err)
	}
	without := check("no reports", 0, int64(enabled+2)) // the index, then each Mod and Core
	t.Logf("with reports %v, without %v", with, without)
}

// 05 §5.7: a check waits for the security scan at most SecurityCheckWait after its analysis;
// the Mods not read by then are read by the next check. On 2026-11-28 a first check after an
// update read 425 Mods on a cold disk for 2 min 55 s after the analysis (33 s before 1.1.7).
func TestSecurityScanDoesNotHoldTheCheck(t *testing.T) {
	e := testkit.New(t)
	base, err := os.ReadFile(filepath.Join(testkit.DotnetBin(), "sec", "SecBenign.dll"))
	if err != nil {
		t.Fatal(err)
	}
	const n = 12
	active := []string{"ludeon.rimworld"}
	for i := 0; i < n; i++ {
		pkg := fmt.Sprintf("tester.s%02d", i)
		e.AddWorkshop(fmt.Sprint(3100000+i), testkit.Mod{PackageID: pkg, Name: pkg, Files: map[string]string{"Assemblies/S.dll": string(base) + fmt.Sprint(i)}})
		active = append(active, pkg)
	}
	e.WriteModsConfig("1.6.4633 rev1261", active...)
	e.AddEnv(false)
	e.MustRun("scan")
	// the scan read them; the update's new reports version has none
	if err := os.RemoveAll(filepath.Join(e.Home, "cache", "security")); err != nil {
		t.Fatal(err)
	}
	undo := app.SlowSecurityScan(2*time.Second, 100*time.Millisecond) // reading all: 6 s with 4 workers
	var lines []string
	t0 := time.Now()
	_, err = e.App.Analyze(func(s string) { lines = append(lines, s) })
	took := time.Since(t0)
	undo()
	if err != nil {
		t.Fatal(err)
	}
	if took >= 6*time.Second { // the analysis alone takes 2-3 s under the race detector
		t.Fatalf("the check took %v: it waited for the security scan", took)
	}
	unread := func() int {
		st, err := e.App.Loadout()
		if err != nil {
			t.Fatal(err)
		}
		k := 0
		for _, en := range st.List {
			if m := st.Ix.ByID[en.Instance]; m != nil && m.PackageID != "ludeon.rimworld" && e.App.SecurityReport(m) == nil {
				k++
			}
		}
		return k
	}
	if k := unread(); k == 0 || !strings.Contains(strings.Join(lines, "\n"), "not read yet") {
		t.Fatalf("%d unread after a cut-short scan; progress:\n%s", k, strings.Join(lines, "\n"))
	}
	if _, err := e.App.Analyze(nil); err != nil {
		t.Fatal(err)
	}
	e.Open()
	if k := unread(); k != 0 {
		t.Fatalf("%d still unread after the next check", k)
	}
}

// TestCheckSecurityScanSkipsOfficial: a check after a new reports version reads the list's
// Mods, not Core and the DLCs, whose files nothing counts (SecurityCoverage). On a cold hard
// disk their thousands of files took the whole wait of a 6-Mod list (#34).
func TestCheckSecurityScanSkipsOfficial(t *testing.T) {
	e := testkit.New(t)
	for i := 0; i < 20; i++ { // a Core with more files than the template's
		e.WriteFile(filepath.Join(e.Game, "Data", "Core", "Defs", fmt.Sprintf("Extra%02d.xml", i)),
			fmt.Sprintf("<Defs><ThingDef><defName>Extra%02d</defName></ThingDef></Defs>", i))
	}
	e.AddWorkshop("3300000", testkit.Mod{PackageID: "tester.one", Name: "One", Files: map[string]string{
		"Defs/One.xml": "<Defs><ThingDef><defName>One</defName></ThingDef></Defs>"}})
	e.WriteModsConfig("1.6.4633 rev1261", "ludeon.rimworld", "tester.one")
	e.AddEnv(false)
	e.MustRun("scan")
	// the update's new reports version has none
	if err := os.RemoveAll(filepath.Join(e.Home, "cache", "security")); err != nil {
		t.Fatal(err)
	}
	game, err := filepath.EvalSymlinks(e.Game) // the scan reads the long form of a short temp path
	if err != nil {
		t.Fatal(err)
	}
	core := filepath.Join(game, "Data") + string(filepath.Separator)
	var mu sync.Mutex
	var official []string
	readHook(t, func(p string) {
		if strings.HasPrefix(p, core) {
			mu.Lock()
			official = append(official, p)
			mu.Unlock()
			time.Sleep(time.Second) // a cold hard disk
		}
	})
	checkWait(t, 5*time.Second)
	if _, err := e.App.Analyze(nil); err != nil {
		t.Fatal(err)
	}
	mu.Lock()
	defer mu.Unlock()
	if len(official) > 0 {
		t.Fatalf("the check's security scan read %d files of official content, first %s", len(official), official[0])
	}
	if e.App.SecurityReport(modByPkg(t, e, "tester.one")) == nil {
		t.Fatal("the list's Mod was not read")
	}
}
