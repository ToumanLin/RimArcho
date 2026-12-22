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

// 19 §1, §9: Monitor's texts are in English, Simplified and Traditional Chinese, Japanese,
// Russian and Korean (the game's folder names) under monitor/Strings, each language folder
// with every key English has, and every key the code asks for exists in English. Monitor
// ships no Languages folder: it loads before Core, and the game takes a language's native
// name and translator credits from the first Mod with a folder for it (GitHub #83).
func TestRule19MonitorKeyedLanguages(t *testing.T) {
	t.Parallel()
	root := filepath.Join("..", "..", "monitor")
	if _, err := os.Stat(filepath.Join(root, "Languages")); err == nil {
		t.Error("monitor/Languages exists: Monitor's texts belong in monitor/Strings (GitHub #83)")
	}
	if b, err := os.ReadFile(filepath.Join(root, "build.ps1")); err != nil || strings.Contains(string(b), `"Languages"`) {
		t.Errorf("monitor/build.ps1 copies a Languages folder (err %v)", err)
	}
	keyRe := regexp.MustCompile(`<(ArchoMonitor_\w+)>`)
	keys := func(lang, file string) map[string]bool {
		b, err := os.ReadFile(filepath.Join(root, "Strings", lang, file))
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
	dirs, err := os.ReadDir(filepath.Join(root, "Strings"))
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
					t.Errorf("Strings/%s/%s lacks %s", lang, file, k)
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

// 19 §6, GitHub #83: an update of the Monitor leaves no Languages folder from an older
// Monitor in the folder the plan loads: a new version gets a fresh folder, and a replaced
// pre-release folder is assembled anew rather than copied over.
func TestRule19MonitorUpdateDropsLanguages(t *testing.T) {
	t.Parallel()
	e := loadoutEnv(t)
	scanNow(t, e)
	old := func(version string) {
		dir := monitorBundle(t, e, version)
		e.WriteFile(filepath.Join(dir, "Languages", "ChineseSimplified", "Keyed", "Settings.xml"), "<LanguageData/>\n")
		e.App.MonitorBundle = dir
	}
	fresh := func(version string) {
		dir := monitorBundle(t, e, version)
		if err := os.RemoveAll(filepath.Join(dir, "Languages")); err != nil {
			t.Fatal(err)
		}
		e.WriteFile(filepath.Join(dir, "Strings", "ChineseSimplified", "Settings.xml"), "<LanguageData/>\n")
		e.App.MonitorBundle = dir
	}
	noLanguages := func(version string) {
		t.Helper()
		target := filepath.Join(monitorDir(e), "ArchoMonitor-"+version)
		if _, err := os.Stat(filepath.Join(target, "Strings")); err != nil {
			t.Fatalf("%s has no Strings: %v", target, err)
		}
		if _, err := os.Stat(filepath.Join(target, "Languages")); err == nil {
			t.Fatalf("%s still has the old Languages folder", target)
		}
	}
	old("0.9.0-dev")
	e.MustRun("monitor", "install")
	fresh("0.9.0-dev")
	if out := e.MustRun("monitor", "install"); !strings.Contains(out, "0.9.0-dev") {
		t.Fatalf("replace:\n%s", out)
	}
	noLanguages("0.9.0-dev")

	old("0.9.1")
	e.MustRun("monitor", "install")
	fresh("0.10.0")
	e.MustRun("monitor", "install")
	noLanguages("0.10.0")
	e.MustRun("save")
	if _, err := os.Stat(filepath.Join(e.Game, "Mods", "_Archo_monitor_ArchoMonitor-0.10.0", "Languages")); err == nil {
		t.Fatal("the game's Mods folder links a Monitor with a Languages folder")
	}
}

// 19 §6: monitor/VERSION, which names the build, is a version (an emptied file once built a
// Monitor without one).
func TestRule19MonitorVersionFile(t *testing.T) {
	t.Parallel()
	b, err := os.ReadFile("../../monitor/VERSION")
	if err != nil {
		t.Fatal(err)
	}
	if v := strings.TrimSpace(string(b)); !regexp.MustCompile(`^\d+\.\d+\.\d+$`).MatchString(v) {
		t.Fatalf("monitor/VERSION is %q", v)
	}
}
