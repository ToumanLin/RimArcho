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

// 16 §4.1 (the Workshop vote: read after 0.7 s on the Mod, kept 10 minutes, the cast vote
// inert, an unfinished call forgets it, nothing dims but Steam out of reach):
// testdata/rule16_4w2.mjs, run on its own so it needs no entry in frontendNodeSuites.
func TestRule164W2FrontendGuards(t *testing.T) {
	t.Parallel()
	rule164W2Node(t, "testdata/rule16_4w2.mjs")
}

// 16 §7.3 rule 13 (key caps), §7.4 (an accent changes only its own variables) and §7.1 (the
// wait expressions' turn is stored): testdata/rule16_7w2.mjs.
func TestRule167W2FrontendGuards(t *testing.T) {
	t.Parallel()
	rule164W2Node(t, "testdata/rule16_7w2.mjs")
}

func rule164W2Node(t *testing.T, suite string) {
	t.Helper()
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node is needed for the frontend behavior tests")
	}
	if out, err := hide.Cmd(exec.Command(node, "--experimental-vm-modules", "--test", suite)).CombinedOutput(); err != nil {
		t.Fatalf("%s: %v\n%s", suite, err, out)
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
