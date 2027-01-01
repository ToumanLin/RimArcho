package netcfg

import (
	"context"
	"net"
	"net/http"
	"time"
)

// StudyTransport is for direct, budgeted controls only. The guard checks
// ProxyFor on every request and stops rather than sampling a proxy or mirror.
func StudyTransport(dial func(context.Context, string, string) (net.Conn, error)) *http.Transport {
	tr := &http.Transport{MaxResponseHeaderBytes: 32768, DisableCompression: true, ResponseHeaderTimeout: 4 * time.Second, TLSHandshakeTimeout: 3 * time.Second, IdleConnTimeout: 5 * time.Second}
	tr.DialContext = dial
	return tr
}
