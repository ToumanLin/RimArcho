package main

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"io"
	"math/big"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/quic-go/quic-go"
	"github.com/quic-go/quic-go/http3"
)

const agent = "RimArcho/1.1.11 (windows)"

type seen struct {
	method, path, query string
	header              http.Header
	body                string
}

// fakeRelay stands in for the Worker: it records what arrived and answers with status and
// body.
func fakeRelay(t *testing.T, status int, body string) (*httptest.Server, *[]seen) {
	var got []seen
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		got = append(got, seen{r.Method, r.URL.Path, r.URL.RawQuery, r.Header.Clone(), string(b)})
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Set-Cookie", "x=1")
		w.WriteHeader(status)
		io.WriteString(w, body)
	}))
	t.Cleanup(s.Close)
	return s, &got
}

func do(h http.Handler, method, target, ua, body string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, target, strings.NewReader(body))
	if ua != "" {
		r.Header.Set("User-Agent", ua)
	}
	r.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	return w
}

// TestRule17IngressAllowList: the mainland ingress forwards exactly POST and GET /report/v2,
// POST /facts, POST /suspect and POST /transport-research/v1; any other method or path is 404 and never reaches the relay
// (17 §2.2 "Mainland ingress").
func TestRule17IngressAllowList(t *testing.T) {
	relay, got := fakeRelay(t, 204, "")
	g := newIngress(relay.URL, nil, nil)
	for _, c := range []struct{ method, path string }{
		{"POST", "/report"}, {"GET", "/status/1?t=abcdefghijklmnop"}, {"GET", "/suspect/status/1"},
		{"POST", "/ping"}, {"POST", "/mine"}, {"POST", "/forget"}, {"POST", "/timings"},
		{"GET", "/requests"}, {"POST", "/plus/1"}, {"GET", "/transport-research/v1"},
		{"POST", "/diagnostics/network-fallback/v1"}, {"GET", "/ech-config"}, {"GET", "/"},
		{"PUT", "/report/v2"}, {"DELETE", "/report/v2"}, {"GET", "/facts"}, {"GET", "/suspect"},
		{"POST", "/report/v2/"}, {"POST", "/facts/../ping"}, {"POST", "//report/v2"},
		{"GET", "/releases/latest"}, {"GET", "/RimArcho.zip"}, {"CONNECT", "/report/v2"},
	} {
		w := do(g, c.method, "http://ingress"+c.path, agent, "{}")
		if w.Code != 404 || !strings.Contains(w.Body.String(), `"not_found"`) {
			t.Errorf("%s %s: %d %s", c.method, c.path, w.Code, w.Body)
		}
	}
	if len(*got) != 0 {
		t.Fatalf("forwarded %v", *got)
	}
	for _, c := range []struct{ method, path string }{
		{"POST", "/report/v2"}, {"GET", "/report/v2"}, {"POST", "/facts"}, {"POST", "/suspect"},
	} {
		body := "{}"
		if c.method == "GET" {
			body = ""
		}
		if w := do(g, c.method, "http://ingress"+c.path, agent, body); w.Code != 204 {
			t.Errorf("%s %s: %d", c.method, c.path, w.Code)
		}
	}
	if w := do(g, "POST", "http://ingress/transport-research/v1", "RimArcho-Transport-Research/1", "{}"); w.Code != 204 {
		t.Errorf("research: %d", w.Code)
	}
	if len(*got) != 5 {
		t.Fatalf("forwarded %d", len(*got))
	}
}

