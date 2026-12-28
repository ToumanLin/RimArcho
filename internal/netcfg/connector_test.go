package netcfg

import (
	"encoding/json"
	"math"
	"strings"
	"testing"
	"time"
)

// TestRule17SteamMetricsBands: helper stages replace, not add to, item
// timings; unmeasured and instantaneous stages remain distinct (17 §2.2).
func TestRule17SteamMetricsBands(t *testing.T) {
	p := ConnectorTiming{Login: time.Minute, First: time.Minute, Manifest: time.Minute, Retries: 9}.Bands("ok")
	raw, err := json.Marshal(p)
	if err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"steam_kind", "metadata", "verify", "stalls"} {
		if strings.Contains(string(raw), key) {
			t.Fatal("legacy connector gained a field", key)
		}
	}
	m := SteamMetrics{Login: -1, Metadata: 0, Manifest: 250, First: 1000, Verify: math.MaxInt64, Retry: 0, Switch: 1, Stall: 2}
	m.Apply(&p, "workshop")
	if p.SteamKind != "workshop" || p.Login != "na" || p.Metadata != "lt250ms" || p.Manifest != "lt1s" ||
		p.First != "lt3s" || p.Verify != "gte60s" || p.Retries != "0" || p.Switches != "1" || p.Stalls != "2+" {
		t.Fatal(p)
	}
}
