//go:build windows || cgo

package gui

import (
	"bytes"
	"image/png"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/ToumanLin/RimArcho/internal/testkit"
	"github.com/ToumanLin/RimArcho/internal/testkit/hide"
	"github.com/ToumanLin/RimArcho/internal/view"
)

// rule168W2JS returns every module under assets/js by file name.
func rule168W2JS(t *testing.T) map[string]string {
	t.Helper()
	out := map[string]string{}
	err := filepath.WalkDir("assets", func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(p, ".js") {
			return err
		}
		b, err := os.ReadFile(p)
		out[filepath.ToSlash(p)] = string(b)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

// 16 §8.2: the frontend is plain HTML, CSS and ES modules embedded with go:embed: no
// framework, no npm dependency, no build step. Every import is a file of its own
// (./x.js) or Wails' runtime, and no package manifest or bundler output sits in assets.
func TestRule168PlainFrontend(t *testing.T) {
	src, err := os.ReadFile("gui.go")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(src), "//go:embed assets") {
		t.Fatal("gui.go does not embed assets")
	}
	for _, f := range []string{"package.json", "package-lock.json", "node_modules", "dist", "tsconfig.json", "vite.config.js"} {
		if _, err := os.Stat(filepath.Join("assets", f)); err == nil {
			t.Errorf("assets/%s: the frontend has no npm dependency or build step", f)
		}
	}
	imp := regexp.MustCompile(`(?m)^\s*(?:import|export)\s[^;'"]*?from\s*["']([^"']+)["']|^\s*import\s*["']([^"']+)["']|\bimport\(\s*["']([^"']+)["']`)
	for name, js := range rule168W2JS(t) {
		for _, m := range imp.FindAllStringSubmatch(js, -1) {
			spec := m[1] + m[2] + m[3]
			if spec != "/wails/runtime.js" && !regexp.MustCompile(`^\./[\w.-]+\.js$`).MatchString(spec) {
				t.Errorf("%s imports %q: only the page's own modules (./x.js) and /wails/runtime.js", name, spec)
			}
		}
	}
	html, err := os.ReadFile("assets/index.html")
	if err != nil {
		t.Fatal(err)
	}
	for _, m := range regexp.MustCompile(`<script[^>]*\bsrc="([^"]+)"`).FindAllStringSubmatch(string(html), -1) {
		if strings.Contains(m[1], "//") {
			t.Errorf("index.html loads a script from %q", m[1])
		}
	}
}

// 16 §8.2 "Language switch": the slow-check and SteamCMD corner cards keep the language they
// came in: their modules have no relang/relabel and main.js's relang does not redraw them.
func TestRule168CornerCardsKeepLanguage(t *testing.T) {
	js := rule168W2JS(t)
	for _, f := range []string{"assets/js/slowcheck.js", "assets/js/steamhint.js"} {
		if regexp.MustCompile(`export\s+(async\s+)?function\s+(relang|relabel)\b`).MatchString(js[f]) {
			t.Errorf("%s redraws its card on a language switch", f)
		}
	}
	main := js["assets/js/main.js"]
	at := strings.Index(main, "async function relang()")
	if at < 0 {
		t.Fatal("main.js has no relang")
	}
	end := strings.Index(main[at:], "\n}\n")
	body := main[at : at+end]
	for _, fn := range []string{"slowCheck", "steamSignIn", "steamPrompt", "steamHint"} {
		if strings.Contains(body, fn) {
			t.Errorf("main.js relang redraws a corner card (%s)", fn)
		}
	}
}

// 16 §8.4: a Game Config that was never scanned says so on the board (neverScanned) and the
// window's start then scans on its own (main.js boot: cmd("rescan")); once scanned it does not.
func TestRule168StartupScanWhenNeverScanned(t *testing.T) {
	e := testkit.New(t)
	e.WriteMod(filepath.Join(e.Game, "Mods", "B"), testkit.Sample("tester.b", "Beta"))
	e.WriteModsConfig("1.6.4633 rev1261", "ludeon.rimworld")
	e.AddEnv(false)
	board := func() bool {
		api := NewAPI(e.App, func(string, any) {})
		api.analyzeSettle = time.Hour
		defer api.Close()
		return api.Board().Never
	}
	if !board() {
		t.Fatal("a never-scanned Game Config is not marked neverScanned")
	}
	e.MustRun("scan")
	if board() {
		t.Fatal("a scanned Game Config is still marked neverScanned")
	}
	main, err := os.ReadFile("assets/js/main.js")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(main), `if (S.board && S.board.neverScanned) cmd("rescan");`) {
		t.Fatal("the window's start no longer scans a never-scanned Game Config")
	}
}

