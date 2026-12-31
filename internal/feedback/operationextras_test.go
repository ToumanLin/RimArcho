package feedback

import (
	"testing"
	"time"

	"github.com/ToumanLin/RimArcho/internal/netcfg"
)

func TestNetworkBetaOperationSchema(t *testing.T) {
	p := netcfg.Delivery("loverslab", "browser", "local", time.Second)
	p.Build = "1.3.4-network.1"
	p.LanguageGroup = "zh-Hans"
	if !validOperation(p) {
		t.Fatal(p)
	}
	for _, change := range []func(*netcfg.Performance){
		func(o *netcfg.Performance) { o.Role = "release" },
		func(o *netcfg.Performance) { o.Build = "1.3.4+private" },
		func(o *netcfg.Performance) { o.Connection = "example.org" },
		func(o *netcfg.Performance) { o.Delivery = "mixed" },
		func(o *netcfg.Performance) { o.Result = "unknown" },
	} {
		bad := p
		change(&bad)
		if validOperation(bad) {
			t.Fatal(bad)
		}
	}
	r := netcfg.ConnectorTiming{}.Bands("chunks")
	r.Connection = "reused"
	r.Delivered("fallback", 5*time.Second)
	if !validOperation(r) {
		t.Fatal(r)
	}
	r.Elapsed = ""
	if validOperation(r) {
		t.Fatal("incomplete group outcome")
	}
}

// TestRule17RealDelivery: only finished actions carry a coarse size and rate,
// and no estimate is inferred from a missing length or failure (17 §2.2).
func TestRule17RealDelivery(t *testing.T) {
	p := netcfg.Completed("github", "release", "update", "ok", 2*time.Second, 4<<20)
	if !validOperation(p) || p.Size != "lt16m" || p.Rate != "lt16m" || p.Total != "lt3s" {
		t.Fatal(p)
	}
	p.Action = "unknown"
	if validOperation(p) {
		t.Fatal("unbounded action")
	}
	for _, q := range []netcfg.Performance{
		netcfg.Completed("steam", "bootstrap", "download", "ok", time.Second, 0),
		netcfg.Completed("loverslab", "site", "update", "error", time.Second, 42),
	} {
		if !validOperation(q) || q.Rate != "na" || q.Size != "na" {
			t.Fatal(q)
		}
	}
}

func TestDeliveryStepAllowlist(t *testing.T) {
	p := netcfg.Completed("steam", "bootstrap", "download", "ok", time.Second, 1024)
	for _, s := range []string{"", "login/ok/lt1s,cncdn/fail/lt250ms,cdn/mixed/lt3s"} {
		p.Steps = s
		if !validOperation(p) {
			t.Fatal("valid report rejected", s)
		}
	}
	for _, s := range []string{"version/ok/lt1s", "cdn/ok/123", "cdn/ok/lt1s,cdn/ok/lt3s", "1.2.3.4/ok/lt1s", "cdn/no/lt1s"} {
		p.Steps = s
		if validOperation(p) {
			t.Fatal("invalid report accepted", s)
		}
	}
	p = netcfg.Completed("github", "release", "update", "error", time.Second, 0)
	p.Steps = "version/ok/lt1s,checksum/ok/lt1s,archive/fail/lt60s"
	if !validOperation(p) {
		t.Fatal("release rejected")
	}
}
