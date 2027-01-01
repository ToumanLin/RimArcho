package steamboot

import (
	"context"
	"time"

	"github.com/ToumanLin/RimArcho/internal/netcfg"
)

type observerKey struct{}

// Observe attaches a concurrency-safe local stage callback. The callback
// receives fixed labels, never an endpoint, content ID or error text.
func Observe(ctx context.Context, record func(string, time.Duration, bool)) context.Context {
	return context.WithValue(ctx, observerKey{}, record)
}
func stage(ctx context.Context, label string) func(bool) {
	record, _ := ctx.Value(observerKey{}).(func(string, time.Duration, bool))
	if record == nil {
		return func(bool) {}
	}
	start := time.Now()
	return func(ok bool) { record(label, time.Since(start), ok) }
}

func localCDN(host string) bool {
	return host == "st.dl.eccdnx.com" || host == "xz.pphimalayanrt.com" || host == "dl.steam.clngaa.com"
}

type blockObserverKey struct{}

// ObserveBlocks is separate from request stages: a successful HTTP response
// is not a verified block. The callback can run on any transfer worker.
func ObserveBlocks(ctx context.Context, f func(netcfg.BlockStats)) context.Context {
	return context.WithValue(ctx, blockObserverKey{}, f)
}
func reportBlock(ctx context.Context, local, miss, ok bool, size uint64) {
	f, _ := ctx.Value(blockObserverKey{}).(func(netcfg.BlockStats))
	if f == nil {
		return
	}
	var b netcfg.BlockStats
	if miss {
		b.Miss = 1
	}
	if ok {
		if local {
			b.Local = 1
		} else {
			b.HTTPS = 1
			if miss {
				b.Recovered = 1
			}
		}
		b.Bytes = int64(size)
	}
	f(b)
}