// TestRule17IngressResearchAnonymous: a Transport Research study passes only with the
// research agent, within the collector's size, and carries no sender hash: the ingress
// forwards only coarse network metadata (17 §2.2 "Transport research").
func TestRule17IngressResearchAnonymous(t *testing.T) {
	var headers []http.Header
	relay := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		headers = append(headers, r.Header.Clone())
		w.WriteHeader(204)
	}))
	t.Cleanup(relay.Close)
	g := newIngress(relay.URL, []byte(strings.Repeat("s", 32)), nil)
	if w := do(g, "POST", "http://ingress/transport-research/v1", agent, "{}"); w.Code != 403 {
		t.Fatalf("app agent: %d", w.Code)
	}
	if w := do(g, "POST", "http://ingress/transport-research/v1", "RimArcho-Transport-Research/1", strings.Repeat("x", 3*1024+1)); w.Code != 413 {
		t.Fatalf("too long: %d", w.Code)
	}
	if w := do(g, "POST", "http://ingress/transport-research/v1", "RimArcho-Transport-Research/1", "{}"); w.Code != 204 {
		t.Fatalf("study: %d", w.Code)
	}
	if w := do(g, "POST", "http://ingress/facts", agent, "{}"); w.Code != 204 {
		t.Fatalf("facts: %d", w.Code)
	}
	if len(headers) != 2 || headers[0].Get("X-Rimarcho-Sender") != "" || headers[0].Get("X-Rimarcho-Ingress") != "" ||
		headers[0].Get("X-Rimarcho-Research-Geo") != "//0" || headers[1].Get("X-Rimarcho-Sender") == "" {
		t.Fatalf("%v", headers)
	}
}

// TestRule17IngressPassesReceipts: the relay's status and receipt body come back byte for
// byte, the Idempotency-Key, User-Agent and Content-Type go forward, and nothing that names
// the client (address, forwarding headers, cookies) is added (17 §2.2 "Mainland ingress").
func TestRule17IngressPassesReceipts(t *testing.T) {
	for _, c := range []struct {
		status int
		body   string
	}{
		{200, `{"number":7,"url":"https://github.com/o/r/issues/7","token":"tok","issues":[{"number":7}]}`},
		{202, `{"error":"delivery_pending","issues":[]}`},
		{409, `{"error":"idempotency_conflict"}`},
		{429, `{"error":"ip_daily"}`},
		{502, `{"error":"github","detail":"x","issues":[]}`},
		{503, `{"error":"not_configured"}`},
	} {
		relay, got := fakeRelay(t, c.status, c.body)
		g := newIngress(relay.URL, nil, nil)
		r := httptest.NewRequest("POST", "http://ingress/report/v2?x=1", strings.NewReader(`{"title":"t"}`))
		r.RemoteAddr = "198.51.100.7:4567"
		r.Header.Set("User-Agent", agent)
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("Idempotency-Key", "0190f2b3c4d5-0123456789abcdef0123456789abcdef")
		r.Header.Set("X-Forwarded-For", "203.0.113.9")
		r.Header.Set("Cookie", "a=b")
		r.Header.Set("Content-Encoding", "gzip")
		w := httptest.NewRecorder()
		g.ServeHTTP(w, r)
		if w.Code != c.status || w.Body.String() != c.body || w.Header().Get("Cache-Control") != "no-store" ||
			w.Header().Get("Set-Cookie") != "" {
			t.Fatalf("%d: got %d %q %v", c.status, w.Code, w.Body, w.Header())
		}
		in := (*got)[0]
		if in.path != "/report/v2" || in.query != "" || in.body != `{"title":"t"}` ||
			in.header.Get("Idempotency-Key") != "0190f2b3c4d5-0123456789abcdef0123456789abcdef" ||
			in.header.Get("User-Agent") != agent || in.header.Get("Content-Type") != "application/json" {
			t.Fatalf("forwarded %+v", in)
		}
		for k := range in.header {
			switch k {
			case "User-Agent", "Content-Type", "Idempotency-Key", "Content-Length", "Accept-Encoding",
				"X-Rimarcho-Sender", "X-Rimarcho-Ingress":
			default:
				t.Fatalf("forwarded header %s", k)
			}
		}
		if strings.Contains(strings.Join(flatten(in.header), " "), "198.51.100.7") {
			t.Fatal("client address forwarded")
		}
	}
}

func flatten(h http.Header) (out []string) {
	for k, v := range h {
		out = append(out, k+": "+strings.Join(v, ","))
	}
	return out
}

