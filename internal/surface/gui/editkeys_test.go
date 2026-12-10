//go:build windows || cgo

package gui

import (
	"os/exec"
	"strings"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/testkit/hide"
)

// TestRule16EditKeysReachPage: ctrl+z and ctrl+shift+z are the list editor's undo and redo
// on every system (16 §3.1 rule 6). Wails' GTK handler consumes both before WebKitGTK, so the
// Linux window binds them and hands each back to the page as a keydown on the focused element
// (Linux VM re-check 2026-12-10: both keys did nothing in the list editor). The page's own
// handler takes the key; a text field nobody handled gets its own undo or redo.
func TestRule16EditKeysReachPage(t *testing.T) {
	acc := editKeyAccelerators()
	if len(acc) != 2 || acc["Ctrl+Z"] == "" || acc["Ctrl+Shift+Z"] == "" {
		t.Fatalf("the bindings must be exactly Wails' consumed accelerators Ctrl+Z and Ctrl+Shift+Z: %v", acc)
	}
	// The toplevel hook's choice of key: ctrl+z undo, ctrl+shift+z redo (shift by its bit,
	// not the letter's case, so caps lock stays undo); alt, super or no ctrl pass.
	for _, c := range []struct {
		keyval, state uint32
		js            string
	}{
		{gdkKeyz, gdkControl, acc["Ctrl+Z"]}, {gdkKeyZ, gdkControl | gdkShift, acc["Ctrl+Shift+Z"]},
		{gdkKeyZ, gdkControl, acc["Ctrl+Z"]}, {gdkKeyz, 0, ""}, {gdkKeyz, gdkControl | gdkAlt, ""},
		{gdkKeyz, gdkControl | gdkSuper, ""}, {'y', gdkControl, ""},
	} {
		if js, ok := editKeyFor(c.keyval, c.state); js != c.js || ok != (c.js != "") {
			t.Errorf("key %#x state %#x: ok %v, wrong script %v", c.keyval, c.state, ok, js != c.js)
		}
	}
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node runs the binding's script")
	}
	// A page with one list row (no handler of its own, the page's document handler takes the
	// key) and one text field (nobody takes the key, so execCommand runs).
	harness := `
class KeyboardEvent extends Event {
  constructor(type, o) { super(type, o); Object.assign(this, { key: o.key, code: o.code, ctrlKey: o.ctrlKey, shiftKey: o.shiftKey }); }
}
globalThis.KeyboardEvent = KeyboardEvent;
const out = [];
class El extends EventTarget {
  constructor(tag, parent) { super(); this.tag = tag; this.parent = parent; }
  matches(sel) { return this.tag === "input" && sel.includes("input"); }
  dispatchEvent(e) { e.origin ??= this; const r = super.dispatchEvent(e); if (this.parent && !e.cancelBubble) this.parent.dispatchEvent(e); return r; }
}
const doc = new El("document");
doc.addEventListener("keydown", (e) => { if (e.origin === row) { out.push((e.shiftKey ? "page-redo:" : "page-undo:") + e.key); e.preventDefault(); } });
const row = new El("div", doc), field = new El("input", doc);
globalThis.document = { activeElement: null, body: doc, execCommand: (c) => out.push("exec-" + c) };
const run = (el, js) => { document.activeElement = el; eval(js); };
`
	script := harness +
		"run(row, " + jsString(acc["Ctrl+Z"]) + ");\n" +
		"run(row, " + jsString(acc["Ctrl+Shift+Z"]) + ");\n" +
		"run(field, " + jsString(acc["Ctrl+Z"]) + ");\n" +
		"run(field, " + jsString(acc["Ctrl+Shift+Z"]) + ");\n" +
		"console.log(out.join(' '));\n"
	got, err := hide.Cmd(exec.Command(node, "-e", script)).CombinedOutput()
	if err != nil {
		t.Fatalf("node: %v\n%s", err, got)
	}
	want := "page-undo:z page-redo:Z exec-undo exec-redo"
	if strings.TrimSpace(string(got)) != want {
		t.Errorf("got %q, want %q", strings.TrimSpace(string(got)), want)
	}
}

// jsString quotes s as a JavaScript template-free string literal.
func jsString(s string) string {
	r := strings.NewReplacer(`\`, `\\`, `"`, `\"`, "\n", `\n`)
	return `"` + r.Replace(s) + `"`
}
