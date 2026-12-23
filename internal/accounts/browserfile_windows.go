package accounts

import (
	"fmt"
	"strings"

	"github.com/wailsapp/wails/v3/pkg/w32"
)

func (w *loginWindow) endFile(status string) {
	d := w.s.transfer
	if d.complete {
		return
	}
	d.complete = true
	fmt.Fprintln(d.out, status)
	w32.PostMessage(w.hwnd, w32.WM_CLOSE, 0, 0)
}

// The download operation, not NavigationCompleted, owns the final result.
// COM slots correspond to WebView2.h ICoreWebView2DownloadOperation.
func (w *loginWindow) acceptFile(args *comObject) bool {
	d := w.s.transfer
	if w.downloadStarted || d.complete || w.closing {
		return false
	}
	var op *comObject
	if args.call(3, ptr(&op)) != 0 || op == nil {
		return false
	}
	defer op.release()
	raw := comString(op, 9)
	if blockedNavigation(raw, false) {
		if externalFileURL(raw) {
			w.endFile(handoff(raw))
		}
		return false
	}
	if !sameFilePage(d.page, strings.Split(comString(w.web, 4), "?")[0]) || !strings.HasSuffix(strings.ToLower(comString(args, 6)), ".zip") {
		w.endFile("failed")
		return false
	}
	var total, token int64
	if op.call(12, ptr(&total)) != 0 || total > maxBrowserFile || args.call(7, ptr(wide(d.path))) != 0 || args.call(9, 1) != 0 {
		w.endFile("failed")
		return false
	}
	update := w.keep(func(_ uintptr, _ *comObject) uintptr {
		if d.complete || w.closing {
			return 0
		}
		var n int64
		if op.call(13, ptr(&n)) != 0 || n > maxBrowserFile {
			w.endFile("failed")
			op.call(18)
			return 0
		}
		fmt.Fprintln(d.out, n, total)
		switch comInt(op, 16) {
		case 1:
			w.endFile("failed")
		case 2:
			if n > 0 && (total <= 0 || total == n) {
				w.endFile("complete")
			} else {
				w.endFile("failed")
			}
		}
		return 0
	})
	if op.call(7, ptr(update), ptr(&token)) != 0 || op.call(3, ptr(update), ptr(&token)) != 0 {
		w.endFile("failed")
		return false
	}
	op.call(1)
	w.releaseDownload = op.release
	w.cancelDownload = func() { op.call(18) }
	w.downloadStarted = true
	fmt.Fprintln(d.out, 0, total)
	w32.ShowWindow(w.hwnd, w32.SW_HIDE)
	return true
}
