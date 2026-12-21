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

// HelloCut is how a Transport Research leg sends the ClientHello (17 §2.2). Every cut falls at
// the same byte, the middle of the server name, so the legs differ only in what they cut.
type HelloCut int

const (
	CutNone          HelloCut = iota
	CutRecordsWrites          // two TLS records, each in its own write (tcp-split)
	CutRecords                // two TLS records in one write (record1)
	CutWrites                 // one TLS record in two writes, helloCutGap apart (seg)
)

// helloCutGap keeps CutWrites' two halves from leaving in one TCP segment.
const helloCutGap = 20 * time.Millisecond

// StudyTCP is a direct TLS-over-TCP transport for one Transport Research trial that varies the
// path (17 §2.2): it connects to peer on port (443 when empty) and sends the ClientHello as cut
// says, inside the server name name. All are ordinary TLS: a server reassembles a handshake
// message across records and a stream across segments.
func StudyTCP(cfg *tls.Config, peer, port, name string, cut HelloCut) *http.Transport {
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
			if err != nil || cut == CutNone {
				return c, err
			}
			return &cutHello{Conn: c, name: name, cut: cut}, nil
		},
	}
}

// cutHello cuts the first TLS record it writes, the ClientHello.
type cutHello struct {
	net.Conn
	name string
	cut  HelloCut
	done bool
}

func (c *cutHello) Write(b []byte) (int, error) {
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
	at := n / 2
	if i := bytes.Index(body, []byte(c.name)); i >= 0 && c.name != "" {
		at = i + len(c.name)/2
	}
	if at <= 0 || at >= n {
		at = n / 2
	}
	record := func(part []byte) []byte {
		return append([]byte{0x16, b[1], b[2], byte(len(part) >> 8), byte(len(part))}, part...)
	}
	first, second := record(body[:at]), append(record(body[at:]), b[5+n:]...)
	switch c.cut {
	case CutRecords:
		first, second = append(first, second...), nil
	case CutWrites:
		first, second = b[:5+at], b[5+at:]
	}
	if _, err := c.Conn.Write(first); err != nil {
		return 0, err
	}
	if len(second) > 0 {
		if c.cut == CutWrites {
			time.Sleep(helloCutGap)
		}
		if _, err := c.Conn.Write(second); err != nil {
			return 0, err
		}
	}
	return len(b), nil
}
