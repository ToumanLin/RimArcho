//go:build windows || cgo

package gui

import (
	"runtime"
	"runtime/debug"
	"runtime/metrics"
	"sync"
	"time"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/perftrace"
)

// The window process's memory (17 §7.3). Go does not collect on its own while the window
// sits idle, so what a page built stays resident after the page is gone; the window returns
// it a moment after heavy work. Change-keyed inventory/log caches survive navigation
// so revisiting a page does not repeat the same database queries or log analysis.

// MemoryLimit is the window process's Go soft memory cap: only a ceiling against runaway
// growth. Idle memory comes from releasing after heavy work, not from the cap; at 32 MiB a
// refresh's live heap sat near the cap and one list edit ran hundreds of collections.
// Retained WAL readers for a 5,000-mod library need about 100 MiB live; 128 MiB
// leaves too little space for concurrent page construction and causes the same GC
// thrashing. The cap leaves allocation headroom; idle release still returns it.
const MemoryLimit = 256 << 20

// maxMemoryLimit bounds the cap memoryLimitFor raises.
const maxMemoryLimit = 2 << 30

// memoryLimitFor is the soft cap for a live heap of live bytes: twice it, so the collector
// paces itself as usual (GOGC) instead of by the cap, never below MemoryLimit nor above
// maxMemoryLimit. A 5,319-Mod library keeps 155–280 MiB live after a list read: under the
// fixed 256 MiB cap the window collected every 15–30 ms (7,688 times in 148 s), and one
// list edit's problem summary took 5–9 s instead of 0.4 s (18 §2 "Common operations").
func memoryLimitFor(live uint64) int64 {
	return min(max(int64(live)*2, MemoryLimit), maxMemoryLimit)
}

// liveHeap is the heap the last collection kept.
func liveHeap() uint64 {
	m := []metrics.Sample{{Name: "/gc/heap/live:bytes"}}
	metrics.Read(m)
	if m[0].Value.Kind() != metrics.KindUint64 {
		return 0
	}
	return m[0].Value.Uint64()
}

// release returns freed memory to the OS, then sets the cap for what stays live.
func release() {
	debug.FreeOSMemory()
	debug.SetMemoryLimit(memoryLimitFor(liveHeap()))
}

// raiseLimit lifts the cap when a collection kept more than it allows for; only release
// lowers it, once things are quiet.
func raiseLimit() {
	if want := memoryLimitFor(liveHeap()); want > debug.SetMemoryLimit(-1) {
		debug.SetMemoryLimit(want)
	}
}

// watchLive calls raiseLimit after each collection, for the window's life: page readers
// work on their own sessions and release only once things are quiet, so heavy work in a
// row would otherwise run at the old cap.
func watchLive() {
	type sentinel struct{ _ [16]byte }
	var arm func()
	arm = func() {
		runtime.AddCleanup(new(sentinel), func(struct{}) { raiseLimit(); arm() }, struct{}{})
	}
	arm()
}

// tuneProcess applies the window's memory settings: the soft cap, and a 256 KiB SQLite page
// cache on the main connection, as in the TUI. ReadSession applies the same cache size to
// each page connection (the default 2 MB stays resident in modernc's allocator).
func tuneProcess(a *app.App) {
	debug.SetMemoryLimit(MemoryLimit)
	a.Store.DB.Exec("PRAGMA cache_size=-256")
}

// releaseAfter is how long the window waits after heavy work before returning freed memory
// to the OS; more work in the meantime starts the wait again.
const releaseAfter = 2 * time.Second

// releaser runs release once things have been quiet for releaseAfter.
type releaser struct {
	on    bool // only the window: not tests or the development harness
	mu    sync.Mutex
	timer *time.Timer
}

func (r *releaser) soon() {
	if !r.on {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.timer != nil {
		r.timer.Reset(releaseAfter)
		return
	}
	r.timer = time.AfterFunc(releaseAfter, release)
}

// LookAtCheck says whether Can it run is open in the window while it has the focus: a check
// the player looks at runs at normal priority, any other automatic one stays in the
// background (app.CheckPace). It takes no lock, so it never waits for a read.
func (s *API) LookAtCheck(on bool) { s.pace.Look(on) }

// Leave cancels abandoned texture reads and drops transient page state. Dedicated
// page readers keep their change-keyed caches for the next visit.
func (s *API) Leave(page string) {
	defer perftrace.Span("Leave")()
	if page == "plans" || page == "needs" || page == "home" {
		s.cancelLoadCost(false)
	}
	if page == "search" {
		s.stopFileSearch()
	}
	if page == "saves" { // view.PageSaves
		s.leaveSaves()
	}
	if page == "review" { // view.PageReview
		s.leaveReview()
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	switch page {
	case "textures":
		if s.texCancel != nil {
			s.texCancel()
			s.texCancel = nil
		}
	case "needs", "log":
		s.a.DropLogCaches()
		s.logLinks, s.monSent = nil, nil
		s.logShown.Store(nil)
	case "home":
		s.a.DropPlanProblems()
	}
	s.free.soon()
}
