package netcfg

import "time"

// ConnectorTiming contains no item or server identifiers. First is measured
// to the first verified chunk, not to a packet in SteamKit's socket.
type ConnectorTiming struct {
	Login, Manifest, First, Gap, Connect, Total time.Duration
	Bytes, Repeated, Chunks, Retries, Switches  int64
}

func connectorCount(n int64) string {
	if n == 0 {
		return "0"
	}
	if n == 1 {
		return "1"
	}
	return "2+"
}

// SteamMetrics is the helper's final batch summary, not an item receipt.
// Durations are adjacent milliseconds (-1 if absent); verification can overlap.
type SteamMetrics struct {
	Blocks                                   *BlockStats
	Login, Metadata, Manifest, First, Verify int64
	Retry, Switch, Stall                     int64
}

// Apply replaces legacy cumulative timings and item counters as one group.
func (m SteamMetrics) Apply(p *Performance, kind string) {
	ms := func(n int64) string {
		return durationClass(time.Duration(min(n, 60000)) * time.Millisecond)
	}
	p.SteamKind = kind
	p.Login, p.Metadata, p.Manifest = ms(m.Login), ms(m.Metadata), ms(m.Manifest)
	p.First, p.Verify = ms(m.First), ms(m.Verify)
	p.Retries, p.Switches, p.Stalls = connectorCount(m.Retry), connectorCount(m.Switch), connectorCount(m.Stall)
}

func (t ConnectorTiming) Bands(result string) Performance {
	chunks := connectorCount(t.Chunks)
	switch {
	case t.Chunks >= 100:
		chunks = "100+"
	case t.Chunks >= 10:
		chunks = "10-99"
	case t.Chunks >= 2:
		chunks = "2-9"
	}
	rate := "na"
	if t.Total > 0 && t.Bytes > 0 {
		rate = byteClass(int64(float64(t.Bytes) / t.Total.Seconds()))
	}
	return Performance{Source: "steam", Operation: "connector", Cache: "network", Result: result,
		DNS: "na", Connect: durationClass(t.Connect), TLS: "na", HTTP: "na", Family: "na",
		Login: durationClass(t.Login), Manifest: durationClass(t.Manifest), First: durationClass(t.First), Gap: durationClass(t.Gap), Total: durationClass(t.Total),
		Size: byteClass(t.Bytes), Rate: rate, Repeated: byteClass(t.Repeated), Chunks: chunks, Retries: connectorCount(t.Retries), Switches: connectorCount(t.Switches)}
}
