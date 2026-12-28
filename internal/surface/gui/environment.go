//go:build windows || cgo

package gui

import (
	"errors"
	"sync"

	"github.com/ToumanLin/RimArcho/internal/perftrace"
	"github.com/ToumanLin/RimArcho/internal/view"
)

// Environment preparation owns a separate session and never holds the page mutex
// during disk reads, linking or scanning (16 §3.1, 16 §8.4).
type environmentWorker struct {
	mu      sync.Mutex
	gate    sync.Mutex
	wg      sync.WaitGroup
	readSeq uint64
	seq     uint64
	closed  bool
}

type workspaceSnapshot struct {
	key    string
	state  string
	result *EnvironmentResult
	// boardAt is the loadout key the snapshot's board was built at: a read served from
	// the snapshot gives the window that board back when an invalidation dropped it.
	boardAt string
	packs   string // packsStamp when it was read: its sidebar lists the packs
}

type EnvironmentResult struct {
	Request uint64          `json:"request"`
	Stale   bool            `json:"stale,omitempty"`
	Error   string          `json:"error,omitempty"`
	Text    string          `json:"text,omitempty"`
	Names   []string        `json:"names,omitempty"`
	Board   *Board          `json:"board,omitempty"`
	Shell   *Shell          `json:"shell,omitempty"`
	History []view.HistItem `json:"history,omitempty"`
	ListKey string          `json:"listKey,omitempty"` // the list and its steps (listKey)
}

// UseEnv returns immediately; environment events carry the prepared game's data.
func (s *API) UseEnv(request uint64, name string) bool {
	return s.queueEnvironment(request, name, "", 0, "", nil)
}

// HomeApply applies the selected game/list in the background (16 §2.3).
func (s *API) HomeApply(request uint64, kind, name string, plan int64, pack string) bool {
	return s.queueEnvironment(request, name, kind, plan, pack, nil)
}

// GuideAdd registers games in the background; GuideScan owns their first scan.
func (s *API) GuideAdd(request uint64, games []view.GameFound) bool {
	return s.queueEnvironment(request, "", "add", 0, "", games)
}

func (s *API) queueEnvironment(request uint64, name, kind string, plan int64, pack string, games []view.GameFound) bool {
	w := &s.environment
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.closed {
		return false
	}
	if request <= w.seq {
		go s.send("environment", &EnvironmentResult{Request: request, Stale: true})
		return true
	}
	w.seq = request
	seq := request
	w.wg.Add(1)
	go func() {
		defer w.wg.Done()
		// Serialise destination writes; superseded queued requests do no work.
		w.gate.Lock()
		defer w.gate.Unlock()
		result := &EnvironmentResult{Request: request}
		current := func() bool {
			w.mu.Lock()
			defer w.mu.Unlock()
			return !w.closed && w.seq == seq
		}
		defer func() {
			result.Stale = !current()
			result.Error, _ = view.BusyText(result.Error)
			s.send("environment", result)
		}()
		if !current() {
			return
		}
		r, err := s.detachedReader()
		if err != nil {
			result.Error = view.ErrorText(err.Error())
			return
		}
		defer r.Close()
		if kind == "add" {
			result.Names, err = view.CreateGames(r, games)
			if err == nil && len(result.Names) > 0 {
				name = result.Names[0]
			}
		} else {
			_, err = r.PrepareEnv(name)
		}
		if err != nil {
			result.Error = view.Humanize(nil, err.Error())
			return
		}
		if name == "" {
			return
		}
		r.EnvName = name
		if !current() {
			return
		}
		if kind == view.RowPlan {
			_, result.Text, err = view.UsePlan(r, plan)
		} else {
			result.Text = view.Tf("Switched to %s", name)
		}
		if err != nil {
			result.Error = view.ErrorText(err.Error())
			return
		}
		// Registration deliberately skips the board: it would import/load thousands
		// of mods before GuideScan even starts (16 §8.4).
		var reader *API
		if kind != "add" {
			reader = &API{a: r, busy: map[string]bool{}}
			result.Board = reader.boardLocked()
			if result.Board.Error != "" {
				result.Error = result.Board.Error
				return
			}
			result.Shell = reader.shellLocked(reader.needs)
			if result.Shell.Error != "" {
				result.Error = result.Shell.Error
				return
			}
			result.ListKey = listKey(r, reader.board.St)
			s.boardRead(result.Board)
			result.History, err = reader.History()
			if err != nil {
				result.Error = view.ErrorText(err.Error())
				return
			}
		}
		defer s.releaseSubscriptionsForEnvironment()
		s.mu.Lock()
		defer s.mu.Unlock()
		w.mu.Lock()
		defer w.mu.Unlock()
		if w.closed || w.seq != seq {
			return
		}
		e, err := r.Env()
		if err == nil && e == nil {
			err = errors.New("no game")
		}
		if err == nil {
			err = s.a.Store.SetCurrentEnv(e.ID)
		}
		if err == nil && (kind == view.RowPlan || kind == view.RowPack) {
			featured := ""
			if kind == view.RowPack {
				st := reader.board.St
				featured = view.FeaturedValue(name, pack, st.Plan.ID)
				result.Text = view.Tf("%s is ready to launch", pack)
			}
			err = s.a.Store.SetMeta(view.FeaturedKey, featured)
		}
		if err != nil {
			result.Error = view.ErrorText(err.Error())
			return
		}
		s.a.EnvName = name
		s.board, s.needs, s.lib = nil, nil, nil
		s.logLinks, s.logPath = nil, ""
		if reader != nil {
			s.a.AdoptReadState(r)
			s.board, s.boardAt = reader.board, reader.boardAt
			if c, _ := reader.cachedNeedsLocked(); c != nil {
				s.saveNeedsLocked(c.ps, c.n, c.eager)
				result.Board.Problems = view.ProblemsOf(c.n)
			}
			result.Board.Stamp = s.boardStamp()
			result.Board.Scanning, result.Board.Analyzing = s.busy["scan"], s.busy["analyze"]
		}
	}()
	return true
}

