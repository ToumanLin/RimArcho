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

func TestTransportStudyPairsSamePeer(t *testing.T) {
	var calls []string
	s := runTransportStudy(context.Background(),
		func(context.Context) (string, error) { return "192.0.2.1", nil },
		func(_ context.Context, peer string) (echBootstrap, string) {
			if peer != "192.0.2.1" {
				t.Fatal(peer)
			}
			return echBootstrap{config: []byte("config"), expiry: time.Now().Add(time.Minute)}, "tcp"
		},
		func(_ context.Context, peer string, quic bool, cfg []byte) ResearchTrial {
			if peer != "192.0.2.1" {
				t.Fatal(peer)
			}
			mode := "tcp"
			if quic {
				mode = "quic"
			}
			if len(cfg) != 0 {
				mode += "+ech"
			}
			calls = append(calls, mode)
			return ResearchTrial{Stage: "body", Result: "ok", Latency: "lt1s"}
		})
	b, _ := json.Marshal(s)
	if !reflect.DeepEqual(calls, []string{"tcp", "quic", "tcp+ech", "quic+ech"}) ||
		strings.Contains(string(b), "192.0.2.1") || s.Config != "tcp" || s.DNS != "ok" {
		t.Fatalf("%v %s", calls, b)
	}
}

func TestTransportStudySkipsUnavailableLegs(t *testing.T) {
	resolve := func(context.Context) (string, error) { return "192.0.2.1", nil }
	config := func(context.Context, string) (echBootstrap, string) { return echBootstrap{}, "unavailable" }
	count := 0
	trial := func(context.Context, string, bool, []byte) ResearchTrial {
		count++
		return ResearchTrial{Stage: "headers", Result: "timeout", Latency: "gte3s"}
	}
	s := runTransportStudy(context.Background(), resolve, config, trial)
	if count != 2 || s.Trials[2].Result != "skipped" || s.Trials[3].Latency != "none" {
		t.Fatal(s)
	}
	s = runTransportStudy(context.Background(), func(context.Context) (string, error) {
		return "", &net.DNSError{IsTimeout: true}
	}, config, trial)
	if count != 2 || s.DNS != "timeout" || s.Config != "skipped" {
		t.Fatal(s)
	}
}
