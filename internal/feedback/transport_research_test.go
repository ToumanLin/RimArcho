package feedback

import (
	"context"
	"encoding/json"
	"net"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/ToumanLin/RimArcho/internal/netcfg"
)

// TestRule17ResearchStudyLegs: a relay study is version 4: the four paired trials (TCP, QUIC v1,
// each with ECH) against one peer, and TCP on port 8443, TCP with the ClientHello cut three ways (two records in two writes, two
// records in one write, one record in two writes) and QUIC after a random datagram, all nine
// in one random order that the study records: a control runs before a technique as often as
// after it (17 §2.2).
func TestRule17ResearchStudyLegs(t *testing.T) {
	var calls []string
	s := runTransportStudy(context.Background(),
		func(context.Context) (studyPeers, error) { return studyPeers{primary: "192.0.2.1"}, nil },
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
			mode += map[netcfg.HelloCut]string{netcfg.CutRecordsWrites: "+split", netcfg.CutRecords: "+record1", netcfg.CutWrites: "+seg"}[leg.cut]
			if leg.noise {
				mode += "+noise"
			}
			calls = append(calls, mode)
			return ResearchTrial{Stage: "body", Result: "ok", Latency: "lt1s"}
		}, true)
	b, _ := json.Marshal(s)
	if len(calls) != 9 {
		t.Fatal(calls)
	}
	for i, at := range strings.Split(s.Order, "") {
		if want := []string{"tcp", "quic", "tcp+ech", "quic+ech", "tcp:8443", "tcp+split", "tcp+record1", "tcp+seg", "quic+noise"}[at[0]-'0']; calls[i] != want {
			t.Fatalf("order %s, ran %v", s.Order, calls)
		}
	}
	slices.Sort(calls)
	if !reflect.DeepEqual(calls, []string{"quic", "quic+ech", "quic+noise", "tcp", "tcp+ech", "tcp+record1", "tcp+seg", "tcp+split", "tcp:8443"}) ||
		strings.Contains(string(b), "192.0.2.1") || s.Config != "tcp" || s.DNS != "ok" || s.Version != 4 || len(s.Extra) != 5 {
		t.Fatalf("%v %s", calls, b)
	}
	if !reflect.DeepEqual(ExtraLegNames, [...]string{"tcp-8443", "tcp-split", "tcp-record1", "tcp-seg", "quic-noise"}) {
		t.Fatal(ExtraLegNames)
	}
	// The mainland ingress has no server name and one port: its study omits extra legs.
	s = runTransportStudy(context.Background(), func(context.Context) (studyPeers, error) { return studyPeers{primary: "192.0.2.1"}, nil },
		func(context.Context, string) (echBootstrap, string) { return echBootstrap{}, "unavailable" },
		func(context.Context, string, researchLeg, []byte) ResearchTrial {
			return ResearchTrial{Stage: "body", Result: "ok", Latency: "lt1s"}
		}, false)
	if b, _ := json.Marshal(s); s.Version != 3 || strings.Contains(string(b), "extra") {
		t.Fatal(string(b))
	}
	// A saved report sent by hand keeps the same shape: version 2 only with both extra legs.
	s.Version = 1
	s.Family = ""
	b, _ = json.Marshal(s)
	for _, bad := range []string{strings.Replace(string(b), `"version":1`, `"version":2`, 1),
		strings.Replace(string(b), `"trials"`, `"extra":[],"trials"`, 1)} {
		if err := SendTransportStudy(context.Background(), strings.NewReader(bad)); err == nil || !strings.Contains(err.Error(), "invalid transport report") {
			t.Fatal(bad, err)
		}
	}
}