// 16 §8.9: Feedback asks the relay for replies at most once a minute; entering the page again
// within the minute shows the recorded replies (the last check time stays).
func TestRule168FeedbackRepliesOnceAMinute(t *testing.T) {
	_, api, _ := fixture(t)
	t.Setenv("RIMARCHO_FEEDBACK_RELAY", "")
	api.FeedbackCheck()
	first := api.feedbackAt
	if first.IsZero() {
		t.Fatal("the first entry did not check")
	}
	api.FeedbackCheck()
	if !api.feedbackAt.Equal(first) {
		t.Fatal("a second entry within the minute checked the relay again")
	}
	api.feedbackAt = time.Now().Add(-61 * time.Second)
	api.FeedbackCheck()
	if time.Since(api.feedbackAt) > 10*time.Second {
		t.Fatal("an entry a minute later did not check again")
	}
}

// 16 §8.9: the Saves index runs one at a time: while a run is on, starting another does
// nothing (startSavesIndex).
func TestRule168SavesIndexOneAtATime(t *testing.T) {
	e, api, events := fixture(t)
	lists, news := savesDrain(events)
	spec := testkit.SaveSpec{Mods: []string{"ludeon.rimworld", "tester.a"}, World: "Ennawrin", Seed: "hollow", Faction: "New Arrivals", Ticks: 90000, ModTime: e.Now().Add(-time.Hour)}
	e.WriteSave("Landing.rws", spec)
	api.saves.mu.Lock()
	api.saves.stop = func() {} // a run is on
	api.saves.mu.Unlock()
	api.SavesRead(1, "")
	select {
	case <-lists:
	case <-time.After(30 * time.Second):
		t.Fatal("no saves listing")
	}
	api.saves.mu.Lock()
	list, visit := api.saves.list, api.saves.visit
	api.saves.mu.Unlock()
	api.startSavesIndex(list, "", visit)
	for _, task := range api.tasks.List() {
		if task.Kind == view.TaskSaves {
			t.Fatalf("a second saves index started while one runs: %+v", task)
		}
	}
	api.saves.mu.Lock()
	api.saves.stop = nil
	api.saves.mu.Unlock()
	_ = news
}

// 16 §8.6: an exe without icon group 3 (a development build, this test binary) gets the
// window icon drawn once, at the system's large-icon size (SM_CXICON).
func TestRule168WindowIconWithoutResource(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("the icon resource is Windows'")
	}
	b := windowIcon()
	img, err := png.Decode(bytes.NewReader(b))
	if err != nil {
		t.Fatalf("no PNG fallback: %v", err)
	}
	want, _, _ := getMetrics.Call(smCxIcon)
	if want < 16 || want > 256 {
		want = 32
	}
	if img.Bounds().Dx() != int(want) {
		t.Fatalf("icon %d px, want SM_CXICON %d", img.Bounds().Dx(), want)
	}
}

// 16 §11 A16: every list row carries an id from its record, its prefix naming the list and the
// record part URI-encoded (editor-<column>-<Mod>, library-row-, task-row-, pack-row-,
// pack-mod-row-, texture-row-, rule-row-, search-row-, log-row-, setting-row-).
// rule16_8w2-guards.mjs checks an editor row's id as drawn.
func TestRule168RowIDsFromRecords(t *testing.T) {
	all := ""
	for _, js := range rule168W2JS(t) {
		all += js
	}
	for _, p := range []string{"library-row-", "task-row-", "pack-row-", "pack-mod-row-", "texture-row-", "rule-row-", "search-row-", "log-row-", "setting-row-"} {
		if !regexp.MustCompile(`"` + regexp.QuoteMeta(p) + `"\s*\+\s*encodeURIComponent\(`).MatchString(all) {
			t.Errorf("no row id %q + encodeURIComponent(record)", p)
		}
	}
	if !strings.Contains(all, "`editor-${k}-${encodeURIComponent(key(it))}`") {
		t.Error("editor rows lost their editor-<column>-<Mod> id")
	}
}

// 16 §8.2 (page reads, list switching, preview action state) and §8.3 (external text never
// as HTML): testdata/rule16_8w2-guards.mjs, run on its own so it needs no entry in
// frontendNodeSuites.
func TestRule168FrontendGuards(t *testing.T) {
	t.Parallel()
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node is needed for the frontend behavior tests")
	}
	if out, err := hide.Cmd(exec.Command(node, "--experimental-vm-modules", "--test", "--test-timeout=20000", "testdata/rule16_8w2-guards.mjs")).CombinedOutput(); err != nil {
		t.Fatalf("rule16_8w2-guards.mjs: %v\n%s", err, out)
	}
}
