package feedback

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptrace"
	"net/url"
	"slices"
	"sync/atomic"
	"time"

	"github.com/ToumanLin/RimArcho/internal/netcfg"
)

const researchOrigin = "https://" + primaryFeedbackHost
const researchAgent = "RimArcho-Transport-Research/1"

// TransportStudy is deliberately independent of feedback and usage data (17 §2.2).
type TransportStudy struct {
	LanguageGroup string           `json:"lang_group,omitempty"`
	Sample        string           `json:"sample,omitempty"`
	Version       int              `json:"version"`
	DNS           string           `json:"dns"`
	Config        string           `json:"config"`
	DNSLatency    string           `json:"dns_latency"`
	ConfigLatency string           `json:"config_latency"`
	Trials        [4]ResearchTrial `json:"trials"`
}

type ResearchTrial struct {
	Stage     string `json:"stage"`
	Result    string `json:"result"`
	Latency   string `json:"latency"`
	Handshake string `json:"handshake_latency,omitempty"`
	Headers   string `json:"headers_latency,omitempty"`
}

func newStudy() TransportStudy {
	s := TransportStudy{Version: 1, DNS: "error", Config: "skipped", ConfigLatency: "none"}
	for i := range s.Trials {
		s.Trials[i] = ResearchTrial{Stage: "skipped", Result: "skipped", Latency: "none"}
	}
	return s
}

// RunTransportStudy compares TCP, QUIC v1, TCP+ECH, QUIC v1+ECH against
// one system-resolved address of the official relay. It does not upload.
func RunTransportStudy(ctx context.Context) TransportStudy {
	s := runTransportStudy(ctx, func(ctx context.Context) (string, error) {
		addrs, err := net.DefaultResolver.LookupIPAddr(ctx, primaryFeedbackHost)
		if err != nil {
			return "", err
		}
		for _, a := range addrs {
			if a.IP.IsGlobalUnicast() && !a.IP.IsPrivate() {
				return a.IP.String(), nil
			}
		}
		return "", errors.New("no public address")
	}, studyConfig, studyTrial)
	s.LanguageGroup = NetworkLanguageGroup()
	return s
}

// TransportResearchIsDirect respects the configured proxy for automatic studies.
func TransportResearchIsDirect() bool {
	req, _ := http.NewRequest(http.MethodGet, researchOrigin+"/health", nil)
	proxy, err := netcfg.ProxyFor(req)
	return err == nil && proxy == nil
}

func runTransportStudy(ctx context.Context, resolve func(context.Context) (string, error),
	config func(context.Context, string) (echBootstrap, string),
	trial func(context.Context, string, bool, []byte) ResearchTrial) TransportStudy {
	s := newStudy()
	start := time.Now()
	q, cancel := context.WithTimeout(ctx, 3*time.Second)
	peer, err := resolve(q)
	s.DNSLatency = researchBand(time.Since(start))
	if researchFailure(err) == "timeout" {
		s.DNS = "timeout"
	}
	cancel()
	if err != nil || ctx.Err() != nil {
		return s
	}
	s.DNS = "ok"
	start = time.Now()
	boot, source := config(ctx, peer)
	s.Config = source
	s.ConfigLatency = researchBand(time.Since(start))
	for i := range s.Trials {
		var use []byte
		if i >= 2 && time.Now().Before(boot.expiry) {
			use = boot.config
		}
		if ctx.Err() == nil && (i < 2 || len(use) != 0) {
			s.Trials[i] = trial(ctx, peer, i%2 == 1, use)
		}
	}
	return s
}

func studyConfig(ctx context.Context, peer string) (echBootstrap, string) {
	u, _ := url.Parse(researchOrigin)
	// Query only the same authenticated relay. TCP is independent of the
	// availability of UDP so one failure need not suppress all ECH controls.
	t := tcpECHDirect(primaryFeedbackHost, peer, nil)
	defer t.CloseIdleConnections()
	q, cancel := context.WithTimeout(ctx, 4*time.Second)
	req, _ := http.NewRequestWithContext(q, http.MethodGet, researchOrigin+"/ech-config", nil)
	req.Header.Set("User-Agent", researchAgent)
	res, err := strictClient(t).Do(req)
	if err == nil {
		if res.StatusCode == http.StatusOK {
			if b, ok := parseECHBootstrap(res.Body, primaryFeedbackHost, time.Now()); ok {
				res.Body.Close()
				cancel()
				return b, "tcp"
			}
		}
		res.Body.Close()
	}
	cancel()
	if b, err := bootstrapH3(ctx, u, peer, researchAgent); err == nil && len(b.config) > 0 {
		return b, "quic"
	}
	return echBootstrap{}, "unavailable"
}

