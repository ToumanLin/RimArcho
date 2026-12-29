package feedback

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math/rand/v2"
	"net"
	"net/http"
	"net/http/httptrace"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	"github.com/ToumanLin/RimArcho/internal/netcfg"
)

const researchOrigin = "https://" + primaryFeedbackHost
const researchAgent = "RimArcho-Transport-Research/1"

// MainlandHost is the mainland ingress's host name (feedback-relay/ingress, 17 §2.2
// "Mainland ingress"): a Transport Research target of its own and, when the player allows
// it, the feedback route after the relay failed. Empty turns both off. Tests set it to a
// local server.
//
// It is the VPS's IP address, not a name: a domain without an ICP filing is blocked by
// name (SNI) on a mainland server, and a connection to an address names nothing. TLS is
// checked against MainlandPin, the server's key, instead of a CA (mainlandTLS).
//
// The address is not written out (mainlandAddr): text and binary searches for it find
// nothing. That stops scrapers, not a reader of this code or of the player's traffic.
var MainlandHost = mainlandAddr("7927d80d")

// MainlandPin is the base64 SHA-256 of the ingress certificate's public key (SPKI). The key
// lives only on the VPS (/etc/rimarcho-ingress/key.pem) and must not change while releases
// carry this pin.
var MainlandPin = "ZIBfU6pkpvSYHeRLQdpgm0lebr6EvQPawHTUsg1bIrw="

// MainlandTarget names studies of MainlandHost. A study's target is its stratum: the
// collector counts each target under its own bins and never adds one to another.
const MainlandTarget = "bj"

// TransportStudy carries the daily ID only for automatic dual opt-in reports (17 §2.2).
type TransportStudy struct {
	Build     string         `json:"build,omitempty"`
	Family    string         `json:"family,omitempty"`
	Alternate *ResearchTrial `json:"alternate,omitempty"`
	First     string         `json:"first,omitempty"`

	InstallID     string           `json:"install_id,omitempty"`
	Beijing       string           `json:"beijing,omitempty"`
	LanguageGroup string           `json:"lang_group,omitempty"`
	Target        string           `json:"target,omitempty"`
	Sample        string           `json:"sample,omitempty"`
	Version       int              `json:"version"`
	DNS           string           `json:"dns"`
	Config        string           `json:"config"`
	DNSLatency    string           `json:"dns_latency"`
	ConfigLatency string           `json:"config_latency"`
	Trials        [4]ResearchTrial `json:"trials"`
	// Extra holds the further legs (studyLegs[4:]; versions 2 and 3 had only the first two):
	// the relay's study has them, the mainland ingress's (no server name, one port) omits them.
	Extra []ResearchTrial `json:"extra,omitempty"`
	// Order is the order version 4 ran studyLegs in, controls included: their indices, first to
	// last. Alternate runs beside the plain QUIC leg, at its position (First says which led).
	Order string `json:"order,omitempty"`
	// UploadVia names the way this upload went (uploadRoutes), set on each try, never by the
	// study. Unsent counts the automatic studies of earlier rounds that could not be sent:
	// "0", "1" or "2+" (the app keeps the number, never the studies; 17 §2.2).
	UploadVia string `json:"upload_via,omitempty"`
	Unsent    string `json:"unsent,omitempty"`
	// reached is how this round reached the relay, for the upload; never on the wire.
	reached studyReach
}

// studyReach is what a relay study found working: TCP+ECH with its configuration, and QUIC
// v1 on a peer. The upload tries those first (uploadRoutes).
type studyReach struct {
	peer     string
	ech      []byte // the configuration TCP+ECH worked with; empty when it did not
	quicPeer string // the peer QUIC v1 worked on; empty when it did not
}

// researchLeg is one way a trial reaches the target.
type researchLeg struct {
	quic  bool
	ech   bool
	port  string // empty: 443
	cut   netcfg.HelloCut
	noise bool // quic: a random datagram from the same socket first (h3Noise)
}

