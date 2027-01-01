package app

import (
	"context"
	"errors"
	"os"
	"strings"
	"time"

	"github.com/ToumanLin/RimArcho/internal/feedback"
	"github.com/ToumanLin/RimArcho/internal/netcfg"
	"github.com/ToumanLin/RimArcho/internal/selfupdate"
)

func operationBuild(v string) string {
	v = strings.TrimPrefix(v, "v")
	if feedback.OperationBuild(v) {
		return v
	}
	return ""
}

// The cooldown and six-per-day budget still cover all lanes together.
func prioritySample(p netcfg.Performance) bool {
	// Sample intermediate pages and file requests at the ordinary rate:
	// giving them priority would always crowd out the final install.
	return p.Operation == "delivery" || p.Operation == "connector" || p.Operation == "reachability" || p.Operation == "clone" || p.Operation == "git-update"
}
func sampleLane(p netcfg.Performance) string {
	if p.Operation == "workshop" {
		return "workshop-read"
	}
	if p.Source == "" {
		return ""
	}
	if p.Operation == "delivery" || p.Operation == "connector" {
		return "end:" + p.Source
	}
	return p.Source
}

func releaseDelivery(err error) string {
	switch {
	case err == nil:
		return "ok"
	case errors.Is(err, context.Canceled):
		return "canceled"
	case errors.Is(err, selfupdate.ErrChecksum):
		return "invalid"
	default:
		return "error"
	}
}

// BeginDelivery binds the observer to the live app, not a short-lived reader.
func (a *App) BeginDelivery(source, role string) func(string, int64) {
	return a.BeginFileDelivery(source, role, "update")
}
func (a *App) BeginFileDelivery(source, role, action string) func(string, int64) {
	return a.fileObserver(source, role, action, nil)
}
func (a *App) fileObserver(source, role, action string, s *deliverySteps) func(string, int64) {
	emit := a.operationObserver()
	start := time.Now()
	return func(result string, size int64) {
		if emit != nil {
			p := netcfg.Completed(source, role, action, result, time.Since(start), size)
			p.Steps = s.bands()
			if s != nil && (role == "bootstrap" || role == "release") {
				s.mu.Lock()
				p.Blocks = s.blocks.Bands(time.Since(start))
				s.mu.Unlock()
			}
			emit(p)
		}
	}
}

func deliveredBytes(path string) int64 {
	if path != "" {
		if fi, err := os.Stat(path); err == nil && fi.Mode().IsRegular() {
			return fi.Size()
		}
	}
	return 0
}

// betaSample starts only after a candidate exists, not on idle checks.
type betaSample struct {
	attempted bool
	begin     func(string, string) func(string, int64)
	finish    func(string, int64)
}

func (s *betaSample) start() {
	s.attempted = true
	if s.begin != nil && s.finish == nil {
		s.finish = s.begin("github", "release")
	}
}
func (s *betaSample) end(p *PreparedBeta, err error) {
	if s.finish == nil {
		return
	}
	if p != nil {
		s.finish("ok", deliveredBytes(p.path))
	} else if err != nil {
		s.finish(releaseDelivery(err), 0)
	}
}
