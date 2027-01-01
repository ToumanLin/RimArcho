//go:build windows || cgo

package gui

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"
	"time"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/cmds"
	"github.com/ToumanLin/RimArcho/internal/perftrace"
	"github.com/ToumanLin/RimArcho/internal/view"
)

// All entries and worker state are guarded by API.mu. Published models are immutable.
type needsSnapshot struct {
	scope, key, index, list string
	directories             string
	ps                      *app.ProblemSet
	base                    *app.ProblemSet
	n                       *view.Needs
	eager                   bool
}

func sameNeedsList(a, b *app.LoadoutState) bool {
	return a != nil && b != nil && a.Ix.Env.ID == b.Ix.Env.ID && a.Plan.ID == b.Plan.ID && a.GameMM() == b.GameMM() && app.ListFingerprint(a.List) == app.ListFingerprint(b.List)
}
func fileNeedsStamp(path string) string {
	if path == "" {
		return ""
	}
	f, err := os.Stat(path)
	if err != nil {
		return path + ":" + err.Error()
	}
	return fmt.Sprintf("%s:%d:%d", path, f.Size(), f.ModTime().UnixNano())
}
func (s *API) needsKeyLocked() (scope, key, index, list string) {
	return s.needsKeyOfLocked(nil)
}

// needsKeyOfLocked is needsKeyLocked with the game links already read, or nil to read
// them now.
func (s *API) needsKeyOfLocked(read []*app.GameLink) (scope, key, index, list string) {
	st, _ := s.a.LoadoutSnapshot()
	if st == nil {
		return
	}
	scope = s.needsScopeLocked()
	index = s.a.Store.IndexKey()
	list = app.ListFingerprint(st.List)
	cur, prev := s.a.LogPaths(st)
	// Links are outside SQLite. Probe them even on a hit; a removed junction target
	// must not hide behind a scan or database version.
	links, err := read, error(nil)
	if links == nil {
		links, err = s.a.InspectGameLinks()
	}
	lh := linksHash(links)
	dirs, _ := s.a.ManagedDirectories()
	db, _ := json.Marshal(dirs)
	dh := sha256.Sum256(db)
	// The save Can it run checks (12 §4.8): a chosen colony's newest save changes when a
	// save is written into its folder; the choice itself is in the store's change key.
	if cs := s.a.SaveChoiceStamp(st.Ix.Env.ID); cs != "" {
		dh = sha256.Sum256([]byte(string(dh[:]) + cs))
	}
	key = fmt.Sprintf("%s|%s|%s|%s|%s|%s|%s|%x|%v", scope, s.a.Store.ChangeKey(), list, s.a.AnalysisKey(st, ""), fileNeedsStamp(cur), fileNeedsStamp(prev), fileNeedsStamp(s.a.ProblemLog(st)), lh, err) + fmt.Sprintf("|%x|%s", dh, s.a.Store.ChoicesStamp())
	// The security findings are read from stored reports (05 §5.7), which the read after a
	// check goes on writing.
	key += "|" + s.a.SecurityStamp()
	return
}

// needsListLocked is the scope, index and list parts of needsKeyLocked, which read nothing
// outside the database: an edit's problem summary decides with them, and the game links
// the full key reads cost 0.1–0.25 s a look on a large home (18 §2 "Common operations").
func (s *API) needsListLocked() (scope, index, list string) {
	st, _ := s.a.LoadoutSnapshot()
	if st == nil {
		return
	}
	return needsScopeOf(st), s.a.Store.IndexKey(), app.ListFingerprint(st.List)
}

// needsCacheCopyLocked is the window's problem sets, the map only: a reader compares them
// with its own inputs (pinNeeds) outside the page mutex, since working out its key may load
// an invalidated index.
func (s *API) needsCacheCopyLocked() map[string]*needsSnapshot {
	cache := make(map[string]*needsSnapshot, len(s.needsCache))
	for k, c := range s.needsCache {
		cache[k] = c
	}
	return cache
}

