package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"sync"
	"time"

	"github.com/ToumanLin/RimArcho/internal/netcfg"
	"github.com/ToumanLin/RimArcho/internal/selfupdate"
)

// PrewarmWorkshop logs in anonymously on the shared pipe, without installing
// a connector or fetching an item. Call from a background worker after ready.
func (a *App) PrewarmWorkshop(ctx context.Context) {
	if ctx.Err() != nil || a == nil || a.Store == nil || a.SteamAPI != "" || os.Getenv("RIMARCHO_MEMPROBE") != "" || !a.WorkshopFetch() {
		return
	}
	w := a.workshopSession()
	request, stop := w.request(netcfg.WithPriority(ctx, netcfg.PriorityBackground))
	defer stop()
	q, cancel := context.WithTimeout(request, 15*time.Second)
	defer cancel()
	if q.Err() != nil {
		return
	}
	if exe := a.cachedWorkshopConnector(q); exe != "" {
		_ = w.run(q, exe, warmJob{Op: "prewarm", Items: []uint64{}}, nil)
	}
}

// CloseWorkshopSession stops the root's anonymous helper before the window
// waits for its workers. Closing a reader releases only its own resources.
func (a *App) CloseWorkshopSession() {
	if a != nil && a.borrowedSteam == nil {
		a.steamWarm.close()
	}
}

func (a *App) workshopSession() *warmSteam {
	if a.borrowedSteam != nil {
		return a.borrowedSteam
	}
	return &a.steamWarm
}

// Provisioning and fallback must stop with the pipe too. A request ending
// never cancels the owner or another reader waiting for its turn.
func (w *warmSteam) request(parent context.Context) (context.Context, context.CancelFunc) {
	w.init()
	ctx, cancel := context.WithCancel(parent)
	stop := context.AfterFunc(w.life, cancel)
	if w.life.Err() != nil {
		cancel()
	}
	return ctx, func() { stop(); cancel() }
}

// One anonymous connection per root App. The gate serializes batches, not individual
// history queries within a batch. No approval or account action uses this pipe.
type warmSteam struct {
	limits  workshopLimits
	once    sync.Once
	gate    chan struct{}
	life    context.Context
	stop    context.CancelFunc
	worker  anonymousSession
	idle    *time.Timer
	readyAt time.Time
}

func (w *warmSteam) init() {
	w.once.Do(func() {
		w.gate = make(chan struct{}, 1)
		w.life, w.stop = context.WithCancel(context.Background())
	})
}
func (w *warmSteam) discard() {
	w.readyAt = time.Time{}
	if w.idle != nil {
		w.idle.Stop()
		w.idle = nil
	}
	if w.worker.cmd != nil {
		w.worker.cancel()
		w.worker.close()
	}
}
func (w *warmSteam) close() {
	w.init()
	w.stop()
	w.gate <- struct{}{}
	w.discard()
	<-w.gate
}
func (w *warmSteam) park() {
	var timer *time.Timer
	// not scheduled: retire the idle anonymous connection after five minutes.
	timer = time.AfterFunc(5*time.Minute, func() {
		w.gate <- struct{}{}
		if w.idle == timer {
			w.discard()
		}
		<-w.gate
	})
	w.idle = timer
}

type warmJob struct {
	Language     string   `json:"language,omitempty"`
	Op           string   `json:"op"`
	Items        []uint64 `json:"items"`
	Warm         bool     `json:"warm"`
	PublicBlocks bool     `json:"publicBlocks,omitempty"`
	Index        bool     `json:"index,omitempty"`
	Offset       uint32   `json:"offset,omitempty"`
	Output       string   `json:"output,omitempty"`
	Reuse        bool     `json:"reuse,omitempty"`
}