// Workspace reads the board/sidebar/history without blocking a GUI method or sharing
// the page mutex during index loads (16 §8.4). Results use the same event contract.
func (s *API) Workspace(request uint64) bool {
	w := &s.environment
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.closed {
		return false
	}
	if request <= w.readSeq {
		go s.send("environment", &EnvironmentResult{Request: request, Stale: true})
		return true
	}
	w.readSeq = request
	seq := w.seq
	w.wg.Add(1)
	go func() {
		defer w.wg.Done()
		var result *EnvironmentResult
		for attempt := 0; attempt < 4; attempt++ {
			var retry bool
			result, retry = s.workspaceRead(request, seq)
			if !retry {
				break
			}
		}
		if result != nil {
			result.Error, _ = view.BusyText(result.Error)
		}
		s.send("environment", result)
		if result != nil && !result.Stale && result.Error == "" {
			s.refreshAfterStep()
		}
		s.checkLinksAfterRead()
	}()
	return true
}

// refreshAfterStep starts, once the read after an undo or redo is sent, the refresh an
// edit's problem summary starts (log attribution for the new order, 16 §8.7). The step
// computed no summary (stepDone), and opening the refresh's session inside the read held
// the page lock for about 40 ms more (18 §2 "Editor undo"). It sends list-problems.
func (s *API) refreshAfterStep() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.stepped {
		return
	}
	s.stepped = false
	if current, _ := s.cachedNeedsLocked(); current != nil {
		s.refreshNeedsLocked(current)
	}
}