// pinNeeds gives a page reader (an API on its own session) the window's problems from cache
// when they were read for the inputs as they are now, so that its board takes them instead
// of reading the whole list's problems again. Only the database change counter may differ:
// it is each connection's own, and any commit moves it.
// It returns the key it worked out, for the read's save of the problems (saveNeedsReadLocked).
// links are the game links the window looked at last: the key takes them instead of looking
// again (about 75 ms with 1,043 links, 18 §2 "List switch"); the workspace read looks after
// its reply (checkLinksAfterRead). nil looks now.
func (s *API) pinNeeds(cache map[string]*needsSnapshot, links []*app.GameLink) *needsKey {
	k := &needsKey{links: links}
	if links == nil {
		var err error
		if links, err = s.a.InspectGameLinks(); err != nil {
			return nil
		}
		k.links, k.fresh = links, true
	}
	k.scope, k.key, k.index, k.list = s.needsKeyOfLocked(links)
	if k.key != "" {
		if c := cache[k.scope]; c != nil && sameNeedsInputs(c.key, k.key) {
			s.pinnedNeeds = c
		}
	}
	return k
}

// needsKey is needsKeyOfLocked's answer, worked out on a page reader with links (fresh:
// looked at for it).
type needsKey struct {
	scope, key, index, list string
	links                   []*app.GameLink
	fresh                   bool
}

