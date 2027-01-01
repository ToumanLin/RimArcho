//go:build windows || cgo

package gui

import (
	"fmt"
	"io/fs"
	"path"
	"regexp"
	"sort"
	"strings"
	"testing"
)

// Press feedback (16 §3.1 rule 9, §7.1 "Press feedback"; 17 §4 "Static checks"): every control
// that reacts to the pointer has the pressed look, and every service call a button makes waits
// on that button (press.js), centrally or through busy().

// pressRule: the one pressed rule, its :is() list and the key echo's class.
var pressRule = regexp.MustCompile(`(?s):is\(([^{}]*?)\):not\([^{}]*?\):active[^{}]*?,\s*\.key-press:not\(:disabled\)\s*\{([^}]*)\}`)

// pressTags: an element of these kinds gets the pressed look from the rule's element part.
var pressTags = map[string]bool{"button": true, "a": true, "summary": true}

// pressExempt: hover rules whose element is not pressed on purpose, with the reason.
var pressExempt = map[string]string{
	"::-webkit-scrollbar-thumb": "the scrollbar is the browser's",
	"#side-split":               "a drag handle: pressing it starts a resize",
	".split":                    "a drag handle: pressing it starts a resize",
	".hsplit":                   "a drag handle: pressing it starts a resize",
	".rz":                       "a column resize handle",
	".separator":                "a drag handle (separator.js)",
	".tag-drag.tag-open":        "a drag handle",
	".fact":                     "text that copies on click: the copied tip answers",
	"dd":                        "text that copies on click: the copied tip answers",
	".lrow":                     "a log line: hover marks it for reading, a click selects text",
	".itx":                      "a description image: hover marks its text and shows its buttons",
	".ev":                       "an evidence line: hover marks it for reading",
	".h":                        "a heading's hover help",
	".c":                        "a chart cell's hover value",
	".v":                        "a value cell's hover",
	".tw":                       "a tag word in running text",
	".th":                       "a table head: a click sorts and its arrow answers",
	".lib-row.empty":            "the empty library's placeholder row",
	".log-size":                 "a size figure with a hover tip",
	".version-name":             "a version name with a hover tip",
	".n.lk":                     "a link-coloured number with a hover tip",
	"h2.pm-title":               "a heading that is renamed in place",
	".hm-note":                  "the launch page's note text",
	".self-update":              "the update notice: its buttons are buttons",
	".vh-entry":                 "version row groups two independently pressed buttons",
	".fd-copy":                  "a copy row: its buttons are buttons",
	".need":                     "a Can it run card: its buttons are buttons",
	".rule":                     "a rule card: its buttons are buttons",
	".lk-ent":                   "a looks entry card: its buttons are buttons",
	".ms-edit":                  "an editable value: a click starts editing (a text field answers)",
}

func TestUIPressFeedback(t *testing.T) {
	t.Parallel()
	css, err := fs.ReadFile(assets, "assets/style.css")
	if err != nil {
		t.Fatal(err)
	}
	scripts := map[string]string{}
	names, _ := fs.Glob(assets, "assets/js/*.js")
	for _, n := range names {
		b, _ := fs.ReadFile(assets, n)
		scripts[path.Base(n)] = string(b)
	}
	html, _ := fs.ReadFile(assets, "assets/index.html")
	for _, p := range pressStyleProblems(string(css), scripts, string(html)) {
		t.Error(p)
	}
	for _, p := range pressScriptProblems(scripts) {
		t.Error(p)
	}
}

var cssHoverSel = regexp.MustCompile(`([^{}]+)\{`)
var jsMade = regexp.MustCompile(`(?:el|node)\("(\w+)",\s*"([^"]*)"|<(\w+)[^<>]*?\bclass="([^"$]*)"`)

