package gui

import (
	"os"
	"strings"
	"testing"
)

type tabChromium struct{ MoveFocusRequestedCallback func(int) bool }

// Tab past the page's last control goes on at its first one: Wails' callback, which gives
// the focus to the native window, is taken away. Another Wails layout changes nothing.
func TestTabStaysInPage(t *testing.T) {
	c := &tabChromium{func(int) bool { return true }}
	if !clearTabOut(&fakeWin{&struct{ chromium *tabChromium }{c}}) || c.MoveFocusRequestedCallback != nil {
		t.Error("the callback stays")
	}
	for name, w := range map[string]any{
		"no impl yet":     &fakeWin{},
		"no chromium yet": &fakeWin{&fakeImpl{}},
		"no callback":     &fakeWin{&fakeImpl{&fakeChromium{}}},
	} {
		if clearTabOut(w) {
			t.Errorf("%s: counts as cleared", name)
		}
	}
	b, err := os.ReadFile("gui.go")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(b), "\tkeepTabInPage(win)") {
		t.Error("gui.go does not call keepTabInPage")
	}
}
