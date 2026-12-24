//go:build windows || cgo

package gui

import (
	"time"

	"github.com/ToumanLin/RimArcho/internal/app"
)

// The window's watcher (04 §1.6): what changes outside RimArcho while the window stays open
// reaches it without the focus moving. Every watchEvery while the window shows, and every
// watchHidden-th time while it is minimised or hidden, it stats the paths of
// app.OutsidePaths. A look that finds nothing moved does nothing: no record, no task, no
// event. A kind that moved is acted on at the first look after it stopped moving, so Steam
// finishes writing its download record and the game finishes a save first:
//   - Mods: the focus path's automatic rescan (rescanIfChanged, one at a time; while a scan
//     runs the change waits for the next look, and that scan's prints usually leave nothing).
//   - ModsConfig.xml and Player.log: held while a game runs (the game writes both as it
//     plays) and taken when it has exited: an outside list change makes the page read the
//     list again; a new log goes to readNewLog as the live poll's would.
//   - Saves: the saves page reads again.

// watchEvery is the watcher's pace while the window shows; watchHidden how many paces it
// skips while minimised; watchPaths how many looks reuse the paths before reading them again
// (another Game Config or source shows within it).
var (
	watchEvery  = 2 * time.Second
	watchHidden = 5
	watchPaths  = 15
)

// outsideWatch is the watcher's state between looks.
type outsideWatch struct {
	paths   *app.OutsidePaths
	age     int // looks since paths were read
	last    app.OutsideStamps
	have    bool
	pending app.OutsideKind // moved, not acted on yet
	runWait int             // looks until a running game is asked about again
}

// watchOutside runs the watcher until the window's work ends.
func (s *API) watchOutside() {
	t := time.NewTicker(watchEvery)
	defer t.Stop()
	var w outsideWatch
	for n := 0; ; n++ {
		select {
		case <-s.branchCtx.Done():
			return
		case <-t.C:
		}
		if s.hidden.Load() && n%watchHidden != 0 {
			continue
		}
		s.look(&w)
	}
}

// look is one look of the watcher.
func (s *API) look(w *outsideWatch) {
	if s.a == nil || s.a.Store == nil {
		return
	}
	s.mu.Lock()
	gone := s.uninstalling()
	s.mu.Unlock()
	if gone {
		return
	}
	if w.paths == nil || w.age >= watchPaths {
		s.mu.Lock()
		p, err := s.a.OutsidePaths()
		s.mu.Unlock()
		if err != nil || p == nil {
			w.paths, w.have, w.pending = nil, false, 0
			return
		}
		if w.paths == nil || w.paths.EnvID != p.EnvID {
			w.have, w.pending = false, 0 // another Game Config: its switch reads everything
		}
		w.paths, w.age = p, 0
	}
	w.age++
	cur := w.paths.Stamps()
	s.lastLook.Store(time.Now().UnixNano())
	if !w.have {
		w.last, w.have = cur, true
		return
	}
	moving := cur.Changed(w.last)
	w.last = cur
	w.pending |= moving
	// act on what stopped moving
	if due := w.pending &^ moving; due != 0 {
		w.pending &^= s.outsideChanged(w, due)
	}
}

// Watching is how many seconds ago the watcher last looked, -1 before its first look:
// hovering the status bar's Pearl says what the window watches and when it last looked.
func (s *API) Watching() int {
	at := s.lastLook.Load()
	if at == 0 {
		return -1
	}
	return int(time.Since(time.Unix(0, at)).Seconds())
}

// outsideChanged acts on the kinds in due and returns those it took (the rest wait).
func (s *API) outsideChanged(w *outsideWatch, due app.OutsideKind) app.OutsideKind {
	var took app.OutsideKind
	if due&app.OutsideMods != 0 {
		s.mu.Lock()
		busy := s.busy["scan"]
		s.mu.Unlock()
		if !busy {
			s.rescanIfChanged("window watch")
			took |= app.OutsideMods
		}
	}
	if due&app.OutsideSaves != 0 {
		s.send("outside", map[string]any{"saves": true})
		took |= app.OutsideSaves
	}
	if game := due & (app.OutsideLog | app.OutsideConfig); game != 0 {
		if w.runWait > 0 {
			w.runWait--
			return took
		}
		s.mu.Lock()
		g, err := s.a.RunningGame()
		s.mu.Unlock()
		if err != nil || g != nil {
			w.runWait = watchHidden // ask again in a few looks, not every one
			return took
		}
		ev := map[string]any{}
		if game&app.OutsideLog != 0 {
			ev["log"] = true
		}
		if game&app.OutsideConfig != 0 {
			s.mu.Lock()
			if s.a.ModsConfigOutside() {
				s.board, s.needs = nil, nil
				ev["config"] = true
			}
			s.mu.Unlock()
		}
		if len(ev) > 0 {
			s.send("outside", ev)
		}
		took |= game
	}
	return took
}