// studyLegs fixes wire slots, not execution order: a study shuffles all it runs, so a leg that
// sets off residual blocking is as likely to come after a control as before it (17 §2.2).
var studyLegs = [...]researchLeg{{}, {quic: true}, {ech: true}, {quic: true, ech: true}, {port: "8443"},
	{cut: netcfg.CutRecordsWrites}, {cut: netcfg.CutRecords}, {cut: netcfg.CutWrites}, {quic: true, noise: true}}

// ExtraLegNames name studyLegs[4:] on the wire's bins (feedback-relay/transport-research.mjs).
var ExtraLegNames = [...]string{"tcp-8443", "tcp-split", "tcp-record1", "tcp-seg", "quic-noise"}

// legacyExtras is how many extra legs versions 2 and 3 carry.
const legacyExtras = 2

type ResearchTrial struct {
	HTTP      string `json:"http,omitempty"`
	Stage     string `json:"stage"`
	Result    string `json:"result"`
	Latency   string `json:"latency"`
	Handshake string `json:"handshake_latency,omitempty"`
	Headers   string `json:"headers_latency,omitempty"`
}

func newStudy() TransportStudy {
	s := TransportStudy{Version: 3, DNS: "error", Config: "skipped", ConfigLatency: "none"}
	for i := range s.Trials {
		s.Trials[i] = ResearchTrial{Stage: "skipped", Result: "skipped", Latency: "none"}
	}
	return s
}

// RunTransportStudy compares TCP, QUIC v1, TCP+ECH, QUIC v1+ECH against
// the official relay, pairing plain QUIC across families when available. It does not upload.
func RunTransportStudy(ctx context.Context) TransportStudy {
	q, cancel := context.WithTimeout(ctx, manualStudyBudget)
	defer cancel()
	return studyHost(q, primaryFeedbackHost)
}

// RunTransportStudies runs the relay's study, then one per further target (MainlandHost
// once it is set), each against its own host with the same budgets. Each comes back as a
// study of its own, to be sent on its own: the relay includes the two comparable Beijing outcomes.
func RunTransportStudies(ctx context.Context) []TransportStudy {
	return runStudies(ctx, studyHost)
}

// studyBudget bounds one target's study. Each target has its own, and each upload its own
// (uploadTransportStudy), so a target that hangs never takes another's time.
const manualStudyBudget = time.Minute

var studyBudget = 30 * time.Second

func runStudies(ctx context.Context, study func(context.Context, string) TransportStudy) []TransportStudy {
	one := func(host string) TransportStudy {
		q, cancel := context.WithTimeout(ctx, studyBudget)
		defer cancel()
		return study(q, host)
	}
	out := []TransportStudy{one(primaryFeedbackHost)}
	if MainlandHost != "" && ctx.Err() == nil {
		s := one(MainlandHost)
		s.Target = MainlandTarget
		// Carry the two comparable outcomes in the relay report itself. Never join by ID or day.
		slot := func(t ResearchTrial) string {
			switch t.Result {
			case "ok":
				return "ok"
			case "skipped", "":
				return "skip"
			default:
				return "fail"
			}
		}
		out[0].Beijing = slot(s.Trials[0]) + "/" + slot(s.Trials[1])
		// Every study goes to the relay: the mainland one by the ways the relay's study found.
		s.reached = out[0].reached
		out = append(out, s)
	}
	return out
}

type studyPeers struct{ primary, alternate string }

// Keep resolver preference for all existing legs. Never send an address on the wire.
func selectStudyPeers(addrs []net.IPAddr) (studyPeers, error) {
	var peers studyPeers
	for _, a := range addrs {
		ip := a.IP
		if !ip.IsGlobalUnicast() || ip.IsPrivate() || a.Zone != "" {
			continue
		}
		if peers.primary == "" {
			peers.primary = ip.String()
			continue
		}
		if (ip.To4() == nil) != (net.ParseIP(peers.primary).To4() == nil) {
			peers.alternate = ip.String()
			break
		}
	}
	if peers.primary == "" {
		return peers, errors.New("no public address")
	}
	return peers, nil
}