// TestIngressRefusals: the Worker's user-agent check and size limits apply before anything
// is forwarded; a relay the ingress cannot reach is 502 with a code RimArcho keeps pending.
func TestIngressRefusals(t *testing.T) {
	relay, got := fakeRelay(t, 204, "")
	g := newIngress(relay.URL, nil, nil)
	if w := do(g, "POST", "http://ingress/facts", "curl/8", "{}"); w.Code != 403 || !strings.Contains(w.Body.String(), `"client"`) {
		t.Fatal(w.Code, w.Body)
	}
	if w := do(g, "POST", "http://ingress/facts", "", "{}"); w.Code != 403 {
		t.Fatal(w.Code)
	}
	for path, limit := range map[string]int{"/report/v2": 3 * 70000, "/facts": 3 * 4096, "/suspect": 3 * 8192} {
		if w := do(g, "POST", "http://ingress"+path, agent, strings.Repeat("a", limit+1)); w.Code != 413 ||
			!strings.Contains(w.Body.String(), `"too_long"`) {
			t.Fatal(path, w.Code)
		}
		if w := do(g, "POST", "http://ingress"+path, agent, strings.Repeat("a", limit)); w.Code != 204 {
			t.Fatal(path, w.Code)
		}
	}
	if len(*got) != 3 {
		t.Fatalf("forwarded %d", len(*got))
	}
	relay.Close()
	w := do(g, "POST", "http://ingress/report/v2", agent, "{}")
	if w.Code != 502 || !strings.Contains(w.Body.String(), `"upstream_unreachable"`) {
		t.Fatal(w.Code, w.Body)
	}
}

// TestIngressPerClientLimit: one client gets perClientLimit forwards a window; another client
// is unaffected; the window's counts are dropped when it ends.
func TestIngressPerClientLimit(t *testing.T) {
	relay, _ := fakeRelay(t, 204, "")
	g := newIngress(relay.URL, nil, nil)
	now := time.Unix(1_800_000_000, 0)
	g.limit = newLimiter(func() time.Time { return now })
	send := func(addr string) int {
		r := httptest.NewRequest("POST", "http://ingress/facts", strings.NewReader("{}"))
		r.RemoteAddr = addr
		r.Header.Set("User-Agent", agent)
		w := httptest.NewRecorder()
		g.ServeHTTP(w, r)
		return w.Code
	}
	for range perClientLimit {
		if c := send("198.51.100.7:1"); c != 204 {
			t.Fatal(c)
		}
	}
	if c := send("198.51.100.7:2"); c != 429 {
		t.Fatal(c)
	}
	if c := send("198.51.100.8:1"); c != 204 {
		t.Fatal(c)
	}
	now = now.Add(perClientWindow)
	if c := send("198.51.100.7:3"); c != 204 {
		t.Fatal(c)
	}
}

// TestRule17IngressHealthLikeWorker: /health has the Worker's fields and methods, so the
// Transport Research trial reads both targets the same way (17 §2.2).
func TestRule17IngressHealthLikeWorker(t *testing.T) {
	g := newIngress("http://127.0.0.1:1", nil, nil)
	w := do(g, "GET", "http://ingress/health", "", "")
	var m map[string]any
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &m) != nil ||
		!reflect.DeepEqual(m, map[string]any{"ok": true, "country": "", "asn": 0.0, "colo": ""}) ||
		w.Header().Get("Content-Type") != "application/json; charset=utf-8" {
		t.Fatal(w.Code, w.Body)
	}
	if w := do(g, "HEAD", "http://ingress/health", "", ""); w.Code != 200 {
		t.Fatal(w.Code)
	}
	if w := do(g, "POST", "http://ingress/health", "", ""); w.Code != 405 {
		t.Fatal(w.Code)
	}
}

func testCert(t *testing.T) (tls.Certificate, *x509.CertPool) {
	key, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	tmpl := &x509.Certificate{SerialNumber: big.NewInt(1), DNSNames: []string{"ingress.test"},
		NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(time.Hour)}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	c, _ := x509.ParseCertificate(der)
	pool := x509.NewCertPool()
	pool.AddCert(c)
	return tls.Certificate{Certificate: [][]byte{der}, PrivateKey: key}, pool
}

