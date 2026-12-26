package app

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/ToumanLin/RimArcho/internal/finding"
	"github.com/ToumanLin/RimArcho/internal/modsec"
	"github.com/ToumanLin/RimArcho/internal/source"
	"github.com/ToumanLin/RimArcho/internal/store"
)

// The Mod security scan (05 §5.7): what each Mod's code and files can do, read before the
// game starts. Reports are cached by content, one per DLL (SHA-256) and per Mod folder
// content (the snapshot hash), in <data>/cache/security/reports.db. Interface processes only
// read the cache; the scan runs in the scan and check children and in `archo security`.

// SecurityLayer is the findings layer of security.* findings.
const SecurityLayer = "security"

// The security codes (05 §4.3 "Security layer"): "security." and a modsec rule
// (TestSecurityCodesAreRules).
const (
	CodeSecurityKnownBad    = "security.known-bad"
	CodeSecurityDownloadRun = "security.download-run"
	CodeSecurityDataTheft   = "security.data-theft"
	CodeSecurityExfil       = "security.exfil"
	CodeSecurityInjection   = "security.injection"
	CodeSecurityPersistence = "security.persistence"
	CodeSecurityFakeLetter  = "security.fake-letter"
	CodeSecurityPrograms    = "security.program-files"
	CodeSecurityCopy        = "security.modified-copy"
	CodeSecurityChain       = "security.blockchain"
	CodeSecurityMemoryRun   = "security.memory-run"
	CodeSecurityNetwork     = "security.network" // info: worth knowing, never counted
)

// SecurityCodes are the codes above, in the order of 05 §4.3.
var SecurityCodes = []string{CodeSecurityKnownBad, CodeSecurityDownloadRun, CodeSecurityDataTheft, CodeSecurityExfil,
	CodeSecurityInjection, CodeSecurityPersistence, CodeSecurityFakeLetter, CodeSecurityPrograms, CodeSecurityCopy,
	CodeSecurityChain, CodeSecurityMemoryRun, CodeSecurityNetwork}

const (
	secCacheUnused = 90 * 24 * time.Hour // reports nothing used; kept long: an update compares with the previous version's
	secCacheTouch  = 7 * 24 * time.Hour
)

// secCache keeps the reports in one cacheDB. Earlier versions kept a JSON file per report in
// dll/, mod/ and part/: a scan moves those it reads into the database, and they age out a few
// at a time (prune).
type secCache struct {
	dir    string
	db     *cacheDB
	old    map[string]bool // the kinds with a folder of earlier versions
	mu     sync.Mutex
	closed atomic.Bool           // its scan was left behind (secScan.wait): nothing more is written
	put    bool                  // something was written: the stamp moves
	levels map[string]secIndexed // Mod reports written, for the level index
}

// secIndexed is what the level index keeps of one Mod report: its level, and how its code
// uses the network (the worth-knowing item, 05 §5.7), so a check reads no report for either.
type secIndexed struct {
	Level modsec.Level  `json:"l"`
	Net   modsec.NetUse `json:"n,omitempty"`
}

func indexOf(r *modsec.Report) secIndexed { return secIndexed{r.Level, r.Net} }

const secReportsDB = "reports.db"

var secKinds = []string{"dll", "mod", "part"}

// securityCache opens the report cache, to store reports too with write (a scan); shut ends
// its use.
func (a *App) securityCache(write bool) *secCache {
	if a.Home == "" {
		return nil
	}
	dir := a.cacheDir("security")
	c := &secCache{dir: dir, old: map[string]bool{},
		db: &cacheDB{path: filepath.Join(dir, secReportsDB), write: write, touch: secCacheTouch}}
	for _, k := range secKinds {
		if _, err := os.Stat(filepath.Join(dir, k)); err == nil {
			c.old[k] = true
		}
	}
	return c
}

// entry names a report in the database: its kind, content and the reports version.
func (c *secCache) entry(kind, key string) string {
	return fmt.Sprintf("%s/%s-v%d", kind, key, modsec.Version)
}

// path is where an earlier version kept the report.
func (c *secCache) path(kind, key string) string {
	return filepath.Join(c.dir, kind, fmt.Sprintf("%s-v%d.json", key, modsec.Version))
}

// shut closes the database; reads find nothing after it.
func (c *secCache) shut() {
	if c != nil {
		c.db.close()
	}
}

// secReads and secCompares count reports read and DLL pairs compared, for the
// regression bound on a check (TestSecurityFindingsBounded, 05 §5.7).
var secReads, secCompares atomic.Int64

func (c *secCache) read(kind, key string, v any) bool {
	cacheHook(kind)
	secReads.Add(1)
	if z, ok := c.db.get(c.entry(kind, key)); ok {
		b, err := dllDec().DecodeAll(z, nil)
		return err == nil && json.Unmarshal(b, v) == nil
	}
	if !c.old[kind] {
		return false
	}
	p := c.path(kind, key)
	b, err := os.ReadFile(p)
	if err != nil || json.Unmarshal(b, v) != nil {
		return false
	}
	if c.db.write {
		if !c.closed.Load() {
			c.db.put(c.entry(kind, key), dllEnc().EncodeAll(b, nil))
		}
		return true
	}
	if fi, err := os.Stat(p); err == nil && time.Since(fi.ModTime()) > secCacheTouch {
		now := time.Now()
		os.Chtimes(p, now, now)
	}
	return true
}

// close ends all writes: the process goes on, or ends, without the scan.
func (c *secCache) close() {
	if c != nil {
		c.closed.Store(true)
	}
}