// TestRule17ResearchControlsShuffled: no pair of a relay study has a fixed order; over many
// studies each technique runs before its control about as often as after it, and every leg
// takes every position. The mainland study runs its four alone and states no order (17 §2.2).
func TestRule17ResearchControlsShuffled(t *testing.T) {
	study := func(extra bool) TransportStudy {
		return runTransportStudy(context.Background(), func(context.Context) (studyPeers, error) { return studyPeers{primary: "192.0.2.1"}, nil },
			func(context.Context, string) (echBootstrap, string) { return echBootstrap{}, "unavailable" },
			func(context.Context, string, researchLeg, []byte) ResearchTrial {
				return ResearchTrial{Stage: "body", Result: "ok", Latency: "lt1s"}
			}, extra)
	}
	const runs = 400
	first := map[int]int{} // by extra leg: studies in which it ran before its control
	at := map[[2]int]bool{}
	for range runs {
		s := study(true)
		for pos, c := range s.Order {
			at[[2]int{int(c - '0'), pos}] = true
		}
		for i := range ExtraLegNames {
			control := "0"
			if studyLegs[4+i].quic {
				control = "1"
			}
			if strings.Index(s.Order, strconv.Itoa(4+i)) < strings.Index(s.Order, control) {
				first[i]++
			}
		}
	}
	for i, name := range ExtraLegNames {
		if first[i] < runs/4 || first[i] > runs*3/4 { // half, give or take ten standard deviations
			t.Errorf("%s ran before its control in %d of %d studies", name, first[i], runs)
		}
	}
	if len(at) != 81 {
		t.Errorf("%d of 81 leg and position pairs seen", len(at))
	}
	if s := study(false); s.Order != "" || s.Version != 3 {
		t.Errorf("%+v", s)
	}
}