// checkLinksAfterRead looks at the game links a workspace read took from the window's last
// look (pinNeeds), after its reply: unchanged, nothing happens; changed (a link removed,
// its folder gone…), the list's problems are read again and reach the page as list-problems.
func (s *API) checkLinksAfterRead() {
	s.mu.Lock()
	k := s.linksUnchecked
	s.linksUnchecked = nil
	s.mu.Unlock()
	if k == nil {
		return
	}
	w := &s.workspaceReader
	w.mu.Lock()
	var links []*app.GameLink
	err := errors.New("no reader")
	if w.a != nil {
		links, err = w.a.InspectGameLinks()
	}
	w.mu.Unlock()
	if err != nil {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.lastLinks = links
	if linksHash(links) == linksHash(k.links) {
		return
	}
	if c := s.needsCache[k.scope]; c != nil {
		c.eager = false
		s.refreshNeedsLocked(c)
	}
}

func linksHash(links []*app.GameLink) [32]byte {
	b, _ := json.Marshal(links)
	return sha256.Sum256(b)
}

// on is k on the window's connection: the database change counter is each connection's own
// (sameNeedsInputs).
func (k *needsKey) on(s *API) (scope, key, index, list string) {
	parts := strings.SplitN(k.key, "|", 6)
	if len(parts) == 6 {
		parts[4] = s.a.Store.ChangeKey()
	}
	return k.scope, strings.Join(parts, "|"), k.index, k.list
}

// sameNeedsInputs: two needs keys (needsKeyOfLocked) that differ at most in the database
// change counter, the part after the scope's four.
func sameNeedsInputs(a, b string) bool {
	pa, pb := strings.SplitN(a, "|", 6), strings.SplitN(b, "|", 6)
	if len(pa) != 6 || len(pb) != 6 {
		return a == b
	}
	pa[4], pb[4] = "", ""
	return slices.Equal(pa, pb)
}

// needsScopeLocked is the scope part of needsKeyLocked, which needs no look at the disk.
func (s *API) needsScopeLocked() string {
	st, _ := s.a.LoadoutSnapshot()
	if st == nil {
		return ""
	}
	return needsScopeOf(st)
}

func needsScopeOf(st *app.LoadoutState) string {
	return fmt.Sprintf("%s|%d|%s|%s", st.Ix.Env.ID, st.Plan.ID, st.GameMM(), view.Lang())
}

// shownNeedsLocked is the newest problem set the window has for the current list's scope,
// maybe from before the last edit while its refresh runs (the rows show the same); nil
// when there is none yet. It reads nothing from the disk.
func (s *API) shownNeedsLocked() *view.Needs {
	if c := s.needsCache[s.needsScopeLocked()]; c != nil && c.n != nil {
		return c.n
	}
	return nil
}

func (s *API) cachedNeedsLocked() (*needsSnapshot, string) {
	scope, key, _, _ := s.needsKeyLocked()
	return s.needsCache[scope], key
}

// saveNeedsLocked keeps n for the list ps was read for. Another process may have changed
// the current list since the caller's last check, so it answers nil and keeps nothing when
// the window's list is another one now; what else changed the caller finds by comparing
// inventoryKey after the save (staleSinceLocked).
func (s *API) saveNeedsLocked(ps *app.ProblemSet, n *view.Needs, eager bool) *needsSnapshot {
	return s.saveNeedsOfLocked(ps, n, eager, false)
}

// saveFreshNeedsLocked is saveNeedsLocked for a ProblemSet that Problems has just read: its
// game links are the ones the key describes, so they are not read a third time (one look
// takes 0.1-0.25 s with a few hundred links, and the launch page saves at every start).
func (s *API) saveFreshNeedsLocked(ps *app.ProblemSet, n *view.Needs, eager bool) *needsSnapshot {
	return s.saveNeedsOfLocked(ps, n, eager, true)
}

// saveNeedsReadLocked is saveNeedsLocked with the key a page reader worked out moments ago
// (pinNeeds); nil works it out.
func (s *API) saveNeedsReadLocked(ps *app.ProblemSet, n *view.Needs, eager bool, k *needsKey) *needsSnapshot {
	return s.saveNeedsWithLocked(ps, n, eager, nil, k)
}

func (s *API) saveNeedsOfLocked(ps *app.ProblemSet, n *view.Needs, eager, fresh bool) *needsSnapshot {
	var read []*app.GameLink
	if ps != nil && fresh && ps.GameLinks != nil {
		read = ps.GameLinks
	}
	return s.saveNeedsWithLocked(ps, n, eager, read, nil)
}

func (s *API) saveNeedsWithLocked(ps *app.ProblemSet, n *view.Needs, eager bool, read []*app.GameLink, k *needsKey) *needsSnapshot {
	if ps == nil {
		return nil
	}
	*n = *view.RebindNeedsLinks(s.a, n, ps.GameLinks)
	var scope, key, index, list string
	if k != nil && k.key != "" {
		scope, key, index, list = k.on(s)
	} else {
		scope, key, index, list = s.needsKeyOfLocked(read)
	}
	n.Environment, n.Plan = ps.State.Ix.Env.ID, ps.State.Plan.ID
	if scope != needsScopeOf(ps.State) {
		return nil
	}
	h := sha256.Sum256([]byte(key))
	n.Revision = fmt.Sprintf("%x", h[:12])
	s.needsSequence++
	n.Sequence = s.needsSequence
	n.ListVersion = list
	n.Updating = s.needsWorkLocked()
	dirs, _ := s.a.ManagedDirectories()
	db, _ := json.Marshal(dirs)
	c := &needsSnapshot{directories: string(db), scope: scope, key: key, index: index, list: list, ps: ps, base: ps, n: n, eager: eager}
	if s.needsCache == nil {
		s.needsCache = map[string]*needsSnapshot{}
	}
	if len(s.needsCache) >= 8 && s.needsCache[scope] == nil {
		for k := range s.needsCache {
			delete(s.needsCache, k)
			break
		}
	}
	s.needsCache[scope] = c
	s.needs, s.needsAt = n, key
	if w := s.workspace; w != nil && w.state == s.inventoryKey() && w.result.Board != nil && sameNeedsList(w.result.Board.St, ps.State) {
		old := *w.result
		board := *old.Board
		board.Problems = view.ProblemsOf(n)
		board.Status = n.Status
		board.Reasons = n.Reasons
		board.Needs = n.Count
		old.Board = &board
		s.workspace = &workspaceSnapshot{key: key, state: w.state, packs: w.packs, result: &old, boardAt: w.boardAt}
	}
	return c
}

// staleSinceLocked reports whether c, saved for inputs checked as expected (inventoryKey),
// was not kept or the inputs changed before the save computed its key. Then c has the new
// inputs' key with the old inputs' findings: only a refresh replaces them.
func (s *API) staleSinceLocked(c *needsSnapshot, expected string) bool {
	if c == nil {
		return true
	}
	if s.inventoryKey() != expected {
		c.eager = false
	}
	return !c.eager
}

// needsWorkLocked reports whether background work will replace the shown findings: a
// refresh of the list's problems, a content analysis, or one about to start by itself
// (analyzeTimer, 16 §8.9). Only then is `updating` true (16 §8.7): a cache-only read, a
// stale or a never-run analysis alone is not work.
func (s *API) needsWorkLocked() bool {
	return s.needsRefreshing || s.busy["analyze"] || s.analyzeTimer != nil
}

// problemsNowLocked is the summary of n with `updating` as of now.
func (s *API) problemsNowLocked(n *view.Needs) *view.ListProblems {
	p := view.ProblemsOf(n)
	p.Updating = s.needsWorkLocked()
	return p
}

// ListProblems supplies editor cards and per-mod counts without a second calculation.
func (s *API) ListProblems() *view.ListProblems {
	return view.ProblemsOf(s.Needs())
}
func (s *API) editProblemsLocked() *view.ListProblems {
	defer perftrace.Span("Edit-problems")()
	scope, index, list := s.needsListLocked()
	previous := s.needsCache[scope]
	if previous != nil && previous.index == index {
		if previous.list == list {
			return s.problemsNowLocked(s.needsLocked())
		}
		base := previous.base
		if base == nil {
			base = previous.ps
		}
		end := perftrace.Span("Edit-problems-incremental")
		ps, err := s.a.IncrementalProblems(base)
		end()
		if err == nil {
			end = perftrace.Span("Edit-problems-build")
			n := view.BuildNeeds(s.a, ps.State, ps)
			end()
			end = perftrace.Span("Edit-problems-keep")
			c := s.saveNeedsLocked(ps, n, false)
			end()
			if c != nil {
				c.base = base
				s.refreshNeedsLocked(c)
			}
			return s.problemsNowLocked(n)
		}
	}
	end := perftrace.Span("Edit-problems-full")
	n := s.needsLocked()
	end()
	if c := s.needsCache[scope]; c != nil {
		s.refreshNeedsLocked(c)
	}
	return s.problemsNowLocked(n)
}

// refreshNeedsLocked coalesces work on an independent session. Publication compares the
// input key again, so a slow log/analysis cannot overwrite a newer edit or environment.
func (s *API) refreshNeedsLocked(c *needsSnapshot) {
	if c == nil || s.needsClosed || s.needsRefreshing || s.tasks == nil {
		return
	}
	_, diskKey := s.cachedNeedsLocked()
	if c.eager && diskKey == c.key {
		return
	}
	expected := s.inventoryKey()
	r, err := s.readInventorySession()
	if err != nil {
		return
	}
	s.needsRefreshing = true
	s.needsJobs.Add(1)
	s.needsActive.Add(1)
	go func() {
		defer s.needsJobs.Done()
		defer s.needsActive.Add(-1)
		defer r.Close()
		r.LazyLog, r.LogCacheOnly = false, false
		s.mu.Lock()
		if s.refsComingLocked() {
			// a log that needs the index comes later (refsBuilt), not the findings
			r.RefIndexWait = app.NoRefIndexWait
		}
		s.mu.Unlock()
		s.noteAnalysisAuto(r)
		ps, err := r.Problems(false, nil)
		var n *view.Needs
		if err == nil && ps != nil && ps.State != nil {
			n = view.BuildNeeds(r, ps.State, ps)
		}
		s.mu.Lock()
		s.needsRefreshing = false
		if s.needsClosed {
			s.mu.Unlock()
			return
		}
		_, nowKey := s.cachedNeedsLocked()
		if s.inventoryKey() != expected || nowKey != diskKey {
			if current, _ := s.cachedNeedsLocked(); current != nil {
				s.refreshNeedsLocked(current)
			}
			s.mu.Unlock()
			return
		}
		var event *view.ListProblems
		if n != nil {
			if s.needsSaving != nil {
				s.needsSaving()
			}
			if s.staleSinceLocked(s.saveFreshNeedsLocked(ps, n, true), expected) {
				current, _ := s.cachedNeedsLocked()
				s.refreshNeedsLocked(current)
				s.mu.Unlock()
				return
			}
			s.autoAnalyzeLocked(n, true)
			s.readPendingLogLocked() // the index may have come while this read
			event = s.problemsNowLocked(n)
		} else {
			copy := *c.n
			copy.Updating = false
			copy.Error = fmt.Sprint(err)
			s.needsSequence++
			copy.Sequence = s.needsSequence
			c.n = &copy
			c.key = nowKey
			c.eager = true
			event = view.ProblemsOf(&copy)
		}
		s.mu.Unlock()
		s.send("list-problems", event)
	}()
}

// refsBuilt reads the findings again once the log's reference index is built after a check,
// if a log was left out of them for it (app.RefBuilds).
func (s *API) refsBuilt() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.readPendingLogLocked()
}