// keys are the keys of the stored reports of one kind ("mod", "part"), from one listing.
func (c *secCache) keys(kind string) map[string]bool {
	out := map[string]bool{}
	if c.old[kind] {
		ents, _ := os.ReadDir(filepath.Join(c.dir, kind))
		for _, e := range ents {
			if k, ok := strings.CutSuffix(e.Name(), fmt.Sprintf("-v%d.json", modsec.Version)); ok {
				out[k] = true
			}
		}
	}
	c.db.each(kind+"/", func(k string, dropped bool) {
		if k, ok := strings.CutSuffix(k, fmt.Sprintf("-v%d", modsec.Version)); ok && dropped {
			delete(out, k)
		} else if ok {
			out[k] = true
		}
	})
	return out
}

func (c *secCache) write(kind, key string, v any) {
	if c.closed.Load() {
		return
	}
	c.mu.Lock()
	c.put = c.put || kind != "part" // a Part changes nothing the interface shows
	c.mu.Unlock()
	if b, err := json.Marshal(v); err == nil {
		c.db.put(c.entry(kind, key), dllEnc().EncodeAll(b, nil))
	}
}

// drop forgets a report, also one an earlier version kept as a file.
func (c *secCache) drop(kind, key string) {
	if !c.closed.Load() {
		c.db.drop(c.entry(kind, key), c.old[kind])
	}
}

func (c *secCache) DLL(sha string) (*modsec.DLL, bool) {
	var d modsec.DLL
	if !c.read("dll", sha, &d) {
		return nil, false
	}
	return &d, true
}

func (c *secCache) PutDLL(d *modsec.DLL) { c.write("dll", d.SHA256, d) }

func (c *secCache) Mod(key string) (*modsec.Report, bool) {
	var r modsec.Report
	if !c.read("mod", key, &r) {
		return nil, false
	}
	return &r, true
}

func (c *secCache) PutMod(key string, r *modsec.Report) {
	c.write("mod", key, r)
	c.indexed(key, indexOf(r))
}

func (c *secCache) Part(key string) (*modsec.Part, bool) {
	var p modsec.Part
	if !c.read("part", key, &p) {
		return nil, false
	}
	return &p, true
}

func (c *secCache) PutPart(key string, p *modsec.Part) { c.write("part", key, p) }

func (c *secCache) DropPart(key string) { c.drop("part", key) }

// indexed adds key to the level index at the next stamp.
func (c *secCache) indexed(key string, lv secIndexed) {
	c.mu.Lock()
	if c.levels == nil {
		c.levels = map[string]secIndexed{}
	}
	c.levels[key], c.put = lv, true
	c.mu.Unlock()
}

// The level index (`levels-v<Version>.json`) is every Mod report's level and network use by key, in one
// file: a check reads full reports only for Mods at medium or high (05 §5.7). A key it
// lacks (a scan stopped before its stamp, or another process's write lost) is read from
// its report.
func (c *secCache) levelsPath() string {
	return filepath.Join(c.dir, fmt.Sprintf("levels-v%d.json", modsec.Version))
}

func (c *secCache) readLevels() map[string]secIndexed {
	secReads.Add(1)
	l := map[string]secIndexed{}
	if b, err := os.ReadFile(c.levelsPath()); err == nil {
		json.Unmarshal(b, &l)
	}
	return l
}

// updateLevels merges set into the index and drops gone.
func (c *secCache) updateLevels(set map[string]secIndexed, gone []string) {
	if len(set) == 0 && len(gone) == 0 || c.closed.Load() {
		return
	}
	l := c.readLevels()
	for k, v := range set {
		l[k] = v
	}
	for _, k := range gone {
		delete(l, k)
	}
	b, err := json.Marshal(l)
	if err != nil || os.MkdirAll(c.dir, 0o755) != nil {
		return
	}
	tmp, err := os.CreateTemp(c.dir, "levels-*.tmp")
	if err != nil {
		return
	}
	_, err = tmp.Write(b)
	if cerr := tmp.Close(); err == nil {
		err = cerr
	}
	if err == nil {
		err = os.Rename(tmp.Name(), c.levelsPath())
	}
	if err != nil {
		os.Remove(tmp.Name())
	}
}

// stamp marks that reports were written, so interface processes read them again.
func (c *secCache) stamp() {
	if c == nil {
		return
	}
	c.mu.Lock()
	set, put := c.levels, c.put
	c.levels, c.put = nil, false
	c.mu.Unlock()
	if !put {
		return
	}
	cacheHook("stamp")
	if c.closed.Load() {
		return
	}
	c.updateLevels(set, nil)
	os.MkdirAll(c.dir, 0o755)
	os.WriteFile(filepath.Join(c.dir, "stamp"), []byte(time.Now().UTC().Format(time.RFC3339Nano)), 0o644)
}

