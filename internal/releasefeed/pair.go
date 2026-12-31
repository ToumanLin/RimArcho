package releasefeed

import "context"

// ReadPair overlaps only the two fixed, independently verified manifests.
// The stable result is mandatory. Preview failure preserves stable fallback.
// Join the optional read on every exit so no work survives the caller.
func ReadPair(ctx context.Context, beta bool, read func(context.Context, string) (Release, error)) (Release, Release, error) {
	if err := ctx.Err(); err != nil {
		return Release{}, Release{}, err
	}
	if !beta {
		stable, err := read(ctx, Product)
		return stable, Release{}, err
	}
	work, stop := context.WithCancel(ctx)
	defer stop()
	done := make(chan struct{})
	var preview Release
	go func() {
		defer close(done)
		if p, err := read(work, Preview); err == nil {
			preview = p
		}
	}()
	stable, err := read(ctx, Product)
	if err != nil {
		stop()
	}
	<-done
	if err != nil {
		return Release{}, Release{}, err
	}
	if ctx.Err() != nil {
		return Release{}, Release{}, ctx.Err()
	}
	return stable, preview, nil
}
