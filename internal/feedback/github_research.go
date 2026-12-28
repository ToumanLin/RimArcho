package feedback

import (
	"context"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"encoding/hex"
	"encoding/json"
	"errors"
	"math/rand/v2"
	"net"
	"net/http"
	"net/netip"
	"slices"
	"strconv"
	"time"

	"github.com/ToumanLin/RimArcho/internal/netcfg"
)

// The GitHub study (17 §2.2 "GitHub study") is Transport Research's benefit half. The relay's
// name is not blocked, so its legs show only what a technique costs; this one fetches the same
// bytes from GitHub plainly and with each technique, in one run, so the outcomes pair. It
// measures only: no download uses its result.

// githubTarget is the file the study fetches. port, roots and trust are for tests' own servers:
// RimArcho leaves them empty and uses the system's roots.
type githubTarget struct {
	host, port, path string
	size             int64  // the first bytes asked for (Range)
	sum              string // their SHA-256
	roots            *x509.CertPool
	trust            func(*tls.Config)
}

// githubFile is the start of the Use This Instead replacements the community data update
// downloads (app.Datasets), at a fixed commit, so its bytes never change. 16 KiB is more than
// a TLS handshake alone proves and less than a tenth of the file.
var githubFile = githubTarget{
	host: "raw.githubusercontent.com",
	path: "/emipa606/UseThisInstead/3c89e28d9472eb34ce7db73e0eab575e8bf343db/replacements.json.gz",
	size: 16 << 10,
	sum:  "8bde86fd494864174a192c8e6ebf1149de760ab39eb4c157e329bb8db6783879",
}

// githubNets are the ranges GitHub publishes for this host (api.github.com/meta, "web"). An
// answer outside them is not GitHub, so the study sends it nothing and reports DNS "other".
var githubNets = []netip.Prefix{netip.MustParsePrefix("185.199.108.0/22"), netip.MustParsePrefix("2606:50c0::/32")}

// githubLeg is one way to fetch githubFile.
type githubLeg struct {
	name  string
	cut   netcfg.HelloCut
	noSNI bool
	other bool // on another of the host's addresses
}

// githubLegs fixes the report's slots, not the execution order. The first is every other's control.
var githubLegs = [...]githubLeg{{name: "plain"}, {name: "record1", cut: netcfg.CutRecords},
	{name: "seg", cut: netcfg.CutWrites}, {name: "nosni", noSNI: true}, {name: "ip2", other: true}}

const (
	githubLegLimit = 10 * time.Second // what a real GitHub request gives a route (netcfg.AttemptLimit)
	// githubResidual outlasts the roughly 180 s for which a censor keeps blocking one (client,
	// server address, port) after it reacted. After a leg failed, the next one on the same
	// address waits this long, so a failure never causes another.
	githubResidual = 185 * time.Second
	githubPause    = time.Second
	githubBudget   = 14 * time.Minute // four residual waits, five legs and the lookup
)

// GitHubTrial is one leg's result. Order is its position in the run, from 1; Gap says what
// came before it: "first", "short" (githubPause) or "clear" (an earlier leg on this address
// failed, and githubResidual has passed since). A leg not run has neither.
type GitHubTrial struct {
	Leg     string `json:"leg"`
	Order   int    `json:"order,omitempty"`
	Gap     string `json:"gap,omitempty"`
	Stage   string `json:"stage"`
	Result  string `json:"result"`
	Latency string `json:"latency"`
}

// GitHubStudy is one run. Its legs travel in one report, which is what pairs them: no run ID
// is needed or sent. InstallID follows TransportStudy's rule.
type GitHubStudy struct {
	Build         string                       `json:"build,omitempty"`
	Study         string                       `json:"study"` // "github"
	Version       int                          `json:"version"`
	Sample        string                       `json:"sample"`
	Unsent        string                       `json:"unsent,omitempty"`
	InstallID     string                       `json:"install_id,omitempty"`
	LanguageGroup string                       `json:"lang_group,omitempty"`
	DNS           string                       `json:"dns"` // ok, error, timeout, or other: no address of GitHub's
	DNSLatency    string                       `json:"dns_latency"`
	Family        string                       `json:"family,omitempty"`
	Legs          [len(githubLegs)]GitHubTrial `json:"legs"`
	UploadVia     string                       `json:"upload_via,omitempty"`
}