func (w *warmSteam) run(ctx context.Context, exe string, j warmJob, emit func(connectorEvent)) error {
	if j.Op == "prewarm" {
		if j.Items == nil || len(j.Items) != 0 {
			return errors.New("invalid Steam prewarm")
		}
	} else if j.Op != "history" && j.Op != "download" && j.Op != "details" || len(j.Items) == 0 || len(j.Items) > workshopBatchSize || j.Op == "history" && len(j.Items) > 4 {
		return errors.New("invalid Steam batch")
	}
	w.init()
	// Count just the active job, never the idle lifetime of the shared pipe.
	request, cancelWait := w.request(ctx)
	defer cancelWait()
	_, free, queueErr := netcfg.BeginTransfer(request, j.Op == "download")
	if queueErr != nil {
		return queueErr
	}
	defer free()
	select {
	case w.gate <- struct{}{}:
	case <-ctx.Done():
		return ctx.Err()
	case <-w.life.Done():
		return context.Canceled
	}
	defer func() { <-w.gate }()
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if w.life.Err() != nil {
		return context.Canceled
	}
	// A real batch or another warmup got here first. Leave its idle limit alone.
	if j.Op == "prewarm" && w.worker.cmd != nil {
		return nil
	}
	s := &w.worker
	if s.cmd != nil && s.cmd.Path != exe {
		w.discard()
	}
	reused := s.cmd != nil
	if err := w.limits.admit(request, j.Op, !reused); err != nil {
		return err
	}
	if w.idle != nil {
		w.idle.Stop()
		w.idle = nil
	}
	if j.Op != "prewarm" && j.Op != "download" {
		if reused {
			observeRead(ctx, readReuse)
		} else {
			observeRead(ctx, readFresh)
		}
	}
	if s.cmd == nil {
		child, kill := context.WithCancel(w.life)
		if err := s.launch(child, kill, exe); err != nil {
			return err
		}
	}
	return w.exchange(ctx, j, reused, emit)
}

var errWorkshopWebWon = errors.New("Workshop web result ready")

// The web won, not the user canceling. Drain exactly this public read so
// the next query can use the same authenticated anonymous pipe. A fresh
// process may still be logging in. An already warm one only needs the RPC.
// The caller gets the web answer immediately; shutdown still kills the child.
func stopWarmJob(ctx context.Context, op string, reused bool, cancel context.CancelFunc) func() bool {
	if op != "details" && op != "history" {
		return context.AfterFunc(ctx, cancel)
	}
	grace := 3 * time.Second
	if !reused {
		grace = 15 * time.Second
	}
	drain := make(chan *time.Timer, 1)
	stop := context.AfterFunc(ctx, func() {
		if context.Cause(ctx) == errWorkshopWebWon {
			// not scheduled: cap the losing job's pipe drain, not the winning read.
			drain <- time.AfterFunc(grace, cancel)
			return
		}
		cancel()
		drain <- nil
	})
	return func() bool {
		if stop() {
			return true
		}
		timer := <-drain
		return timer != nil && timer.Stop()
	}
}

// Called with the gate held and a running helper.
func (w *warmSteam) exchange(ctx context.Context, j warmJob, reused bool, emit func(connectorEvent)) error {
	s := &w.worker
	cancel := s.cancel
	// not scheduled: each job keeps the one-shot helper's absolute deadline.
	limit := time.AfterFunc(20*time.Minute, cancel)
	unhook := stopWarmJob(ctx, j.Op, reused, cancel)
	// not scheduled: bound a stalled Steam RPC, including the initial login.
	deadline := time.AfterFunc(90*time.Second, cancel)
	j.Warm = true
	err := json.NewEncoder(s.in).Encode(j)
	if err == nil {
		err = warmReceipt(s, j, func(e connectorEvent) { e.sessionReused = reused; emit(e) }, func() { deadline.Reset(90 * time.Second) })
	}
	stopped := unhook()
	withinLimit := limit.Stop()
	if !deadline.Stop() || !withinLimit || !stopped || err != nil || w.life.Err() != nil {
		w.discard()
	} else {
		if j.Op != "download" {
			w.readyAt = time.Now()
		}
		w.park()
	}
	// The page may have won already. Honor a late explicit limit even
	// though the caller sees only cancellation, not the losing reply.
	if j.Op != "download" {
		w.limits.result(ctx, !reused, err)
	}
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if w.life.Err() != nil {
		return context.Canceled
	}
	if err != nil && !errors.Is(err, errWarmRejected) && !errors.Is(err, errCMThrottle) && !errors.Is(err, errReadThrottle) {
		return errSessionLost
	}
	return err
}

