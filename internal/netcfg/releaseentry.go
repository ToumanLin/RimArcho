package netcfg

import (
	"context"
	"net/http"
	"strings"
	"time"
)

// ReleaseEntry bounds only the GitHub redirect hop when trusted fallback
// is configured. Do not shorten CDN transfers, API calls or manual downloads.
type ReleaseEntry struct{ Base http.RoundTripper }

func (e ReleaseEntry) RoundTrip(r *http.Request) (*http.Response, error) {
	if r.URL.Host != "github.com" || !eligibleAsset(r) || !strings.HasPrefix(r.URL.Path, "/ToumanLin/RimArcho/releases/download/") {
		return e.Base.RoundTrip(r)
	}
	res, cancel, err := assetHeaders(e.Base, r, 4*time.Second)
	if err != nil {
		return nil, err
	}
	res.Body = &cancelAsset{res.Body, cancel}
	return res, nil
}

func assetHeaders(base http.RoundTripper, r *http.Request, wait time.Duration) (*http.Response, context.CancelFunc, error) {
	ctx, cancel := context.WithCancel(r.Context())
	var timer *time.Timer
	if wait > 0 {
		// not scheduled: cap this hop before handing off to signed delivery.
		timer = time.AfterFunc(wait, cancel)
	}
	res, err := base.RoundTrip(r.Clone(ctx))
	if timer != nil && !timer.Stop() {
		if res != nil {
			res.Body.Close()
		}
		cancel()
		if r.Context().Err() != nil {
			return nil, nil, r.Context().Err()
		}
		return nil, nil, context.DeadlineExceeded
	}
	if err != nil {
		cancel()
		return nil, nil, err
	}
	return res, cancel, nil
}
