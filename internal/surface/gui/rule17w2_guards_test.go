//go:build windows || cgo

package gui

import (
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"runtime/debug"
	"strings"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/app"
)

// rule17Import is a static import, a side-effect import or a dynamic import of a module.
var rule17Import = regexp.MustCompile(`(?m)(?:^\s*import\s[^;"']*?from\s*|^\s*import\s*|\bimport\(\s*)["']([^"']+)["']`)

// 17 §1: the window's frontend is plain HTML, CSS and JavaScript ES modules embedded with
// go:embed: no package manager, framework, build step or generated bindings. Every module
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

// 17 §7.3 "GUI process": the window's Go soft memory limit is 256 MiB, and freed memory is
// returned to the OS once, a debounce interval after the last heavy work.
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
