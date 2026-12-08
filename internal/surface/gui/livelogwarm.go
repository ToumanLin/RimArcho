//go:build windows || cgo

package gui

import (
	"sync"
	"time"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/view"
)

// The running game's Player.log is analysed in the background while the game runs (06 §5 "A
// growing log"), so that opening the game log reads only what the game appended since: the
// first analysis of a run that logged thousands of errors takes a second, each later one
// takes the new lines. When the game exits, the log is analysed once more (the report the
// finished log's page and Can it run read from the log cache) and the kept state is dropped.

// liveWarmEvery is how often the background analysis catches up with the running game.
const liveWarmEvery = time.Minute

// liveWarmSoonest is the shortest gap between catch-ups after a new workspace read.
const liveWarmSoonest = 5 * time.Second

// liveWarm is the background analysis's state, guarded by API.mu.
type liveWarm struct {
	path    string    // the running game's Player.log being kept analysed ("" none)
	at      time.Time // the last catch-up's start
	running bool      // a catch-up is running
	// board is the workspace read the last catch-up followed: a new read (a scan, an
	// analysis, an edit) may change what attribution reads, so the log is caught up again.
	board *view.Board
	jobs  sync.WaitGroup
}

// warmLiveLogLocked starts a catch-up of the running game's log, or the last analysis after
// the game exited. Live calls it with s.mu held.
func (s *API) warmLiveLogLocked(running bool) {
	if s.needsClosed { // the window is closing
		return
	}
	path := s.live.Path()
	switch {
	case running && path != "":
		since := time.Since(s.warm.at)
		if s.warm.running || path == s.warm.path && since < liveWarmEvery && (s.board == s.warm.board || since < liveWarmSoonest) {
			return
		}
		s.warm.path, s.warm.at, s.warm.running, s.warm.board = path, time.Now(), true, s.board
		s.warm.jobs.Add(1)
		go s.warmLiveLog(path, false)
	case !running && s.warm.path != "":
		path := s.warm.path
		s.warm.path = ""
		s.warm.jobs.Add(1)
		go s.warmLiveLog(path, true)
	}
}

func (s *API) warmLiveLog(path string, exited bool) {
	defer s.warm.jobs.Done()
	s.logRead.mu.Lock()
	defer s.logRead.mu.Unlock()
	defer s.free.soon()
	if r, err := s.logSession(); err == nil {
		r.AnalyzeLog(path)
		// the report itself is the page's to keep (17 §7.3); the kept parser state stays
		r.DropLogCaches()
	}
	s.mu.Lock()
	if !exited {
		s.warm.running = false
	}
	s.mu.Unlock()
	if exited {
		app.DropGrowingLogs()
	}
}
