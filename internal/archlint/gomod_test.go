package archlint

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
)

// forbiddenModules are rejected by 17 §1: cgo SQLite, Bubbles, ORMs and Web frameworks
// (no frontend framework or build tool either: the GUI is plain HTML / CSS / JS, 16 §8).
var forbiddenModules = map[string]string{
	"github.com/mattn/go-sqlite3":          "cgo SQLite; RimArcho uses pure Go modernc.org/sqlite with CGO_ENABLED=0",
	"github.com/charmbracelet/bubbles":     "the TUI uses Bubble Tea and Lip Gloss without Bubbles",
	"gorm.io/gorm":                         "no ORM; store writes SQL against schema.sql",
	"github.com/jinzhu/gorm":               "no ORM; store writes SQL against schema.sql",
	"entgo.io/ent":                         "no ORM; store writes SQL against schema.sql",
	"github.com/uptrace/bun":               "no ORM; store writes SQL against schema.sql",
	"xorm.io/xorm":                         "no ORM; store writes SQL against schema.sql",
	"github.com/go-xorm/xorm":              "no ORM; store writes SQL against schema.sql",
	"github.com/volatiletech/sqlboiler/v4": "no ORM; store writes SQL against schema.sql",
	"github.com/gin-gonic/gin":             "no Web framework; the GUI has no server (16 §8)",
	"github.com/labstack/echo/v4":          "no Web framework; the GUI has no server (16 §8)",
	"github.com/gofiber/fiber/v2":          "no Web framework; the GUI has no server (16 §8)",
}

// pinned is the version go.mod must name for each module (17 §7.1). Bumping one is
// deliberate: verify the upgrade (the why says what can break), then change it here in
// the same commit.
var pinned = map[string]struct{ version, why string }{
	"go":                                     {"1.27.2", "toolchain; CI (go-version-file) and preflight use it; Windows monotonic clock includes sleep in this runtime (machine.Slept)"},
	"github.com/charmbracelet/bubbletea":     {"v1.3.10", "TUI; its cellbuf breaks with x/ansi v0.11.9; no Bubbles"},
	"github.com/charmbracelet/lipgloss":      {"v1.1.1-0.20250404203927-76690c660834", "pseudo-version raised by Wails through minimal version selection"},
	"github.com/wailsapp/wails/v3":           {"v3.2.0", "a new minor every one or two weeks, whatever it changes; gui/winmem_windows.go, gui/winnet_windows.go and gui/winfocus_windows.go read Wails private fields by name (minimized memory target, response-body buffers, Tab at the page's end): a layout change makes them silent no-ops, so re-measure the memory with and without them and press Tab past the last control"},
	"modernc.org/sqlite":                     {"v1.60.1", "pure Go SQLite, CGO_ENABLED=0; WAL shared by archo.exe, RimArcho.exe and children"},
	"github.com/antchfx/xpath":               {"v1.3.9", "XPath engine of the patch simulation over internal/xdoc"},
	"github.com/antchfx/xmlquery":            {"v1.5.2", "used only by spikes/xpathcompat"},
	"github.com/saferwall/pe":                {"v1.6.5", "returns raw coded indexes (decode tag bits yourself); heaps map into the file, copy before Close; Harmony enums are int32"},
	"github.com/modelcontextprotocol/go-sdk": {"v1.8.0", "tool argument structs need direct fields; embedded structs are not flattened (14 §3)"},
	"github.com/zeebo/xxh3":                  {"v1.1.0", "xxh3-128 content hashes stored in the database"},
	"github.com/klauspost/compress":          {"v1.20.3", "zstd for .archopack, compressed saves and 1.7 menu backgrounds"},
	"github.com/woozymasta/bcn":              {"v0.7.0", "BC1 / BC3 / BC7 texture decoding for menu backgrounds"},
	"github.com/mattn/go-runewidth":          {"v0.0.31", "keep EastAsianWidth off: Windows Terminal draws – … · as 1 cell"},
	"github.com/ebitengine/purego":           {"v0.11.3", "cgo-free calls into GTK / WebKitGTK: loaded into rimarcho (sidebuttons_linux.go, webkit_linux.go), or opened by the LoversLab login window (accounts/browser_linux.go); ONNX Runtime's C API on all systems (imgtext/ort.go)"},
	"github.com/charmbracelet/x/ansi":        {"v0.11.4", "raised by Wails; v0.11.9 is incompatible with bubbletea v1.3.10 cellbuf"},
	"github.com/clipperhouse/displaywidth":   {"v0.11.0", "compiles with uax29 v2.7.0"},
	"github.com/clipperhouse/uax29/v2":       {"v2.7.0", "see displaywidth"},
	"github.com/godbus/dbus/v5":              {"v5.2.2", "pure Go D-Bus for the Secret Service keyring on Linux (secret/secret_linux.go) and the desktop color scheme (surface/gui/webkit_linux.go); raised by Wails"},
}

