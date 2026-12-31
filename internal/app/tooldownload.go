package app

import (
	"io"
	"net/http"
	"time"

	"github.com/ToumanLin/RimArcho/internal/netcfg"
)

// downloadWindow is how long a large download may stand still (17 §2.2).
var downloadWindow time.Duration = netcfg.StallWindow

// steadyGet downloads src without a limit on its whole length; it ends when nothing moves.
func (a *App) steadyGet(src string) (*http.Response, error) {
	req, err := http.NewRequestWithContext(a.subscriptionContext(), "GET", src, nil)
	if err != nil {
		return nil, err
	}
	return a.steadyDo(req)
}

func (a *App) steadyDo(req *http.Request) (*http.Response, error) {
	return netcfg.SteadyDo(a.httpClient(), req, downloadWindow, netcfg.StallBytes)
}

// steadyClient is steadyDo for a package with a client of its own (selfupdate).
func steadyClient(c *http.Client, req *http.Request) (*http.Response, error) {
	copy := *c
	copy.Transport = netcfg.AssetTransport{Base: c.Transport}
	return netcfg.SteadyDo(&copy, req, downloadWindow, netcfg.StallBytes)
}

type downloadCounter struct {
	done, total int64
	progress    func(int64, int64)
}

func (c *downloadCounter) Write(b []byte) (int, error) {
	c.done += int64(len(b))
	c.progress(c.done, c.total)
	return len(b), nil
}

func readToolDownload(resp *http.Response, progress func(int64, int64)) ([]byte, error) {
	var r io.Reader = io.LimitReader(resp.Body, 64<<20)
	if progress != nil {
		progress(0, resp.ContentLength)
		r = io.TeeReader(r, &downloadCounter{total: resp.ContentLength, progress: progress})
	}
	return io.ReadAll(r)
}
