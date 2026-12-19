package netcfg

import "time"

// ConnectorTiming contains no item or server identifiers. First is measured
// to the first verified chunk, not to a packet in SteamKit's socket.
type ConnectorTiming struct {
	Login, Manifest, First, Gap, Connect, Total time.Duration
	Bytes, Repeated, Chunks, Retries, Switches  int64
}

func (t ConnectorTiming) Bands(result string) Performance {
	count := func(n int64) string {
		if n == 0 {
			return "0"
		}
		if n == 1 {
			return "1"
		}
		return "2+"
	}
	chunks := count(t.Chunks)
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
		Size: byteClass(t.Bytes), Rate: rate, Repeated: byteClass(t.Repeated), Chunks: chunks, Retries: count(t.Retries), Switches: count(t.Switches)}
}
