//go:build direct13

package main

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"net"
	"net/http"
	"os"
	"time"

	"github.com/ToumanLin/RimArcho/internal/feedback"
	"github.com/quic-go/quic-go/http3"
)

// Compare the reference addresses without sending HTTP, cookies or challenge responses.
func handshake(peer, leg string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 6*time.Second)
	defer cancel()
	rt, done := feedback.Direct13Transport(lab, peer, leg, nil)
	defer done()
	if h, ok := rt.(*http3.Transport); ok {
		cfg := h.TLSClientConfig.Clone()
		cfg.NextProtos = []string{"h3"}
		c, e := h.Dial(ctx, net.JoinHostPort(peer, "443"), cfg, h.QUICConfig)
		if e != nil {
			return "", e
		}
		defer c.CloseWithError(0, "")
		return c.ConnectionState().TLS.NegotiatedProtocol, nil
	}
	t := rt.(*http.Transport)
	c, e := t.DialContext(ctx, "tcp", net.JoinHostPort(lab, "443"))
	if e != nil {
		return "", e
	}
	defer c.Close()
	cfg := t.TLSClientConfig.Clone()
	cfg.NextProtos = []string{"h2", "http/1.1"}
	tc := tls.Client(c, cfg)
	if e = tc.HandshakeContext(ctx); e != nil {
		return "", e
	}
	defer tc.Close()
	return tc.ConnectionState().NegotiatedProtocol, nil
}

func hands(h hints) {
	if len(h.IPs) < 2 || !allowed(lab, h.IPs[0], h) || !allowed(lab, h.IPs[1], h) || !h.H3 {
		panic("incomplete reference")
	}
	legs := []string{"plain", "quic", "split", "record1", "seg", "ip2", "quic-noise", "nosni"}
	for r := 1; r <= 3; r++ {
		for i := range legs {
			l := legs[(i+3*(r-1))%len(legs)]
			peer := h.IPs[0]
			if l == "ip2" {
				peer = h.IPs[1]
			}
			s := sample{Site: lab, Leg: l, Round: r, Order: i + 1, Route: "reference", Stage: "handshake-only", Result: "error"}
			begin := time.Now()
			s.At = begin.UTC().Format(time.RFC3339)
			proto, e := handshake(peer, l)
			if e == nil && proto != "" {
				s.Result = "negotiated"
				s.HTTP = proto
			}
			if x, ok := e.(net.Error); ok && x.Timeout() {
				s.Result = "timeout"
			}
			s.TotalMS = time.Since(begin).Milliseconds()
			json.NewEncoder(os.Stdout).Encode(s)
			time.Sleep(2 * time.Second)
		}
	}
}