// refsComingLocked reports whether the log's reference index is built next without this
// window's reads: by the build after a check, or after the check that runs or is about to.
func (s *API) refsComingLocked() bool {
	return s.a.Refs.Busy() || s.busy["analyze"] || s.analyzeTimer != nil
}

// readPendingLogLocked refreshes the shown findings when they lack a log not read yet. While
// its index is coming it does nothing: the end of that does it.
func (s *API) readPendingLogLocked() {
	if s.refsComingLocked() {
		return
	}
	if c, _ := s.cachedNeedsLocked(); c != nil && c.n.LogPending && c.eager {
		c.eager = false
		s.refreshNeedsLocked(c)
	}
}

// autoAnalyzeLocked keeps the shown findings current, the automatic part of 16 §8.9 (as
// far as the analysis.auto setting allows):
// wherever a list's findings are read (Can it run, the editor's problems, Launch) and its
// files' check is stale or never ran, a check follows by itself. Edits settle first: each
// call puts the start analyzeSettle later (analyzeSoonLocked), so a run of edits ends in
// one check of the final list. Entering a page (settle false) starts it at once. s.mu is
// held; n is what was just read (nil: analyzeSettled reads the state itself).
func (s *API) autoAnalyzeLocked(n *view.Needs, settle bool) bool {
	if s.needsClosed || s.guideShown.Load() || n != nil && (n.Error != "" || !(n.Stale || n.Never)) {
		return false
	}
	// analysis.auto (16 §2.14): "save" leaves edits to the save (runListAction) and the
	// pages that show findings (needsAsked); "off" leaves every check to the button
	switch s.analysisAuto() {
	case "off":
		return false
	case "save":
		if settle && !s.needsAsked {
			return false
		}
	}
	d := time.Duration(0)
	if settle {
		d = s.analyzeSettle
		if d == 0 {
			d = analyzeSettle
		}
	}
	s.analyzeSoonLocked(d)
	return true
}

