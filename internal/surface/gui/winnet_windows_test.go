package gui

import (
	"errors"
	"os"
	"strings"
	"testing"
)

type fakeView struct{}

type fakeChromium struct {
	webview *fakeView
	calls   [][2]string
	err     error
}

func (c *fakeChromium) CallDevTools(method, params string, _ func(string, error)) error {
	c.calls = append(c.calls, [2]string{method, params})
	return c.err
}

type (
	fakeImpl  struct{ chromium *fakeChromium }
	otherImpl struct{ engine *fakeChromium }
	plainView struct{ webview *fakeView }
	plainImpl struct{ chromium *plainView }
	fakeWin   struct{ impl any }
)

// The kept response bodies are limited to nothing, on Wails' own session (17 §7.3).
func TestKeepNoBodies(t *testing.T) {
	c := &fakeChromium{webview: &fakeView{}}
	if !limitBodies(devToolsOf(&fakeWin{&fakeImpl{c}})) {
		t.Fatal("not asked")
	}
	want := [2]string{"Network.enable", `{"maxTotalBufferSize":0,"maxResourceBufferSize":0}`}
	if len(c.calls) != 1 || c.calls[0] != want {
		t.Fatalf("calls %q, want %q once", c.calls, want)
	}
	c.err = errors.New("closed")
	if limitBodies(devToolsOf(&fakeWin{&fakeImpl{c}})) {
		t.Error("a refused call counts as asked")
	}
}

// Before the web view exists, and with another Wails layout, nothing is asked and nothing fails.
func TestKeepNoBodiesOtherLayout(t *testing.T) {
	c := &fakeChromium{}
	for name, w := range map[string]any{
		"no impl yet":         &fakeWin{},
		"no impl field":       &struct{ other int }{},
		"no chromium yet":     &fakeWin{&fakeImpl{}},
		"no web view yet":     &fakeWin{&fakeImpl{c}},
		"chromium renamed":    &fakeWin{&otherImpl{c}},
		"no CallDevTools":     &fakeWin{&plainImpl{&plainView{&fakeView{}}}},
		"impl is not pointer": &fakeWin{fakeImpl{c}},
	} {
		if limitBodies(devToolsOf(w)) {
			t.Errorf("%s: asked", name)
		}
	}
	if len(c.calls) != 0 {
		t.Errorf("calls %q", c.calls)
	}
}

// The window asks, and at the event that comes after Wails turned the domain on and again on
// every page load: a window cannot be opened here, so the source is checked.
func TestKeepNoBodiesWired(t *testing.T) {
	for file, want := range map[string]string{
		"gui.go":            "\n\tkeepNoBodies(win)\n",
		"winnet_windows.go": "\tw.OnWindowEvent(events.Common.WindowRuntimeReady, func(*application.WindowEvent) {\n\t\tapplication.InvokeAsync(func() { limitBodies(devToolsOf(w)) })\n",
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