func studyHost(ctx context.Context, host string) TransportStudy {
	s := runTransportStudy(ctx, func(ctx context.Context) (studyPeers, error) {
		addrs, err := net.DefaultResolver.LookupIPAddr(ctx, host)
		if err != nil {
			return studyPeers{}, err
		}
		return selectStudyPeers(addrs)
	}, func(ctx context.Context, peer string) (echBootstrap, string) {
		return studyConfig(ctx, host, peer)
	}, func(ctx context.Context, peer string, leg researchLeg, cfg []byte) ResearchTrial {
		return studyTrial(ctx, host, peer, leg, cfg)
	}, host == primaryFeedbackHost)
	s.LanguageGroup = NetworkLanguageGroup()
	return s
}

// TransportResearchIsDirect respects the configured proxy for automatic studies: every
// target must be reached directly.
func TransportResearchIsDirect() bool {
	for _, host := range []string{primaryFeedbackHost, MainlandHost} {
		if host == "" {
			continue
		}
		req, _ := http.NewRequest(http.MethodGet, "https://"+host+"/health", nil)
		if proxy, err := netcfg.ProxyFor(req); err != nil || proxy != nil {
			return false
		}
	}
	return true
}

func runTransportStudy(ctx context.Context, resolve func(context.Context) (studyPeers, error),
	config func(context.Context, string) (echBootstrap, string),
	trial func(context.Context, string, researchLeg, []byte) ResearchTrial, extra bool) TransportStudy {
	s := newStudy()
	if extra {
		s.Version = 4
		s.Extra = make([]ResearchTrial, len(ExtraLegNames))
		for i := range s.Extra {
			s.Extra[i] = ResearchTrial{Stage: "skipped", Result: "skipped", Latency: "none"}
		}
	}
	start := time.Now()
	q, cancel := context.WithTimeout(ctx, 3*time.Second)
	peers, err := resolve(q)
	s.DNSLatency = researchBand(time.Since(start))
	if researchFailure(err) == "timeout" {
		s.DNS = "timeout"
	}
	cancel()
	if err != nil || ctx.Err() != nil {
		return s
	}
	peer := peers.primary
	s.Family = "v4"
	if net.ParseIP(peer).To4() == nil {
		s.Family = "v6"
	}
	if peers.alternate != "" {
		skipped := s.Trials[1]
		s.Alternate = &skipped
		s.First = s.Family
		if rand.IntN(2) == 0 {
			s.First = otherFamily(s.Family)
		}
	}
	s.DNS = "ok"
	start = time.Now()
	boot, source := config(ctx, peer)
	s.Config = source
	s.ConfigLatency = researchBand(time.Since(start))
	if boot.band != "" {
		s.ConfigLatency = boot.band // a cached configuration: how long its fetch took
	}
	// Keep the two QUIC observations adjacent and exchange their order at random.
	// Both use the existing five-second leg limit and the same target deadline.
	for _, i := range rand.Perm(len(s.Trials) + len(s.Extra)) {
		if extra {
			s.Order += strconv.Itoa(i)
		}
		if ctx.Err() != nil {
			continue
		}
		if i >= len(s.Trials) {
			s.Extra[i-len(s.Trials)] = trial(ctx, peer, studyLegs[i], nil)
			continue
		}
		if i == 1 && s.Alternate != nil {
			for _, family := range []string{s.First, otherFamily(s.First)} {
				if ctx.Err() != nil {
					break
				}
				if family == s.Family {
					s.Trials[i] = trial(ctx, peer, studyLegs[i], nil)
				} else {
					*s.Alternate = trial(ctx, peers.alternate, studyLegs[i], nil)
				}
			}
			continue
		}
		var use []byte
		if i >= 2 {
			if len(boot.config) == 0 || !time.Now().Before(boot.expiry) {
				continue
			}
			use = boot.config
		}
		s.Trials[i] = trial(ctx, peer, studyLegs[i], use)
	}
	s.reached.peer = peer
	if s.Trials[2].Result == "ok" {
		s.reached.ech = boot.config
	}
	switch {
	case s.Trials[1].Result == "ok":
		s.reached.quicPeer = peer
	case s.Alternate != nil && s.Alternate.Result == "ok":
		s.reached.quicPeer = peers.alternate
	}
	return s
}

