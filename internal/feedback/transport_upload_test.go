package feedback

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// TestRule17ResearchUploadWorkingRoute: a study goes up by a way the relay's study just found
// working, TCP+ECH first, then QUIC v1 (on the address family it worked on), and plain TLS
// over TCP last, always; the mainland study uses the relay study's ways. Each try names
// itself in upload_via; a relay that answered ends the tries, and one that refuses the new
// fields (HTTP 400, a collector from before them) gets the study once more without them
// (17 §2.2).
func TestRule17ResearchUploadWorkingRoute(t *testing.T) {
	ok := ResearchTrial{Stage: "body", Result: "ok", Latency: "lt1s"}
	fail := ResearchTrial{Stage: "quic-handshake", Result: "timeout", Latency: "gte3s"}
	study := func(trial func(peer string, leg researchLeg) ResearchTrial) TransportStudy {
		return runTransportStudy(context.Background(),
			func(context.Context) (studyPeers, error) {
				return studyPeers{primary: "192.0.2.1", alternate: "2001:db8::1"}, nil
			},
			func(context.Context, string) (echBootstrap, string) {
				return echBootstrap{config: []byte("cfg"), expiry: time.Now().Add(time.Minute)}, "quic"
			},
			func(_ context.Context, peer string, leg researchLeg, _ []byte) ResearchTrial { return trial(peer, leg) }, true)
	}
	vias := func(r studyReach) []string {
		var out []string
		for _, rt := range uploadRoutes(researchOrigin, r) {
			out = append(out, rt.via)
		}
		return out
	}
	all := study(func(string, researchLeg) ResearchTrial { return ok })
	if all.reached.peer != "192.0.2.1" || all.reached.quicPeer != "192.0.2.1" || string(all.reached.ech) != "cfg" ||
		!slices.Equal(vias(all.reached), []string{"tcp-ech", "quic", "tcp"}) {
		t.Fatalf("%+v %v", all.reached, vias(all.reached))
	}
	// QUIC worked only on the other family; TCP+ECH failed: QUIC on that address, then TCP.
	other := study(func(peer string, leg researchLeg) ResearchTrial {
		if leg.ech || leg.quic && peer == "192.0.2.1" {
			return fail
		}
		return ok
	})
	if other.reached.quicPeer != "2001:db8::1" || len(other.reached.ech) != 0 || !slices.Equal(vias(other.reached), []string{"quic", "tcp"}) {
		t.Fatalf("%+v", other.reached)
	}
	none := study(func(string, researchLeg) ResearchTrial { return fail })
	if !slices.Equal(vias(none.reached), []string{"tcp"}) {
		t.Fatalf("%+v", none.reached)
	}
	b, _ := json.Marshal(all)
	if strings.Contains(string(b), "192.0.2.1") || strings.Contains(string(b), "cfg") || strings.Contains(string(b), "upload_via") {
		t.Fatalf("the study's ways leaked onto the wire: %s", b)
	}
	old := MainlandHost
	t.Cleanup(func() { MainlandHost = old })
	MainlandHost = "ingress.example"
	out := runStudies(context.Background(), func(_ context.Context, host string) TransportStudy {
		if host == MainlandHost {
			return newStudy()
		}
		return all
	})
	if len(out) != 2 || out[1].reached.quicPeer != "192.0.2.1" || string(out[1].reached.ech) != "cfg" {
		t.Fatalf("%+v", out)
	}

	// The tries: a way that fails moves on; the first that answers ends them.
	var posts []string
	route := func(via string, status int, err error) uploadRoute {
		return uploadRoute{via, func(_ context.Context, _ string, b []byte) (int, error) {
			posts = append(posts, via+" "+string(b))
			return status, err
		}}
	}
	s := TransportStudy{Version: 4, Build: "1.3.4-network.2", Unsent: "1"}
	body := studyBody(s)
	routes := []uploadRoute{route("tcp-ech", 0, context.DeadlineExceeded), route("quic", 204, nil), route("tcp", 204, nil)}
	if err := uploadTransportStudy(context.Background(), "https://relay.invalid", routes, body); err != nil ||
		len(posts) != 2 || !strings.Contains(posts[0], `"build":"1.3.4-network.2"`) || !strings.Contains(posts[0], `"upload_via":"tcp-ech"`) || !strings.Contains(posts[1], `"upload_via":"quic","unsent":"1"`) {
		t.Fatalf("%v %q", err, posts)
	}
	// An older collector: 400 for the new fields, then the same way without them.
	posts = nil
	older := uploadRoute{"tcp", func(_ context.Context, _ string, b []byte) (int, error) {
		posts = append(posts, string(b))
		if strings.Contains(string(b), "build") || strings.Contains(string(b), "upload_via") || strings.Contains(string(b), "unsent") {
			return http.StatusBadRequest, nil
		}
		return http.StatusNoContent, nil
	}}
	if err := uploadTransportStudy(context.Background(), "https://relay.invalid", []uploadRoute{older}, body); err != nil || len(posts) != 2 {
		t.Fatalf("%v %q", err, posts)
	}
	// A report refused for itself is not retried endlessly: twice at most, then an error.
	posts = nil
	if err := uploadTransportStudy(context.Background(), "https://relay.invalid", []uploadRoute{route("tcp", 400, nil)}, body); err == nil || len(posts) != 2 {
		t.Fatalf("%v %q", err, posts)
	}
}

