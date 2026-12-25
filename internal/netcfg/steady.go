package netcfg

import (
	"context"
	"errors"
	"io"
	"sync/atomic"
	"time"
)

// ErrStalled ends a download that no longer moves.
var ErrStalled = errors.New("the download stalled")

// Steady is the limit of a large download (17 §2.2): none on its whole length, which only a
// fast connection could keep, but each Window has to bring Least bytes, answer included.
type Steady struct {
	Ctx    context.Context
	cancel context.CancelCauseFunc
	got    atomic.Int64
}

// StallWindow and StallBytes are the limits downloads use: about 4 KB a second.
const (
	StallWindow = time.Minute
	StallBytes  = 256 << 10
)

// NewSteady starts watching; Stop ends it.
func NewSteady(parent context.Context, window time.Duration, least int64) *Steady {
	s := &Steady{}
	s.Ctx, s.cancel = context.WithCancelCause(parent)
	go func() {
		t := time.NewTicker(window) // not scheduled: only while a download runs
		defer t.Stop()
		var before int64
		for {
			select {
			case <-s.Ctx.Done():
				return
			case <-t.C:
				now := s.got.Load()
				if now-before < least {
					s.cancel(ErrStalled)
					return
				}
				before = now
			}
		}
	}()
	return s
}

// Read counts what r brings.
func (s *Steady) Read(r io.Reader) io.Reader { return steadyReader{s, r} }

// Err is ErrStalled when the watch ended the download, else err.
func (s *Steady) Err(err error) error {
	if err != nil && errors.Is(context.Cause(s.Ctx), ErrStalled) {
		return ErrStalled
	}
	return err
}

// Stop ends the watch and the requests made with Ctx.
func (s *Steady) Stop() { s.cancel(nil) }

type steadyReader struct {
	s *Steady
	r io.Reader
}

func (r steadyReader) Read(b []byte) (int, error) {
	n, err := r.r.Read(b)
	r.s.got.Add(int64(n))
	return n, err
}