// prune removes reports nothing used for secCacheUnused, and of the files of earlier versions
// at most oldFilesAtOnce: those not used that long, and temporary files over an hour old.
func (c *secCache) prune() {
	if c == nil || c.closed.Load() {
		return
	}
	var gone []string
	defer func() { c.updateLevels(nil, gone) }()
	tmps, _ := filepath.Glob(filepath.Join(c.dir, "levels-*.tmp")) // a process that ended while writing
	for _, p := range tmps {
		if fi, err := os.Stat(p); err == nil && time.Since(fi.ModTime()) > time.Hour {
			os.Remove(p)
		}
	}
	version := fmt.Sprintf("-v%d", modsec.Version)
	for _, k := range c.db.prune(secCacheUnused) {
		if k, ok := strings.CutPrefix(k, "mod/"); ok {
			gone = append(gone, strings.TrimSuffix(k, version))
		}
	}
	removed := 0
	for _, kind := range secKinds {
		if !c.old[kind] {
			continue
		}
		ents, _ := os.ReadDir(filepath.Join(c.dir, kind))
		for _, e := range ents {
			p := filepath.Join(c.dir, kind, e.Name())
			fi, err := e.Info()
			if err != nil {
				continue
			}
			if c.closed.Load() || removed == oldFilesAtOnce {
				return
			}
			age := time.Since(fi.ModTime())
			if age > secCacheUnused || strings.HasSuffix(e.Name(), ".tmp") && age > time.Hour {
				if k, ok := strings.CutSuffix(e.Name(), version+".json"); os.Remove(p) == nil && ok && kind == "mod" {
					if _, moved := c.db.get(c.entry(kind, k)); !moved {
						gone = append(gone, k)
					}
				}
				removed++
			}
		}
		os.Remove(filepath.Join(c.dir, kind)) // once empty
	}
}

// securityKey names a Mod's content for the report cache: its snapshot.
func securityKey(m *store.Mod) string {
	if len(m.SnapHash) == 0 {
		return ""
	}
	return hex.EncodeToString(m.SnapHash)
}

// SecurityStamp changes whenever a scan writes reports (part of the problem cache key), and
// whenever a known-bad list changes.
func (a *App) SecurityStamp() string {
	if a.Home == "" {
		return ""
	}
	return a.securityScanStamp() + a.knownBadStamp()
}

// securityScanStamp changes whenever a scan writes reports.
func (a *App) securityScanStamp() string {
	fi, err := os.Stat(filepath.Join(a.cacheDir("security"), "stamp"))
	if err != nil {
		return ""
	}
	return fi.ModTime().String()
}

// secMemo keeps reports read from the cache in this process, by key, until the stamp moves,
// and the installed DLLs that copy detection compares against.
type secMemo struct {
	stamp  string
	r      map[string]*modsec.Report
	levels map[string]secIndexed // the level index, read on first need
	copies *copyIndex            // built on first need (copyFinding)
}

// secReports reads reports for one pass: the stamp is read once, not per Mod (a check of
// 450 Mods against 1,300 installed once stat'ed the stamp per pair, 05 §5.7).
type secReports struct {
	a *App
	c *secCache
	m *secMemo
}

// The caller ends the pass with close.
func (a *App) securityReports() *secReports {
	c := a.securityCache(false)
	if c == nil {
		return &secReports{a: a}
	}
	st := a.securityScanStamp()
	a.secMu.Lock()
	defer a.secMu.Unlock()
	if a.secMemo == nil || a.secMemo.stamp != st {
		a.secMemo = &secMemo{stamp: st, r: map[string]*modsec.Report{}}
	}
	return &secReports{a: a, c: c, m: a.secMemo}
}

// close ends the pass. What it read stays in the process's memo.
func (s *secReports) close() { s.c.shut() }

// of is the report under key (a Mod's or a previous snapshot's content hash), or nil. Its
// DLLs are read only when asked for (dlls): a check of 450 Mods reads 450 files, not 1,500.
func (s *secReports) of(key string) *modsec.Report {
	if key == "" || s.c == nil {
		return nil
	}
	s.a.secMu.Lock()
	defer s.a.secMu.Unlock()
	if r, ok := s.m.r[key]; ok {
		return r
	}
	r, _ := modsec.CachedHead(key, s.c)
	s.m.r[key] = r
	return r
}

// level is what the level index holds for key (false when the index lacks it).
func (s *secReports) level(key string) (secIndexed, bool) {
	if key == "" || s.c == nil {
		return secIndexed{}, false
	}
	s.a.secMu.Lock()
	defer s.a.secMu.Unlock()
	if s.m.levels == nil {
		s.m.levels = s.c.readLevels()
	}
	lv, ok := s.m.levels[key]
	return lv, ok
}

// dlls is r with its DLLs read (false when one is gone).
func (s *secReports) dlls(r *modsec.Report) bool {
	if r == nil || s.c == nil {
		return false
	}
	s.a.secMu.Lock()
	defer s.a.secMu.Unlock()
	return r.Attach(s.c)
}

// SecurityReport is m's stored report (nil when m has not been scanned in its current
// content). It never reads the Mod's files.
func (a *App) SecurityReport(m *store.Mod) *modsec.Report {
	rs := a.securityReports()
	defer rs.close()
	return rs.of(securityKey(m))
}

// SecurityScan reads the Mods in mods that have no report for their current content (all of
// them with rescan), until deadline (zero: no limit). It returns how many it read and how
// many are left. It runs in children and the CLI, never in an interface process (05 §5.7).
func (a *App) SecurityScan(ix *Index, mods []*store.Mod, rescan bool, deadline time.Time) (scanned, left int) {
	r := a.startSecurityScan(context.Background(), ix, mods, secScanOptions{workers: securityWorkers, rescan: rescan, verify: true})
	return r.wait(context.Background(), untilDeadline(deadline))
}

// noLimit: wait until the scan is done.
const noLimit time.Duration = -1

func untilDeadline(t time.Time) time.Duration {
	if t.IsZero() {
		return noLimit
	}
	return max(0, time.Until(t))
}

// securityWorkers read Mods at once: reading is mostly waiting for the disk (a first check
// after an update on a cold disk read 425 Mods in 2 min 55 s one at a time).
var securityWorkers = 4

