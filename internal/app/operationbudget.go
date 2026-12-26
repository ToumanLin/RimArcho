package app

import (
	"context"
	"errors"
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
	return p.Operation == "delivery" || p.Operation == "connector" || p.Operation == "reachability"
}
func sampleLane(p netcfg.Performance) string {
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
func (a *App) BeginDelivery(source, role string) func(string) {
	emit := a.operationObserver()
	start := time.Now()
	return func(result string) {
		if emit != nil {
			emit(netcfg.Delivery(source, role, result, time.Since(start)))
		}
	}
}
