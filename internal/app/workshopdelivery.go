package app

import (
	"context"
	"errors"
	"math/rand/v2"
	"time"

	"github.com/ToumanLin/RimArcho/internal/netcfg"
)

// One roll-up per download group. Reservoir-sample one item's CDN timings,
// independent of whether the first or last item succeeded. No item IDs.
type workshopDelivery struct {
	start   time.Time
	tried   bool
	update  bool
	blocks  netcfg.BlockStats
	samples int
	timing  netcfg.Performance
	emit    func(netcfg.Performance)
}

func (o *workshopDelivery) sample(p netcfg.Performance) bool {
	o.samples++
	if rand.IntN(o.samples) == 0 {
		o.timing = p
		return true
	}
	return false
}

func (o *workshopDelivery) finish(items []SubscribeItem, err error) {
	var cmd, rsc int
	for _, it := range items {
		switch it.Result {
		case steamCMDDownloaded:
			cmd++
		case connectorDownloaded:
			rsc++
		}
	}
	role, result := "steamcmd", "ok"
	switch {
	case rsc > 0 && cmd > 0:
		role = "mixed"
	case rsc > 0:
		role = "rsc"
	case o.tried && cmd > 0:
		role = "fallback"
	case o.tried:
		role = "rsc"
	}
	switch {
	case errors.Is(err, context.Canceled):
		result = "canceled"
	case cmd+rsc == 0:
		result = "error"
	case cmd+rsc != len(items):
		result = "partial"
	case err != nil:
		result = "local"
	}
	elapsed := time.Since(o.start)
	action := "download"
	if o.update {
		action = "update"
	}
	if o.samples == 0 {
		o.emit(netcfg.Completed("steam", role, action, result, elapsed, 0))
		return
	}
	if result == "ok" {
		result = role
	} else if result == "error" {
		result = "failed"
	}
	o.timing.Blocks = o.blocks.Bands(elapsed)
	o.timing.Action = action
	o.timing.Delivered(result, elapsed)
	o.emit(o.timing)
}