// checkSecurityNarrow is how many of a check's security workers read beside its analysis,
// its DLL phase included. On a cold disk the Harmony layer's first open of a DLL waits for
// the antivirus: one worker opening DLLs ahead of it left Harmony as fast as before the
// scan moved (8.9 against 12.8 s median), while stopping the worker for the DLL phase made
// whole checks 5 s slower (44.1 against 39.5 s; #34, a 480-Mod list on a laptop, 14 cold
// runs each, 2026-12-11).
const checkSecurityNarrow = 1

// secStopGrace is how much of a scan's limit is kept for its end: at the limit less this (a
// tenth of a limit under 10 s) its Mods stop, and save what they read; at the limit the
// caller goes on without it.
const secStopGrace = time.Second

type secScanOptions struct {
	workers int
	// narrow, when above 0 and below workers, is how many read until wide closes: a check
	// reads beside its analysis with few and with all once the analysis ends.
	narrow int
	wide   <-chan struct{}
	rescan bool // read again even when a report is stored
	verify bool // after the reads, read every stored report with its DLLs: a Mod whose report or DLL report is gone or broken is read again
	prune  bool // at the end, when every Mod is read, remove reports nothing uses
	// progress, when set, hears how many of the Mods to read are read (done of total, the
	// failed ones counted): the total grows when the stored reports' pass finds one to read
	// again. Never called for a scan with nothing to read.
	progress func(done, total int)
}

// secScan is one security scan under way on its own goroutines. They share only this and the
// cache with the caller, never the store or the index, so
// the caller can go on, or the process end, without them.
type secScan struct {
	c      *secCache
	cancel context.CancelFunc
	done   chan struct{}

	mu                  sync.Mutex
	scanned, left, read int // read: Mods done, failed ones included
}

// tell passes how far the scan is to o.progress.
func (s *secScan) tell(o secScanOptions) {
	if o.progress == nil {
		return
	}
	s.mu.Lock()
	done, total := s.read, s.read+s.left
	s.mu.Unlock()
	if total > 0 {
		o.progress(done, total)
	}
}

// secJob is one Mod to scan.
type secJob struct{ dir, key string }

// startSecurityScan starts scanning the live Mods in mods; wait ends it.
func (a *App) startSecurityScan(ctx context.Context, ix *Index, mods []*store.Mod, o secScanOptions) *secScan {
	s := &secScan{c: a.securityCache(true), done: make(chan struct{})}
	ctx, s.cancel = context.WithCancel(ctx)
	if s.c == nil {
		close(s.done)
		return s
	}
	var jobs []secJob
	var other []string // not live: their reports are kept
	for _, m := range mods {
		switch key := securityKey(m); {
		case key == "":
		case m.Status == "live":
			jobs = append(jobs, secJob{ix.ModDir(m), key})
		default:
			other = append(other, key)
		}
	}
	s.left = len(jobs)
	go func() {
		defer close(s.done)
		defer s.c.shut()
		s.run(ctx, jobs, other, o)
	}()
	return s
}

// wait returns when the scan is done, and at the latest after limit (noLimit: none) or when
// ctx ends: it stops the scan and then goes on without what a stuck disk still holds
// (05 §5.7). What was left behind writes nothing more.
func (s *secScan) wait(ctx context.Context, limit time.Duration) (scanned, left int) {
	defer s.cancel()
	if limit < 0 {
		select {
		case <-s.done:
		case <-ctx.Done():
		}
	} else {
		// Charge scheduling delays against the same budget. A cancelled
		// check never starts a second, uncancellable wait for a stuck disk.
		end := time.Now().Add(limit)
		grace := min(secStopGrace, limit/10)
		if !s.doneIn(ctx, limit-grace) {
			s.cancel()
			if remaining := time.Until(end); remaining > 0 && ctx.Err() == nil {
				s.doneIn(ctx, remaining)
			}
		}
	}
	s.c.close()
	select {
	case <-s.done:
	default:
		go s.c.shut() // left behind: not waited for, a stuck disk may hold it too
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.scanned, s.left
}

func (s *secScan) doneIn(ctx context.Context, d time.Duration) bool {
	t := time.NewTimer(d) // not scheduled: the limit of one wait (05 §5.7)
	defer t.Stop()
	select {
	case <-s.done:
		return true
	case <-t.C:
	case <-ctx.Done():
	}
	return false
}

// run first reads the Mods with no report (one listing of the cache tells which), then goes
// over the stored reports: a slow pass over those never keeps a new Mod from being read.
func (s *secScan) run(ctx context.Context, jobs []secJob, other []string, o secScanOptions) {
	c := s.c
	index := c.readLevels()
	stored, parts := c.keys("mod"), c.keys("part")
	var todo, later, check []secJob
	for _, j := range jobs {
		switch _, in := index[j.key]; {
		case !o.rescan && stored[j.key]:
			if o.verify || !in { // not in the index: a report from before it, or a lost write
				check = append(check, j)
			}
		case parts[j.key]: // cut short before: after the others, so it never keeps them waiting
			later = append(later, j)
		default:
			todo = append(todo, j)
		}
	}
	todo = append(todo, later...)
	s.mu.Lock()
	s.left = len(todo)
	s.mu.Unlock()
	s.tell(o)
	s.scan(ctx, todo, o)
	c.stamp()

	again := s.verify(ctx, check, index)
	if len(again) > 0 {
		s.mu.Lock()
		s.left += len(again)
		s.mu.Unlock()
		s.tell(o)
	}
	s.scan(ctx, again, o)
	c.stamp()

	if !o.prune {
		return
	}
	for _, k := range other {
		if ctx.Err() != nil {
			return
		}
		modsec.Cached(k, c) // mark as used
	}
	s.mu.Lock()
	all := s.left == 0
	s.mu.Unlock()
	if all && ctx.Err() == nil {
		c.prune()
	}
}

// scan reads jobs, o.workers at a time, until ctx ends.
func (s *secScan) scan(ctx context.Context, jobs []secJob, o secScanOptions) {
	var next atomic.Int64
	var wg sync.WaitGroup
	for w := 0; w < min(o.workers, len(jobs)); w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if o.narrow > 0 && w >= o.narrow && o.wide != nil {
				select {
				case <-o.wide:
				case <-ctx.Done():
					return
				}
			}
			for ctx.Err() == nil {
				i := int(next.Add(1)) - 1
				if i >= len(jobs) {
					return
				}
				j := jobs[i]
				if o.rescan {
					s.c.drop("mod", j.key)
					s.c.DropPart(j.key)
				}
				if h := securityScanHook.Load(); h != nil {
					(*h)()
				}
				_, err := modsec.ScanMod(ctx, j.dir, j.key, s.c)
				if err != nil && ctx.Err() != nil {
					return // cut short: still to read
				}
				s.mu.Lock()
				s.left--
				s.read++
				if err == nil {
					s.scanned++
				}
				s.mu.Unlock()
				s.tell(o)
			}
		}()
	}
	wg.Wait()
}