// goModVersions reads the go directive and every require line of go.mod.
func goModVersions(gomod string) map[string]string {
	out := map[string]string{}
	block := false
	for _, line := range strings.Split(gomod, "\n") {
		line = strings.TrimSpace(strings.SplitN(line, "//", 2)[0])
		switch {
		case line == "":
		case strings.HasPrefix(line, "go "):
			out["go"] = strings.TrimSpace(line[3:])
		case line == "require (":
			block = true
		case block && line == ")":
			block = false
		case block, strings.HasPrefix(line, "require "):
			f := strings.Fields(strings.TrimPrefix(line, "require "))
			if len(f) >= 2 {
				out[f[0]] = f[1]
			}
		}
	}
	return out
}

func goModProblems(gomod string) []string {
	var out []string
	mods := goModVersions(gomod)
	for m, why := range forbiddenModules {
		if _, ok := mods[m]; ok {
			out = append(out, fmt.Sprintf("17 §1: go.mod requires %s: %s", m, why))
		}
	}
	for m, p := range pinned {
		v, ok := mods[m]
		switch {
		case !ok:
			out = append(out, fmt.Sprintf("17 §7.1: go.mod no longer requires %s; remove it from pinned in internal/archlint/gomod_test.go", m))
		case v != p.version:
			out = append(out, fmt.Sprintf("17 §7.1: go.mod has %s %s but pinned says %s (%s); verify the upgrade, then update pinned in the same commit", m, v, p.version, p.why))
		}
	}
	sort.Strings(out)
	return out
}

func TestArchGoMod(t *testing.T) {
	t.Parallel()
	root, _ := repoRoot(t)
	gomod, err := os.ReadFile(filepath.Join(root, "go.mod"))
	if err != nil {
		t.Fatal(err)
	}
	report(t, goModProblems(string(gomod)))
}

func TestArchGoModDetection(t *testing.T) {
	t.Parallel()
	mod := "module x\n\n"
	req := "require (\n"
	for m, p := range pinned {
		if m == "go" {
			mod += "go " + p.version + "\n\n"
			continue
		}
		req += "\t" + m + " " + p.version + " // indirect\n"
	}
	good := mod + req
	expect(t, "pins match", goModProblems(good+")\n"), 0)
	bumped := strings.Replace(good, "bubbletea "+pinned["github.com/charmbracelet/bubbletea"].version, "bubbletea v9.9.9", 1)
	expect(t, "forbidden and bumped", goModProblems(bumped+"\tgithub.com/mattn/go-sqlite3 v1.14.0\n)\nrequire github.com/charmbracelet/bubbles v0.1.0\n"), 3)
	dropped := strings.Replace(good, "\tgithub.com/zeebo/xxh3 "+pinned["github.com/zeebo/xxh3"].version+" // indirect\n", "", 1)
	expect(t, "dropped", goModProblems(dropped+")\n"), 1)
}
