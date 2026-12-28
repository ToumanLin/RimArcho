package netcfg

import (
	"context"
	"errors"
	"io"
	"net/http"
	"sync/atomic"
	"time"
)

// ErrStalled ends a download that no longer moves.
var ErrStalled = errors.New("the download stood still; check the connection and try again")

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
	return newSteady(parent, window, least, 0)
}

// newSteady lets grace windows pass before the first byte.
func newSteady(parent context.Context, window time.Duration, least int64, grace int) *Steady {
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
				if now == 0 && grace > 0 {
					grace--
					continue
				}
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

// SteadyDo sends req without client's own time limit and watches it until its body is
// closed (17 §2.2): a download that stands still ends with ErrStalled. The answer may take
// one window more, for the routes tried before one works.
func SteadyDo(client *http.Client, req *http.Request, window time.Duration, least int64) (*http.Response, error) {
	c := *client
	c.Timeout = 0
	// Queue time is not a download stall. Redirects share this admission.
	ctx, free, err := BeginTransfer(req.Context(), true)
	if err != nil {
		if req.Body != nil {
			req.Body.Close()
		}
		return nil, err
	}
	s := newSteady(ctx, window, least, 1)
	resp, err := c.Do(req.WithContext(s.Ctx))
	if err != nil {
		err = s.Err(err)
		s.Stop()
		free()
		return nil, err
	}
	resp.Body = &steadyBody{s: s, body: resp.Body, r: s.Read(resp.Body), free: free}
	return resp, nil
}

type steadyBody struct {
	s    *Steady
	body io.ReadCloser
	r    io.Reader
	free func()
}

func (b *steadyBody) Read(p []byte) (int, error) {
	n, err := b.r.Read(p)
	return n, b.s.Err(err)
}

func (b *steadyBody) Close() error {
	err := b.body.Close()
	b.s.Stop()
	b.free()
	return err
}
