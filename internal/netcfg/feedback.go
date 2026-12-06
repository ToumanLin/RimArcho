package netcfg

import (
	"context"
	"crypto/tls"
	"net"
	"net/http"
	"time"
)

// FeedbackTCP (17 §2.2) keeps feedback delivery's application-owned retry
// budget separate from the default recovery/mirror chain. Ordinary TCP follows
// ProxyFor; ECH is direct-only and the feedback caller checks proxy policy before
// selecting it. A peer hint changes the connection address, not the TLS name.
func FeedbackTCP(cfg *tls.Config, peer string) *http.Transport {
	dialer := &net.Dialer{Timeout: 4 * time.Second, KeepAlive: 30 * time.Second}
	t := &http.Transport{
		ForceAttemptHTTP2:   true,
		TLSClientConfig:     cfg,
		IdleConnTimeout:     30 * time.Second,
		MaxIdleConnsPerHost: 2,
		DialContext: func(ctx context.Context, network, addr string) (net.Conn, error) {
			if peer != "" {
				addr = net.JoinHostPort(peer, "443")
			}
			return dialer.DialContext(ctx, network, addr)
		},
	}
	if cfg == nil {
		t.Proxy = ProxyFor
	}
	return t
}
