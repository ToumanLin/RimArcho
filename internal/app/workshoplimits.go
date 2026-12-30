package app

import (
	"context"
	"errors"
	"sync/atomic"
	"time"
)

var (
	errReadHeld     = errors.New("Steam read cooling down")
	errCMThrottle   = errors.New("Steam login limited")
	errReadThrottle = errors.New("Steam Workshop read limited")
)

// Owned by the shared anonymous pipe gate. No background retries or account state.
type workshopLimits struct {
	login, read, next time.Time
	failures          int
	transient         bool
}

// A foreground read can wait out a brief local login backoff without
// holding the pipe or a network slot. Never schedule through a Steam limit.
type loginPause struct{ until time.Time }

func (p loginPause) Error() string { return errReadHeld.Error() }
func (p loginPause) Unwrap() error { return errReadHeld }

func resumePublicRead(ctx context.Context, run func() error) error {
	err := run()
	var pause loginPause
	if !errors.As(err, &pause) {
		return err
	}
	timer := time.NewTimer(time.Until(pause.until)) // not scheduled: one foreground read
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return run()
	}
}

func (l *workshopLimits) admit(ctx context.Context, op string, fresh bool) error {
	if op == "download" {
		return nil
	}
	now := time.Now()
	if fresh && now.Before(l.login) || op != "prewarm" && now.Before(l.read) {
		observeRead(ctx, readHeld)
		if fresh && l.transient && l.failures <= 2 && !now.Before(l.read) && op != "prewarm" {
			return loginPause{l.login}
		}
		return errReadHeld
	}
	if op == "prewarm" {
		return nil
	}
	if d := l.next.Sub(now); d > 0 {
		timer := time.NewTimer(d) // not scheduled: pace consecutive public reads
		defer timer.Stop()
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-timer.C:
		}
	}
	l.next = time.Now().Add(250 * time.Millisecond)
	return nil
}

func (l *workshopLimits) result(ctx context.Context, fresh bool, err error) {
	switch {
	case errors.Is(err, errCMThrottle):
		observeRead(ctx, readCM)
		l.transient = false
		l.login = time.Now().Add(time.Minute)
	case errors.Is(err, errReadThrottle):
		observeRead(ctx, readAPI)
		l.read = time.Now().Add(time.Minute)
	case err == nil:
		l.failures = 0
		l.transient = false
		l.login = time.Time{}
	case fresh && (errors.Is(ctx.Err(), context.DeadlineExceeded) || ctx.Err() == nil && !errors.Is(err, errWarmRejected)):
		l.transient = true
		l.failures = min(6, l.failures+1)
		l.login = time.Now().Add(min(time.Minute, time.Second<<l.failures))
	}
}

type readKey struct{}
type readFacts struct{ flags atomic.Uint32 }

const (
	readFresh uint32 = 1 << iota
	readReuse
	readPage
	readCM
	readAPI
	readHTTP
	readHeld
)

func observeRead(ctx context.Context, flag uint32) {
	if f, _ := ctx.Value(readKey{}).(*readFacts); f != nil {
		f.flags.Or(flag)
	}
}

// Snapshot at publication. Late replies never change an already sent observation.
func readSummary(bits uint32, route string) string {
	if bits == 0 {
		return ""
	}
	link := "none"
	if bits&readFresh != 0 {
		link = "fresh"
	} else if bits&readReuse != 0 {
		link = "reused"
	}
	page := "off"
	if bits&readPage != 0 {
		page = "used"
		if route == "rsc" {
			page = "unused"
		}
	}
	limit := "clear"
	switch {
	case bits&readCM != 0:
		limit = "cm"
	case bits&readAPI != 0:
		limit = "api"
	case bits&readHTTP != 0:
		limit = "web"
	case bits&readHeld != 0:
		limit = "held"
	}
	return link + "/" + page + "/" + limit
}
