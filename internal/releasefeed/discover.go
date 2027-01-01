package releasefeed

import (
	"context"
	"time"
)

// Discover overlaps the listing with the signed check already required for
// previews. Only an actionable, verified preview can shorten the listing.
// Wait from the start, not from when the signed answer arrived. Join the
// lookup even when canceled, and leave selection to the channel owner.
func Discover[T any](ctx context.Context, listing func(context.Context) (T, error), signed func(context.Context) (Release, error), usable func(Release) bool) (T, error, Release, error) {
	var result T
	if err := ctx.Err(); err != nil {
		return result, err, Release{}, err
	}
	work, stop := context.WithCancel(ctx)
	defer stop()
	start := time.Now()
	done := make(chan struct{})
	var lookupErr error
	go func() {
		defer close(done)
		result, lookupErr = listing(work)
	}()
	v, feedErr := signed(ctx)
	if feedErr == nil && ctx.Err() == nil && usable(v) {
		// not scheduled: grace for the current in-flight listing only.
		grace := time.NewTimer(1500*time.Millisecond - time.Since(start))
		defer grace.Stop()
		select {
		case <-done:
		case <-ctx.Done():
			stop()
		case <-grace.C:
			stop()
		}
	}
	<-done
	return result, lookupErr, v, feedErr
}
