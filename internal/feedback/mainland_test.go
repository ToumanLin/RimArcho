package feedback

import (
	"context"
	"crypto/x509"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"slices"
	"strings"
	"syscall"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/netcfg"
)

type mainlandHit struct{ path, key, body string }

// fakeMainland is a local stand-in for the ingress; it answers each path like the relay.
func fakeMainland(t *testing.T, fallback string) *[]mainlandHit {
	var hits []mainlandHit
	s := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		hits = append(hits, mainlandHit{r.URL.Path, r.Header.Get("Idempotency-Key"), string(b)})
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/report/v2":
			io.WriteString(w, `{"number":12,"url":"https://github.com/o/r/issues/12","token":"tok12","issues":[{"number":12,"url":"https://github.com/o/r/issues/12","token":"tok12"}]}`)
		case "/suspect":
			io.WriteString(w, `{"ok":true,"number":3,"token":"s3"}`)
		default:
			w.WriteHeader(http.StatusNoContent)
		}
	}))
	t.Cleanup(s.Close)
	oldHost, oldClient := MainlandHost, mainlandClient
	t.Cleanup(func() {
		MainlandHost, mainlandClient = oldHost, oldClient
		netcfg.Configure(netcfg.Settings{})
	})
	u, _ := url.Parse(s.URL)
	MainlandHost = u.Host
	mainlandClient = func() *http.Client { return strictClient(s.Client().Transport) }
	netcfg.Configure(netcfg.Settings{Proxy: "off", Fallback: fallback})
	return &hits
}

// closedRelay is a loopback address nothing listens on: connection refused.
func closedRelay(t *testing.T) string {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := ln.Addr().String()
	ln.Close()
	return "http://" + addr
}

// TestReachabilityRealSocketErrors: a refused connection, as the operating system reports it
// (on Windows a Winsock code, not syscall.ECONNREFUSED), counts as a relay not reached, so the
// alternate routes and the ingress are tried; a relay that answered does not.
func TestReachabilityRealSocketErrors(t *testing.T) {
	_, err := http.Get(closedRelay(t) + "/health")
	if err == nil || !reachabilityError(err) {
		t.Fatalf("refused: %v", err)
	}
	for _, e := range platformUnreachable {
		if !reachabilityError(&net.OpError{Op: "read", Net: "tcp", Err: os.NewSyscallError("wsarecv", e)}) {
			t.Fatal(e)
		}
	}
	if reachabilityError(errors.New("HTTP 503")) || reachabilityError(x509.UnknownAuthorityError{}) {
		t.Fatal("not a reachability error")
	}
}

// TestRule17MainlandIngressAfterRelayFails: the mainland ingress gets a feedback upload only
// when the relay could not be reached and network.fallback is not off; the same
// Idempotency-Key and body go, so the relay's receipt still makes it one report; a relay
// that answered, or a certificate error, never moves the upload (17 §2.2 "Mainland
// ingress").
func TestRule17MainlandIngressAfterRelayFails(t *testing.T) {
	refused := fmt.Errorf("dial: %w", syscall.ECONNREFUSED)
	official, _ := url.Parse("https://" + primaryFeedbackHost + "/report/v2")
	r := deliveryRequest{endpoint: official, agent: "RimArcho/test", snapshot: deliverySnapshot{id: "0190f2b3c4d5-0123456789abcdef0123456789abcdef", body: []byte(`{"title":"t"}`)}}
	ctx := context.Background()

	hits := fakeMainland(t, "off")
	if _, err := r.viaMainland(ctx, deliveryResponse{}, refused); !errors.Is(err, syscall.ECONNREFUSED) || len(*hits) != 0 {
		t.Fatalf("network.fallback off: %v %v", err, *hits)
	}
	netcfg.Configure(netcfg.Settings{Proxy: "off"})
	if res, err := r.viaMainland(ctx, deliveryResponse{status: 502, Error: "github"}, nil); err != nil || res.Error != "github" || len(*hits) != 0 {
		t.Fatalf("relay answered: %v %v", err, *hits)
	}
	if _, err := r.viaMainland(ctx, deliveryResponse{}, x509.UnknownAuthorityError{}); err == nil || len(*hits) != 0 {
		t.Fatalf("certificate error: %v %v", err, *hits)
	}
	res, err := r.viaMainland(ctx, deliveryResponse{}, refused)
	if err != nil || res.status != 200 || len(res.Issues) != 1 || res.Issues[0].ReplyToken != "tok12" {
		t.Fatalf("%+v %v", res, err)
	}
	if h := (*hits)[0]; len(*hits) != 1 || h.path != "/report/v2" || h.key != r.snapshot.id || h.body != `{"title":"t"}` {
		t.Fatalf("%+v", *hits)
	}
	if sent, err := deliveryOutcome(res, "k", r.snapshot.id, 1); err != nil || sent[0].Number != 12 {
		t.Fatal(sent, err)
	}
	old := MainlandHost
	MainlandHost = ""
	if _, err := r.viaMainland(ctx, deliveryResponse{}, refused); err == nil || len(*hits) != 1 {
		t.Fatal("no ingress host yet, still tried")
	}
	MainlandHost = old
}

// TestRule17MainlandIngressFactsAndSuspect: Mod facts and suspicious-Mod reports take the
// ingress the same way: once, after the relay was unreachable, not with network.fallback off.
func TestRule17MainlandIngressFactsAndSuspect(t *testing.T) {
	ctx := context.Background()
	relay := closedRelay(t)
	hits := fakeMainland(t, "off")
	if err := SendFacts(ctx, nil, relay+"/facts", "RimArcho/test", `{"facts":[]}`); !errors.Is(err, ErrPingRetry) || len(*hits) != 0 {
		t.Fatal(err, *hits)
	}
	if _, err := SendSuspect(ctx, relay+"/suspect", "RimArcho/test", Suspect{}); err == nil || len(*hits) != 0 {
		t.Fatal(err, *hits)
	}
	netcfg.Configure(netcfg.Settings{Proxy: "off"})
	// Only uploads meant for the official relay move: not a test's or a self-hosted one.
	if err := SendFacts(ctx, nil, relay+"/facts", "RimArcho/test", `{"facts":[]}`); !errors.Is(err, ErrPingRetry) || len(*hits) != 0 {
		t.Fatal(err, *hits)
	}
	old := officialRelays
	t.Cleanup(func() { officialRelays = old })
	officialRelays = append(slices.Clone(old), strings.TrimPrefix(relay, "http://"))
	if err := SendFacts(ctx, nil, relay+"/facts", "RimArcho/test", `{"facts":[]}`); err != nil {
		t.Fatal(err)
	}
	rec, err := SendSuspect(ctx, relay+"/suspect", "RimArcho/test", Suspect{})
	if err != nil || rec.Number != 3 || rec.Token != "s3" {
		t.Fatal(rec, err)
	}
	if len(*hits) != 2 || (*hits)[0].path != "/facts" || (*hits)[0].body != `{"facts":[]}` ||
		(*hits)[1].path != "/suspect" || !strings.Contains((*hits)[1].body, `"workshop"`) {
		t.Fatalf("%+v", *hits)
	}
	// A relay that answers, even 5xx, is final.
	up := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(503) }))
	defer up.Close()
	if err := SendFacts(ctx, nil, up.URL+"/facts", "RimArcho/test", `{}`); !errors.Is(err, ErrPingRetry) || len(*hits) != 2 {
		t.Fatal(err, *hits)
	}
}
