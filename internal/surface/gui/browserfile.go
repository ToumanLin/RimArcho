//go:build windows || cgo

package gui

import (
	"archive/zip"
	"errors"
	"fmt"
	"io"
	"os"
	"time"

	"github.com/ToumanLin/RimArcho/internal/accounts"
	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/netcfg"
	"github.com/ToumanLin/RimArcho/internal/view"
)

func (s *API) fileProgress(task, source string) func(int64, int64) {
	phase := view.T("Requesting the file from LoversLab…")
	if source == "GitGud" {
		phase = view.T("Download ZIP from GitGud")
	}
	if source == "WebView2" {
		phase = view.T("Choose a ZIP file in WebView2")
	}
	s.tasks.Update(task, func(t *app.Task) { t.Phase = phase; t.Transfer = &app.SiteTransfer{Source: source} })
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
			t.Transfer = &app.SiteTransfer{Source: source, Bytes: n, Total: total}
			t.Phase = view.T("Downloading") + "    " + line
			t.Frac = 0
			if total > 0 {
				t.Frac = min(0.99, float64(n)/float64(total))
			}
		})
	}
}

func (s *API) siteDelivery(source, action string) func(string, int64) {
	s.mu.Lock()
	defer s.mu.Unlock()
	switch source {
	case "GitGud":
		return s.a.BeginFileDelivery("gitgud", "archive", action)
	case "WebView2":
		return s.a.BeginFileDelivery("loverslab", "browser", action)
	default:
		return s.a.BeginFileDelivery("loverslab", "site", action)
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
		transport.FinishBrowserFile(observation, result)
	}
	return path, err
}

func checkSiteZIP(path string) bool {
	z, e := zip.OpenReader(path)
	if e != nil {
		return false
	}
	defer z.Close()
	if len(z.File) == 0 || len(z.File) > 100000 {
		return false
	}
	remaining := int64(2 << 30)
	for _, f := range z.File {
		if f.UncompressedSize64 > uint64(remaining) {
			return false
		}
		r, e := f.Open()
		if e != nil {
			return false
		}
		n, e := io.Copy(io.Discard, io.LimitReader(r, remaining+1))
		r.Close()
		if e != nil || n > remaining {
			return false
		}
		remaining -= n
	}
	return true
}
func (s *API) installSiteZIP(a *app.App, task, page, path, ref string) error {
	st, e := os.Stat(path)
	if e != nil {
		return accounts.ErrFileInterrupted
	}
	mark := func(state, phase string) {
		s.tasks.Update(task, func(t *app.Task) {
			data := *t.Transfer
			data.Check = state
			data.Bytes = st.Size()
			data.Total = st.Size()
			t.Transfer = &data
			t.Phase = phase
		})
	}
	mark("checking", view.T("Download complete. Checking the archive…"))
	if !checkSiteZIP(path) {
		mark("fail", view.T("Verification failed"))
		return errors.New(view.T("Verification failed"))
	}
	mark("ok", view.T("Installing"))
	_, e = a.InstallLoversLabFile(page, path, ref, false)
	return e
}