var errWarmRejected = errors.New("Steam request rejected")

func warmReceipt(s *anonymousSession, j warmJob, emit func(connectorEvent), touch func()) error {
	pending := map[uint64]bool{}
	for _, id := range j.Items {
		pending[id] = true
	}
	for s.out.Scan() {
		var e connectorEvent
		if decodeConnectorEvent(s.out.Bytes(), &e) != nil {
			return errSessionLost
		}
		switch e.Stage {
		case "cm-limit":
			return errCMThrottle
		case "read-limit":
			return errReadThrottle
		}
		if j.Op == "prewarm" {
			if e.Stage != "ready" || e.Code != 0 || e.ID != 0 {
				return errSessionLost
			}
			return nil
		}
		touch()
		switch e.Stage {
		case "steam-metrics":
			if j.Op == "download" {
				emit(e)
			}
		case "login":
			if j.Op != "history" {
				emit(e)
			}
		case "batch-end":
			if j.Op == "history" && len(pending) != 0 {
				return errSessionLost
			}
			if e.Code != 0 {
				return errWarmRejected
			}
			return nil
		default:
			if !pending[e.ID] {
				return errSessionLost
			}
			if e.Stage == "end" {
				if j.Op != "history" {
					return errSessionLost
				}
				delete(pending, e.ID)
			}
			emit(e)
		}
	}
	return errSessionLost
}
func (a *App) warmTransfer(ctx context.Context, exe, dir string, ids []string, op string, emit func(connectorEvent)) error {
	job := warmJob{Op: op}
	if op == "download" {
		job.PublicBlocks = selfupdate.NetworkBuild(a.SelfVersionNow()) && a.NetworkBetaChosen() && a.signedEnabled()
		job.Output = dir
		job.Reuse = true
	}
	for _, id := range ids {
		n, err := revisionNumber(id)
		if err != nil {
			return err
		}
		job.Items = append(job.Items, n)
	}
	return a.workshopSession().run(ctx, exe, job, emit)
}

type historyWindow struct {
	ids     []string
	started time.Time
	pages   map[uint64][]connectorEvent
}

// Only prefetch the first page. Consume it under the normal per-item lock;
// a newer snapshot written meanwhile takes precedence over the prefetched one.
func (a *App) warmHistory(ctx context.Context, id uint64, offset uint32, index bool, old time.Time, emit func(connectorEvent)) error {
	group, _ := ctx.Value(historySessionKey{}).(*historyWindow)
	if index || offset != 0 || old.IsZero() || group == nil {
		group = &historyWindow{}
	}
	if old.After(group.started) && group.pages[id] != nil {
		delete(group.pages, id)
	}
	if group.pages[id] == nil {
		exe, err := a.connectorExe(ctx)
		if err != nil {
			return err
		}
		job := warmJob{Op: "history", Items: []uint64{id}, Offset: offset, Index: index}
		if group.pages == nil {
			group.pages = map[uint64][]connectorEvent{}
			group.started = a.Now().UTC()
			for _, ref := range group.ids {
				n, _ := revisionNumber(ref)
				if n != id {
					if path := a.historyCache(ref).path(); path != "" {
						if _, err := os.Stat(path); err != nil {
							continue
						}
						job.Items = append(job.Items, n)
					}
				}
			}
		}
		pages := map[uint64][]connectorEvent{}
		err = a.workshopSession().run(ctx, exe, job, func(e connectorEvent) {
			if index && e.Stage != "end" {
				emit(e)
				return
			}
			pages[e.ID] = append(pages[e.ID], e)
		})
		if err != nil {
			return err
		}
		for n, events := range pages {
			group.pages[n] = events
		}
	}
	rows := group.pages[id]
	delete(group.pages, id)
	if len(rows) == 0 || rows[len(rows)-1].Stage != "end" || rows[len(rows)-1].Code != 0 {
		return fmt.Errorf("Workshop %d revision unavailable", id)
	}
	for _, e := range rows[:len(rows)-1] {
		emit(e)
	}
	return nil
}
