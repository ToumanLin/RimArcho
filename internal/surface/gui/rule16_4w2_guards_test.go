//go:build windows || cgo

package gui

import (
	"io/fs"
	"os/exec"
	"regexp"
	"strings"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/testkit/hide"
)

// The JS guards of 16 §4–6 and §7 (testdata/rule16_*w*.mjs, each case's comment states its
// rule): the Workshop vote, details, full details, images, Can it run, dialogs, key caps,
// accents, the colour picker, page entry and Archo's pause. They run in one node process
// (no per-file isolation), so they add one node start to the package, not six.
func TestRule164FrontendGuards(t *testing.T) {
	t.Parallel()
	rule164W2Node(t, "testdata/rule16_4w2.mjs", "testdata/rule16_7w2.mjs", "testdata/rule16_4w3a.mjs",
		"testdata/rule16_4w3b.mjs", "testdata/rule16_4w3c.mjs", "testdata/rule16_7w3.mjs",
		"testdata/rule16_47w3f-guards.mjs")
}

// 16 §7 row marks (testdata/rule16_7-rowmarks.mjs, each case states its rule): the kind of
// problem as the mark's shape, the severity as its class, one slot for several problems (one
// mark per kind, worst first, info left out beside problems, at most three then +N), and the
// Mod library's state marks.
func TestRule167RowMarks(t *testing.T) {
	t.Parallel()
	rule164W2Node(t, "testdata/rule16_7-rowmarks.mjs")
}

func rule164W2Node(t *testing.T, suites ...string) {
	t.Helper()
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node is needed for the frontend behavior tests")
	}
	args := append([]string{"--experimental-vm-modules", "--test", "--experimental-test-isolation=none"}, suites...)
	if out, err := hide.Cmd(exec.Command(node, args...)).CombinedOutput(); err != nil {
		t.Fatalf("%v: %v\n%s", suites, err, out)
	}
}

// 16 §4.1: details changing Mods dim the old ones only after 0.2 s ([data-stale] fades in
// after a 200ms delay) and swap to the next Mod after 0.25 s at most (REVEAL_MS caps the wait).
func TestRule164W2DetailSwapTimes(t *testing.T) {
	t.Parallel()
	found := false
	for _, r := range rule167Rules(rule167Style(t)) {
		if r.media == "" && r.sel == "[data-stale]" {
			found = true
			if !regexp.MustCompile(`transition: opacity [^;]*\b200ms\b`).MatchString(r.body) || !strings.Contains(r.body, "opacity: .45") {
				t.Errorf("[data-stale] must dim after a 200ms delay: %s", r.body)
			}
		}
	}
	if !found {
		t.Fatal("style.css has no [data-stale] rule")
	}
	b, err := fs.ReadFile(assets, "assets/js/detail.js")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(b), "const REVEAL_MS = 250;") || !strings.Contains(string(b), "setTimeout(done, REVEAL_MS)") {
		t.Error("detail.js: the swap must wait 0.25 s at most (REVEAL_MS = 250, settle's timer)")
	}
}

// 16 §7.1 "Touch": Archo's hit area (.archo-hit) is only her head's outline: it carries no
// text, tooltip or icon.
func TestRule167W2HitAreaIsBare(t *testing.T) {
	t.Parallel()
	b, err := fs.ReadFile(assets, "assets/js/archopat.js")
	if err != nil {
		t.Fatal(err)
	}
	if m := regexp.MustCompile(`\bhit\.(title|textContent|innerHTML|innerText|append|appendChild|prepend|setAttribute)\b`).FindString(string(b)); m != "" {
		t.Errorf("archopat.js: the hit area gets %s; it must carry no text, tooltip or icon", m)
	}
	for _, r := range rule167Rules(rule167Style(t)) {
		if strings.Contains(r.sel, ".archo-hit") && (strings.Contains(r.sel, "::") || strings.Contains(r.body, "content:") || strings.Contains(r.body, "background")) {
			t.Errorf("%s: the hit area must draw nothing (%s)", r.sel, r.body)
		}
	}
}