// secVerifiers read stored reports at once in verify: small files, mostly waiting for the
// disk (one at a time, 5,570 reports and their DLLs took 2.2–2.9 s, 2026-12-09).
const secVerifiers = 8

// verify reads the stored reports of check with their DLLs, secVerifiers at a time: a Mod
// whose report or DLL report is gone is returned to be read again (in check's order), and
// a report the level index lacks or has another level for is indexed.
func (s *secScan) verify(ctx context.Context, check []secJob, index map[string]secIndexed) []secJob {
	gone := make([]bool, len(check))
	var next atomic.Int64
	var wg sync.WaitGroup
	for range min(secVerifiers, len(check)) {
		wg.Go(func() {
			for i := int(next.Add(1)) - 1; i < len(check) && ctx.Err() == nil; i = int(next.Add(1)) - 1 {
				j := check[i]
				r, ok := modsec.Cached(j.key, s.c) // with its DLLs: a pruned DLL report is read again
				if !ok {
					gone[i] = true
				} else if lv, in := index[j.key]; !in || lv != indexOf(r) {
					s.c.indexed(j.key, indexOf(r))
				}
			}
		})
	}
	wg.Wait()
	var again []secJob
	for i, j := range check {
		if gone[i] {
			again = append(again, j)
		}
	}
	return again
}

// SecurityScanBudget is how long a scan spends reading Mods for the security scan.
var SecurityScanBudget = 60 * time.Second

// SecurityScanLibrary scans every installed Mod without a report, within budget (0: no
// limit): what a scan does after it finds new or updated Mods (05 §5.7 "When it runs").
func (a *App) SecurityScanLibrary(budget time.Duration) (scanned, left int, err error) {
	return a.SecurityScanLibraryProgress(budget, nil)
}

// SecurityScanLibraryProgress is SecurityScanLibrary telling progress how many of the Mods
// to read are read (not called when there is none).
func (a *App) SecurityScanLibraryProgress(budget time.Duration, progress func(done, total int)) (scanned, left int, err error) {
	ix, err := a.Index()
	if err != nil {
		return 0, 0, err
	}
	if budget <= 0 {
		budget = noLimit
	}
	r := a.startSecurityScan(context.Background(), ix, a.listModsFirst(ix), secScanOptions{workers: securityWorkers, verify: true, prune: true, progress: progress})
	scanned, left = r.wait(context.Background(), budget)
	return scanned, left, nil
}

// listModsFirst is ix.Mods with the open list's enabled Mods first, in load order: within
// its budget a library read clears what the next check would otherwise wait for (#34:
// after a new reports version a 480-Mod list among 1,400 Mods waited 9 s on several checks
// in a row). ix.Mods as they are when the list cannot be read.
func (a *App) listModsFirst(ix *Index) []*store.Mod {
	st, err := a.Loadout()
	if err != nil || st == nil {
		return ix.Mods
	}
	out := make([]*store.Mod, 0, len(ix.Mods))
	first := map[string]bool{}
	for _, e := range st.List {
		if m := ix.ByID[e.Instance]; m != nil && !first[m.ID] {
			first[m.ID] = true
			out = append(out, m)
		}
	}
	for _, m := range ix.Mods {
		if !first[m.ID] {
			out = append(out, m)
		}
	}
	return out
}

// SecurityCoverage counts the list's Mods and how many of them have a stored scan report
// (05 §5.7): what "Nothing found" on Can it run rests on. It reads only the report index.
func (a *App) SecurityCoverage(st *LoadoutState) (read, mods int) {
	if a.Home == "" || st == nil {
		return 0, 0
	}
	rs := a.securityReports()
	defer rs.close()
	for _, e := range st.List {
		m := st.Ix.ByID[e.Instance]
		if m == nil || m.Kind == source.Official {
			continue
		}
		mods++
		if _, ok := rs.level(securityKey(m)); ok {
			read++
		}
	}
	return read, mods
}

