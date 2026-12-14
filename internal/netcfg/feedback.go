package netcfg

import (
	"bytes"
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

// StudyTCP is a direct TLS-over-TCP transport for one Transport Research trial that varies the
// path (17 §2.2): it connects to peer on port (443 when empty) and, when split is set, sends
// the ClientHello as two TLS records cut inside the server name split, each in its own write.
// Both are ordinary TLS: a server reassembles a handshake message across records.
func StudyTCP(cfg *tls.Config, peer, port, split string) *http.Transport {
	if port == "" {
		port = "443"
	}
	dialer := &net.Dialer{Timeout: 4 * time.Second}
	return &http.Transport{
		ForceAttemptHTTP2: true,
		TLSClientConfig:   cfg,
		IdleConnTimeout:   30 * time.Second,
		DialContext: func(ctx context.Context, network, addr string) (net.Conn, error) {
			if peer != "" {
				_, p, err := net.SplitHostPort(addr)
				if err != nil {
					return nil, err
				}
				addr = net.JoinHostPort(peer, p)
			}
			c, err := dialer.DialContext(ctx, network, addr)
			if err != nil || split == "" {
				return c, err
			}
			return &splitHello{Conn: c, name: split}, nil
		},
	}
}

// splitHello cuts the first TLS record it writes, the ClientHello, into two records.
type splitHello struct {
	net.Conn
	name string
	done bool
}

func (c *splitHello) Write(b []byte) (int, error) {
	if c.done {
		return c.Conn.Write(b)
	}
	c.done = true
	if len(b) < 7 || b[0] != 0x16 {
		return c.Conn.Write(b)
	}
	n := int(b[3])<<8 | int(b[4])
	if n < 2 || len(b) < 5+n {
		return c.Conn.Write(b)
	}
	body := b[5 : 5+n]
	cut := n / 2
	if i := bytes.Index(body, []byte(c.name)); i >= 0 {
		cut = i + len(c.name)/2
	}
	if cut <= 0 || cut >= n {
		cut = n / 2
	}
	for _, part := range [][]byte{body[:cut], body[cut:]} {
		record := append([]byte{0x16, b[1], b[2], byte(len(part) >> 8), byte(len(part))}, part...)
		if _, err := c.Conn.Write(record); err != nil {
			return 0, err
		}
	}
	if rest := b[5+n:]; len(rest) > 0 {
		if _, err := c.Conn.Write(rest); err != nil {
			return 0, err
		}
	}
	return len(b), nil
}
