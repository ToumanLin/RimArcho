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
