package steamboot

import (
	"context"
	"time"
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