// TestIngressWritesNothing serves the health check and forwards over real TLS and QUIC from
// an empty working and temporary directory, and checks both stay empty; the servers' error
// logs are discarded (a TLS handshake error names the client's address), and the source
// has no call that writes a file (17 §2.2 "Mainland ingress": no bodies, queue or logs).
func TestIngressWritesNothing(t *testing.T) {
	work, tmp := t.TempDir(), t.TempDir()
	t.Chdir(work)
	t.Setenv("TMPDIR", tmp)
	t.Setenv("TEMP", tmp)
	t.Setenv("TMP", tmp)
	var forwarded atomic.Int32
	relay := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		io.Copy(io.Discard, r.Body)
		forwarded.Add(1)
		w.WriteHeader(204)
	}))
	defer relay.Close()
	pair, pool := testCert(t)
	tcp, h3 := servers("127.0.0.1:0", &tls.Config{MinVersion: tls.VersionTLS12, Certificates: []tls.Certificate{pair}}, newIngress(relay.URL, nil, nil))
	if tcp.ErrorLog == nil || h3.Logger != nil {
		t.Fatal("a server would log")
	}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	go tcp.ServeTLS(ln, "", "")
	defer tcp.Close()
	udp, err := net.ListenPacket("udp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	go h3.Serve(udp)
	defer h3.Close()
	cfg := &tls.Config{ServerName: "ingress.test", RootCAs: pool, MinVersion: tls.VersionTLS13}
	h3c := &http3.Transport{TLSClientConfig: cfg, QUICConfig: &quic.Config{Versions: []quic.Version{quic.Version1}}}
	defer h3c.Close()
	legs := map[string]struct {
		rt   http.RoundTripper
		base string
	}{
		"tcp":  {&http.Transport{TLSClientConfig: cfg, ForceAttemptHTTP2: true}, "https://" + ln.Addr().String()},
		"quic": {h3c, "https://" + udp.LocalAddr().String()},
	}
	for name, leg := range legs {
		client := &http.Client{Transport: leg.rt, Timeout: 10 * time.Second}
		for _, path := range []string{"/health", "/facts", "/suspect", "/report/v2", "/nope"} {
			method := "POST"
			if path == "/health" {
				method = "GET"
			}
			req, _ := http.NewRequestWithContext(context.Background(), method, leg.base+path, strings.NewReader(`{"synthetic":true}`))
			req.Header.Set("User-Agent", agent)
			res, err := client.Do(req)
			if err != nil {
				t.Fatal(name, path, err)
			}
			res.Body.Close()
		}
	}
	// a failed handshake, which net/http would log with the client's address
	if c, err := tls.Dial("tcp", ln.Addr().String(), &tls.Config{ServerName: "other.test", MinVersion: tls.VersionTLS13}); err == nil {
		c.Close()
	}
	if forwarded.Load() != 6 {
		t.Fatalf("forwarded %d", forwarded.Load())
	}
	for _, d := range []string{work, tmp} {
		if e, _ := os.ReadDir(d); len(e) != 0 {
			t.Fatalf("%s has %v", d, e)
		}
	}
	writes := regexp.MustCompile(`os\.(Create|WriteFile|OpenFile|Mkdir|MkdirAll|Rename|CreateTemp|MkdirTemp)|log\.SetOutput|ioutil\.`)
	files, _ := filepath.Glob(filepath.Join(sourceDir(t), "*.go"))
	for _, f := range files {
		if strings.HasSuffix(f, "_test.go") {
			continue
		}
		b, _ := os.ReadFile(f)
		if m := writes.Find(b); m != nil {
			t.Errorf("%s: %s", filepath.Base(f), m)
		}
	}
}

// testSourceDir is the package folder, read before any test changes directory.
var testSourceDir, _ = os.Getwd()

func sourceDir(t *testing.T) string {
	if testSourceDir == "" {
		t.Fatal("no source folder")
	}
	return testSourceDir
}