// Analysis/log commits may change the database while rows are read. Re-read those
// inputs on a fresh snapshot; an edit or navigation still rejects the original request.
func (s *API) workspaceRead(request, seq uint64) (*EnvironmentResult, bool) {
	defer perftrace.Span("Workspace-read")()
	w := &s.environment
	result := &EnvironmentResult{Request: request}
	s.workspaceReader.mu.Lock()
	defer s.workspaceReader.mu.Unlock()
	// Even a warm board can be expensive (all copies, needs and sidebar).
	// Capture a detached index under mu; render on its own session.
	s.mu.Lock()
	key, packs := s.inventoryKey(), s.packsStamp()
	edits := s.listEdits
	// Validating needs loads the loadout. Only try the fast path while the main
	// index is warm; a scan-invalidated index must load on the detached reader.
	if cached := s.workspace; cached != nil && cached.state == key && cached.packs == packs && s.a.IndexCached() {
		if _, needsKey := s.cachedNeedsLocked(); cached.key == needsKey {
			copy := *cached.result
			copy.Request = request
			*result = copy
			board := *result.Board
			board.Scanning, board.Analyzing = s.busy["scan"], s.busy["analyze"]
			result.Board = &board
			// The snapshot is of this very workspace: an invalidation that changed nothing
			// (the Monitor check, a plan left alone) must not leave the window without its
			// board, or Live, the history and the filter read nothing (VM round 1.0.6, B2).
			if s.board == nil && board.Board != nil {
				s.board, s.boardAt = board.Board, cached.boardAt
			}
			w.mu.Lock()
			result.Stale = w.closed || w.seq != seq || w.readSeq != request
			w.mu.Unlock()
			s.mu.Unlock()
			return result, false
		}
	}
	r, err := s.inventorySession(&s.workspaceReader)
	// The window's problem sets, compared below with the reader's inputs. Only the map is
	// copied here: working out the window's own key may load an invalidated index, which
	// must not happen under the page mutex.
	cache, links := s.needsCacheCopyLocked(), s.lastLinks
	s.mu.Unlock()
	if err == nil {
		err = s.refreshPageIndex(r)
	}
	if err != nil {
		result.Error = view.ErrorText(err.Error())
		return result, false
	}
	release, err := pinPageRead(r)
	if err != nil {
		result.Error = view.ErrorText(err.Error())
		return result, false
	}
	defer release()
	reader := &API{a: r, busy: map[string]bool{}, board: s.workspaceReader.board, boardAt: s.workspaceReader.boardAt}
	// The window's problems when they were read for the inputs as they are now: the reader
	// takes them instead of reading the whole list's problems again after an edit or a sort
	// (18 §2 "Sort and list edits"). Only the database change counter may differ: it is
	// each connection's own, and any commit moves it.
	keyDone := perftrace.Span("Workspace-needs-key")
	pinned := reader.pinNeeds(cache, links)
	keyDone()
	boardDone := perftrace.Span("Workspace-board")
	result.Board = reader.boardLocked()
	boardDone()
	s.workspaceReader.board, s.workspaceReader.boardAt = reader.board, reader.boardAt
	if result.Board.Error != "" {
		result.Error = result.Board.Error
		return result, false
	}
	result.Shell = reader.shellLocked(reader.needs)
	if result.Shell.Error != "" {
		result.Error = result.Shell.Error
		return result, false
	}
	result.ListKey = listKey(reader.a, result.Board.St)
	s.boardRead(result.Board)
	histDone := perftrace.Span("Workspace-history")
	result.History, err = reader.History()
	histDone()
	if err != nil {
		result.Error = view.ErrorText(err.Error())
		return result, false
	}
	c := reader.needsCache[reader.needsScopeLocked()] // its snapshot only: the save below computes the key
	release()
	s.mu.Lock()
	defer s.mu.Unlock()
	w.mu.Lock()
	defer w.mu.Unlock()
	defer perftrace.Span("Workspace-adopt")()
	// before the check: a change after it must still look new to the page
	stamp := s.boardStamp()
	result.Stale = w.closed || w.seq != seq || w.readSeq != request || s.listEdits != edits
	if !result.Stale && s.inventoryKey() != key {
		result.Stale = true
		if !s.a.IndexCached() {
			return result, true
		}
		current, _ := s.a.Loadout()
		if sameNeedsList(current, result.Board.St) {
			return result, true
		}
	}
	if result.Stale {
		return result, false
	}
	// Adopt only if no edit or option change overtook this read.
	s.a.AdoptReadSnapshot(r)
	if pinned != nil {
		if pinned.fresh {
			s.lastLinks = pinned.links
		} else {
			s.linksUnchecked = pinned
		}
	}
	s.board, s.boardAt = reader.board, reader.boardAt
	result.Board.Stamp = stamp
	result.Board.Scanning, result.Board.Analyzing = s.busy["scan"], s.busy["analyze"]
	cacheKey := ""
	if c != nil {
		saved := s.saveNeedsReadLocked(c.ps, c.n, c.eager, pinned)
		if saved == nil { // another process made another list current since the check above
			result.Stale = true
			return result, false
		}
		s.staleSinceLocked(saved, key)
		cacheKey = saved.key
		result.Board.Problems = view.ProblemsOf(c.n)
	}
	if cacheKey == "" {
		if pinned != nil && pinned.key != "" {
			_, cacheKey, _, _ = pinned.on(s)
		} else {
			_, cacheKey = s.cachedNeedsLocked()
		}
	}
	saved := *result
	// key, not inventoryKey now: a change since the check above makes the next read build it again
	s.workspace = &workspaceSnapshot{key: cacheKey, state: key, packs: packs, result: &saved, boardAt: reader.boardAt}
	return result, false
}