// pressStyleProblems: the pressed rule exists, never moves, and covers every element a hover
// rule makes look interactive.
func pressStyleProblems(css string, scripts map[string]string, html string) []string {
	css = cssComments.ReplaceAllString(css, "")
	m := pressRule.FindStringSubmatch(css)
	if m == nil {
		return []string{"style.css: no pressed rule (:is(…):active, .key-press { box-shadow … }), 16 §7.1 \"Press feedback\""}
	}
	var problems []string
	body := m[2]
	if !strings.Contains(body, "var(--press-tint)") {
		problems = append(problems, "style.css: the pressed rule must tint with var(--press-tint)")
	}
	if regexp.MustCompile(`\b(transform|translate|scale|animation)\b`).MatchString(body) || !strings.Contains(body, "transition: none") {
		problems = append(problems, "style.css: the pressed rule must not move (no transform or animation, transition: none)")
	}
	// pending and done hold the size of every kind press.js marks, not only <button> (a
	// [role=button] span grew by the spinner before)
	if strings.Contains(css, ".press-hold") && !strings.Contains(css, ":is(button, [role=button], [role=menuitem]).press-hold") {
		problems = append(problems, "style.css: the pending / done rules (.press-hold) must cover button, [role=button] and [role=menuitem]")
	}
	listed := map[string]bool{}
	for _, part := range strings.Split(m[1], ",") {
		listed[strings.TrimSpace(part)] = true
	}
	// the element kinds each class is made as, in the scripts and the page
	made := map[string]map[string]bool{}
	add := func(src string) {
		for _, x := range jsMade.FindAllStringSubmatch(src, -1) {
			tag, cls := x[1], x[2]
			if tag == "" {
				tag, cls = x[3], x[4]
			}
			for _, c := range strings.Fields(cls) {
				if made[c] == nil {
					made[c] = map[string]bool{}
				}
				made[c][strings.ToLower(tag)] = true
			}
		}
	}
	for _, s := range scripts {
		add(s)
	}
	add(html)
	// a class given in a joined or template string: a line that names it and makes a button
	for _, src := range append([]string{html}, mapValues(scripts)...) {
		for _, line := range strings.Split(src, "\n") {
			if !strings.Contains(line, "\"button\"") && !strings.Contains(line, "<button") && !strings.Contains(line, "button.className") {
				continue
			}
			for _, w := range regexp.MustCompile(`[\w-]+`).FindAllString(line, -1) {
				if made[w] == nil {
					made[w] = map[string]bool{}
				}
				made[w]["button"] = true
			}
			for _, id := range regexp.MustCompile(`<button id="([\w-]+)"`).FindAllStringSubmatch(line, -1) {
				made["#"+id[1]] = map[string]bool{"button": true}
			}
		}
	}
	seen := map[string]bool{}
	for _, sm := range cssHoverSel.FindAllStringSubmatch(css, -1) {
		for _, sel := range strings.Split(sm[1], ",") {
			sel = strings.TrimSpace(sel)
			if !strings.Contains(sel, ":hover") || strings.HasPrefix(sel, "@") {
				continue
			}
			subject := pressSubject(sel)
			if subject == "" || seen[subject] {
				continue
			}
			seen[subject] = true
			if why := pressCovered(subject, listed, made); why != "" {
				problems = append(problems, fmt.Sprintf("style.css: %q reacts to hover but has no pressed look (%s): add it to the pressed rule, make it a button, or list it in pressExempt with the reason (16 §7.1 \"Press feedback\")", subject, why))
			}
		}
	}
	sort.Strings(problems)
	return problems
}

func mapValues(m map[string]string) []string {
	var out []string
	for _, v := range m {
		out = append(out, v)
	}
	return out
}

// pressSubject: the compound selector that carries :hover, without pseudo-classes and :not().
func pressSubject(sel string) string {
	for _, part := range regexp.MustCompile(`\s+|>|\+|~`).Split(sel, -1) {
		if strings.Contains(part, ":hover") {
			part = regexp.MustCompile(`:not\([^)]*\)|:has\([^)]*\)|:is\([^)]*\)`).ReplaceAllString(part, "")
			part = regexp.MustCompile(`::?[\w-]+(\([^)]*\))?`).ReplaceAllStringFunc(part, func(s string) string {
				if strings.HasPrefix(s, "::-webkit") {
					return s
				}
				return ""
			})
			return part
		}
	}
	return ""
}

func pressCovered(subject string, listed map[string]bool, made map[string]map[string]bool) string {
	if _, ok := pressExempt[subject]; ok || listed[subject] {
		return ""
	}
	if id := regexp.MustCompile(`^#([\w-]+)$`).FindStringSubmatch(subject); id != nil && made["#"+id[1]]["button"] {
		return ""
	}
	tag := regexp.MustCompile(`^[a-z][\w-]*`).FindString(subject)
	if pressTags[tag] || strings.Contains(subject, "[role=") {
		return ""
	}
	classes := regexp.MustCompile(`\.([\w-]+)`).FindAllStringSubmatch(subject, -1)
	if len(classes) == 0 {
		return "no class to tell what it is"
	}
	for _, c := range classes {
		if listed["."+c[1]] {
			return ""
		}
	}
	for _, c := range classes {
		kinds := made[c[1]]
		if len(kinds) == 0 {
			continue
		}
		// a class some button carries: the hover rule is that button's
		for k := range kinds {
			if pressTags[k] {
				return ""
			}
		}
		var ks []string
		for k := range kinds {
			ks = append(ks, k)
		}
		sort.Strings(ks)
		return "made as " + strings.Join(ks, ", ")
	}
	return "not made in the scripts"
}

