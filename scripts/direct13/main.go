//go:build direct13

// Fixed public, read-only probes. No telemetry, redirects, credentials or persisted bodies.
package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptrace"
	"net/netip"
	"os"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/ToumanLin/RimArcho/internal/feedback"
)

type hints struct {
	IPs, Ranges []string
	ECH         []byte
	H3          bool
}
type sample struct {
	Site, Leg, Route, DNS, Stage, Result, HTTP string
	Round, Order, Status, Bytes                int
	DNSms, ReadyMS, HeadersMS, TotalMS         int64
	ECH, Challenge                             bool
	At                                         string
}

var raw, sum = feedback.Direct13Raw()

const lab = "www.loverslab.com"
const control = "feedback.zixianz.com"
const rawHost = "raw.githubusercontent.com"

var paths = map[string]string{lab: "/", control: "/health", rawHost: raw, "github.com": "/ToumanLin/RimArcho", "api.github.com": "/repos/ToumanLin/RimArcho"}

func allowed(name, ip string, h hints) bool {
	a, err := netip.ParseAddr(ip)
	if err != nil || !a.Is4() || !a.IsGlobalUnicast() || a.IsPrivate() {
		return false
	}
	if name == rawHost {
		return netip.MustParsePrefix("185.199.108.0/22").Contains(a)
	}
	if name == lab || name == control {
		return slices.Contains(h.IPs, ip)
	}
	for _, s := range h.Ranges {
		p, e := netip.ParsePrefix(s)
		if e == nil && p.Contains(a) {
			return true
		}
	}
	return false
}
func verdict(site string, status int, b []byte, challenge bool) string {
	if challenge {
		return "challenge"
	}
	if status != 200 && !(site == rawHost && status == 206) {
		return "status"
	}
	v := bytes.ToLower(b)
	switch site {
	case rawHost:
		if len(b) == 16384 && fmt.Sprintf("%x", sha256.Sum256(b)) == sum {
			return "ok"
		}
	case "api.github.com":
		var r struct {
			Full string `json:"full_name"`
		}
		if json.Unmarshal(b, &r) == nil && strings.EqualFold(r.Full, "ToumanLin/RimArcho") {
			return "ok"
		}
	case control:
		var r struct{ OK bool }
		if json.Unmarshal(b, &r) == nil && r.OK {
			return "ok"
		}
	default:
		if bytes.Contains(v, []byte("<title>just a moment")) {
			return "challenge"
		}
		marker := "toumanlin/rimarcho"
		if site == lab {
			marker = "loverslab"
		}
		if bytes.Contains(v, []byte("<html")) && bytes.Contains(v, []byte(marker)) {
			return "prefix-ok"
		}
	}
	return "invalid"
}
func get(s sample, peer string, ech []byte) sample {
	start := time.Now()
	rt, closeT := feedback.Direct13Transport(s.Site, peer, s.Leg, ech)
	defer closeT()
	ctx, cancel := context.WithTimeout(context.Background(), 6*time.Second)
	defer cancel()
	var handshake atomic.Bool
	var ready atomic.Int64
	ctx = httptrace.WithClientTrace(ctx, &httptrace.ClientTrace{TLSHandshakeStart: func() { handshake.Store(true) }, GotConn: func(httptrace.GotConnInfo) { ready.Store(time.Since(start).Milliseconds()) }})
	url := "https://" + s.Site + paths[s.Site]
	if s.Leg == "tcp-8443" {
		url = "https://" + control + ":8443/health"
	}
	req, _ := http.NewRequestWithContext(ctx, "GET", url, nil)
	req.Header.Set("User-Agent", "RimArcho-Transport-Research/1 (+https://github.com/ToumanLin/RimArcho)")
	req.Header.Set("Accept-Encoding", "identity")
	limit := int64(32768)
	if s.Site == rawHost {
		limit = 16384
		req.Header.Set("Range", "bytes=0-16383")
	}
	res, err := rt.RoundTrip(req)
	s.ReadyMS = ready.Load()
	if err == nil {
		defer res.Body.Close()
		s.HeadersMS = time.Since(start).Milliseconds()
		s.Status = res.StatusCode
		s.HTTP = res.Proto
		s.ECH = res.TLS != nil && res.TLS.ECHAccepted
		s.Challenge = res.Header.Get("Cf-Mitigated") == "challenge"
		b, e := io.ReadAll(io.LimitReader(res.Body, limit))
		s.Bytes = len(b)
		s.Stage = "body"
		s.Result = verdict(s.Site, s.Status, b, s.Challenge)
		if e != nil {
			s.Result = "read-error"
		}
		if len(ech) > 0 && !s.ECH {
			s.Result = "unconfirmed"
		}
	} else {
		s.Stage = "connect"
		if handshake.Load() {
			s.Stage = "tls"
		}
		if strings.HasPrefix(s.Leg, "quic") {
			s.Stage = "quic-handshake"
		}
		if s.ReadyMS > 0 {
			s.Stage = "headers"
		}
		s.Result = "error"
		var cert *tls.CertificateVerificationError
		var reject *tls.ECHRejectionError
		var ne net.Error
		switch {
		case errors.As(err, &cert):
			s.Result = "cert"
		case errors.As(err, &reject):
			s.Result = "ech-reject"
		case errors.As(err, &ne) && ne.Timeout():
			s.Result = "timeout"
		case strings.Contains(err.Error(), "reset"):
			s.Result = "reset"
		case strings.Contains(err.Error(), "EOF"):
			s.Result = "eof"
		case strings.Contains(err.Error(), "refused"):
			s.Result = "refused"
		}
	}
	s.TotalMS = time.Since(start).Milliseconds()
	return s
}
func trial(site string, h hints, round int) {
	begin := time.Now()
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
	answers, err := net.DefaultResolver.LookupIP(ctx, "ip4", site)
	cancel()
	base := sample{Site: site, Round: round, DNSms: time.Since(begin).Milliseconds(), DNS: "outside", Route: "reference"}
	if err != nil {
		base.DNS = "error"
	}
	var peers []string
	for _, a := range answers {
		ip := a.String()
		if allowed(site, ip, h) && !slices.Contains(peers, ip) {
			peers = append(peers, ip)
		}
	}
	slices.Sort(peers)
	if len(peers) > 0 {
		base.DNS = "ok"
		base.Route = "system"
	} else {
		for _, ip := range h.IPs {
			if allowed(site, ip, h) {
				peers = append(peers, ip)
			}
		}
	}
	legs := []string{"plain", "quic", "tcp-ech", "quic-ech", "tcp-8443", "split", "record1", "seg", "quic-noise", "nosni", "ip2"}
	k := (round - 1) * 4
	legs = append(slices.Clone(legs[k:]), legs[:k]...)
	var last time.Time
	for i, l := range legs {
		s := base
		s.Leg = l
		s.Order = i + 1
		s.Stage = "skip"
		var cfg []byte
		switch {
		case len(peers) == 0:
			s.Result = "no-address"
		case strings.Contains(l, "ech") && len(h.ECH) == 0:
			s.Result = "no-config"
		case l == "tcp-8443" && site != control:
			s.Result = "not-advertised"
		case l == "quic-noise" && !h.H3:
			s.Result = "no-h3-hint"
		case l == "ip2" && len(peers) < 2:
			s.Result = "no-second-ip"
		default:
			if strings.Contains(l, "ech") {
				cfg = h.ECH
			}
			peer := peers[0]
			if l == "ip2" {
				peer = peers[1]
			}
			time.Sleep(3*time.Second - time.Since(last))
			s.At = time.Now().UTC().Format(time.RFC3339)
			s = get(s, peer, cfg)
			last = time.Now()
		}
		json.NewEncoder(os.Stdout).Encode(s)
		if s.Status == 429 || s.Challenge || s.Result == "challenge" || s.Status == 403 {
			return
		}
	}
}
func main() {
	var m map[string]hints
	if err := json.NewDecoder(os.Stdin).Decode(&m); err != nil {
		panic(err)
	}
	if len(os.Args) == 2 && os.Args[1] == "hands" {
		hands(m[lab])
		return
	}
	for round := 1; round <= 3; round++ {
		var wg sync.WaitGroup
		for name := range paths {
			wg.Go(func() { trial(name, m[name], round) })
		}
		wg.Wait()
		if round != 3 {
			time.Sleep(12 * time.Second)
		}
	}
}