func studyTrial(ctx context.Context, peer string, quic bool, cfg []byte) ResearchTrial {
	var rt http.RoundTripper
	if quic {
		t := h3Direct(primaryFeedbackHost, peer, cfg)
		defer t.Close()
		rt = t
	} else {
		t := tcpECHDirect(primaryFeedbackHost, peer, cfg)
		defer t.CloseIdleConnections()
		rt = t
	}
	q, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	start := time.Now()
	var tlsStart atomic.Bool
	var handshake atomic.Int64
	q = httptrace.WithClientTrace(q, &httptrace.ClientTrace{
		TLSHandshakeStart: func() { tlsStart.Store(true) },
		GotConn:           func(httptrace.GotConnInfo) { handshake.CompareAndSwap(0, int64(time.Since(start))+1) },
	})
	req, _ := http.NewRequestWithContext(q, http.MethodGet, researchOrigin+"/health", nil)
	req.Header.Set("User-Agent", researchAgent)
	res, err := strictClient(rt).Do(req)
	trace := ResearchTrial{}
	stage, result := "connect", researchFailure(err)
	if quic {
		stage = "quic-handshake"
	}
	if !quic && tlsStart.Load() {
		stage = "tls"
	}
	if ready := handshake.Load(); ready != 0 {
		stage = "headers"
		trace.Handshake = researchBand(time.Duration(ready - 1))
	}
	var reject *tls.ECHRejectionError
	if errors.As(err, &reject) {
		stage, result = "ech", "rejected"
	}
	if err == nil {
		trace.Headers = researchBand(time.Since(start))
		defer res.Body.Close()
		var health struct {
			OK bool `json:"ok"`
		}
		b, readErr := io.ReadAll(io.LimitReader(res.Body, 4097))
		switch {
		case len(cfg) != 0 && (res.TLS == nil || !res.TLS.ECHAccepted):
			stage, result = "ech", "unconfirmed"
		case res.StatusCode != http.StatusOK:
			stage, result = "http", "status"
		case readErr != nil:
			stage, result = "body", researchFailure(readErr)
		case len(b) > 4096 || json.Unmarshal(b, &health) != nil || !health.OK:
			stage, result = "body", "invalid"
		default:
			stage, result = "body", "ok"
		}
	}
	trace.Stage, trace.Result, trace.Latency = stage, result, researchBand(time.Since(start))
	return trace
}

func researchBand(elapsed time.Duration) string {
	switch {
	case elapsed < 250*time.Millisecond:
		return "lt250ms"
	case elapsed < time.Second:
		return "lt1s"
	case elapsed < 3*time.Second:
		return "lt3s"
	}
	return "gte3s"
}

func researchFailure(err error) string {
	var timeout net.Error
	switch {
	case errors.Is(err, context.Canceled):
		return "canceled"
	case errors.Is(err, context.DeadlineExceeded) || errors.As(err, &timeout) && timeout.Timeout():
		return "timeout"
	default:
		return "error"
	}
}

// SendTransportStudy sends one explicitly selected report. Decode only the
// fixed schema and re-encode it; no text from a report file goes out verbatim.
func SendTransportStudy(ctx context.Context, r io.Reader) error {
	var wire struct {
		LanguageGroup string          `json:"lang_group,omitempty"`
		Sample        string          `json:"sample,omitempty"`
		Version       int             `json:"version"`
		DNS           string          `json:"dns"`
		Config        string          `json:"config"`
		DNSLatency    string          `json:"dns_latency"`
		ConfigLatency string          `json:"config_latency"`
		Trials        []ResearchTrial `json:"trials"`
	}
	b, err := io.ReadAll(io.LimitReader(r, 1025))
	if err != nil || len(b) > 1024 {
		return errors.New("invalid transport report")
	}
	d := json.NewDecoder(bytes.NewReader(b))
	d.DisallowUnknownFields()
	if d.Decode(&wire) != nil || d.Decode(new(any)) != io.EOF || wire.Version != 1 || len(wire.Trials) != 4 ||
		!slices.Contains([]string{"", "zh-Hans", "other"}, wire.LanguageGroup) ||
		!slices.Contains([]string{"ok", "timeout", "error"}, wire.DNS) ||
		!slices.Contains([]string{"tcp", "quic", "unavailable", "skipped"}, wire.Config) ||
		!validResearchBand(wire.DNSLatency) || wire.ConfigLatency != "none" && !validResearchBand(wire.ConfigLatency) {
		return errors.New("invalid transport report")
	}
	wire.Sample = "manual"
	for _, t := range wire.Trials {
		if !slices.Contains([]string{"skipped", "connect", "quic-handshake", "tls", "ech", "headers", "http", "body"}, t.Stage) ||
			!slices.Contains([]string{"skipped", "canceled", "error", "timeout", "rejected", "unconfirmed", "status", "invalid", "ok"}, t.Result) ||
			(t.Latency != "none" && !validResearchBand(t.Latency)) ||
			(t.Handshake != "" && !validResearchBand(t.Handshake)) ||
			(t.Headers != "" && !validResearchBand(t.Headers)) {
			return errors.New("invalid transport report")
		}
	}
	b, _ = json.Marshal(wire)
	return uploadTransportStudy(ctx, b)
}

func UploadTransportStudy(ctx context.Context, study TransportStudy) error {
	b, err := json.Marshal(study)
	if err != nil {
		return err
	}
	return uploadTransportStudy(ctx, b)
}

func uploadTransportStudy(ctx context.Context, b []byte) error {
	q, cancel := context.WithTimeout(ctx, 6*time.Second)
	defer cancel()
	req, _ := http.NewRequestWithContext(q, http.MethodPost, researchOrigin+"/transport-research/v1", bytes.NewReader(b))
	req.GetBody = nil
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", researchAgent)
	t := netcfg.FeedbackTCP(nil, "")
	defer t.CloseIdleConnections()
	res, err := strictClient(t).Do(req)
	if err != nil {
		return errors.New("transport report could not reach the collector; keep the file to retry")
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusNoContent {
		return fmt.Errorf("transport collector returned HTTP %d; keep the file to retry", res.StatusCode)
	}
	return nil
}

func validResearchBand(s string) bool {
	return slices.Contains([]string{"lt250ms", "lt1s", "lt3s", "gte3s"}, s)
}
