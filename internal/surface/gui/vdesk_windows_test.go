//go:build windows

package gui

import (
	"os"
	"strings"
	"testing"

	"golang.org/x/sys/windows"
)

// Two windows on one data folder share a browser process that only the first started: it is
// told by the data folder on its command line (#29), and no other program's is.
func TestWebviewBrowserOfDataFolder(t *testing.T) {
	const data = `C:\Users\Me\AppData\Roaming\RimArcho\webview2`
	const exe = `"C:\Program Files (x86)\Microsoft\EdgeWebView\Application\140\msedgewebview2.exe" --embedded-browser-webview=1 `
	for cmd, want := range map[string]bool{
		exe + `--user-data-dir="` + data + `\EBWebView" --noerrdialogs`:                 true,
		exe + `--user-data-dir=` + strings.ToUpper(data) + `\EBWebView --noerrdialogs`:  true,
		exe + `--user-data-dir="` + data + `-old\EBWebView"`:                            false,
		exe + `--user-data-dir="C:\Users\Me\AppData\Local\Other\EBWebView"`:             false,
		`"C:\Program Files\Chrome\chrome.exe" --user-data-dir="` + data + `\EBWebView"`: false,
		exe: false,
		"":  false,
	} {
		if got := webviewBrowserOf(cmd, data); got != want {
			t.Errorf("%q: %v, want %v", cmd, got, want)
		}
	}
	if got := commandLine(windows.GetCurrentProcessId()); !strings.Contains(got, os.Args[len(os.Args)-1]) {
		t.Errorf("this process's command line: %q", got)
	}
}

// Only WebView2's window-sized popup in RimArcho's own browser process lets clicks through
// (16 §8.2): Chromium's real popups and other apps' windows keep their input.
func TestWebviewPopupOnlyOwnWindowSizedPopup(t *testing.T) {
	main := rect{560, 256, 2000, 1136}
	browsers := map[uint32]bool{10: true, 20: false}
	const observed = 0x08280080 // the popup's ex-style as seen on Windows 11 (issue #29)
	cases := []struct {
		name string
		w    popupWindow
		want bool
	}{
		{"the popup", popupWindow{pid: 10, ex: observed, r: main}, true},
		{"select list", popupWindow{pid: 10, ex: observed, r: rect{600, 300, 800, 500}}, false},
		{"not layered", popupWindow{pid: 10, ex: wsExToolWindow, r: main}, false},
		{"another app", popupWindow{pid: 20, ex: observed, r: main}, false},
		{"unknown process", popupWindow{pid: 30, ex: observed, r: main}, false},
	}
	for _, c := range cases {
		if got := webviewPopup(c.w, main, browsers); got != c.want {
			t.Errorf("%s: webviewPopup = %v, want %v", c.name, got, c.want)
		}
	}
}

// With no window handle nothing is touched.
func TestPassThroughWebviewPopupNeedsWindow(t *testing.T) {
	if n := passThroughWebviewPopup(0, `C:\x`); n != 0 {
		t.Fatalf("passThroughWebviewPopup(0) = %d", n)
	}
}