// SecurityFindings are the security.* findings of the list's enabled Mods from their stored
// reports (05 §4.3, §5.7): one per Mod and rule at medium or high, the known-bad list, and
// modified copies. Mods not scanned yet have none.
func (a *App) SecurityFindings(st *LoadoutState) []*finding.Finding {
	if a.Home == "" {
		return nil
	}
	bad := a.knownBad()
	rs := a.securityReports()
	defer rs.close()
	var out []*finding.Finding
	for _, e := range st.List {
		m := st.Ix.ByID[e.Instance]
		if m == nil {
			continue
		}
		key := securityKey(m)
		// The index says most Mods meet no rule: their reports are not read, unless the
		// known-bad list names files.
		if lv, ok := rs.level(key); ok && !lv.Level.AtLeast(modsec.Medium) && len(bad.bySHA) == 0 {
			if f := knownBadFinding(m, nil, bad); f != nil {
				out = append(out, f)
			} else if f := networkFinding(m, lv.Net); f != nil {
				out = append(out, f)
			}
			continue
		}
		r := rs.of(key)
		bf := knownBadFinding(m, r, bad)
		if bf != nil {
			out = append(out, bf)
		}
		// Most Mods meet no rule: nothing below (a database read, the copy comparison)
		// runs for them.
		if r == nil || !r.Level.AtLeast(modsec.Medium) {
			if r != nil && bf == nil {
				if f := networkFinding(m, r.Net); f != nil {
					out = append(out, f)
				}
			}
			continue
		}
		prev := a.previousReport(rs, m)
		for _, h := range r.Hits {
			if h.Level.AtLeast(modsec.Medium) {
				out = append(out, securityFinding(m, h, prev))
			}
		}
		if f := a.copyFinding(rs, st, m, r); f != nil {
			out = append(out, f)
		}
	}
	return out
}

// securityFinding turns one rule a Mod meets into its finding.
func securityFinding(m *store.Mod, h modsec.Hit, prev *modsec.Report) *finding.Finding {
	sev := finding.Warning
	if h.Level == modsec.High {
		sev = finding.Error
	}
	f := &finding.Finding{Code: "security." + h.Rule, Severity: sev, Layer: SecurityLayer, Confidence: finding.Possible,
		Key: h.Rule, Subjects: []string{finding.Inst(m.ID)}, Claim: finding.Inst(m.ID) + " " + h.Claim,
		Suggestions: []string{"archo security " + finding.Inst(m.ID), "archo disable " + finding.Inst(m.ID)}}
	for _, e := range h.Evidence {
		f.Evidence = append(f.Evidence, finding.Evidence{Source: finding.Inferred, Ref: finding.Inst(m.ID), Text: e})
	}
	if len(h.Files) > 0 {
		f.Evidence = append(f.Evidence, finding.Evidence{Source: finding.Declared, Ref: finding.Inst(m.ID), Text: "in " + strings.Join(firstFiles(h.Files, 4), ", ")})
	}
	if h.Hidden {
		f.Confidence = finding.Likely // hidden code behind it (05 §5.7)
	}
	if prev != nil && !hasRule(prev, h.Rule, h.Level) {
		f.Confidence = finding.Likely
		f.Evidence = append(f.Evidence, finding.Evidence{Source: finding.Inferred, Ref: finding.Inst(m.ID), Text: NewInUpdate})
	}
	return f
}

// networkFinding is the worth-knowing note of a Mod whose loaded code uses the network and
// meets no rule (05 §5.7): information, never counted, never a warning (nil when it does not).
func networkFinding(m *store.Mod, n modsec.NetUse) *finding.Finding {
	claim := " uses the network"
	switch n {
	case modsec.NetNone:
		return nil
	case modsec.NetAtStart:
		claim = " uses the network when the game starts"
	}
	return &finding.Finding{Code: CodeSecurityNetwork, Severity: finding.Info, Layer: SecurityLayer, Confidence: finding.Certain,
		Key: modsec.RuleNetwork + "/" + string(n), Subjects: []string{finding.Inst(m.ID)}, Claim: finding.Inst(m.ID) + claim,
		Suggestions: []string{"archo security " + finding.Inst(m.ID)},
		Evidence:    []finding.Evidence{{Source: finding.Inferred, Ref: finding.Inst(m.ID), Text: "read from its DLLs before the game runs them"}}}
}

// NewInUpdate is the evidence line of a capability the previous version of the Mod lacked
// (05 §5.7 "Context").
const NewInUpdate = "new in the latest update: the previous version could not do this"

func hasRule(r *modsec.Report, rule string, lv modsec.Level) bool {
	for _, h := range r.Hits {
		if h.Rule == rule && h.Level.AtLeast(lv) {
			return true
		}
	}
	return false
}

func firstFiles(l []string, n int) []string {
	if len(l) > n {
		return l[:n]
	}
	return l
}

// previousReport is the report of m's previous content, when that was scanned.
func (a *App) previousReport(rs *secReports, m *store.Mod) *modsec.Report {
	hash, err := a.Store.PreviousSnapshotHash(m.ID, m.SnapID)
	if err != nil || len(hash) == 0 || string(hash) == string(m.SnapHash) {
		return nil
	}
	return rs.of(hex.EncodeToString(hash))
}

// copyThreshold: a DLL sharing this share of its method names with another Mod's is a copy.
const copyThreshold = 0.8

