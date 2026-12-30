package feedback

import (
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	crand "crypto/rand"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"math/big"
	"net"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/quic-go/quic-go/http3"
)

// testCert is a self-signed certificate for names and the pool that trusts it.
func testCert(t *testing.T, names ...string) (tls.Certificate, *x509.CertPool) {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), crand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	tmpl := &x509.Certificate{SerialNumber: big.NewInt(1), NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(time.Hour),
		DNSNames: names, IsCA: true, BasicConstraintsValid: true}
	der, err := x509.CreateCertificate(crand.Reader, tmpl, tmpl, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	leaf, _ := x509.ParseCertificate(der)
	pool := x509.NewCertPool()
	pool.AddCert(leaf)
	return tls.Certificate{Certificate: [][]byte{der}, PrivateKey: key}, pool
}

// githubServer is a synthetic GitHub on loopback: it serves body by Range and keeps each
// ClientHello's server name.
func githubServer(t *testing.T, body []byte, certName string) (g githubTarget, names func() []string) {
	t.Helper()
	cert, pool := testCert(t, certName)
	var mu sync.Mutex
	var seen []string
	srv := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Host != githubFile.host+":"+g.port || r.URL.Path != githubFile.path || r.Header.Get("Accept-Encoding") != "identity" {
			http.Error(w, "unexpected request", http.StatusTeapot)
			return
		}
		http.ServeContent(w, r, "", time.Time{}, bytes.NewReader(body))
	}))
	srv.TLS = &tls.Config{Certificates: []tls.Certificate{cert}, GetConfigForClient: func(h *tls.ClientHelloInfo) (*tls.Config, error) {
		mu.Lock()
		seen = append(seen, h.ServerName)
		mu.Unlock()
		return nil, nil
	}}
	srv.StartTLS()
	t.Cleanup(srv.Close)
	_, port, _ := net.SplitHostPort(srv.Listener.Addr().String())
	sum := sha256.Sum256(body[:100])
	g = githubTarget{host: githubFile.host, port: port, path: githubFile.path, size: 100, sum: hex.EncodeToString(sum[:]), roots: pool,
		trust: func(c *tls.Config) { c.RootCAs = pool }}
	return g, func() []string { mu.Lock(); defer mu.Unlock(); return slices.Clone(seen) }
}

// TestRule17GitHubStudyFetch: a GitHub leg is "ok" only when the expected bytes arrived: the
// plain, record1, seg and ip2 legs send GitHub's name and nosni sends none, yet still refuses a
// certificate that does not cover the name. Other bytes are "invalid" and a missing file is
// "status", never "ok" (17 §2.2 "GitHub study").
func TestRule17GitHubStudyFetch(t *testing.T) {
	body := bytes.Repeat([]byte("synthetic "), 50)
	g, names := githubServer(t, body, githubFile.host)
	for _, leg := range githubLegs {
		before := len(names())
		if r := g.fetch(context.Background(), "127.0.0.1", leg); r.Stage != "body" || r.Result != "ok" {
			t.Fatalf("%s: %+v", leg.name, r)
		}
		want := githubFile.host
		if leg.noSNI {
			want = ""
		}
		if got := names()[before:]; !slices.Equal(got, []string{want}) {
			t.Errorf("%s sent the names %q, want %q", leg.name, got, want)
		}
	}
	other := g
	other.sum = strings.Repeat("0", 64)
	if r := other.fetch(context.Background(), "127.0.0.1", githubLegs[0]); r.Stage != "body" || r.Result != "invalid" {
		t.Errorf("other bytes: %+v", r)
	}
	gone := g
	gone.path = "/gone"
	if r := gone.fetch(context.Background(), "127.0.0.1", githubLegs[0]); r.Stage != "http" || r.Result != "status" {
		t.Errorf("a missing file: %+v", r)
	}
	wrong, _ := githubServer(t, body, "other.example")
	for _, leg := range githubLegs {
		if r := wrong.fetch(context.Background(), "127.0.0.1", leg); r.Result != "error" || r.Stage == "body" {
			t.Errorf("%s took a certificate for another name: %+v", leg.name, r)
		}
	}
}

