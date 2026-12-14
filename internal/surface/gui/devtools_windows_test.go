package gui

import (
	"errors"
	"fmt"
	"os"
	"strings"
	"testing"
)

type fakeSettings struct {
	devTools bool
	released int
	err      error
}

func (s *fakeSettings) PutAreDevToolsEnabled(on bool) error {
	s.devTools = on
	return s.err
}

func (s *fakeSettings) Release() uint32 { s.released++; return 0 }

type settingsChromium struct {
	webview  *fakeView
	settings *fakeSettings
	err      error
}

func (c *settingsChromium) GetSettings() (*fakeSettings, error) { return c.settings, c.err }

type settingsImpl struct{ chromium *settingsChromium }

// TestRule16NoDevToolsInPlayersWindow: a player's Windows window offers no DevTools: a text
// field's right-click menu has no Inspect and F12 or ctrl+shift+i open nothing, although
// release builds run Wails in debug mode, which turns DevTools on. The menu shows only its
// editing items (undo, redo, cut, copy, paste, select all): no Edge "Import passwords",
// emoji, writing direction or More tools (V3 VM round 2026-12-14). Only a testing window (RIMARCHO_DEVTOOLS_PORT, which shots.mjs and
// vm/cdp.mjs set) keeps them (16 §8.5, 17 §4).
func TestRule16NoDevToolsInPlayersWindow(t *testing.T) {
	s := &fakeSettings{devTools: true}
	win := &fakeWin{&settingsImpl{&settingsChromium{webview: &fakeView{}, settings: s}}}
	if err := closeDevTools(settingsOf(win)); err != nil {
		t.Fatal(err)
	}
	if s.devTools || s.released != 1 {
		t.Errorf("DevTools %v, released %d times; want off, once", s.devTools, s.released)
	}
	s.err = errors.New("gone")
	if closeDevTools(settingsOf(win)) == nil {
		t.Error("a refused setting is not reported")
	}

	t.Setenv("RIMARCHO_DEVTOOLS_PORT", "")
	if devToolsWanted() {
		t.Error("a player's window keeps DevTools")
	}
	t.Setenv("RIMARCHO_DEVTOOLS_PORT", "9222")
	if !devToolsWanted() {
		t.Error("a testing window loses DevTools")
	}

	// AreDevToolsEnabled counts from the next navigation only, so the menu WebView2 builds
	// loses Inspect itself (the 1.1.11 VM round saw it in a field's menu): a text field's
	// menu as WebView2 158 builds it, "other" at 2 being Edge's "Import passwords".
	sep := menuItem{"other", menuSeparator}
	field := []menuItem{{"emoji", 0}, sep, {"other", 0}, sep, {"undo", 0}, {"redo", 0}, sep, {"cut", 0}, {"copy", 0}, {"paste", 0},
		{"pasteAndMatchStyle", 0}, {"selectAll", 0}, sep, {"other", 4}, sep, {"moreTools", 4}, sep, {"inspectElement", 0}}
	if got := fmt.Sprint(menuRemovals(field)); got != "[17 16 15 14 13 12 10 3 2 1 0]" {
		t.Errorf("field menu: removes %s, want all but undo, redo, cut, copy, paste, select all and the separator between them", got)
	}
	for _, c := range []struct {
		items []menuItem
		want  string
	}{
		{[]menuItem{{"inspectElement", 0}}, "[0]"},
		{[]menuItem{{"inspectElement", 0}, sep, {"copy", 0}}, "[1 0]"},
		{[]menuItem{{"copy", 0}, sep, {"inspectElement", 0}, sep, {"paste", 0}}, "[3 2]"},
		{[]menuItem{{"copy", 0}, sep, {"paste", 0}}, "[]"},
	} {
		if got := fmt.Sprint(menuRemovals(c.items)); got != c.want {
			t.Errorf("%v: removes %s, want %s", c.items, got, c.want)
		}
	}

	// The window asks on every page load (a rebuilt web view gets Wails' settings and a
	// menu without the filter again).
	for file, want := range map[string]string{
		"gui.go":              "\n\tnoDevTools(win)",
		"devtools_windows.go": "\tw.OnWindowEvent(events.Common.WindowRuntimeReady, func(*application.WindowEvent) {\n\t\tapplication.InvokeAsync(func() {\n\t\t\tif err := closeDevTools(settingsOf(w)); err != nil {\n\t\t\t\tlog.Printf(\"DevTools: %v\", err)\n\t\t\t}\n\t\t\tif err := menu.attach(webviewOf(w)); err != nil {",
	} {
		b, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(strings.ReplaceAll(string(b), "\r\n", "\n"), want) {
			t.Errorf("%s lacks %q", file, want)
		}
	}
}

// Before the web view exists, and with another Wails layout, nothing is changed and nothing fails.
func TestNoDevToolsOtherLayout(t *testing.T) {
	s := &fakeSettings{devTools: true}
	for name, w := range map[string]any{
		"no impl yet":      &fakeWin{},
		"no web view yet":  &fakeWin{&settingsImpl{&settingsChromium{settings: s}}},
		"GetSettings fail": &fakeWin{&settingsImpl{&settingsChromium{webview: &fakeView{}, settings: s, err: errors.New("x")}}},
		"no settings":      &fakeWin{&settingsImpl{&settingsChromium{webview: &fakeView{}}}},
		"no GetSettings":   &fakeWin{&fakeImpl{&fakeChromium{webview: &fakeView{}}}},
	} {
		if err := closeDevTools(settingsOf(w)); err != nil {
			t.Errorf("%s: %v", name, err)
		}
	}
	if !s.devTools || s.released != 0 {
		t.Errorf("settings changed: %+v", s)
	}
}
