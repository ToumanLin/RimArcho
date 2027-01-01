package netcfg

import (
	"errors"
	"net/http"
	"net/url"
	"time"
)

// PublicSteamBlocks isolates anonymous depot queries from mirrors, browser
// state and operation reporting. A configured proxy means use normal HTTPS
// delivery instead; never silently send the CDN permit through a proxy.
func PublicSteamBlocks() *http.Client {
	return &http.Client{
		Transport: NewPool(&http.Transport{
			Proxy:              directSteamBlock,
			DisableCompression: true, MaxIdleConnsPerHost: 4, IdleConnTimeout: 30 * time.Second, MaxResponseHeaderBytes: 16384,
		}),
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		Timeout:       6 * time.Second,
	}
}

func directSteamBlock(req *http.Request) (*url.URL, error) {
	if p, e := ProxyFor(req); p != nil || e != nil {
		return nil, errors.New("Steam cache requires direct delivery")
	}
	return nil, nil
}