// risky are the bits whose arrival in a copy matters. A copy is context, not a finding by
// itself: it shows only for a Mod that already meets a medium or high rule (05 §5.7).
const risky = modsec.Download | modsec.Upload | modsec.LoadBytes | modsec.LoadFile | modsec.Inject | modsec.Hook |
	modsec.Credentials | modsec.SBrowser | modsec.SDiscord | modsec.SSteam | modsec.STelegram | modsec.SWallet | modsec.SWebhook |
	modsec.STelegramBot | modsec.SDefender | modsec.SAutostart

// copyIndex is every live installed Mod's DLLs with a method summary, read once per stamp
// and index: copyFinding compares a flagged Mod's DLLs against it.
type copyIndex struct {
	ix   *Index
	dlls []copyDLL
}

type copyDLL struct {
	m   *store.Mod
	rel string
	d   *modsec.DLL
}

func (a *App) copies(rs *secReports, ix *Index) *copyIndex {
	a.secMu.Lock()
	ci := rs.m.copies
	a.secMu.Unlock()
	if ci != nil && ci.ix == ix {
		return ci
	}
	ci = &copyIndex{ix: ix}
	for _, o := range ix.Mods {
		if o.Status != "live" {
			continue
		}
		or := rs.of(securityKey(o))
		if or == nil || !rs.dlls(or) {
			continue
		}
		for j := range or.DLLs {
			if od := or.DLLOf(j); od != nil && len(od.MinHash) > 0 {
				ci.dlls = append(ci.dlls, copyDLL{m: o, rel: or.DLLs[j].Rel, d: od})
			}
		}
	}
	if rs.m != nil {
		a.secMu.Lock()
		rs.m.copies = ci
		a.secMu.Unlock()
	}
	return ci
}

// copyFinding: a DLL of m behind its medium or high rules, nearly identical to another
// installed Mod's DLL, with risky capabilities the other lacks (05 §5.7 "Modified copies");
// nil when there is none. Another DLL of m is not one: two Mods that ship builds of one
// library are not copies of each other (GitHub #90: an AI agent Mod's Roslyn).
func (a *App) copyFinding(rs *secReports, st *LoadoutState, m *store.Mod, r *modsec.Report) *finding.Finding {
	var ci *copyIndex
	if !rs.dlls(r) {
		return nil
	}
	behind := map[string]bool{}
	for _, h := range r.Hits {
		if h.Level.AtLeast(modsec.Medium) {
			for _, f := range h.Files {
				behind[f] = true
			}
		}
	}
	for i := range r.DLLs {
		d := r.DLLOf(i)
		if d == nil || d.Library != "" || len(d.MinHash) == 0 || !behind[r.DLLs[i].Rel] {
			continue
		}
		if ci == nil {
			ci = a.copies(rs, st.Ix)
		}
		for _, c := range ci.dlls {
			o, od := c.m, c.d
			secCompares.Add(1)
			if o.ID == m.ID || strings.EqualFold(o.PackageID, m.PackageID) || od.SHA256 == d.SHA256 || modsec.Similarity(d, od) < copyThreshold {
				continue
			}
			if extra := d.Bits &^ od.Bits & risky; extra != 0 {
				return &finding.Finding{Code: "security." + modsec.RuleCopy, Severity: finding.Warning, Layer: SecurityLayer, Confidence: finding.Possible,
					Key: modsec.RuleCopy, Subjects: []string{finding.Inst(m.ID), finding.Inst(o.ID)},
					Claim: fmt.Sprintf("%s is nearly a copy of %s, and can do more: %s", finding.Inst(m.ID), finding.Inst(o.ID), strings.Join(extra.Names(), ", ")),
					Evidence: []finding.Evidence{
						{Source: finding.Inferred, Ref: finding.Inst(m.ID), Text: fmt.Sprintf("%s shares %.0f%% of its method names with %s", r.DLLs[i].Rel, 100*modsec.Similarity(d, od), c.rel)},
						{Source: finding.Inferred, Ref: finding.Inst(m.ID), Text: "the copy can also: " + strings.Join(extra.Names(), ", ")}},
					Suggestions: []string{"archo security " + finding.Inst(m.ID), "archo security " + finding.Inst(o.ID)}}
			}
		}
	}
	return a.addedCopy(rs, ci, st, m, r)
}

// versionsOfOneItem: m and o declare one Workshop item, so they are versions of it, and an
// update may add a DLL: addedCopy does not pair them. A folder in Mods/ that RimArcho did not
// copy is paired all the same: copied by hand or from outside Steam, its PublishedFileId.txt
// proves nothing (1.1.11 V1: a Mods/ copy with a DLL added was never called a changed copy).
func versionsOfOneItem(m, o *store.Mod) bool {
	handMade := m.Kind == source.Local && m.Origin == ""
	return !handMade && m.DeclaredWorkshop != "" && o.DeclaredWorkshop == m.DeclaredWorkshop
}