// Worth reports whether the run learned anything: a leg ran, or the name did not resolve to GitHub.
func (s GitHubStudy) Worth() bool {
	return s.DNS != "ok" || slices.ContainsFunc(s.Legs[:], func(t GitHubTrial) bool { return t.Order > 0 })
}

// GitHubResearchIsDirect: the study measures the direct path, so it never runs past a proxy
// configured for GitHub.
func GitHubResearchIsDirect() bool {
	req, _ := http.NewRequest(http.MethodGet, "https://"+githubFile.host+"/", nil)
	proxy, err := netcfg.ProxyFor(req)
	return err == nil && proxy == nil
}

// RunGitHubStudy runs the study once. failedAt is the latest time RimArcho's own GitHub
// requests may have failed (zero: none known): the first leg waits githubResidual from then.
// allowed is asked before the lookup and each leg; once it says no, nothing more is sent.
func RunGitHubStudy(ctx context.Context, failedAt time.Time, allowed func() bool) GitHubStudy {
	s := githubRun{
		resolve: func(ctx context.Context) ([]net.IPAddr, error) {
			return net.DefaultResolver.LookupIPAddr(ctx, githubFile.host)
		},
		trial: func(ctx context.Context, peer string, leg githubLeg) ResearchTrial {
			return githubFile.fetch(ctx, peer, leg)
		},
		now: time.Now, sleep: sleepCtx, allowed: allowed, limit: time.Now().Add(githubBudget), failedAt: failedAt,
	}.run(ctx)
	s.LanguageGroup = NetworkLanguageGroup()
	return s
}

func sleepCtx(ctx context.Context, d time.Duration) {
	t := time.NewTimer(d) // not scheduled: a pause between the legs of one A19 round
	defer t.Stop()
	select {
	case <-ctx.Done():
	case <-t.C:
	}
}

// githubRun is a run's surroundings, so tests need neither network nor clock.
type githubRun struct {
	resolve  func(context.Context) ([]net.IPAddr, error)
	trial    func(context.Context, string, githubLeg) ResearchTrial
	now      func() time.Time
	sleep    func(context.Context, time.Duration)
	allowed  func() bool
	limit    time.Time
	failedAt time.Time
}

func (r githubRun) run(ctx context.Context) GitHubStudy {
	s := GitHubStudy{Study: "github", Version: 1, DNS: "error"}
	for i, leg := range githubLegs {
		s.Legs[i] = GitHubTrial{Leg: leg.name, Stage: "skipped", Result: "skipped", Latency: "none"}
	}
	if !r.allowed() {
		return s
	}
	start := r.now()
	q, cancel := context.WithTimeout(ctx, 3*time.Second)
	addrs, err := r.resolve(q)
	cancel()
	s.DNSLatency = researchBand(r.now().Sub(start))
	if err != nil {
		if researchFailure(err) == "timeout" {
			s.DNS = "timeout"
		}
		return s
	}
	peer, other := githubPeers(addrs)
	if peer == "" {
		s.DNS = "other"
		return s
	}
	s.DNS, s.Family = "ok", "v4"
	if net.ParseIP(peer).To4() == nil {
		s.Family = "v6"
	}
	failed := map[string]time.Time{}
	if !r.failedAt.IsZero() {
		failed[peer], failed[other] = r.failedAt, r.failedAt
	}
	order := 0
	for _, i := range rand.Perm(len(githubLegs)) {
		to := peer
		if githubLegs[i].other {
			if other == "" {
				continue // the name has one address: ip2 stays skipped
			}
			to = other
		}
		gap, wait := "short", githubPause
		if at, ok := failed[to]; ok {
			gap, wait = "clear", max(at.Add(githubResidual).Sub(r.now()), githubPause)
		}
		if order == 0 {
			gap = "first"
			if len(failed) == 0 {
				wait = 0
			}
		}
		// A leg that could not finish is not started: running out of time is no result.
		if r.limit.Sub(r.now()) < wait+githubLegLimit {
			break
		}
		r.sleep(ctx, wait)
		if ctx.Err() != nil || !r.allowed() {
			break
		}
		t := r.trial(ctx, to, githubLegs[i])
		if ctx.Err() != nil || t.Stage == "skipped" {
			// A leg that never got a slot has no order, gap or network failure.
			break
		}
		order++
		s.Legs[i] = GitHubTrial{Leg: githubLegs[i].name, Order: order, Gap: gap, Stage: t.Stage, Result: t.Result, Latency: t.Latency}
		if t.Result != "ok" {
			failed[to] = r.now()
		}
	}
	return s
}