// pressScriptProblems: the service calls wait on the pressed button — api.js routes every call
// through the press hook, press.js sets it, main.js wires it — and a button's handler that
// calls the service after an await (the press' window has ended then, even after an awaited
// api call) goes through busy() or closeThen(), or is listed with the reason. The check reads
// the handler's own body, not the functions it calls.
var arrowBlock = regexp.MustCompile(`(?:async\s*)?(?:\([^()]*\)|\w+)\s*=>\s*\{`)
var handlerLead = regexp.MustCompile(`(?:\.onclick\s*=|addEventListener\(\s*"click"\s*,|\brun:|\b(?:btn|button|tool)\([^;]*,)\s*$`)

// pressHandlers: the arrow functions a button runs: an onclick, a click listener, a menu
// item's run:, or the action given to the button helpers (btn, button, tool), as the
// [start, just after "{"] of each block.
func pressHandlers(s string) [][]int {
	var out [][]int
	for _, loc := range arrowBlock.FindAllStringIndex(s, -1) {
		lineStart := strings.LastIndex(s[:loc[0]], "\n") + 1
		if handlerLead.MatchString(s[lineStart:loc[0]]) {
			out = append(out, loc)
		}
	}
	return out
}

// pressLate: click handlers that call the service after another await without busy(), and why
// that is right ("file.js: the handler's first words" → reason).
var pressLate = map[string]string{
	"needtext.js: e.preventDefault(); e.stopPropagation();": "a link, not a button: it goes to the list or opens the Workshop page, and that page answers",
}

func pressScriptProblems(scripts map[string]string) []string {
	var problems []string
	if s := scripts["api.js"]; !strings.Contains(s, "callWatch(method, perfCall(method") {
		problems = append(problems, "api.js: every call must go through callWatch (press.js), 16 §3.1 rule 9")
	}
	if s := scripts["press.js"]; !strings.Contains(s, "setCallWatch(watch)") {
		problems = append(problems, "press.js: wirePress must set the call hook (setCallWatch(watch))")
	}
	if s := scripts["main.js"]; !regexp.MustCompile(`\n\s+wirePress\(\);`).MatchString(s) {
		problems = append(problems, "main.js: the window must call wirePress() at start")
	}
	var files []string
	for f := range scripts {
		files = append(files, f)
	}
	sort.Strings(files)
	// press.js' waiting marker is its own: a page's data-* of that name turned every click of
	// Settings' task buttons off (1.1.9 VM round, when the marker was data-pending)
	for _, f := range files {
		if f != "press.js" && regexp.MustCompile(`\bpressWait\b|data-press-wait`).MatchString(scripts[f]) {
			problems = append(problems, f+": only press.js sets or reads its waiting marker (data-press-wait): a page's own attribute of that name blocks the button's clicks (16 §3.1 rule 9)")
		}
	}
	for _, f := range files {
		s := scripts[f]
		for _, loc := range pressHandlers(s) {
			body := blockAt(s, loc[1])
			if strings.Contains(body, "busy(") || strings.Contains(body, "closeThen(") {
				continue
			}
			// the press' window ends at the first await: a call after it is no longer the button's
			first := regexp.MustCompile(`\bawait\b`).FindStringIndex(body)
			if first == nil {
				continue
			}
			rest := body[first[1]:]
			// the awaited call itself is made at once, in the press
			if m := regexp.MustCompile(`^\s*api\.\w+\(`).FindStringIndex(rest); m != nil {
				rest = rest[m[1]:]
			}
			if !regexp.MustCompile(`\bapi\.\w+\(`).MatchString(rest) {
				continue
			}
			key := f + ": " + strings.Join(strings.Fields(body), " ")
			if len(key) > len(f)+42 {
				key = key[:len(f)+42]
			}
			if _, ok := pressLate[key]; ok {
				continue
			}
			line := strings.Count(s[:loc[0]], "\n") + 1
			problems = append(problems, fmt.Sprintf("%s:%d: a button's handler calls the service after an await: wrap the work in busy(button, …) (press.js) or list %q in pressLate with the reason", f, line, key))
		}
	}
	return problems
}

