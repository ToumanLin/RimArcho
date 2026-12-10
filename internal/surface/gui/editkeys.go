//go:build windows || cgo

package gui

// Undo and redo keys on the Linux window (16 §3.1 rule 6: the list editor's ctrl+z and
// ctrl+shift+z). Wails' GTK key handler takes "Ctrl+Z" and "Ctrl+Shift+Z" before WebKitGTK
// (Wails v3.0.0-beta.28 onKeyPressEvent returns TRUE for both), so the page never sees the
// keydown; with no binding for them Wails runs document.execCommand('undo'/'redo'), which
// does nothing outside a text field. RimArcho binds both keys on Linux (platform_linux.go),
// and the binding hands the key back to the page: a keydown on the focused element, as the
// browser would have sent; when no handler takes it and the focus is a text field, the
// field's own undo or redo runs, as Wails' fallback did. Windows and macOS are untouched:
// WebView2 and WKWebView pass both keys to the page themselves.

// editKeyJS is the script a binding runs; redo is "true" or "false".
func editKeyJS(redo bool) string {
	r := "false"
	if redo {
		r = "true"
	}
	return `(() => {
  const redo = ` + r + `;
  const el = document.activeElement || document.body;
  const ev = new KeyboardEvent("keydown", { key: redo ? "Z" : "z", code: "KeyZ", ctrlKey: true, shiftKey: redo, bubbles: true, cancelable: true });
  el.dispatchEvent(ev);
  if (!ev.defaultPrevented && el.matches?.("input,textarea,[contenteditable=true],[contenteditable='']")) document.execCommand(redo ? "redo" : "undo");
})();`
}

// editKeyAccelerators are the accelerators Wails' GTK handler consumes, each with its script.
func editKeyAccelerators() map[string]string {
	return map[string]string{"Ctrl+Z": editKeyJS(false), "Ctrl+Shift+Z": editKeyJS(true)}
}
