//go:build windows || cgo

package gui

import (
	"io/fs"
	"regexp"
	"strings"
	"testing"
)

// rule167W3Src returns an embedded asset's text.
func rule167W3Src(t *testing.T, name string) string {
	t.Helper()
	b, err := fs.ReadFile(assets, "assets/"+name)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// rule167W3Need fails unless src matches every pattern; why names the rule.
func rule167W3Need(t *testing.T, name, src, why string, patterns ...string) {
	t.Helper()
	for _, p := range patterns {
		if !regexp.MustCompile(p).MatchString(src) {
			t.Errorf("%s: no match for %s: %s", name, p, why)
		}
	}
}

// 16 §7 "Icons" rule 6: an aliased Mod's row carries a small pencil (icon.edit, hidden from
// assistive tech) by its name, and the original name is in the row's hover text and in its
// accessible description.
func TestRule167W3AliasPencilAndOriginalName(t *testing.T) {
	t.Parallel()
	src := rule167W3Src(t, "js/lists.js")
	rule167W3Need(t, "lists.js", src, "16 §7 aliased Mods",
		`const original = it\.originalName \? Tf\("Original name: %s", it\.originalName\) : "";`,
		`d\.setAttribute\("aria-description", \[[^\n]*original, updated\]`,
		`if \(original\) \{\s*const mark = el\("span", "mod-alias-mark"\);\s*mark\.setAttribute\("aria-hidden", "true"\);\s*mark\.innerHTML = icon\.edit;`,
		`d\.title = it\.name[^\n]*\(original \? "\\n" \+ original : ""\);`)
}

// 16 §7.1 "List changes": a list change moves the drawn rows from their old places (FLIP over
// the virtual list's rendered rows) in --t-layout and flashes the affected rows with a soft
// accent over --t-flash (motion.js LAYOUT_MS and FLASH_MS match the tokens).
func TestRule167W3ListFlipAndFlash(t *testing.T) {
	t.Parallel()
	js := rule167W3Src(t, "js/motion.js")
	rule167W3Need(t, "motion.js", js, "16 §7.1 list changes",
		`const LAYOUT_MS = 250;`, `const FLASH_MS = 400;`,
		`box\.querySelectorAll\(":scope > \.row"\)`)
	found := false
	for _, r := range rule167Rules(rule167Style(t)) {
		if r.media == "" && r.sel == ".row.flash::after" {
			found = true
			if !strings.Contains(r.body, "background: var(--accent-soft)") || !strings.Contains(r.body, "animation: flash var(--t-flash)") {
				t.Errorf(".row.flash::after must fade a soft accent over --t-flash: %s", r.body)
			}
		}
	}
	if !found {
		t.Error("style.css has no .row.flash::after")
	}
}

// 16 §7.1 "Start-up": the start-up screen shows one tip line (bootLive starts one tipLine),
// lasts until the first page is drawn (main.js ends it after the first page) and a dialog
// takes it away (the Workshop folder dialog and the first-run guide end it first).
func TestRule167W3StartScreenEnds(t *testing.T) {
	t.Parallel()
	rule167W3Need(t, "archo.js", rule167W3Src(t, "js/archo.js"), "one tip on the start-up screen",
		`boot = \{ figure: show\(slot, [^\n]*\), stop: tipLine\(line\) \};`)
	rule167W3Need(t, "main.js", rule167W3Src(t, "js/main.js"), "the start-up screen lasts until the first page",
		`homePage\.forgetEarly\(\);\s*bootDone\(\);\s*shell\.settle\(\);`)
	rule167W3Need(t, "firstrun.js", rule167W3Src(t, "js/firstrun.js"), "a dialog removes the start-up screen",
		`bootDone\(\); // the dialog needs the window\s*const moved = await folderDialog\(`)
	rule167W3Need(t, "guide.js", rule167W3Src(t, "js/guide.js"), "the guide removes the start-up screen",
		`await find\(from !== "env", game\);\s*bootDone\(\);`)
}

// 16 §7.1 "Loading": a loading card appears only after 0.21 s and a grid page's placeholder
// spans all its columns.
func TestRule167W3LoadingCardDelayAndSpan(t *testing.T) {
	t.Parallel()
	var delay, span bool
	for _, r := range rule167Rules(rule167Style(t)) {
		if r.media != "" {
			continue
		}
		if r.sel == ".page-loading" && regexp.MustCompile(`animation: fade var\(--t-enter\) var\(--ease\) 210ms backwards`).MatchString(r.body) {
			delay = true
		}
		if strings.Contains(r.sel, ".page > .page-loading") && strings.Contains(r.body, "grid-column: 1 / -1") {
			span = true
		}
	}
	if !delay {
		t.Error(".page-loading must fade in after 210ms (16 §7.1)")
	}
	if !span {
		t.Error(".page > .page-loading must span all grid columns (16 §7.1)")
	}
}

// 16 §7.1 "Archo": the wait expressions' turn stored in archo.turn is read when the window
// starts, so the next start goes on from it.
func TestRule167W3WaitTurnReadAtStart(t *testing.T) {
	t.Parallel()
	rule167W3Need(t, "archo.js", rule167W3Src(t, "js/archo.js"), "the stored turn is read at start",
		`(?m)^let turn = 0;\ntry \{ turn = \+localStorage\.getItem\("archo\.turn"\) \|\| 0; \}`)
}

// 16 §7.1 "Touch": the touch counts (archopat.js mem) are module state shared by every figure
// and kept until the window closes; nothing in archopat.js stores, logs or sends anything:
// no storage, no console, no RimArcho call, and fetch only for its own clips.
func TestRule167W3TouchCountsStayInMemory(t *testing.T) {
	t.Parallel()
	src := cssComments.ReplaceAllString(rule167W3Src(t, "js/archopat.js"), "")
	rule167W3Need(t, "archopat.js", src, "touch counts are module state", `(?m)^export const mem = \{[^\n]*pokes: 0, taps: 0`)
	if m := regexp.MustCompile(`\b(localStorage|sessionStorage|indexedDB|console\.\w+|sendBeacon|XMLHttpRequest|WebSocket|api\.\w+)\b`).FindString(src); m != "" {
		t.Errorf("archopat.js uses %s; touch counts are never stored, logged or sent", m)
	}
	for _, m := range regexp.MustCompile(`fetch\(([^)]*)\)`).FindAllStringSubmatch(src, -1) {
		if !strings.HasPrefix(strings.TrimSpace(m[1]), "PAT +") {
			t.Errorf("archopat.js fetches %s; only its own clips (PAT) are fetched", m[1])
		}
	}
}

// 16 §7.1 "Touch": opening a dialog or a menu and changing the language end a press on her
// (archoLetGo).
func TestRule167W3DialogsAndLanguageLetGo(t *testing.T) {
	t.Parallel()
	rule167W3Need(t, "popups.js", rule167W3Src(t, "js/popups.js"), "a dialog or a menu ends a press",
		`export function open\(kind, title, build\) \{\s*archoLetGo\(\);`,
		`if \(!m\.childNodes\.length\) return;\s*archoLetGo\(\);`)
	rule167W3Need(t, "main.js", rule167W3Src(t, "js/main.js"), "a language change ends a press",
		`document\.documentElement\.lang = s\.lang;\s*archoLetGo\(\);`)
}

// 16 §7.5: back and a page change close the colour picker unchanged: a new page entry closes
// it, and back closes it as the top layer before going anywhere.
func TestRule167W3PickerClosesOnBackAndPageChange(t *testing.T) {
	t.Parallel()
	rule167W3Need(t, "navigation.js", rule167W3Src(t, "js/navigation.js"), "16 §7.5",
		`export function pageEntering\(name\) \{\s*closeChoiceMenu\(\);\s*closeColorPicker\(\);`,
		`export async function travel\(direction\) \{\s*if \(direction < 0 && \(closeChoiceMenu\(true\) \|\| closeColorPicker\(true\)\)\) return;`)
}
