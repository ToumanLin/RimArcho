package gui

import (
	"errors"
	"fmt"
	"time"

	"github.com/ToumanLin/RimArcho/internal/accounts"
	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/netcfg"
	"github.com/ToumanLin/RimArcho/internal/view"
)

func (s *API) fileProgress(task string, browser bool) func(int64, int64) {
	phase := view.T("Requesting the file from LoversLab…")
	if browser {
		phase = view.T("Choose a ZIP file in WebView2")
	}
	s.tasks.Update(task, func(t *app.Task) { t.Phase = phase })
	var start, last time.Time
	return func(n, total int64) {
		if start.IsZero() {
			start = time.Now()
		}
		if (total <= 0 || n < total) && time.Since(last) < 300*time.Millisecond {
			return
		}
		last = time.Now()
		sec := time.Since(start).Seconds()
		line := fmt.Sprintf("%.2f MiB", float64(n)/(1<<20))
		if total > 0 {
			line += fmt.Sprintf(" / %.2f MiB", float64(total)/(1<<20))
		}
		if sec >= 1 && n > 0 {
			line += fmt.Sprintf("    %.0f KiB/s", float64(n)/1024/sec)
			if total > n {
				line += fmt.Sprintf("    ~%.0f s", float64(total-n)*sec/float64(n))
			}
		}
		s.tasks.Update(task, func(t *app.Task) {
			t.Phase = view.T("Downloading") + "    " + line
			t.Frac = 0
			if total > 0 {
				t.Frac = min(0.99, float64(n)/float64(total))
			}
		})
	}
}

func (s *API) browserFile(a *app.App, page string, progress func(int64, int64)) (string, error) {
	s.mu.Lock()
	transport, _ := s.a.OperationClient("file").Transport.(netcfg.TransferTransport)
	s.mu.Unlock()
	observation := netcfg.NewBrowserFile()
	path, err := accounts.BrowserFile(a.AccountsDir(), page, func(n, total int64) { observation.Bytes(n); progress(n, total) })
	if transport.Emit != nil {
		result := "ok"
		switch {
		case errors.Is(err, accounts.ErrExternalFile):
			result = "external"
		case errors.Is(err, accounts.ErrFileCanceled):
			result = "canceled"
		case err != nil:
			result = "error"
		}
		if p, ok := observation.End(result); ok {
			transport.Emit(p)
		}
	}
	return path, err
}
