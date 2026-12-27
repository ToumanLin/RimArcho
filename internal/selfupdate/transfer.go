package selfupdate

import (
	"context"
	"errors"
	"io"
	"time"
)

// Allow routing and redirects before the response. Once it starts, distinguish
// a blocked read from a trickle that would otherwise keep resetting the timer.
const (
	archiveHeaderWait = time.Minute
	archiveIdleWait   = 20 * time.Second
	archiveRateWindow = 30 * time.Second
	archiveMinRate    = 32 << 10 // bytes per second
)

var (
	ErrStalled = errors.New("the release archive download stalled")
	ErrSlow    = errors.New("the release archive download is too slow")
)

func stallError(parent context.Context) error {
	if err := parent.Err(); err != nil {
		return err
	}
	return ErrStalled
}

// archiveReader counts time waiting for network reads, not disk writes, local
// verification or progress callbacks. The timer cancels only the HTTP request.
type archiveReader struct {
	parent        context.Context
	timer         *time.Timer
	src           io.Reader
	remaining     int64
	tailGraceUsed bool
	waited        time.Duration
	bytes         int64
}

func (r *archiveReader) Read(p []byte) (int, error) {
	start := time.Now()
	r.timer.Reset(archiveIdleWait)
	n, err := r.src.Read(p)
	// Only rearm a successfully stopped timer: a late callback must never
	// cancel a subsequent read.
	if !r.timer.Stop() {
		return n, stallError(r.parent)
	}
	if cause := r.parent.Err(); cause != nil {
		return n, cause
	}
	if err != nil {
		return n, err
	}
	r.waited += time.Since(start)
	r.bytes += int64(n)
	if r.remaining > 0 {
		r.remaining -= int64(n)
		if r.remaining == 0 {
			// The last chunk can precede EOF by one read.
			return n, nil
		}
	}
	if r.waited >= archiveRateWindow {
		if float64(r.bytes) < archiveMinRate*r.waited.Seconds() {
			// Give a short tail one extra window to finish rather than
			// restarting the archive. Never relax the idle or digest checks.
			if r.tailGraceUsed || r.remaining <= 0 || r.remaining > 256<<10 {
				return n, ErrSlow
			}
			r.tailGraceUsed = true
		}
		r.waited, r.bytes = 0, 0
	}
	return n, nil
}
