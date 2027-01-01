package netstudy

import (
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"sync/atomic"
	"time"

	"github.com/ToumanLin/RimArcho/internal/netcfg"
)

const MaxBytes = 2_000_000

var errStop = errors.New("study stopped")

// Reserve before I/O across all sockets, including WebSocket frames,
// TLS handshake, plan fetch and report upload. DNS and IP overhead excluded.
type budget struct {
	left    atomic.Int64
	stop    context.CancelFunc
	limited atomic.Bool
}
type socket struct {
	net.Conn
	b *budget
}

func (s socket) Read(p []byte) (int, error) { return s.b.io(p, s.Conn.Read) }
func (s socket) Write(p []byte) (int, error) {
	n, e := s.b.io(p, s.Conn.Write)
	if n < len(p) && e == nil {
		e = io.ErrShortWrite
	}
	return n, e
}
func (b *budget) io(p []byte, f func([]byte) (int, error)) (int, error) {
	if len(p) == 0 {
		return 0, nil
	}
	for {
		left := b.left.Load()
		if left <= 0 {
			b.stop()
			return 0, errStop
		}
		size := min(left, int64(len(p)))
		if !b.left.CompareAndSwap(left, left-size) {
			continue
		}
		n, e := f(p[:size])
		b.left.Add(size - int64(n))
		return n, e
	}
}

func (b *budget) limit() { b.limited.Store(true); b.stop() }

type guarded struct {
	generation netcfg.Generation
	base       *http.Transport
	b          *budget
}

func (g guarded) RoundTrip(r *http.Request) (*http.Response, error) {
	if r.URL.Scheme != "https" || r.URL.User != nil || g.b.limited.Load() {
		return nil, errStop
	}
	// A moved connection invalidates the entire pair, including the upload.
	if netcfg.NetworkGeneration() != g.generation {
		g.b.stop()
		return nil, errStop
	}
	if p, e := netcfg.ProxyFor(r); e != nil || p != nil {
		g.b.stop()
		return nil, errStop
	}
	res, e := g.base.RoundTrip(r)
	if e == nil && (res.StatusCode == 429 || res.Header.Get("Retry-After") != "" || res.StatusCode == 403 && res.Header.Get("X-RateLimit-Remaining") == "0") {
		g.b.limit()
		res.Body.Close()
		return nil, errStop
	}
	return res, e
}
func (b *budget) client() *http.Client {
	d := net.Dialer{Timeout: 3 * time.Second}
	tr := netcfg.StudyTransport(func(ctx context.Context, network, address string) (net.Conn, error) {
		c, e := d.DialContext(ctx, network, address)
		if e != nil {
			return nil, e
		}
		return socket{c, b}, nil
	})
	return &http.Client{Timeout: 5 * time.Second, Transport: guarded{base: tr, b: b, generation: netcfg.NetworkGeneration()}, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
}
func (g guarded) CloseIdleConnections() { g.base.CloseIdleConnections() }
