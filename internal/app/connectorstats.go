package app

import (
	"encoding/json"
	"time"

	"github.com/ToumanLin/RimArcho/internal/netcfg"
)

// The same wire key means a uint64 revision on receipts and a signed
// duration on the batch summary. A malformed summary must not fail a transfer.
func decodeConnectorEvent(raw []byte, e *connectorEvent) error {
	err := json.Unmarshal(raw, e)
	if e.Stage != "steam-metrics" {
		return err
	}
	*e = connectorEvent{Stage: "steam-metrics"}
	var w struct {
		Blocks                                   *netcfg.BlockStats
		Login, Metadata, Manifest, First, Verify *int64
		Retry, Switch, Stall                     *int64
	}
	if json.Unmarshal(raw, &w) != nil {
		return nil
	}
	for _, v := range []*int64{w.Login, w.Metadata, w.Manifest, w.First, w.Verify} {
		if v == nil || *v < -1 {
			return nil
		}
	}
	for _, v := range []*int64{w.Retry, w.Switch, w.Stall} {
		if v == nil || *v < 0 {
			return nil
		}
	}
	e.metrics = &netcfg.SteamMetrics{Blocks: w.Blocks, Login: *w.Login, Metadata: *w.Metadata, Manifest: *w.Manifest,
		First: *w.First, Verify: *w.Verify, Retry: *w.Retry, Switch: *w.Switch, Stall: *w.Stall}
	return nil
}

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
		} else {
			switch e.Phase {
			case "login", "metadata", "manifest", "integrity":
				result = e.Phase
			}
		}
		s.emit(t.Bands(result))
		s.reset(t.Login)
	}
}

// Keep the existing one-item reservoir across batches. Only the batch that
// supplied the selected item can annotate it, after its last terminal event.
type workshopBatchStats struct {
	delivery *workshopDelivery
	start    time.Time
	phase    string
	reused   bool
	login    connectorEvent
	items    map[uint64]*connectorStats
	reported bool
	selected bool
	metrics  *netcfg.SteamMetrics
}

func (b *workshopBatchStats) sample(p netcfg.Performance) {
	p.Connection = "fresh"
	if b.reused {
		p.Connection = "reused"
	}
	if b.delivery.sample(p) {
		b.selected = true
	}
}

func (b *workshopBatchStats) event(e connectorEvent) {
	if b.delivery == nil {
		return
	}
	b.reused = b.reused || e.sessionReused
	switch e.Stage {
	case "steam-metrics":
		b.metrics = e.metrics
		return
	case "login":
		b.login, b.phase = e, "metadata"
		return
	case "details":
		b.phase = "manifest"
		return
	case "manifest":
		b.phase = "chunks"
	case "complete", "failed":
		b.reported = true
	}
	if b.items[e.ID] == nil {
		b.items[e.ID] = newConnectorStats(b.sample)
		b.items[e.ID].event(b.login)
	}
	b.items[e.ID].event(e)
}

func (b *workshopBatchStats) finish(canceled bool) {
	if b.delivery == nil {
		return
	}
	if !b.reported {
		if canceled {
			b.phase = "canceled"
		} else if b.phase == "login" && (b.reused || b.metrics != nil && b.metrics.Login >= 0) {
			b.phase = "metadata"
		}
		stats := newConnectorStats(b.sample)
		stats.event(b.login)
		stats.timing.Total = time.Since(b.start)
		b.sample(stats.timing.Bands(b.phase))
	}
	if b.metrics != nil && b.metrics.Blocks != nil {
		b.delivery.blocks.Add(*b.metrics.Blocks)
	}
	if b.selected && b.metrics != nil {
		b.metrics.Apply(&b.delivery.timing, "workshop")
	}
}
