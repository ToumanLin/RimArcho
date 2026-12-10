package app_test

import (
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// 19 §6 "Installation": the folder's version is About.xml modVersion, allowing only
// [0-9A-Za-z.+-]; a bundle with another modVersion is not installed.
func TestRule19MonitorVersionCharacters(t *testing.T) {
	t.Parallel()
	e := loadoutEnv(t)
	scanNow(t, e)
	e.App.MonitorBundle = monitorBundle(t, e, "1.0 beta")
	out, _ := e.Run("monitor", "install")
	if !strings.Contains(out, "bundled: none found") {
		t.Errorf("monitor install with modVersion %q:\n%s", "1.0 beta", out)
	}
	if ents, _ := os.ReadDir(monitorDir(e)); len(ents) != 0 {
		t.Errorf("installed %d folders: %v", len(ents), ents)
	}
}

// 19 §6 "Commands": `archo monitor install --dry-run` only lists what would happen: nothing
// is copied and no source is registered.
func TestRule19MonitorInstallDryRun(t *testing.T) {
	t.Parallel()
	e := loadoutEnv(t)
	scanNow(t, e)
	e.App.MonitorBundle = monitorBundle(t, e, "0.9.0")
	out := e.MustRun("monitor", "install", "--dry-run")
	if ents, _ := os.ReadDir(monitorDir(e)); len(ents) != 0 {
		t.Errorf("a dry run installed %v:\n%s", ents, out)
	}
	if srcs := e.MustRun("folder", "list"); strings.Contains(srcs, "src:monitor") {
		t.Errorf("a dry run registered src:monitor:\n%s", srcs)
	}
}

// 19 §1, §9: Monitor's texts are Keyed translations in English, Simplified and Traditional
// Chinese, Japanese, Russian and Korean (the game's folder names), each language folder with
// every key English has, and every key the code asks for exists in English.
func TestRule19MonitorKeyedLanguages(t *testing.T) {
	t.Parallel()
	root := filepath.Join("..", "..", "monitor")
	keyRe := regexp.MustCompile(`<(ArchoMonitor_\w+)>`)
	keys := func(lang, file string) map[string]bool {
		b, err := os.ReadFile(filepath.Join(root, "Languages", lang, "Keyed", file))
		if err != nil {
			t.Fatal(err)
		}
		out := map[string]bool{}
		for _, m := range keyRe.FindAllStringSubmatch(string(b), -1) {
			out[m[1]] = true
		}
		return out
	}
	var langs []string
	dirs, err := os.ReadDir(filepath.Join(root, "Languages"))
	if err != nil {
		t.Fatal(err)
	}
	for _, d := range dirs {
		if d.IsDir() && d.Name() != "English" {
			langs = append(langs, d.Name())
		}
	}
	for _, want := range []string{"ChineseSimplified", "ChineseTraditional", "Japanese", "Russian", "Korean"} {
		if !slices.Contains(langs, want) {
			t.Errorf("Monitor has no %s texts", want)
		}
	}
	english := map[string]bool{}
	for _, file := range []string{"ErrorWindow.xml", "Settings.xml"} {
		en := keys("English", file)
		for k := range en {
			english[k] = true
		}
		for _, lang := range langs {
			got := keys(lang, file)
			for k := range en {
				if !got[k] {
					t.Errorf("%s/Keyed/%s lacks %s", lang, file, k)
				}
			}
		}
	}
	srcs, err := filepath.Glob(filepath.Join(root, "src", "*.cs"))
	if err != nil || len(srcs) == 0 {
		t.Fatal("no Monitor sources", err)
	}
	used := regexp.MustCompile(`"(ArchoMonitor_\w+)"`)
	for _, f := range srcs {
		b, _ := os.ReadFile(f)
		for _, m := range used.FindAllStringSubmatch(string(b), -1) {
			if strings.HasSuffix(m[1], "_") { // a prefix the code completes (Kind_<type>): English has some
				found := false
				for k := range english {
					found = found || strings.HasPrefix(k, m[1])
				}
				if !found {
					t.Errorf("%s asks for keys %s…, which English does not have", filepath.Base(f), m[1])
				}
				continue
			}
			if !english[m[1]] {
				t.Errorf("%s asks for %s, which English does not have", filepath.Base(f), m[1])
			}
		}
	}
}

// 19 §6 step 3: the Monitor directory is registered as a source only when it and the data
// directory or any source root do not contain one another.
func TestRule19MonitorDirMustNotOverlapSources(t *testing.T) {
	t.Parallel()
	e := loadoutEnv(t)
	scanNow(t, e)
	e.App.MonitorBundle = monitorBundle(t, e, "0.9.0")
	inside := filepath.Join(e.Game, "Mods", "monitors")
	if err := os.MkdirAll(inside, 0o755); err != nil {
		t.Fatal(err)
	}
	e.MustRun("config", "set", "monitor.dir", inside)
	out, _ := e.Run("monitor", "install")
	if !strings.Contains(out, "overlaps") || strings.Contains(out, "registered src:monitor") {
		t.Errorf("monitor.dir inside the game's Mods/:\n%s", out)
	}
}
