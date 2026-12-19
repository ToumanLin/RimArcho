package app

import (
	"time"

	"github.com/ToumanLin/RimArcho/internal/netcfg"
)

type connectorStats struct {
	emit   func(netcfg.Performance)
	timing netcfg.ConnectorTiming
	last   time.Duration
}

func newConnectorStats(emit func(netcfg.Performance)) *connectorStats {
	s := &connectorStats{emit: emit}
	s.reset(-1)
	return s
}
func (s *connectorStats) reset(login time.Duration) {
	s.timing = netcfg.ConnectorTiming{Login: login, First: -1, Manifest: -1, Gap: -1, Connect: -1}
	s.last = 0
}
func (s *connectorStats) event(e connectorEvent) {
	if s.emit == nil {
		return
	}
	t := &s.timing
	ms := time.Duration(e.MS) * time.Millisecond
	switch e.Stage {
	case "login":
		s.reset(ms)
	case "manifest":
		t.Manifest = ms
	case "progress":
		if t.First < 0 {
			t.First = t.Manifest + ms
		} else {
			t.Gap = max(t.Gap, ms-s.last)
		}
		t.Bytes = e.Bytes
		s.last = ms
	case "failed", "complete":
		// Local reads are not CDN throughput. Keep the network-only bins comparable.
		if e.Reused > 0 {
			s.reset(t.Login)
			return
		}
		t.Total = ms
		if e.ConnectMS != nil {
			t.Connect = time.Duration(*e.ConnectMS) * time.Millisecond
		}
		t.Chunks, t.Repeated = e.Chunks, e.Repeated
		t.Retries, t.Switches = e.Retries, e.Switches
		result := "chunks"
		if e.Stage == "complete" {
			result = "ok"
			t.Bytes = e.Bytes
		} else if e.Phase == "manifest" {
			result = "manifest"
		} else if e.Phase == "integrity" {
			result = "integrity"
		}
		s.emit(t.Bands(result))
		s.reset(t.Login)
	}
}