func otherFamily(f string) string {
	if f == "v4" {
		return "v6"
	}
	return "v4"
}

// studyConfig gives the target's ECH configuration. One still valid from this session (the
// study's or feedback delivery's, echCache) comes first, with the source and time of its
// fetch; otherwise it asks /ech-config over TCP and QUIC at once and takes the first valid
// answer: the TCP request names the host in the clear, which a network that blocks by name
// stops, and QUIC no longer waits for its timeout (17 §2.2). A target without one (the
// mainland ingress serves none) gives "unavailable", and its ECH trials are skipped, not
// counted as failures.
func studyConfig(ctx context.Context, host, peer string) (echBootstrap, string) {
	echCache.Lock()
	cached := echCache.byHost[host]
	echCache.Unlock()
	if len(cached.config) > 0 && cached.source != "" && time.Now().Before(cached.expiry) {
		return cached, cached.source
	}
	u, _ := url.Parse("https://" + host)
	q, cancel := context.WithTimeout(ctx, 4*time.Second)
	defer cancel()
	// Keep the TCP/QUIC pair together so the scheduler cannot decide the race.
	q, free, err := BeginResearch(q)
	if err != nil {
		return echBootstrap{}, "unavailable"
	}
	defer free()
	type answer struct {
		boot   echBootstrap
		source string
	}
	answers := make(chan answer, 2)
	start := time.Now()
	for source, fetch := range map[string]func(context.Context, *url.URL, string) (echBootstrap, error){
		"tcp": configFetch.tcp, "quic": configFetch.quic} {
		go func() {
			b, err := fetch(q, u, peer)
			if err != nil || len(b.config) == 0 {
				b = echBootstrap{}
			}
			answers <- answer{b, source}
		}()
	}
	for range 2 {
		a := <-answers
		if len(a.boot.config) == 0 {
			continue
		}
		a.boot.peer, a.boot.source, a.boot.band = peer, a.source, researchBand(time.Since(start))
		echCache.Lock()
		echCache.byHost[host] = a.boot
		echCache.Unlock()
		return a.boot, a.source
	}
	return echBootstrap{}, "unavailable"
}

// configFetch asks a target for /ech-config, over TCP (its name in the clear) and over QUIC
// v1. Tests replace them.
var configFetch = struct {
	tcp, quic func(context.Context, *url.URL, string) (echBootstrap, error)
}{tcp: tcpConfig, quic: func(ctx context.Context, u *url.URL, peer string) (echBootstrap, error) {
	return bootstrapH3(ctx, u, peer, researchAgent)
}}

func tcpConfig(ctx context.Context, u *url.URL, peer string) (echBootstrap, error) {
	t := tcpECHDirect(u.Hostname(), peer, nil)
	defer t.CloseIdleConnections()
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, u.String()+"/ech-config", nil)
	req.Header.Set("User-Agent", researchAgent)
	res, err := strictClient(t).Do(req)
	if err != nil {
		return echBootstrap{}, err
	}
	defer res.Body.Close()
	if res.StatusCode == http.StatusOK {
		if b, ok := parseECHBootstrap(res.Body, u.Hostname(), time.Now()); ok {
			return b, nil
		}
	}
	return echBootstrap{}, nil
}