func ips(list ...string) []net.IPAddr {
	var out []net.IPAddr
	for _, s := range list {
		out = append(out, net.IPAddr{IP: net.ParseIP(s)})
	}
	return out
}

// githubSim runs a study against fake legs on a fake clock and keeps when each leg started.
type githubSim struct {
	addrs    []net.IPAddr
	fail     func(peer, leg string) bool
	budget   time.Duration
	failedAt time.Duration // before the start; zero for none
	allowed  func() bool
}

type simLeg struct {
	name, peer string
	at         time.Duration
}

func (m githubSim) run(ctx context.Context) (GitHubStudy, []simLeg) {
	start := time.Date(2026, 12, 21, 0, 0, 0, 0, time.UTC)
	now := start
	var ran []simLeg
	r := githubRun{
		resolve: func(context.Context) ([]net.IPAddr, error) { return m.addrs, nil },
		trial: func(_ context.Context, peer string, leg githubLeg) ResearchTrial {
			ran = append(ran, simLeg{leg.name, peer, now.Sub(start)})
			if m.fail != nil && m.fail(peer, leg.name) {
				now = now.Add(githubLegLimit)
				return ResearchTrial{Stage: "tls", Result: "timeout", Latency: "gte3s"}
			}
			return ResearchTrial{Stage: "body", Result: "ok", Latency: "lt1s"}
		},
		now:   func() time.Time { return now },
		sleep: func(_ context.Context, d time.Duration) { now = now.Add(d) },
		limit: start.Add(m.budget), allowed: m.allowed,
	}
	if r.allowed == nil {
		r.allowed = func() bool { return true }
	}
	if m.failedAt > 0 {
		r.failedAt = start.Add(-m.failedAt)
	}
	return r.run(ctx), ran
}