// TestRule17IngressSenderHash: with the Worker's secret, each forward names its client by a
// keyed hash of the address and the UTC day (never the address) with a tag the Worker checks,
// so the Worker's per-sender limits count mainland players apart (17 §2.2 "Mainland
// ingress"); without the secret neither header is sent.
func TestRule17IngressSenderHash(t *testing.T) {
	relay, got := fakeRelay(t, 204, "")
	secret := []byte(strings.Repeat("s", 40))
	g := newIngress(relay.URL, secret, nil)
	g.now = func() time.Time { return time.Date(2026, 12, 11, 23, 0, 0, 0, time.UTC) }
	send := func(g *ingress, addr string) http.Header {
		r := httptest.NewRequest("POST", "http://ingress/facts", strings.NewReader("{}"))
		r.RemoteAddr = addr
		r.Header.Set("User-Agent", agent)
		g.ServeHTTP(httptest.NewRecorder(), r)
		return (*got)[len(*got)-1].header
	}
	mac := func(msg string) string {
		m := hmac.New(sha256.New, secret)
		m.Write([]byte(msg))
		return base64.RawURLEncoding.EncodeToString(m.Sum(nil))
	}
	a, b := send(g, "198.51.100.7:1"), send(g, "198.51.100.8:1")
	want := mac("sender\n2026-12-11\n198.51.100.7")
	if a.Get("X-Rimarcho-Sender") != want || a.Get("X-Rimarcho-Ingress") != mac("tag\n"+want) ||
		b.Get("X-Rimarcho-Sender") == want || len(want) != 43 ||
		strings.Contains(strings.Join(flatten(a), " "), "198.51.100.7") {
		t.Fatal(a, b)
	}
	if h := send(newIngress(relay.URL, nil, nil), "198.51.100.7:1"); h.Get("X-Rimarcho-Sender") != "" || h.Get("X-Rimarcho-Ingress") != "" {
		t.Fatal(h)
	}
}

// TestRule17IngressAnswersByIP: a connection without a server name (RimArcho connects by IP)
// gets the files' certificate, whose key RimArcho pins, also when Let's Encrypt serves the
// host name; a pinned client accepts that key and refuses another (17 §2.2 "Mainland
// ingress").
func TestRule17IngressAnswersByIP(t *testing.T) {
	pair, _ := testCert(t)
	dir := t.TempDir()
	certFile, keyFile := filepath.Join(dir, "cert.pem"), filepath.Join(dir, "key.pem")
	der, _ := x509.MarshalPKCS8PrivateKey(pair.PrivateKey)
	os.WriteFile(certFile, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: pair.Certificate[0]}), 0o600)
	os.WriteFile(keyFile, pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: der}), 0o600)
	cfg, err := certificates(certFile, keyFile, "ingress.example", filepath.Join(dir, "acme"))
	if err != nil {
		t.Fatal(err)
	}
	got, err := cfg.GetCertificate(&tls.ClientHelloInfo{ServerName: ""})
	if err != nil || string(got.Certificate[0]) != string(pair.Certificate[0]) {
		t.Fatal(err)
	}
	leaf, _ := x509.ParseCertificate(pair.Certificate[0])
	tcp, _ := servers("127.0.0.1:0", cfg, newIngress("http://127.0.0.1:1", nil, nil))
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	go tcp.ServeTLS(ln, "", "")
	defer tcp.Close()
	for _, c := range []struct {
		pin string
		ok  bool
	}{{pinOf(leaf), true}, {base64.StdEncoding.EncodeToString(make([]byte, 32)), false}} {
		client := &http.Client{Timeout: 5 * time.Second, Transport: &http.Transport{TLSClientConfig: pinnedConfig(c.pin)}}
		res, err := client.Get("https://" + ln.Addr().String() + "/health")
		if (err == nil) != c.ok {
			t.Fatal(c.ok, err)
		}
		if err == nil {
			res.Body.Close()
		}
	}
}

// TestRule17ResearchRegionCode: prefer the local subdivision code and map known
// Chinese provinces by name only when absent; never return raw names (17 §2.2).
func TestRule17ResearchRegionCode(t *testing.T) {
	for _, c := range [][4]string{{"CN", "", "Zhejiang", "ZJ"}, {"CN", "", "Shanghai", "SH"}, {"US", "CA", "California", "CA"}, {"US", "", "Shanghai", ""}, {"CN", "", "unknown", ""}} {
		if got := provinceCode(c[0], c[1], c[2]); got != c[3] {
			t.Errorf("%v: %q", c, got)
		}
	}
}