func studyTrial(ctx context.Context, host, peer string, leg researchLeg, cfg []byte) ResearchTrial {
	var rt http.RoundTripper
	origin := "https://" + host
	switch {
	case leg.quic:
		t := h3Direct(host, peer, cfg)
		if leg.noise {
			t.Dial = h3Noise(peer)
		}
		defer t.Close()
		rt = t
	case leg.port != "" || leg.cut != netcfg.CutNone:
		if leg.port != "" {
			origin += ":" + leg.port
		}
		t := netcfg.StudyTCP(tlsFor(host, cfg), peer, leg.port, host, leg.cut)
		defer t.CloseIdleConnections()
		rt = t
	default:
		t := tcpECHDirect(host, peer, cfg)
		defer t.CloseIdleConnections()
		rt = t
	}
	return studyGet{url: origin + "/health", limit: 5 * time.Second, quic: leg.quic, ech: len(cfg) != 0,
		status: http.StatusOK, size: 4096, valid: func(b []byte) bool {
			var health struct {
				OK bool `json:"ok"`
			}
			return json.Unmarshal(b, &health) == nil && health.OK
		}}.run(ctx, rt)
}

// studyGet is one trial's request and what its answer must be: the status, a body of at most
// size bytes, and valid's word on it. Only that is "ok"; a handshake alone never is.
type studyGet struct {
	url       string
	header    map[string]string
	limit     time.Duration
	quic, ech bool
	status    int
	size      int64
	valid     func([]byte) bool
}

func (g studyGet) run(ctx context.Context, rt http.RoundTripper) ResearchTrial {
	// Bound the queue separately. Keep the admitted context (and its
	// scheduler slot), but start the network clock only after admission.
	wait, cancel := context.WithCancel(ctx)
	defer cancel()
	timer := time.AfterFunc(g.limit, cancel) // not scheduled: bounds this trial's queue wait
	admitted, free, err := BeginResearch(wait)
	inTime := timer.Stop()
	skipped := ResearchTrial{Stage: "skipped", Result: "skipped", Latency: "none"}
	if err != nil {
		return skipped
	}
	defer free()
	if !inTime || admitted.Err() != nil {
		return skipped
	}
	start := time.Now()
	q, end := context.WithTimeout(admitted, g.limit)
	defer end()
	var tlsStart atomic.Bool
	var handshake atomic.Int64
	q = httptrace.WithClientTrace(q, &httptrace.ClientTrace{
		TLSHandshakeStart: func() { tlsStart.Store(true) },
		GotConn:           func(httptrace.GotConnInfo) { handshake.CompareAndSwap(0, int64(time.Since(start))+1) },
	})
	req, _ := http.NewRequestWithContext(q, http.MethodGet, g.url, nil)
	req.Header.Set("User-Agent", researchAgent)
	for k, v := range g.header {
		req.Header.Set(k, v)
	}
	res, err := strictClient(rt).Do(req)
	trace := ResearchTrial{}
	stage, result := "connect", researchFailure(err)
	if g.quic {
		stage = "quic-handshake"
	}
	if !g.quic && tlsStart.Load() {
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
		trace.HTTP = responseProtocol(res)
		trace.Headers = researchBand(time.Since(start))
		defer res.Body.Close()
		b, readErr := io.ReadAll(io.LimitReader(res.Body, g.size+1))
		switch {
		case g.ech && (res.TLS == nil || !res.TLS.ECHAccepted):
			stage, result = "ech", "unconfirmed"
		case res.StatusCode != g.status:
			stage, result = "http", "status"
		case readErr != nil:
			stage, result = "body", researchFailure(readErr)
		case int64(len(b)) > g.size || !g.valid(b):
			stage, result = "body", "invalid"
		default:
			stage, result = "body", "ok"
		}
	}
	if result == "timeout" && ctx.Err() != nil && time.Since(start) < g.limit {
		return skipped // the whole study ran out of time, not this route
	}
	trace.Stage, trace.Result, trace.Latency = stage, result, researchBand(time.Since(start))
	return trace
}