// TestRule17GitHubStudyOrder: the GitHub legs share one address but ip2, which takes another of
// the same family; they run in a random order that the report states; after a failure the next
// leg on that address waits out residual blocking (185 s) and says so, while a leg on the other
// address and a leg after a success do not wait. The whole run fits its budget, and a leg that
// would not is left skipped (17 §2.2 "GitHub study").
func TestRule17GitHubStudyOrder(t *testing.T) {
	addrs := ips("185.199.110.133", "2606:50c0:8000::154", "185.199.108.133", "192.0.2.1")
	orders := map[string]bool{}
	for range 60 {
		s, ran := githubSim{addrs: addrs, budget: githubBudget}.run(context.Background())
		if s.DNS != "ok" || s.Family != "v4" || len(ran) != len(githubLegs) || !s.Worth() || ran[len(ran)-1].at > 10*time.Second {
			t.Fatalf("%+v %v", s, ran)
		}
		var order []string
		for i, l := range ran {
			order = append(order, l.name)
			want := "185.199.110.133"
			if l.name == "ip2" {
				want = "185.199.108.133"
			}
			slot := s.Legs[slices.IndexFunc(s.Legs[:], func(g GitHubTrial) bool { return g.Leg == l.name })]
			if gap := map[bool]string{true: "first", false: "short"}[i == 0]; l.peer != want || slot.Order != i+1 || slot.Gap != gap || slot.Result != "ok" {
				t.Fatalf("%+v: %+v", l, slot)
			}
		}
		orders[strings.Join(order, " ")] = true
	}
	if len(orders) < 20 {
		t.Errorf("%d orders in 60 runs", len(orders))
	}

	// Everything fails, just after RimArcho's own request failed: the longest run.
	longest := time.Duration(0)
	for range 60 {
		s, ran := githubSim{addrs: addrs, budget: githubBudget, failedAt: time.Second, fail: func(string, string) bool { return true }}.run(context.Background())
		last := map[string]time.Duration{}
		for i, l := range ran {
			if at, seen := last[l.peer]; seen && l.at-at < githubResidual+githubLegLimit || !seen && l.at < githubResidual-time.Second {
				t.Fatalf("%s started at %v, too soon: %v", l.name, l.at, ran)
			}
			last[l.peer] = l.at
			longest = max(longest, l.at+githubLegLimit)
			slot := s.Legs[slices.IndexFunc(s.Legs[:], func(g GitHubTrial) bool { return g.Leg == l.name })]
			if gap := map[bool]string{true: "first", false: "clear"}[i == 0]; slot.Gap != gap {
				t.Fatalf("%+v: gap %q, want %q", l, slot.Gap, gap)
			}
		}
		if len(ran) != len(githubLegs) {
			t.Fatalf("the budget cut a full run short: %v", ran)
		}
	}
	if longest > githubBudget {
		t.Errorf("the longest run took %v of %v", longest, githubBudget)
	}

	// Out of time: the legs that would not finish stay skipped, never failures.
	s, ran := githubSim{addrs: addrs, budget: time.Minute, fail: func(peer, _ string) bool { return peer == "185.199.110.133" }}.run(context.Background())
	skipped := 0
	for _, l := range s.Legs {
		if l.Result == "skipped" {
			skipped++
		}
	}
	if len(ran) == 0 || len(ran) > 2 || skipped != len(githubLegs)-len(ran) {
		t.Fatalf("%v %+v", ran, s)
	}
	if s, ran := (githubSim{addrs: addrs, budget: time.Minute, failedAt: time.Second}).run(context.Background()); len(ran) != 0 || s.Worth() {
		t.Fatalf("%v %+v", ran, s)
	}
	// One address: ip2 is skipped. No address of GitHub's: nothing is contacted, DNS "other".
	if s, ran := (githubSim{addrs: addrs[:2], budget: githubBudget}).run(context.Background()); len(ran) != 4 || s.Legs[4].Result != "skipped" {
		t.Fatalf("%v %+v", ran, s)
	}
	if s, ran := (githubSim{addrs: ips("192.0.2.1", "127.0.0.1", "10.0.0.1"), budget: githubBudget}).run(context.Background()); len(ran) != 0 || s.DNS != "other" || s.Family != "" || !s.Worth() {
		t.Fatalf("%v %+v", ran, s)
	}
	// Canceled (consent withdrawn, RimArcho closing): no further leg, and no false failure.
	ctx, cancel := context.WithCancel(context.Background())
	s, ran = githubSim{addrs: addrs, budget: githubBudget, fail: func(string, string) bool { cancel(); return true }}.run(ctx)
	if len(ran) != 1 || s.Worth() {
		t.Fatalf("%v %+v", ran, s)
	}
	// Consent and the direct path are asked before every leg: a no after two legs stops the third.
	asked := 0
	if _, ran := (githubSim{addrs: addrs, budget: githubBudget, allowed: func() bool { asked++; return asked <= 3 }}).run(context.Background()); len(ran) != 2 {
		t.Fatalf("ran %v after %d questions", ran, asked)
	}
	if s, ran := (githubSim{addrs: addrs, budget: githubBudget, allowed: func() bool { return false }}).run(context.Background()); len(ran) != 0 || s.DNSLatency != "" {
		t.Fatalf("%v %+v", ran, s)
	}
}

// TestRule17GitHubStudyReport: the report holds the legs' names, positions, gaps, outcomes and
// time bands and nothing else: no address, URL, host or error text; the upload names its way
// (17 §2.2 "GitHub study"). It fits the relay's limit.
func TestRule17GitHubStudyReport(t *testing.T) {
	s, _ := githubSim{addrs: ips("185.199.110.133", "185.199.108.133"), budget: githubBudget, fail: func(string, string) bool { return true }}.run(context.Background())
	s.Sample, s.InstallID, s.LanguageGroup = "fallback", NewID(), "zh-Hans"
	s.Unsent = "2+"
	b := githubBody(s)("tcp-ech")
	for _, no := range []string{"185.199", "raw.", "http", "emipa606", "://"} {
		if strings.Contains(string(b), no) {
			t.Errorf("the report has %q: %s", no, b)
		}
	}
	var m map[string]any
	if json.Unmarshal(b, &m) != nil || len(b) > 1536 {
		t.Fatalf("%d bytes: %s", len(b), b)
	}
	keys := map[string]bool{}
	for k := range m {
		keys[k] = true
	}
	for _, l := range m["legs"].([]any) {
		for k := range l.(map[string]any) {
			keys["legs."+k] = true
		}
	}
	var got []string
	for k := range keys {
		got = append(got, k)
	}
	slices.Sort(got)
	want := "dns dns_latency family install_id lang_group legs legs.gap legs.latency legs.leg legs.order legs.result legs.stage sample study unsent upload_via version"
	if strings.Join(got, " ") != want {
		t.Errorf("fields %v", got)
	}
}