// addedCopy: m is another installed Mod copied whole, with DLLs added that carry its medium or
// high rules (the re-uploads of 2026-12-06 kept the original's packageId, author and DLLs, and
// added one DLL). Most of m's other DLLs match the other Mod's, by SHA-256 or method names,
// and most of the other Mod's DLLs are in m; none of the DLLs behind the rules is. Libraries
// (libraries.json) do not count. nil when there is no such Mod.
func (a *App) addedCopy(rs *secReports, ci *copyIndex, st *LoadoutState, m *store.Mod, r *modsec.Report) *finding.Finding {
	added := map[string]bool{} // the DLLs behind m's medium and high rules
	for _, h := range r.Hits {
		if h.Level.AtLeast(modsec.Medium) {
			for _, f := range h.Files {
				added[f] = true
			}
		}
	}
	var own, flagged []int // m's DLLs: the rest, and those behind the rules
	for i := range r.DLLs {
		d := r.DLLOf(i)
		switch {
		case d == nil || d.Library != "":
		case added[r.DLLs[i].Rel]:
			flagged = append(flagged, i)
		case len(d.MinHash) > 0:
			own = append(own, i)
		}
	}
	if len(own) == 0 || len(flagged) == 0 {
		return nil
	}
	if ci == nil {
		ci = a.copies(rs, st.Ix)
	}
	same := func(x, y *modsec.DLL) bool {
		secCompares.Add(1)
		return x.SHA256 == y.SHA256 || modsec.Similarity(x, y) >= copyThreshold
	}
	byMod := map[string][]copyDLL{}
	var order []string
	for _, c := range ci.dlls {
		if c.m.ID == m.ID || c.d.Library != "" || versionsOfOneItem(m, c.m) {
			continue
		}
		if byMod[c.m.ID] == nil {
			order = append(order, c.m.ID)
		}
		byMod[c.m.ID] = append(byMod[c.m.ID], c)
	}
	var best *store.Mod
	var bestShared, bestExact int // the most DLLs in common; identical files first
	var bestRel string
	for _, id := range order {
		theirs := byMod[id]
		shared, exact, covered := 0, 0, map[int]bool{}
		rel := ""
		for _, i := range own {
			k := -1 // an identical file, else the first near copy
			for j, c := range theirs {
				if r.DLLOf(i).SHA256 == c.d.SHA256 {
					k = j
					exact++
					break
				}
			}
			for j := 0; k < 0 && j < len(theirs); j++ {
				if same(r.DLLOf(i), theirs[j].d) {
					k = j
				}
			}
			if k >= 0 {
				shared++
				covered[k] = true
				if rel == "" {
					rel = r.DLLs[i].Rel
				}
			}
		}
		if shared*2 < len(own) || len(covered)*2 < len(theirs) || exact < bestExact || exact == bestExact && shared <= bestShared {
			continue
		}
		inOther := false
		for _, i := range flagged {
			for _, c := range theirs {
				if same(r.DLLOf(i), c.d) {
					inOther = true
				}
			}
		}
		if !inOther {
			best, bestShared, bestExact, bestRel = theirs[0].m, shared, exact, rel
		}
	}
	if best == nil {
		return nil
	}
	var names []string
	for _, i := range flagged {
		names = append(names, r.DLLs[i].Rel)
	}
	return &finding.Finding{Code: "security." + modsec.RuleCopy, Severity: finding.Warning, Layer: SecurityLayer, Confidence: finding.Possible,
		Key: modsec.RuleCopy, Subjects: []string{finding.Inst(m.ID), finding.Inst(best.ID)},
		Claim: fmt.Sprintf("%s is a copy of %s with DLLs added: %s", finding.Inst(m.ID), finding.Inst(best.ID), strings.Join(names, ", ")),
		Evidence: []finding.Evidence{
			{Source: finding.Inferred, Ref: finding.Inst(m.ID), Text: fmt.Sprintf("%d of its %d other DLLs are %s's (%s …)", bestShared, len(own), finding.Inst(best.ID), bestRel)},
			{Source: finding.Inferred, Ref: finding.Inst(m.ID), Text: "added, and not in " + finding.Inst(best.ID) + ": " + strings.Join(names, ", ")}},
		Suggestions: []string{"archo security " + finding.Inst(m.ID), "archo security " + finding.Inst(best.ID)}}
}

// SecuritySummary is the Mod's capability line for its details (16 §4.1): its level and what
// its code can do; Scanned is false before the first scan of its current content.
type SecuritySummary struct {
	Scanned    bool
	Level      modsec.Level
	Caps       []string
	Hits       []modsec.Hit
	Incomplete []string
	KnownBad   string // the known-bad list's reason, when listed
}

// Security is m's summary from its stored report.
func (a *App) Security(m *store.Mod) SecuritySummary {
	r := a.SecurityReport(m)
	s := SecuritySummary{}
	if e := a.knownBad().match(m, r); e != nil {
		s.KnownBad = e.Reason
	}
	if r == nil {
		return s
	}
	s.Scanned, s.Level, s.Caps, s.Incomplete = true, r.Level, r.Caps.Names(), r.Incomplete
	s.Hits = r.Hits
	sort.SliceStable(s.Hits, func(i, j int) bool {
		return s.Hits[i].Level.AtLeast(s.Hits[j].Level) && !s.Hits[j].Level.AtLeast(s.Hits[i].Level)
	})
	return s
}

// SecurityCheckWait is how long a check spends on the security scan, after its analysis
// (05 §5.7): the Mods not read by then are read by the next check or scan.
var SecurityCheckWait = 10 * time.Second

// SecurityLaterWait is that wait when the caller reads the rest itself (App.SecurityLater).
// A quarter of 1.2.1's slow checks still ended with the whole SecurityCheckWait and left
// Mods unread all the same (#34: 35 of 136), and a new reports version unreads every Mod.
const SecurityLaterWait = time.Second

// securityCacheHook, when set, runs before each read of a stored report ("dll", "mod") and
// before the stamp is written ("stamp") (tests: a slow or stuck disk).
var securityCacheHook atomic.Pointer[func(what string)]

func cacheHook(what string) {
	if h := securityCacheHook.Load(); h != nil {
		(*h)(what)
	}
}

// securityScanHook runs before each Mod is read (tests: a slow disk).
var securityScanHook atomic.Pointer[func()]