// TestResearchUploadECHRetry: a TCP+ECH upload whose configuration the server rejects with a
// current one is made once more with that one, and only once.
func TestResearchUploadECHRetry(t *testing.T) {
	var got []string
	status, err := retryECH([]byte("old"), func(cfg []byte) (int, error) {
		got = append(got, string(cfg))
		return 0, &tls.ECHRejectionError{RetryConfigList: []byte("new" + string(cfg))}
	})
	if !slices.Equal(got, []string{"old", "newold"}) || status != 0 || err == nil {
		t.Fatal(got, err)
	}
	got = nil
	if _, err := retryECH([]byte("old"), func(cfg []byte) (int, error) {
		got = append(got, string(cfg))
		return 0, &tls.ECHRejectionError{}
	}); len(got) != 1 || err == nil {
		t.Fatal(got, err)
	}
}

// TestRule17ResearchConfigParallel: a study asks for the ECH configuration over TCP and QUIC at
// once and takes the first valid answer, so a network that holds the plain-name TCP request
// no longer costs its timeout; a configuration still valid from this session goes first,
// with the source and time of its fetch, and asks nothing (17 §2.2).
func TestRule17ResearchConfigParallel(t *testing.T) {
	saved := configFetch
	t.Cleanup(func() {
		configFetch = saved
		echCache.Lock()
		delete(echCache.byHost, "relay.test")
		echCache.Unlock()
	})
	configFetch.tcp = func(ctx context.Context, _ *url.URL, _ string) (echBootstrap, error) {
		<-ctx.Done() // the plain-name request is held
		return echBootstrap{}, ctx.Err()
	}
	configFetch.quic = func(context.Context, *url.URL, string) (echBootstrap, error) {
		return echBootstrap{config: []byte("cfg"), expiry: time.Now().Add(time.Minute)}, nil
	}
	start := time.Now()
	b, source := studyConfig(context.Background(), "relay.test", "192.0.2.1")
	if source != "quic" || string(b.config) != "cfg" || b.peer != "192.0.2.1" || b.band != "lt250ms" || time.Since(start) > 2*time.Second {
		t.Fatalf("%s %+v after %v", source, b, time.Since(start))
	}
	// Cached: no new request, the first fetch's source and time.
	var again atomic.Int32
	configFetch.tcp = func(context.Context, *url.URL, string) (echBootstrap, error) {
		again.Add(1)
		return echBootstrap{}, nil
	}
	configFetch.quic = configFetch.tcp
	s := runTransportStudy(context.Background(),
		func(context.Context) (studyPeers, error) { return studyPeers{primary: "192.0.2.1"}, nil },
		func(ctx context.Context, peer string) (echBootstrap, string) {
			time.Sleep(300 * time.Millisecond) // would read lt1s if timed again
			return studyConfig(ctx, "relay.test", peer)
		},
		func(context.Context, string, researchLeg, []byte) ResearchTrial {
			return ResearchTrial{Stage: "body", Result: "ok", Latency: "lt1s"}
		}, false)
	if again.Load() != 0 || s.Config != "quic" || s.ConfigLatency != "lt250ms" {
		t.Fatalf("asked %d, %s %s", again.Load(), s.Config, s.ConfigLatency)
	}
	// Expired, and neither way answers: unavailable.
	echCache.Lock()
	b = echCache.byHost["relay.test"]
	b.expiry = time.Now().Add(-time.Second)
	echCache.byHost["relay.test"] = b
	echCache.Unlock()
	configFetch.quic = func(context.Context, *url.URL, string) (echBootstrap, error) {
		return echBootstrap{}, errors.New("blocked")
	}
	configFetch.tcp = func(context.Context, *url.URL, string) (echBootstrap, error) { return echBootstrap{}, nil }
	if b, source := studyConfig(context.Background(), "relay.test", "192.0.2.1"); source != "unavailable" || len(b.config) != 0 {
		t.Fatal(source, b)
	}
}
