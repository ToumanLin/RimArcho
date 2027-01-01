package netcfg

import (
	"context"
	"errors"
	"slices"
	"sync"
	"time"
)

// Priority orders waiting work, never interrupting a response in progress.
type Priority uint8

const (
	PriorityDownload Priority = iota
	PriorityVisible
	PriorityBackground
	PriorityResearch
	priorityCount
)

type priorityKey struct{}
type scheduledKey struct{}

// WithPriority marks the caller's intent independently of the operation being
// measured. The value stays local, including across retries and redirects.
func WithPriority(ctx context.Context, p Priority) context.Context {
	return context.WithValue(ctx, priorityKey{}, p)
}

func priority(ctx context.Context, file bool) Priority {
	if p, ok := ctx.Value(priorityKey{}).(Priority); ok && p < priorityCount {
		return p
	}
	if file {
		return PriorityDownload
	}
	return PriorityVisible
}

// ErrQueueFull is local backpressure, not a failure of a route or a host.
var ErrQueueFull = errors.New("too many network requests waiting")

const (
	metadataLimit   = 6
	fileLimit       = 3
	queueLimit      = 64 // per priority per lane: prefetch cannot fill the visible queue
	metadataTimeout = 20 * time.Second
	fileTimeout     = 20 * time.Minute
)

type lane struct {
	limit, active int
	waiting       [priorityCount][]chan struct{}
}

type scheduler struct {
	mu              sync.Mutex
	files, metadata lane
	study           context.CancelFunc
}

var transfers = scheduler{files: lane{limit: fileLimit}, metadata: lane{limit: metadataLimit}}

// dispatch runs under mu. A refresh leaves the last slot in each lane for
// foreground work. Research starts only between other transfers. No goroutine
// waits holding one lane for the other, or holds mu over a client callback.
func (s *scheduler) dispatch() {
	for p := range priorityCount {
		for _, l := range []*lane{&s.files, &s.metadata} {
			q := &l.waiting[p]
			for len(*q) > 0 && l.active < l.limit {
				if p == PriorityResearch && s.files.active+s.metadata.active != 0 {
					return
				}
				if p == PriorityBackground && l.active == l.limit-1 {
					break
				}
				l.active++
				close((*q)[0])
				(*q)[0] = nil
				*q = (*q)[1:]
			}
		}
	}
}

func (s *scheduler) acquire(ctx context.Context, file bool) (func(), error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	l := &s.metadata
	if file {
		l = &s.files
	}
	q := &l.waiting[priority(ctx, file)]
	s.mu.Lock()
	if s.study != nil && priority(ctx, file) != PriorityResearch {
		s.study()
	}
	if len(*q) >= queueLimit {
		s.mu.Unlock()
		return nil, ErrQueueFull
	}
	ready := make(chan struct{})
	*q = append(*q, ready)
	s.dispatch()
	waiting := len(*q) != 0 // the new entry was last in its FIFO
	s.mu.Unlock()

	// Legacy callers may have no deadline. Bound only their queue time, not
	// the length of a moving download.
	if _, ok := ctx.Deadline(); waiting && !ok {
		limit := metadataTimeout
		if file {
			limit = fileTimeout
		}
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, limit)
		defer cancel()
	}
	select {
	case <-ready:
	case <-ctx.Done():
	}
	if err := ctx.Err(); err != nil {
		s.mu.Lock()
		if i := slices.Index(*q, ready); i >= 0 {
			*q = slices.Delete(*q, i, i+1)
		} else {
			l.active-- // dispatch won the race; hand the unused slot on
			s.dispatch()
		}
		s.mu.Unlock()
		return nil, err
	}
	return sync.OnceFunc(func() {
		s.mu.Lock()
		l.active--
		s.dispatch()
		s.mu.Unlock()
	}), nil
}

// TransferSlot reserves capacity for work that does not call another
// scheduled transport. Protocols making HTTP requests use BeginTransfer.
func TransferSlot(ctx context.Context, file bool) (func(), error) {
	return transfers.acquire(ctx, file)
}

// BeginTransfer reserves one slot for a protocol exchange. Pass the returned
// context to all its HTTP legs so the default transport does not queue again.
// Ordinary HTTP callers use WithPriority instead.
func BeginTransfer(ctx context.Context, file bool) (context.Context, func(), error) {
	if ctx.Value(scheduledKey{}) != nil {
		return ctx, func() {}, ctx.Err()
	}
	free, err := TransferSlot(ctx, file)
	if err != nil {
		return ctx, nil, err
	}
	ctx, cancel := context.WithCancel(ctx)
	stop := context.AfterFunc(ctx, free)
	return context.WithValue(ctx, scheduledKey{}, true), func() {
		stop()
		cancel()
		free()
	}, nil
}

// IdleStudy never waits in a queue. A competing foreground transfer cancels
// the entire trial, including any anonymous Steam connection.
func IdleStudy(parent context.Context) (context.Context, func(), bool) {
	return transfers.idleStudy(parent)
}
func (s *scheduler) idleStudy(parent context.Context) (context.Context, func(), bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if parent.Err() != nil || s.study != nil || s.files.active+s.metadata.active > 0 {
		return parent, nil, false
	}
	ctx, cancel := context.WithCancel(parent)
	s.study = cancel
	return ctx, sync.OnceFunc(func() { cancel(); s.mu.Lock(); s.study = nil; s.mu.Unlock() }), true
}
