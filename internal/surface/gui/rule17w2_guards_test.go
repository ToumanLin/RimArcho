//go:build windows || cgo

package gui

import (
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"runtime/debug"
	"strings"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/view"
)

// 17 §7.3 "GUI process": the main connection and every page reader's connection keep a
// 256 KiB SQLite page cache (cache_size -256); leaving the game log or Can it run drops the
// log links and live Monitor section the page held.
func TestRule17PageCacheSizeAndLeave(t *testing.T) {
	e, api, _ := fixture(t)
	r, err := e.App.ReadSession()
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	var size int
	if err := r.Store.DB.QueryRow("PRAGMA cache_size").Scan(&size); err != nil || size != -256 {
		t.Errorf("page reader cache_size %d (%v), want -256", size, err)
	}
	old := debug.SetMemoryLimit(-1)
	defer debug.SetMemoryLimit(old)
	tuneProcess(e.App)
	if err := e.App.Store.DB.QueryRow("PRAGMA cache_size").Scan(&size); err != nil || size != -256 {
		t.Errorf("main connection cache_size %d (%v), want -256", size, err)
	}
	for _, page := range []string{"log", "needs"} {
		api.mu.Lock()
		api.logLinks, api.monSent = map[string]view.LogLink{"x": {Cluster: "y"}}, &view.MonitorLog{}
		api.mu.Unlock()
		api.Leave(page)
		api.mu.Lock()
		if api.logLinks != nil || api.monSent != nil {
			t.Errorf("leaving %s kept the log page's state", page)
		}
		api.mu.Unlock()
	}
}

// rule17Import is a static import, a side-effect import or a dynamic import of a module.
var rule17Import = regexp.MustCompile(`(?m)(?:^\s*import\s[^;"']*?from\s*|^\s*import\s*|\bimport\(\s*)["']([^"']+)["']`)

// 17 §1: the window's frontend is plain HTML, CSS and JavaScript ES modules embedded with go:embed:
// no package manager, framework, build step or generated bindings. Every module
// imports only files next to it, besides Wails' own runtime.
func TestRule17FrontendNoBuildStep(t *testing.T) {
	filepath.WalkDir("assets", func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		name := d.Name()
		switch {
		case name == "package.json" || name == "node_modules" || name == "package-lock.json" || name == "bindings":
			t.Errorf("%s: the frontend has no package manager or generated bindings", p)
		case strings.HasSuffix(name, ".ts") || strings.HasSuffix(name, ".tsx") || strings.HasSuffix(name, ".jsx") || strings.HasSuffix(name, ".vue") || strings.HasSuffix(name, ".scss"):
			t.Errorf("%s needs a build step", p)
		case strings.HasSuffix(name, ".js"):
			b, err := os.ReadFile(p)
			if err != nil {
				return err
			}
			for _, m := range rule17Import.FindAllStringSubmatch(string(b), -1) {
				if spec := m[1]; !strings.HasPrefix(spec, "./") && !strings.HasPrefix(spec, "../") && spec != "/wails/runtime.js" {
					t.Errorf("%s imports %q: only files next to it and /wails/runtime.js", p, spec)
				}
			}
		}
		return nil
	})
	if _, err := os.Stat(filepath.Join("assets", "index.html")); err != nil {
		t.Error("assets/index.html is the embedded page")
	}
}

// 17 §7.3 "Page DOM cache": only warm pages (Can it run) keep their last drawing; every other
// page drops it when left and shows its skeleton on return.
func TestRule17OnlyWarmPagesKeepTheirDrawing(t *testing.T) {
	b, err := os.ReadFile(filepath.Join("assets", "js", "screens.js"))
	if err != nil {
		t.Fatal(err)
	}
	src := string(b)
	if !strings.Contains(src, `const WARM = new Set(["needs"]);`) {
		t.Error(`screens.js: the warm pages are no longer exactly ["needs"] (Can it run)`)
	}
	if !regexp.MustCompile(`if \(WARM\.has\(S\.screen\)\) pageCache\.set\([^\n]*\n\s*else pageCache\.delete\(S\.screen\);`).MatchString(src) {
		t.Error("screens.js: openScreen must keep a left page's drawing only for warm pages and drop the others'")
	}
}

// 17 §7.3 "GUI process": the window's Go soft memory limit starts at 256 MiB, and freed memory
// is returned to the OS once, a debounce interval after the last heavy work. The release sets
// the limit to twice the live heap, within 256 MiB and 2 GiB, so a large library's heap does
// not sit at the limit and collect without pause (18 §2 "Common operations").
func TestRule17WindowMemorySettings(t *testing.T) {
	old := debug.SetMemoryLimit(-1)
	defer debug.SetMemoryLimit(old)
	a, err := app.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	tuneProcess(a)
	if got := debug.SetMemoryLimit(-1); got != 256<<20 {
		t.Errorf("window memory limit %d, want 256 MiB", got)
	}
	for _, c := range []struct{ live, want int64 }{{0, 256 << 20}, {100 << 20, 256 << 20}, {240 << 20, 480 << 20}, {3 << 30, 2 << 30}} {
		if got := memoryLimitFor(uint64(c.live)); got != c.want {
			t.Errorf("live %d MiB: limit %d MiB, want %d", c.live>>20, got>>20, c.want>>20)
		}
	}
	// a collection that keeps more live than the cap allows for lifts it (watchLive)
	debug.SetMemoryLimit(256 << 20)
	held := make([]byte, 160<<20)
	runtime.GC()
	raiseLimit()
	if got := debug.SetMemoryLimit(-1); got < 320<<20 {
		t.Errorf("160 MiB live: limit %d MiB, want at least 320", got>>20)
	}
	runtime.KeepAlive(held)
	held = nil
	release()
	if got := debug.SetMemoryLimit(-1); got != 256<<20 {
		t.Errorf("limit after a release with little live %d MiB, want 256", got>>20)
	}
	r := &releaser{on: true}
	r.soon()
	first := r.timer
	r.soon()
	if r.timer != first || first == nil {
		t.Error("heavy work in a row started a second release instead of postponing the first")
	}
	first.Stop()
	off := &releaser{}
	off.soon()
	if off.timer != nil {
		t.Error("a releaser that is off (tests, development harness) scheduled a release")
	}
}