// datagrams keeps each datagram a loopback QUIC server receives, with its sender and time.
type datagrams struct {
	net.PacketConn
	mu   sync.Mutex
	got  [][]byte
	from []string
	at   []time.Time
}

func (d *datagrams) ReadFrom(b []byte) (int, net.Addr, error) {
	n, a, err := d.PacketConn.ReadFrom(b)
	if err == nil {
		d.mu.Lock()
		d.got, d.from, d.at = append(d.got, slices.Clone(b[:n])), append(d.from, a.String()), append(d.at, time.Now())
		d.mu.Unlock()
	}
	return n, a, err
}

// TestRule17QUICNoiseWire: the quic-noise leg sends one datagram of 16 to 64 random bytes, then
// at least 10 ms later its first QUIC Initial from the same port, and an HTTP/3 server answers
// it; its control, plain QUIC, starts with the Initial (17 §2.2). The times are the server's
// reads, and a late first read shortens the gap (7 ms seen on a Mac), so 5 ms passes.
func TestRule17QUICNoiseWire(t *testing.T) {
	cert, pool := testCert(t, "relay.example")
	var noises []string
	for _, noise := range []bool{false, true, true} {
		udp, err := net.ListenPacket("udp", "127.0.0.1:0")
		if err != nil {
			t.Fatal(err)
		}
		wire := &datagrams{PacketConn: udp}
		srv := &http3.Server{TLSConfig: &tls.Config{Certificates: []tls.Certificate{cert}}, Handler: http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { io.WriteString(w, `{"ok":true}`) })}
		done := make(chan error, 1)
		go func() { done <- srv.Serve(wire) }()
		tr := h3Direct("relay.example", "", nil)
		tr.TLSClientConfig.RootCAs = pool
		_, port, _ := net.SplitHostPort(udp.LocalAddr().String())
		tr.Dial = h3Noise("127.0.0.1")
		origin := "https://relay.example:" + port
		if !noise {
			tr.Dial = nil
			tr.TLSClientConfig.ServerName = "relay.example"
			origin = "https://127.0.0.1:" + port
		}
		r := studyGet{url: origin + "/health", limit: 5 * time.Second, quic: true, status: 200, size: 64,
			valid: func(b []byte) bool { return string(b) == `{"ok":true}` }}.run(context.Background(), tr)
		tr.Close()
		srv.Close()
		udp.Close()
		<-done
		if r.Result != "ok" || r.HTTP != "h3" {
			t.Fatalf("noise %v: %+v", noise, r)
		}
		wire.mu.Lock()
		got, from, at := wire.got, wire.from, wire.at
		wire.mu.Unlock()
		// A QUIC v1 Initial: long header, type 0, version 1, padded to at least 1,200 bytes.
		initial := func(b []byte) bool {
			return len(b) >= 1200 && b[0]&0xf0 == 0xc0 && bytes.Equal(b[1:5], []byte{0, 0, 0, 1})
		}
		if !noise {
			if !initial(got[0]) {
				t.Fatalf("plain QUIC began with %d bytes", len(got[0]))
			}
			continue
		}
		if n := len(got[0]); n < 16 || n > 64 || !initial(got[1]) || from[0] != from[1] || at[1].Sub(at[0]) < 5*time.Millisecond {
			t.Fatalf("first datagrams %d and %d bytes from %v, %v apart", n, len(got[1]), from[:2], at[1].Sub(at[0]))
		}
		noises = append(noises, fmt.Sprintf("%x", got[0]))
	}
	if noises[0] == noises[1] {
		t.Error("the noise repeats")
	}
}