func TestTransportStudySkipsUnavailableLegs(t *testing.T) {
	resolve := func(context.Context) (studyPeers, error) { return studyPeers{primary: "192.0.2.1"}, nil }
	config := func(context.Context, string) (echBootstrap, string) { return echBootstrap{}, "unavailable" }
	count := 0
	trial := func(context.Context, string, researchLeg, []byte) ResearchTrial {
		count++
		return ResearchTrial{Stage: "headers", Result: "timeout", Latency: "gte3s"}
	}
	s := runTransportStudy(context.Background(), resolve, config, trial, true)
	if count != 7 || s.Extra[1].Result != "timeout" || s.Trials[2].Result != "skipped" || s.Trials[3].Latency != "none" {
		t.Fatal(s)
	}
	s = runTransportStudy(context.Background(), func(context.Context) (studyPeers, error) {
		return studyPeers{}, &net.DNSError{IsTimeout: true}
	}, config, trial, true)
	if count != 7 || s.Order != "" || s.DNS != "timeout" || s.Config != "skipped" || s.Extra[0].Stage != "skipped" {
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
	if studyBudget != 30*time.Second || manualStudyBudget != time.Minute {
		t.Fatal("automatic studies get half the manual budget")
	}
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

// TestRule17ResearchDualFamily: use the resolver's first public peer for the
// standard slots, adding at most one plain QUIC observation on the opposite
// family, adjacent in time and independent of wire order (17 §2.2).
func TestRule17ResearchDualFamily(t *testing.T) {
	for _, primary := range []string{"192.0.2.1", "2001:db8::1"} {
		a, b := "v4", "v6"
		alt := "2001:db8::2"
		if strings.Contains(primary, ":") {
			a, b = b, a
			alt = "192.0.2.2"
		}
		var addresses []net.IPAddr
		for _, ip := range []string{"127.0.0.1", "10.0.0.1", "fc00::1", primary, primary, alt, alt} {
			addresses = append(addresses, net.IPAddr{IP: net.ParseIP(ip)})
		}
		peers, err := selectStudyPeers(addresses)
		if err != nil || peers.primary != primary || peers.alternate != alt {
			t.Fatal(peers, err)
		}
		if one, err := selectStudyPeers(addresses[:5]); err != nil || one.alternate != "" {
			t.Fatal(one, err)
		}
		if _, err := selectStudyPeers(addresses[:3]); err == nil {
			t.Fatal("private peers")
		}
		var order []string
		s := runTransportStudy(context.Background(), func(context.Context) (studyPeers, error) { return peers, nil },
			func(context.Context, string) (echBootstrap, string) {
				return echBootstrap{config: []byte{1}, expiry: time.Now().Add(time.Minute)}, "tcp"
			},
			func(_ context.Context, peer string, leg researchLeg, cfg []byte) ResearchTrial {
				if peer == alt {
					if !leg.quic || leg.ech || len(cfg) > 0 {
						t.Fatal(leg)
					}
					order = append(order, b)
					return ResearchTrial{Stage: "quic-handshake", Result: "timeout", Latency: "gte3s"}
				}
				if leg.quic && !leg.ech && !leg.noise {
					order = append(order, a)
				} else {
					order = append(order, "-")
				}
				proto := "h2"
				if leg.quic {
					proto = "h3"
				}
				return ResearchTrial{Stage: "body", Result: "ok", Latency: "lt250ms", HTTP: proto, Headers: "lt250ms", Handshake: "lt250ms"}
			}, true)
		i := slices.Index(order, s.First)
		if len(order) != 10 || i < 0 || i+1 >= len(order) || order[i+1] != otherFamily(s.First) ||
			s.Family != a || s.Alternate == nil || s.Alternate.Result != "timeout" || s.Trials[1].HTTP != "h3" || s.Trials[0].HTTP != "h2" {
			t.Fatal(s, order)
		}
		s.InstallID = NewID()
		s.Sample = "fallback"
		s.Beijing = "skip/skip"
		s.LanguageGroup = "zh-Hans"
		*s.Alternate = s.Trials[1]
		raw, _ := json.Marshal(s)
		if len(raw) > 2560 || strings.Contains(string(raw), primary) || strings.Contains(string(raw), alt) {
			t.Fatal(string(raw))
		}
	}
}

// A canceled draw must not launch the other family or turn an unattempted
// observation into a network failure, whichever family was scheduled first.
func TestResearchDualCancel(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	calls := 0
	s := runTransportStudy(ctx, func(context.Context) (studyPeers, error) { return studyPeers{"192.0.2.1", "2001:db8::1"}, nil },
		func(context.Context, string) (echBootstrap, string) { return echBootstrap{}, "unavailable" },
		func(ctx context.Context, _ string, leg researchLeg, _ []byte) ResearchTrial {
			if ctx.Err() != nil {
				t.Fatal("started a trial after cancellation")
			}
			if leg.quic && !leg.noise {
				calls++
				cancel()
			}
			return ResearchTrial{Stage: "body", Result: "ok", Latency: "lt250ms"}
		}, true)
	if calls != 1 || s.Alternate == nil || (s.Trials[1].Result == "skipped") == (s.Alternate.Result == "skipped") {
		t.Fatal(calls, s)
	}
}

func TestResearchSavedLayouts(t *testing.T) {
	extra := make([]ResearchTrial, 2)
	if !validStudyLayout(1, "", "ok", "", "", nil, nil) || !validStudyLayout(1, "bj", "ok", "", "", nil, nil) ||
		!validStudyLayout(2, "", "ok", "", "", nil, extra) || !validStudyLayout(3, "", "ok", "v4", "v6", &ResearchTrial{}, extra) ||
		!validStudyLayout(3, "", "timeout", "", "", nil, extra) || validStudyLayout(3, "", "ok", "v4", "", &ResearchTrial{}, extra) ||
		validStudyLayout(2, "", "ok", "v6", "", nil, extra) {
		t.Fatal("unexpected saved study layout")
	}
	v4 := make([]ResearchTrial, len(ExtraLegNames))
	if !validStudyLayout(4, "", "ok", "v4", "", nil, v4) || validStudyLayout(4, "", "ok", "v4", "", nil, extra) ||
		validStudyLayout(4, "bj", "ok", "v4", "", nil, nil) || validStudyLayout(5, "", "ok", "v4", "", nil, v4) ||
		!validStudyOrder(4, "408215637") || !validStudyOrder(4, "") || validStudyOrder(4, "408215636") || validStudyOrder(4, "40213") || validStudyOrder(3, "408215637") {
		t.Fatal("unexpected version 4 layout")
	}
}

// A stalled automatic study leaves unstarted probes skipped, not failed.
func TestAutomaticStudyDeadlineSkipsRemainder(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ctx, cancel := context.WithTimeout(t.Context(), studyBudget)
		defer cancel()
		start := time.Now()
		n := 0
		s := runTransportStudy(ctx,
			func(context.Context) (studyPeers, error) { return studyPeers{primary: "192.0.2.1"}, nil },
			func(context.Context, string) (echBootstrap, string) {
				return echBootstrap{config: []byte("test"), expiry: time.Now().Add(time.Minute)}, "tcp"
			},
			func(ctx context.Context, _ string, _ researchLeg, _ []byte) ResearchTrial {
				n++
				<-ctx.Done()
				return ResearchTrial{Stage: "headers", Result: "timeout", Latency: "gte3s"}
			}, true)
		if n != 1 || time.Since(start) != 30*time.Second || len(s.Order) != 9 {
			t.Fatal(n, time.Since(start), s.Order)
		}
		skipped := 0
		for _, trial := range append(s.Trials[:], s.Extra...) {
			if trial.Result == "skipped" {
				skipped++
			}
		}
		if skipped != 8 {
			t.Fatal(skipped)
		}
	})
}
