//go:build windows || cgo

package gui

import (
	"io/fs"
	"regexp"
	"strings"
	"testing"
)

// rule164W3CBody is the block that follows the first match of start in src (from its first
// "{" to the matching "}"), or "" when start is not found.
func rule164W3CBody(src, start string) string {
	i := strings.Index(src, start)
	if i < 0 {
		return ""
	}
	open := strings.IndexByte(src[i:], '{')
	if open < 0 {
		return ""
	}
	depth := 0
	for j := i + open; j < len(src); j++ {
		switch src[j] {
		case '{':
			depth++
		case '}':
			depth--
			if depth == 0 {
				return src[i+open : j+1]
			}
		}
	}
	return ""
}

// 16 §6 "Changes never open dialogs": what a scan, the check, the background problems
// event and the running game's new errors bring only updates the status line and counts;
// none of their handlers opens a popup (popups.js open, confirm, panel, choose, text…).
func TestRule164W3CChangesOpenNoDialog(t *testing.T) {
	t.Parallel()
	b, err := fs.ReadFile(assets, "assets/js/main.js")
	if err != nil {
		t.Fatal(err)
	}
	src := string(b)
	popCall := regexp.MustCompile(`\bpop\.[a-zA-Z]+\(`)
	for _, start := range []string{`on("scan",`, `on("analyze",`, `on("list-problems",`, `async function pollLive()`, `function readNewLog()`} {
		body := rule164W3CBody(src, start)
		if body == "" {
			t.Errorf("main.js: no %s handler", start)
			continue
		}
		if m := popCall.FindString(body); m != "" {
			t.Errorf("main.js %s calls %s: a change must update only the status line and counts", start, m)
		}
	}
}

// 16 §6 "Confirm actions that RimArcho cannot undo" (the window's half; view's actions and
// settings carry their own): deleting a list, recycling a pack and deleting what an unfinished
// build copied each ask in a dialog before they run.
func TestRule164W3CWindowConfirmsWhatCannotBeUndone(t *testing.T) {
	t.Parallel()
	for file, call := range map[string]string{
		"plans.js": `pop.confirm(T("Delete the list"),`,
		"packs.js": `pop.confirm(T("Move to the recycle bin"),`,
	} {
		b, err := fs.ReadFile(assets, "assets/js/"+file)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(string(b), call) {
			t.Errorf("%s: no %s; the action cannot be undone, so it is confirmed", file, call)
		}
	}
	b, err := fs.ReadFile(assets, "assets/js/packs.js")
	if err != nil {
		t.Fatal(err)
	}
	if !regexp.MustCompile(`button\(T\("Delete what it copied"\), "", \(\) => pop\.confirm\(T\("Delete what it copied"\)`).Match(b) {
		t.Error(`packs.js: "Delete what it copied" must open a confirmation`)
	}
}

// 16 §6 "Preview": the palette's sort, save and launch previews are text to read (pop.text):
// no confirmation, no continue button; running sort, save or launch never waits for one.
func TestRule164W3CPreviewIsReadOnly(t *testing.T) {
	t.Parallel()
	b, err := fs.ReadFile(assets, "assets/js/main.js")
	if err != nil {
		t.Fatal(err)
	}
	src := string(b)
	body := rule164W3CBody(src, "async function preview(what)")
	if !strings.Contains(body, "await api.Preview(what)") || !strings.Contains(body, "pop.text(") || regexp.MustCompile(`pop\.(confirm|panel|choose)\(`).MatchString(body) {
		t.Errorf("main.js preview: must show api.Preview as read-only text, with nothing to confirm: %s", body)
	}
	if run := rule164W3CBody(src, "async function run(what, anyway = false)"); run == "" || strings.Contains(run, "api.Preview(") || strings.Contains(run, "preview(") {
		t.Error("main.js run: sort, save and launch must not wait for a preview")
	}
}

// 16 §6 "Uninstall": the uninstall page is the preview; the uninstall itself runs only from
// its one confirmation dialog (run(choice) is called once, inside confirm()).
func TestRule164W3CUninstallOneConfirmation(t *testing.T) {
	t.Parallel()
	b, err := fs.ReadFile(assets, "assets/js/uninstall.js")
	if err != nil {
		t.Fatal(err)
	}
	src := string(b)
	calls := regexp.MustCompile(`[^.\w]run\(`).FindAllStringIndex(src, -1)
	confirm := rule164W3CBody(src, "function confirm(pg)")
	at := strings.Index(src, "function confirm(pg)")
	var outside int
	for _, c := range calls {
		if strings.HasPrefix(src[c[0]+1:], "run(choice) {") { // its own declaration
			continue
		}
		if c[0] < at || c[0] > at+len(confirm)+40 {
			outside++
		}
	}
	if confirm == "" || !strings.Contains(confirm, "run(choice)") || outside != 0 {
		t.Errorf("uninstall.js: the uninstall must run only from confirm()'s dialog (%d calls outside it)", outside)
	}
}

// 16 §6 "Recycle and rename actions": in the Mod library unhide, unpin and trash (delete)
// change files, so their confirmation shows the dry-run preview (api.LibraryPreview) first:
// copyop.js, the one runner Mod library, the full details and Play review share, reads the
// preview before pop.confirm for every op marked confirm.
func TestRule164W3CLibraryPreviewBeforeConfirm(t *testing.T) {
	t.Parallel()
	b, err := fs.ReadFile(assets, "assets/js/copyop.js")
	if err != nil {
		t.Fatal(err)
	}
	src := string(b)
	gate := strings.Index(src, "if (!op.confirm) return o.done(api.LibraryDo(code, refs), false);")
	if gate < 0 {
		t.Fatal("copyop.js: no confirm gate for library ops")
	}
	rest := src[gate:]
	preview, ask := strings.Index(rest, "await api.LibraryPreview(code, refs)"), strings.Index(rest, "pop.confirm(p.title")
	if preview < 0 || ask < 0 || preview > ask {
		t.Error("copyop.js: a confirmed library op must read its dry-run preview (api.LibraryPreview) before pop.confirm shows it")
	}
	for _, f := range []string{"library.js", "fulldetail.js", "review.js"} {
		b, err := fs.ReadFile(assets, "assets/js/"+f)
		if err != nil {
			t.Fatal(err)
		}
		if s := string(b); strings.Contains(s, "api.LibraryDo(") || !strings.Contains(s, "runCopyOp(") {
			t.Errorf("%s: a copy's ops run through copyop.js runCopyOp, not a runner of its own", f)
		}
	}
}