func responseProtocol(res *http.Response) string {
	switch {
	case res.ProtoMajor == 1 && res.ProtoMinor == 1:
		return "h1"
	case res.ProtoMajor == 2:
		return "h2"
	case res.ProtoMajor == 3:
		return "h3"
	}
	return ""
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

// maxSavedStudy bounds a saved report, which SaveTransportResearch indents: larger than the
// same study on the wire.
const maxSavedStudy = 4096

// SendTransportStudy sends one explicitly selected report. Decode only the
// fixed schema and re-encode it; no text from a report file goes out verbatim.
func SendTransportStudy(ctx context.Context, r io.Reader) error {
	var wire struct {
		Family    string         `json:"family,omitempty"`
		Alternate *ResearchTrial `json:"alternate,omitempty"`
		First     string         `json:"first,omitempty"`

		LanguageGroup string          `json:"lang_group,omitempty"`
		Target        string          `json:"target,omitempty"`
		Sample        string          `json:"sample,omitempty"`
		Build         string          `json:"build,omitempty"`
		Version       int             `json:"version"`
		DNS           string          `json:"dns"`
		Config        string          `json:"config"`
		DNSLatency    string          `json:"dns_latency"`
		ConfigLatency string          `json:"config_latency"`
		Trials        []ResearchTrial `json:"trials"`
		Extra         []ResearchTrial `json:"extra,omitempty"`
		Order         string          `json:"order,omitempty"`
		UploadVia     string          `json:"upload_via,omitempty"` // set on sending
	}
	b, err := io.ReadAll(io.LimitReader(r, maxSavedStudy+1))
	if err != nil || len(b) > maxSavedStudy {
		return errors.New("invalid transport report")
	}
	d := json.NewDecoder(bytes.NewReader(b))
	d.DisallowUnknownFields()
	if d.Decode(&wire) != nil || wire.Build != "" && !OperationBuild(wire.Build) || d.Decode(new(any)) != io.EOF || len(wire.Trials) != 4 ||
		!validStudyLayout(wire.Version, wire.Target, wire.DNS, wire.Family, wire.First, wire.Alternate, wire.Extra) ||
		!validStudyOrder(wire.Version, wire.Order) ||
		!slices.Contains([]string{"", "zh-Hans", "other"}, wire.LanguageGroup) ||
		!slices.Contains([]string{"", MainlandTarget}, wire.Target) ||
		!slices.Contains([]string{"ok", "timeout", "error"}, wire.DNS) ||
		!slices.Contains([]string{"tcp", "quic", "unavailable", "skipped"}, wire.Config) ||
		!validResearchBand(wire.DNSLatency) || wire.ConfigLatency != "none" && !validResearchBand(wire.ConfigLatency) {
		return errors.New("invalid transport report")
	}
	wire.Sample = "manual"
	legs := append(slices.Clone(wire.Trials), wire.Extra...)
	if wire.Alternate != nil {
		legs = append(legs, *wire.Alternate)
	}
	for _, t := range legs {
		if t.HTTP != "" && (wire.Version < 3 || !slices.Contains([]string{"h1", "h2", "h3"}, t.HTTP)) {
			return errors.New("invalid transport report")
		}
		if !slices.Contains([]string{"skipped", "connect", "quic-handshake", "tls", "ech", "headers", "http", "body"}, t.Stage) ||
			!slices.Contains([]string{"skipped", "canceled", "error", "timeout", "rejected", "unconfirmed", "status", "invalid", "ok"}, t.Result) ||
			(t.Latency != "none" && !validResearchBand(t.Latency)) ||
			(t.Handshake != "" && !validResearchBand(t.Handshake)) ||
			(t.Headers != "" && !validResearchBand(t.Headers)) {
			return errors.New("invalid transport report")
		}
	}
	// A report from a file has no working ways recorded: plain TCP, then the ingress.
	return uploadTransportStudy(ctx, researchOrigin, uploadRoutes(researchOrigin, studyReach{}), func(via string) []byte {
		w := wire
		w.UploadVia = via
		if via == "" {
			w.Build = ""
		}
		b, _ := json.Marshal(w)
		return b
	})
}

func UploadTransportStudy(ctx context.Context, study TransportStudy) error {
	return uploadTransportStudy(ctx, researchOrigin, uploadRoutes(researchOrigin, study.reached), studyBody(study))
}

// studyBody is study as a route sends it; via "" gives the form without upload_via and
// unsent or build (older collectors reject all three).
func studyBody(study TransportStudy) func(via string) []byte {
	return func(via string) []byte {
		s := study
		s.UploadVia = via
		if via == "" {
			s.Unsent = ""
			s.Build = ""
		}
		b, _ := json.Marshal(s)
		return b
	}
}

const researchPath = "/transport-research/v1"

// uploadRoute is one way to post a study: via names it on the wire (upload_via).
type uploadRoute struct {
	via  string
	post func(ctx context.Context, endpoint string, b []byte) (int, error)
}

// uploadRoutes are the ways to send a study to origin, best first: the ones the relay's
// study just found working, TCP+ECH then QUIC v1 (in the 12-10..12-14 studies TCP+ECH
// worked 63 times in 64, and a network that blocks plain TCP to the relay lost its study),
// then plain TLS over TCP, always (17 §2.2). A study runs only without a proxy, so every
// route is direct.
func uploadRoutes(origin string, reached studyReach) []uploadRoute {
	u, _ := url.Parse(origin)
	host := u.Hostname()
	var routes []uploadRoute
	if len(reached.ech) > 0 {
		routes = append(routes, uploadRoute{"tcp-ech", func(ctx context.Context, endpoint string, b []byte) (int, error) {
			return postECH(ctx, host, reached.peer, reached.ech, endpoint, b)
		}})
	}
	if reached.quicPeer != "" {
		routes = append(routes, uploadRoute{"quic", func(ctx context.Context, endpoint string, b []byte) (int, error) {
			t := h3Direct(host, reached.quicPeer, nil)
			defer t.Close()
			return postStudy(ctx, strictClient(t), endpoint, b)
		}})
	}
	return append(routes, uploadRoute{"tcp", func(ctx context.Context, endpoint string, b []byte) (int, error) {
		t := netcfg.FeedbackTCP(nil, "")
		defer t.CloseIdleConnections()
		return postStudy(ctx, strictClient(t), endpoint, b)
	}})
}

// postECH posts over TCP+ECH. The study's configuration may have expired by now (the relay
// gives at most 60 s): a server that no longer takes it rejects it with its current one,
// signed for the public name, and the post is made once more with that (retryECH).
func postECH(ctx context.Context, host, peer string, cfg []byte, endpoint string, b []byte) (int, error) {
	return retryECH(cfg, func(cfg []byte) (int, error) {
		t := tcpECHDirect(host, peer, cfg)
		defer t.CloseIdleConnections()
		return postStudy(ctx, strictClient(t), endpoint, b)
	})
}

func retryECH(cfg []byte, post func([]byte) (int, error)) (int, error) {
	status, err := post(cfg)
	var reject *tls.ECHRejectionError
	if errors.As(err, &reject) && len(reject.RetryConfigList) > 0 {
		return post(reject.RetryConfigList)
	}
	return status, err
}

// uploadTransportStudy posts one study to the collector at origin by each route in turn
// until the collector answers, and, when it could not be reached at all, once through the
// mainland ingress like the other uploads (mainlandRetry): a study is most worth having
// from a player who cannot reach the relay. body gives the study as sent by a route (its
// upload_via); body("") is the form a collector from before upload_via and unsent takes,
// sent once when a collector refuses the new one (HTTP 400). Each try has its own time.
func uploadTransportStudy(ctx context.Context, origin string, routes []uploadRoute, body func(via string) []byte) error {
	endpoint := origin + researchPath
	status, err := 0, errors.New("no route")
	var answered uploadRoute
	for _, r := range routes {
		if status, err = r.post(ctx, endpoint, body(r.via)); err == nil {
			answered = r
			break
		}
		if ctx.Err() != nil {
			break
		}
	}
	if m := mainlandRetry(ctx, endpoint, researchPath, err); m != "" {
		ingress := uploadRoute{"bj", func(ctx context.Context, _ string, b []byte) (int, error) {
			return postStudy(ctx, mainlandClient(), m, b)
		}}
		if s, mErr := ingress.post(ctx, m, body(ingress.via)); mErr == nil {
			status, err, answered = s, nil, ingress
		}
	}
	if err == nil && status == http.StatusBadRequest {
		if old := body(""); !bytes.Equal(old, body(answered.via)) {
			if s, oldErr := answered.post(ctx, endpoint, old); oldErr == nil {
				status = s
			}
		}
	}
	if err != nil {
		return errors.New("transport report could not reach the collector; keep the file to retry")
	}
	if status != http.StatusNoContent {
		return fmt.Errorf("transport collector returned HTTP %d; keep the file to retry", status)
	}
	return nil
}

type researchConsentKey struct{}

// WithResearchConsent attaches a live check to automatic work. Manual tests
// and explicit file uploads do not depend on the automatic settings.
func WithResearchConsent(ctx context.Context, allowed func() bool) context.Context {
	return context.WithValue(ctx, researchConsentKey{}, allowed)
}

// BeginResearch checks after waiting for foreground transfers, including on
// every retry. Polling for cancellation alone misses short waits.
func BeginResearch(ctx context.Context) (context.Context, func(), error) {
	q, free, err := netcfg.BeginTransfer(netcfg.WithPriority(ctx, netcfg.PriorityResearch), false)
	if err != nil {
		return nil, nil, err
	}
	if allowed, ok := q.Value(researchConsentKey{}).(func() bool); ok && !allowed() {
		free()
		return nil, nil, context.Canceled
	}
	return q, free, nil
}

func postStudy(ctx context.Context, client *http.Client, endpoint string, b []byte) (int, error) {
	q, cancel := context.WithTimeout(ctx, 6*time.Second)
	defer cancel()
	q, free, err := BeginResearch(q)
	if err != nil {
		return 0, err
	}
	defer free()
	req, _ := http.NewRequestWithContext(q, http.MethodPost, endpoint, bytes.NewReader(b))
	req.GetBody = nil
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", researchAgent)
	res, err := client.Do(req)
	if err != nil {
		return 0, err
	}
	res.Body.Close()
	return res.StatusCode, nil
}

func validResearchBand(s string) bool {
	return slices.Contains([]string{"lt250ms", "lt1s", "lt3s", "gte3s"}, s)
}

func validStudyLayout(v int, target, dns, family, first string, alt *ResearchTrial, extra []ResearchTrial) bool {
	if v < 3 {
		return family == "" && first == "" && alt == nil && (v == 1 && extra == nil || v == 2 && len(extra) == legacyExtras)
	}
	want := legacyExtras
	if v == 4 {
		want = len(ExtraLegNames)
	}
	if v > 4 || v == 4 && target != "" ||
		target == MainlandTarget && (extra != nil || alt != nil) || target == "" && len(extra) != want {
		return false
	}
	if dns != "ok" {
		return family == "" && first == "" && alt == nil
	}
	return (family == "v4" || family == "v6") && (alt == nil && first == "" || alt != nil && (first == "v4" || first == "v6"))
}

// validStudyOrder: version 4 names each leg once, or none when its name never resolved.
func validStudyOrder(v int, order string) bool {
	if v != 4 || order == "" {
		return order == ""
	}
	seen := strings.Split(order, "")
	slices.Sort(seen)
	return strings.Join(seen, "") == "012345678"
}