// githubPeers picks the address the paired legs share, the resolver's first of GitHub's, and at
// random another of the same family for ip2 (empty when there is none).
func githubPeers(addrs []net.IPAddr) (peer, other string) {
	var all []netip.Addr
	for _, a := range addrs {
		ip, ok := netip.AddrFromSlice(a.IP)
		ip = ip.Unmap()
		if ok && a.Zone == "" && !slices.Contains(all, ip) &&
			slices.ContainsFunc(githubNets, func(p netip.Prefix) bool { return p.Contains(ip) }) {
			all = append(all, ip)
		}
	}
	if len(all) == 0 {
		return "", ""
	}
	rest := slices.DeleteFunc(slices.Clone(all[1:]), func(ip netip.Addr) bool { return ip.Is4() != all[0].Is4() })
	if len(rest) > 0 {
		other = rest[rand.IntN(len(rest))].String()
	}
	return all[0].String(), other
}

// fetch asks peer for the target's first bytes by leg, on a connection of its own. Only the
// expected bytes are "ok".
func (g githubTarget) fetch(ctx context.Context, peer string, leg githubLeg) ResearchTrial {
	cfg := &tls.Config{ServerName: g.host}
	if leg.noSNI {
		cfg = g.noSNI(peer)
	}
	if g.trust != nil {
		g.trust(cfg)
	}
	t := netcfg.StudyTCP(cfg, peer, g.port, g.host, leg.cut)
	defer t.CloseIdleConnections()
	origin := "https://" + g.host
	if g.port != "" {
		origin += ":" + g.port
	}
	return studyGet{url: origin + g.path, limit: githubLegLimit, status: http.StatusPartialContent, size: g.size,
		// identity: the bytes as stored, whatever the server could compress
		header: map[string]string{"Range": "bytes=0-" + strconv.FormatInt(g.size-1, 10), "Accept-Encoding": "identity"},
		valid: func(b []byte) bool {
			sum := sha256.Sum256(b)
			return hex.EncodeToString(sum[:]) == g.sum
		}}.run(ctx, t)
}

// noSNI sends no server name: crypto/tls leaves it out for an address. The certificate must
// still chain to a trusted root and cover the real name, as an ordinary connection's must;
// crypto/tls would check it against the address, so the same check runs here instead.
func (g githubTarget) noSNI(peer string) *tls.Config {
	return &tls.Config{ServerName: peer, InsecureSkipVerify: true, VerifyConnection: func(cs tls.ConnectionState) error {
		if len(cs.PeerCertificates) == 0 {
			return errors.New("no certificate")
		}
		o := x509.VerifyOptions{DNSName: g.host, Roots: g.roots, Intermediates: x509.NewCertPool()}
		for _, c := range cs.PeerCertificates[1:] {
			o.Intermediates.AddCert(c)
		}
		_, err := cs.PeerCertificates[0].Verify(o)
		return err
	}}
}

// UploadGitHubStudy sends s to the relay by the ways relay, the same round's relay study, found
// working, like every study (uploadTransportStudy).
func UploadGitHubStudy(ctx context.Context, s GitHubStudy, relay TransportStudy) error {
	return uploadTransportStudy(ctx, researchOrigin, uploadRoutes(researchOrigin, relay.reached), githubBody(s))
}

// githubBody is s as a route sends it. A collector that refuses it is older than the whole
// study, so there is no older form to offer (via "").
func githubBody(s GitHubStudy) func(via string) []byte {
	return func(via string) []byte {
		if via != "" {
			s.UploadVia = via
		}
		b, _ := json.Marshal(s)
		return b
	}
}
