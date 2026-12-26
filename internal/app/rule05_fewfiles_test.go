package app_test

import (
	"crypto/sha256"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/testkit"
)

// fewFilesHome is a scanned home of n enabled Mods, each with a DLL and a file of defs Defs of its own,
// and no cached check data: the next check is a first check.
func fewFilesHome(t *testing.T, n, defs int) *testkit.Env {
	t.Helper()
	e := testkit.New(t)
	base, err := os.ReadFile(filepath.Join(testkit.DotnetBin(), "sec", "SecBenign.dll"))
	if err != nil {
		t.Fatal(err)
	}
	active := []string{"ludeon.rimworld"}
	for i := range n {
		pkg := fmt.Sprintf("tester.f%04d", i)
		var xml strings.Builder
		for d := range defs {
			fmt.Fprintf(&xml, "<ThingDef><defName>F%04d_%d</defName><description>%x</description></ThingDef>", i, d, sha256.Sum256([]byte(fmt.Sprint(i, d))))
		}
		e.AddWorkshop(fmt.Sprint(3400000+i), testkit.Mod{PackageID: pkg, Name: pkg, Files: map[string]string{
			"Assemblies/F.dll": string(base) + fmt.Sprint(i),
			"Defs/F.xml":       "<Defs>" + xml.String() + "</Defs>"}})
		active = append(active, pkg)
	}
	e.WriteModsConfig("1.6.4633 rev1261", active...)
	e.AddEnv(false)
	e.MustRun("scan")
	if err := os.RemoveAll(filepath.Join(e.Home, "cache")); err != nil {
		t.Fatal(err)
	}
	e.Open()
	return e
}

// cacheFiles counts the files of each folder under the home's cache.
func cacheFiles(e *testkit.Env) (n int, by map[string]int) {
	by = map[string]int{}
	root := filepath.Join(e.Home, "cache")
	filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			rel, _ := filepath.Rel(root, p)
			by[strings.Split(filepath.ToSlash(rel), "/")[0]]++
			n++
		}
		return nil
	})
	return n, by
}

// TestRule05FirstCheckWritesFewFiles: what a first check keeps is in a few files, however many
// Mods the list has, and so is what a scan keeps (05 §5.7 "Storage"). One file per Mod and DLL,
// each written as *.tmp and renamed, is how ransomware looks to an antivirus. The next check
// uses them: it reads no Mod's code again.
func TestRule05FirstCheckWritesFewFiles(t *testing.T) {
	const most = 12
	checkWait(t, time.Minute)
	e := fewFilesHome(t, 40, 1)
	var reads atomic.Int64
	readHook(t, func(string) { reads.Add(1) })
	for _, what := range []string{"first", "repeat"} {
		e.Open()
		before := reads.Load()
		if _, err := e.App.Analyze(nil); err != nil {
			t.Fatal(err)
		}
		if n, by := cacheFiles(e); n > most {
			t.Errorf("%d cache files after the %s check of 40 Mods, want at most %d: %v", n, what, most, by)
		}
		if n := reads.Load() - before; (n > 0) != (what == "first") {
			t.Errorf("%s check: %d files read by the security scan", what, n)
		}
	}
	if _, left, err := e.App.SecurityScanLibrary(0); err != nil || left != 0 {
		t.Fatal(left, err)
	}
	if n, by := cacheFiles(e); n > most {
		t.Errorf("%d cache files after a scan of 40 Mods, want at most %d: %v", n, most, by)
	}
}

// TestFirstCheckScale logs files and times of a first and a repeat check of a large list.
func TestFirstCheckScale(t *testing.T) {
	if os.Getenv("RIMARCHO_SCALE_TESTS") == "" {
		t.Skip("set RIMARCHO_SCALE_TESTS=1")
	}
	checkWait(t, 5*time.Minute)
	e := fewFilesHome(t, 600, 200)
	for _, what := range []string{"first", "repeat", "repeat"} {
		e.Open()
		var m0, m1 runtime.MemStats
		runtime.ReadMemStats(&m0)
		t0 := time.Now()
		if _, err := e.App.Analyze(nil); err != nil {
			t.Fatal(err)
		}
		took := time.Since(t0)
		runtime.ReadMemStats(&m1)
		n, by := cacheFiles(e)
		t.Logf("%s check: %v, %d MB allocated, %d cache files %v", what, took.Round(time.Millisecond), (m1.TotalAlloc-m0.TotalAlloc)>>20, n, by)
	}
	t0 := time.Now()
	_, left, err := e.App.SecurityScanLibrary(app.SecurityScanBudget)
	t.Logf("library scan of stored reports: %v, left %d, %v", time.Since(t0).Round(time.Millisecond), left, err)
	n, _ := cacheFiles(e)
	t.Logf("%d cache files", n)
}