// noteAnalysisAuto reads analysis.auto (16 §2.14) through a; never with s.mu held.
func (s *API) noteAnalysisAuto(a *app.App) {
	v := cmds.Setting(a, "analysis.auto")
	s.autoMode.Store(&v)
}

// analysisAuto is analysis.auto as last read (edit before any read).
func (s *API) analysisAuto() string {
	if v := s.autoMode.Load(); v != nil {
		return *v
	}
	return "edit"
}

// analyzeSettle: how long after the last edit the automatic check starts.
const analyzeSettle = 2 * time.Second

// analyzeSoonLocked (re)arms the one pending automatic check d from now; s.mu is held.
func (s *API) analyzeSoonLocked(d time.Duration) {
	if s.analyzeTimer != nil {
		s.analyzeTimer.Stop()
	}
	s.analyzeTimer = time.AfterFunc(d, s.analyzeSettled) // not scheduled: an edit settle (16 §8.9), once per edit run
}

// analyzeSettled starts the automatic check if the open list still needs one. The newest
// state wins: a check already running is left to end (it writes its result only at the
// end) and one more follows it for the list as it is then (analyzeAfter). The same inputs
// (scope and app.AnalysisKey) start by themselves once a session: a check that failed or
// left them stale waits for check again, so nothing loops.
func (s *API) analyzeSettled() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.analyzeTimer = nil
	if s.needsClosed {
		return
	}
	if s.busy["analyze"] {
		s.analyzeAfter = true
		return
	}
	started := false
	defer func() {
		// not needed after all: the findings shown as updating are the current ones
		if !started && !s.needsWorkLocked() {
			if c, _ := s.cachedNeedsLocked(); c != nil {
				ev := s.problemsNowLocked(c.n)
				go s.send("list-problems", ev)
			}
			s.readPendingLogLocked()
		}
	}()
	st, err := s.a.LoadoutSnapshot()
	if err != nil || st == nil {
		return
	}
	if as, err := s.a.Analysis(st); err != nil || as.Run != nil && as.Fresh {
		return
	}
	key := s.needsScopeLocked() + "|" + s.a.AnalysisKey(st, "")
	if s.autoAnalyzed[key] || key == s.analyzedKey {
		return
	}
	if !s.startAnalyzeOf("", true) {
		return
	}
	started = true
	if s.autoAnalyzed == nil {
		s.autoAnalyzed = map[string]bool{}
	}
	s.autoAnalyzed[key] = true
}
