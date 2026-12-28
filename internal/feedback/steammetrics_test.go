package feedback

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/ToumanLin/RimArcho/internal/netcfg"
)

// TestRule17SteamMetricsSchema: only a complete, bounded helper summary
// may accompany a Steam connector observation (17 §2.2).
func TestRule17SteamMetricsSchema(t *testing.T) {
	p := netcfg.ConnectorTiming{}.Bands("chunks")
	p.Action, p.Connection = "download", "reused"
	p.Build, p.LanguageGroup = "1.3.4-network.2", "other"
	p.Delivered("fallback", time.Second)
	if !validOperation(p) {
		t.Fatal("legacy connector rejected")
	}
	for _, kind := range []string{"workshop", "game"} {
		netcfg.SteamMetrics{Login: -1, Metadata: 550, Verify: -1, Stall: 4}.Apply(&p, kind)
		raw, err := json.Marshal(p)
		if err != nil || len(raw) > 1024 || !validOperation(p) {
			t.Fatal(string(raw), err)
		}
	}
	for _, change := range []func(*netcfg.Performance){
		func(q *netcfg.Performance) { q.SteamKind = "" },
		func(q *netcfg.Performance) { q.SteamKind = "private" },
		func(q *netcfg.Performance) { q.Metadata = "12345" },
		func(q *netcfg.Performance) { q.Verify = "" },
		func(q *netcfg.Performance) { q.Stalls = "na" },
		func(q *netcfg.Performance) { q.Retries = "na" },
	} {
		q := p
		change(&q)
		if validOperation(q) {
			t.Fatal(q)
		}
	}
	q := netcfg.Completed("steam", "steamcmd", "download", "ok", time.Second, 1)
	q.SteamKind, q.Metadata, q.Verify, q.Stalls = "workshop", "na", "na", "0"
	if validOperation(q) {
		t.Fatal("non-connector accepted helper fields")
	}
}