// blockAt: the text of the block that starts at i (just after its "{").
func blockAt(s string, i int) string {
	d := 1
	for j := i; j < len(s); j++ {
		switch s[j] {
		case '{':
			d++
		case '}':
			d--
			if d == 0 {
				return s[i:j]
			}
		}
	}
	return s[i:]
}

func TestUIPressFeedbackDetection(t *testing.T) {
	t.Parallel()
	rule := `:is(button, .row):not(:disabled):active, .key-press:not(:disabled) { box-shadow: inset 0 0 0 100vmax var(--press-tint) !important; transition: none !important; }`
	scripts := map[string]string{"x.js": "el(\"div\", \"tile\");\nel(\"button\", \"go\");\nel(\"div\", \"row\");"}
	got := strings.Join(pressStyleProblems(rule+` .tile:hover { color: red } .go:hover { color: red } .row:hover { color: red }`, scripts, ""), "\n")
	if !strings.Contains(got, `".tile"`) || strings.Contains(got, `".go"`) || strings.Contains(got, `".row"`) {
		t.Fatalf("a hovered div without the pressed look must be named, a button and a listed class not:\n%s", got)
	}
	if got := pressStyleProblems(`.x:hover{color:red}`, nil, ""); len(got) != 1 || !strings.Contains(got[0], "no pressed rule") {
		t.Fatalf("a missing pressed rule must be named: %v", got)
	}
	moving := strings.Replace(rule, "transition: none !important;", "transform: translateY(1px);", 1)
	if got := strings.Join(pressStyleProblems(moving, nil, ""), "\n"); !strings.Contains(got, "must not move") {
		t.Fatalf("a pressed rule that moves must be named: %s", got)
	}
	base := map[string]string{
		"api.js": "callWatch(method, perfCall(method", "press.js": "setCallWatch(watch)", "main.js": "\n  wirePress();",
	}
	late := map[string]string{"y.js": `b.onclick = async () => { await ask(); await api.Delete(id); };`}
	for k, v := range base {
		late[k] = v
	}
	if got := strings.Join(pressScriptProblems(late), "\n"); !strings.Contains(got, "y.js:1") {
		t.Fatalf("a late service call without busy() must be named: %s", got)
	}
	late["y.js"] = `b.onclick = async () => { await busy(b, async () => { await ask(); await api.Delete(id); }); };`
	if got := pressScriptProblems(late); len(got) != 0 {
		t.Fatalf("a late call through busy() is fine: %v", got)
	}
	late["y.js"] = `b.onclick = async () => { const r = await api.Read(); await api.Write(r); };`
	if got := strings.Join(pressScriptProblems(late), "\n"); !strings.Contains(got, "y.js:1") {
		t.Fatalf("a write after an awaited read is past the press: it must be named: %s", got)
	}
	late["y.js"] = `b.onclick = held(async () => { const r = await api.Read(); await api.Write(r); });`
	if got := pressScriptProblems(late); len(got) != 0 {
		t.Fatalf("a handler held() whole is fine: %v", got)
	}
	late["y.js"] = `b.onclick = async () => { await api.Write(id); say("ok"); };`
	if got := pressScriptProblems(late); len(got) != 0 {
		t.Fatalf("one call made at once is the hook's: %v", got)
	}
	late["y.js"] = "const tool = (x) => x;\nconst b = btn(T(\"go\"), \"g\", async () => { await ask(); await api.Delete(id); });"
	if got := strings.Join(pressScriptProblems(late), "\n"); !strings.Contains(got, "y.js:2") {
		t.Fatalf("a handler given to a button helper counts too: %s", got)
	}
	late["y.js"] = `b.dataset.pressWait = a.pending;`
	if got := strings.Join(pressScriptProblems(late), "\n"); !strings.Contains(got, "y.js: only press.js") {
		t.Fatalf("a page using press.js' waiting marker must be named: %s", got)
	}
	if got := strings.Join(pressScriptProblems(map[string]string{}), "\n"); !strings.Contains(got, "callWatch") || !strings.Contains(got, "wirePress()") {
		t.Fatalf("an unwired hook must be named: %s", got)
	}
}
