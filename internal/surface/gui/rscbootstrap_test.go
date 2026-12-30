//go:build windows || cgo

package gui

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/ToumanLin/RimArcho/internal/app"
)

type bootstrapFixture struct {
	offline        bool
	issue, failure error
	withdraw       bool
	calls          string
}

func (f *bootstrapFixture) WorkshopFetch() bool   { return !f.offline }
func (f *bootstrapFixture) ConnectorIssue() error { return f.issue }
func (f *bootstrapFixture) PrepareConnector(context.Context) error {
	f.calls += "prepare"
	if f.withdraw {
		f.issue = app.ErrConnectorResearch
	}
	return f.failure
}
func (f *bootstrapFixture) PrewarmWorkshop(context.Context) { f.calls += "/warm" }

// Automatic login requires an eligible reader both before and after successful provisioning.
func TestRSCBootstrapPolicy(t *testing.T) {
	for _, tc := range []struct {
		name   string
		reader bootstrapFixture
		want   string
	}{
		{"ready", bootstrapFixture{}, "prepare/warm"},
		{"offline", bootstrapFixture{offline: true}, ""},
		{"consent", bootstrapFixture{issue: app.ErrConnectorResearch}, ""},
		{"proxy", bootstrapFixture{issue: app.ErrConnectorProxy}, ""},
		{"failed", bootstrapFixture{failure: errors.New("download failed")}, "prepare"},
		{"withdrawn", bootstrapFixture{withdraw: true}, "prepare"},
	} {
		prepareRSC(t.Context(), &tc.reader)
		if tc.reader.calls != tc.want {
			t.Errorf("%s: got %q, want %q", tc.name, tc.reader.calls, tc.want)
		}
	}
}

// Repeated notifications share one attempt, even after completion. Disabling
// cancels the waiter and only a subsequent enable can start another attempt.
func TestRSCBootstrapSchedule(t *testing.T) {
	var b rscBootstrap
	var wg sync.WaitGroup
	var count atomic.Int32
	ctx, stop := context.WithCancel(t.Context())
	defer stop()
	started := make(chan struct{})
	run := func(c context.Context) {
		if count.Add(1) == 1 {
			close(started)
			<-c.Done()
		}
	}
	set := func(enabled bool) { b.schedule(ctx, &wg, enabled, run) }
	set(false)
	set(true)
	select {
	case <-started:
	case <-time.After(3 * time.Second):
		t.Fatal("background preparation did not start")
	}
	set(true)
	set(false)
	wg.Wait()
	set(true)
	wg.Wait()
	set(true)
	wg.Wait()
	set(false)
	stop()
	set(true)
	wg.Wait()
	if count.Load() != 2 {
		t.Fatalf("got %d attempts, want 2", count.Load())
	}
}

// A test window never provisions a real helper, even after repeated Ready signals.
func TestRSCBootstrapTestWindow(t *testing.T) {
	s := &API{branchCtx: t.Context()}
	s.startRSC()
	s.startRSC()
	s.autoWG.Wait()
	if !s.rsc.ready || s.rsc.cancel != nil {
		t.Fatal("test window scheduled a connector")
	}
}
