package feedback

import (
	"context"
	"encoding/json"
	"net"
	"reflect"
	"strings"
	"testing"
	"time"
)

// TestRule17ResearchStudyLegs: a relay study is version 2: the four paired trials (TCP, QUIC v1,
// each with ECH) against one peer, then TCP on port 8443 and TCP with a split ClientHello,
// last so the first four keep version 1's conditions (17 §2.2).
func TestRule17ResearchStudyLegs(t *testing.T) {
	var calls []string
	s := runTransportStudy(context.Background(),
		func(context.Context) (string, error) { return "192.0.2.1", nil },
		func(_ context.Context, peer string) (echBootstrap, string) {
			if peer != "192.0.2.1" {
				t.Fatal(peer)
			}
			return echBootstrap{config: []byte("config"), expiry: time.Now().Add(time.Minute)}, "tcp"
		},
		func(_ context.Context, peer string, leg researchLeg, cfg []byte) ResearchTrial {
			if peer != "192.0.2.1" || leg.ech != (len(cfg) != 0) {
				t.Fatal(peer, leg)
			}
			mode := "tcp"
			if leg.quic {
				mode = "quic"
			}
			if len(cfg) != 0 {
				mode += "+ech"
			}
			if leg.port != "" {
				mode += ":" + leg.port
			}
			if leg.split {
				mode += "+split"
			}
			calls = append(calls, mode)
			return ResearchTrial{Stage: "body", Result: "ok", Latency: "lt1s"}
		}, true)
	b, _ := json.Marshal(s)
	if !reflect.DeepEqual(calls, []string{"tcp", "quic", "tcp+ech", "quic+ech", "tcp:8443", "tcp+split"}) ||
		strings.Contains(string(b), "192.0.2.1") || s.Config != "tcp" || s.DNS != "ok" || s.Version != 2 || len(s.Extra) != 2 {
		t.Fatalf("%v %s", calls, b)
	}
	if !reflect.DeepEqual(ExtraLegNames, [...]string{"tcp-8443", "tcp-split"}) {
		t.Fatal(ExtraLegNames)
	}
	// The mainland ingress has no server name and one port: its study stays version 1.
	s = runTransportStudy(context.Background(), func(context.Context) (string, error) { return "192.0.2.1", nil },
		func(context.Context, string) (echBootstrap, string) { return echBootstrap{}, "unavailable" },
		func(context.Context, string, researchLeg, []byte) ResearchTrial {
			return ResearchTrial{Stage: "body", Result: "ok", Latency: "lt1s"}
		}, false)
	if b, _ := json.Marshal(s); s.Version != 1 || strings.Contains(string(b), "extra") {
		t.Fatal(string(b))
	}
	// A saved report sent by hand keeps the same shape: version 2 only with both extra legs.
	b, _ = json.Marshal(s)
	for _, bad := range []string{strings.Replace(string(b), `"version":1`, `"version":2`, 1),
		strings.Replace(string(b), `"trials"`, `"extra":[],"trials"`, 1)} {
		if err := SendTransportStudy(context.Background(), strings.NewReader(bad)); err == nil || !strings.Contains(err.Error(), "invalid transport report") {
			t.Fatal(bad, err)
		}
	}
}

func TestTransportStudySkipsUnavailableLegs(t *testing.T) {
	resolve := func(context.Context) (string, error) { return "192.0.2.1", nil }
	config := func(context.Context, string) (echBootstrap, string) { return echBootstrap{}, "unavailable" }
	count := 0
	trial := func(context.Context, string, researchLeg, []byte) ResearchTrial {
		count++
		return ResearchTrial{Stage: "headers", Result: "timeout", Latency: "gte3s"}
	}
	s := runTransportStudy(context.Background(), resolve, config, trial, true)
	if count != 4 || s.Extra[1].Result != "timeout" || s.Trials[2].Result != "skipped" || s.Trials[3].Latency != "none" {
		t.Fatal(s)
	}
	s = runTransportStudy(context.Background(), func(context.Context) (string, error) {
		return "", &net.DNSError{IsTimeout: true}
	}, config, trial, true)
	if count != 4 || s.DNS != "timeout" || s.Config != "skipped" || s.Extra[0].Stage != "skipped" {
		t.Fatal(s)
	}
}

// TestRule17ResearchMainlandTargetSeparate: with the mainland ingress set, one study runs per
// target, against its own host, and the mainland study carries target "bj" so the collector
// keeps it apart; without it only the relay is studied. A report with any other target is
// refused before upload (17 §2.2 "Mainland ingress").
func TestRule17ResearchMainlandTargetSeparate(t *testing.T) {
	var hosts []string
	study := func(_ context.Context, host string) TransportStudy {
		hosts = append(hosts, host)
		return newStudy()
	}
	old := MainlandHost
	t.Cleanup(func() { MainlandHost = old })
	MainlandHost = ""
	if s := runStudies(context.Background(), study); len(s) != 1 || s[0].Target != "" {
		t.Fatal(s)
	}
	MainlandHost = "ingress.example"
	s := runStudies(context.Background(), study)
	if len(s) != 2 || s[0].Beijing != "skip/skip" || s[1].Beijing != "" || s[0].Target != "" || s[1].Target != MainlandTarget ||
		!reflect.DeepEqual(hosts, []string{primaryFeedbackHost, primaryFeedbackHost, "ingress.example"}) {
		t.Fatal(s, hosts)
	}
	b, _ := json.Marshal(s[1])
	if !strings.Contains(string(b), `"target":"bj"`) {
		t.Fatal(string(b))
	}
	b, _ = json.Marshal(s[0])
	if strings.Contains(string(b), `"target"`) {
		t.Fatal(string(b))
	}
	report := strings.Replace(string(b), `{"version"`, `{"target":"elsewhere","version"`, 1)
	if err := SendTransportStudy(context.Background(), strings.NewReader(report)); err == nil ||
		!strings.Contains(err.Error(), "invalid transport report") {
		t.Fatal(err)
	}
}

// TestRule17ResearchBudgetPerTarget: each target's study has its own time, so a relay study
// that uses all of its budget leaves the mainland study a whole one (17 §2.2).
func TestRule17ResearchBudgetPerTarget(t *testing.T) {
	oldHost, oldBudget := MainlandHost, studyBudget
	t.Cleanup(func() { MainlandHost, studyBudget = oldHost, oldBudget })
	MainlandHost, studyBudget = "ingress.example", 80*time.Millisecond
	var left time.Duration
	out := runStudies(context.Background(), func(ctx context.Context, host string) TransportStudy {
		if host == MainlandHost {
			d, _ := ctx.Deadline()
			left = time.Until(d)
		} else {
			<-ctx.Done()
		}
		return TransportStudy{Version: 1}
	})
	if len(out) != 2 || out[1].Target != MainlandTarget || left < studyBudget/2 {
		t.Fatalf("%d studies, mainland had %v", len(out), left)
	}
}
