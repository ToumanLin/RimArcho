package app

import (
	"context"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/ToumanLin/RimArcho/internal/netcfg"
	"github.com/ToumanLin/RimArcho/internal/selfupdate"
	"github.com/ToumanLin/RimArcho/internal/steamboot"
)

type deliveryStepKey struct{}
type stepPeak struct {
	wait            time.Duration
	success, failed bool
}
type deliverySteps struct {
	mu     sync.Mutex
	peaks  map[string]stepPeak
	blocks netcfg.BlockStats
}

func watchSteps(ctx context.Context) (context.Context, *deliverySteps) {
	s := &deliverySteps{peaks: map[string]stepPeak{}}
	ctx = steamboot.ObserveBlocks(ctx, func(b netcfg.BlockStats) { s.mu.Lock(); defer s.mu.Unlock(); s.blocks.Add(b) })
	return steamboot.Observe(context.WithValue(ctx, deliveryStepKey{}, s), s.record), s
}
func (s *deliverySteps) record(k string, d time.Duration, ok bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	p := s.peaks[k]
	p.wait = max(p.wait, d)
	p.success = p.success || ok
	p.failed = p.failed || !ok
	s.peaks[k] = p
}
func (s *deliverySteps) bands() string {
	if s == nil {
		return ""
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	var bins []string
	for k, p := range s.peaks {
		result := "ok"
		if p.failed {
			result = "fail"
			if p.success {
				result = "mixed"
			}
		}
		bins = append(bins, k+"/"+result+"/"+netcfg.StepDuration(p.wait))
	}
	sort.Strings(bins)
	return strings.Join(bins, ",")
}
func deliveryStep(ctx context.Context, k string) func(error) {
	if ctx == nil {
		return func(error) {}
	}
	s, _ := ctx.Value(deliveryStepKey{}).(*deliverySteps)
	if s == nil {
		return func(error) {}
	}
	start := time.Now()
	return func(e error) { s.record(k, time.Since(start), e == nil) }
}

// The final check compares a streaming hash. Download time includes hashing.
func measuredArchive(ctx context.Context, c *selfupdate.Client, r *selfupdate.Release, dir string, sum []byte, progress func(int64, int64)) (string, error) {
	client := *c
	done := deliveryStep(ctx, "archive")
	client.Verifying = func() { done(nil); done = deliveryStep(ctx, "verify") }
	path, e := client.DownloadWithChecksum(ctx, r, dir, sum, progress)
	done(e)
	return path, e
}

// UpdateObserver shares one set of stage bands with the existing final sample.
// No new upload, separate ID, budget or background work.
func (a *App) UpdateObserver(ctx context.Context) (context.Context, func(string, string) func(string, int64)) {
	ctx, s := watchSteps(ctx)
	return ctx, func(source, role string) func(string, int64) { return a.fileObserver(source, role, "update", s) }
}
