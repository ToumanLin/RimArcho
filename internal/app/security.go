package app

import (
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
	"github.com/ToumanLin/RimArcho/internal/store"
)

// The Mod security scan (05 §5.7): what each Mod's code and files can do, read before the
// game starts. Reports are cached by content: one JSON file per DLL (SHA-256) and per Mod
// folder content (the snapshot hash) in <data>/cache/security/. Interface processes only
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
)

// SecurityCodes are the codes above, in the order of 05 §4.3.
var SecurityCodes = []string{CodeSecurityKnownBad, CodeSecurityDownloadRun, CodeSecurityDataTheft, CodeSecurityExfil,
	CodeSecurityInjection, CodeSecurityPersistence, CodeSecurityFakeLetter, CodeSecurityPrograms, CodeSecurityCopy}

const (
	secCacheUnused = 90 * 24 * time.Hour // reports nothing used; kept long: an update compares with the previous version's
	secCacheTouch  = 7 * 24 * time.Hour
)

type secCache struct {
	dir    string
	mu     sync.Mutex
	used   map[string]bool
	put    bool                    // something was written: the stamp moves
	levels map[string]modsec.Level // Mod reports written, for the level index
}

func (a *App) securityCache() *secCache {
	if a.Home == "" {
		return nil
	}
	return &secCache{dir: a.cacheDir("security"), used: map[string]bool{}}
}

func (c *secCache) path(kind, key string) string {
	return filepath.Join(c.dir, kind, fmt.Sprintf("%s-v%d.json", key, modsec.Version))
}

// secReads and secCompares count report files read and DLL pairs compared, for the
// regression bound on a check (TestSecurityFindingsBounded, 05 §5.7).
var secReads, secCompares atomic.Int64

func (c *secCache) read(kind, key string, v any) bool {
	secReads.Add(1)
	p := c.path(kind, key)
	c.mu.Lock()
	c.used[p] = true
	c.mu.Unlock()
	b, err := os.ReadFile(p)
	if err != nil || json.Unmarshal(b, v) != nil {
		return false
	}
	if fi, err := os.Stat(p); err == nil && time.Since(fi.ModTime()) > secCacheTouch {
		now := time.Now()
		os.Chtimes(p, now, now)
	}
	return true
}

func (c *secCache) write(kind, key string, v any) {
	p := c.path(kind, key)
	c.mu.Lock()
	c.used[p], c.put = true, true
	c.mu.Unlock()
	b, err := json.Marshal(v)
	if err != nil || os.MkdirAll(filepath.Dir(p), 0o755) != nil {
		return
	}
	tmp, err := os.CreateTemp(filepath.Dir(p), "*.tmp")
	if err != nil {
		return
	}
	_, err = tmp.Write(b)
	if cerr := tmp.Close(); err == nil {
		err = cerr
	}
	if err == nil {
		err = os.Rename(tmp.Name(), p)
	}
	if err != nil {
		os.Remove(tmp.Name())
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
	c.indexed(key, r.Level)
}

// indexed adds key to the level index at the next stamp.
func (c *secCache) indexed(key string, lv modsec.Level) {
	c.mu.Lock()
	if c.levels == nil {
		c.levels = map[string]modsec.Level{}
	}
	c.levels[key], c.put = lv, true
	c.mu.Unlock()
}

// The level index (`levels-v<Version>.json`) is every Mod report's level by key, in one
// file: a check reads full reports only for Mods at medium or high (05 §5.7). A key it
// lacks (a scan stopped before its stamp, or another process's write lost) is read from
// its report.
func (c *secCache) levelsPath() string {
	return filepath.Join(c.dir, fmt.Sprintf("levels-v%d.json", modsec.Version))
}

func (c *secCache) readLevels() map[string]modsec.Level {
	secReads.Add(1)
	l := map[string]modsec.Level{}
	if b, err := os.ReadFile(c.levelsPath()); err == nil {
		json.Unmarshal(b, &l)
	}
	return l
}

// updateLevels merges set into the index and drops gone.
func (c *secCache) updateLevels(set map[string]modsec.Level, gone []string) {
	if len(set) == 0 && len(gone) == 0 {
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
	if c == nil || !c.put {
		return
	}
	c.mu.Lock()
	set := c.levels
	c.levels = nil
	c.mu.Unlock()
	c.updateLevels(set, nil)
	os.MkdirAll(c.dir, 0o755)
	os.WriteFile(filepath.Join(c.dir, "stamp"), []byte(time.Now().UTC().Format(time.RFC3339Nano)), 0o644)
}

// prune removes reports nothing used for secCacheUnused and temporary files over an hour old.
func (c *secCache) prune() {
	if c == nil {
		return
	}
	var gone []string
	defer func() { c.updateLevels(nil, gone) }()
	for _, kind := range []string{"dll", "mod"} {
		ents, _ := os.ReadDir(filepath.Join(c.dir, kind))
		for _, e := range ents {
			p := filepath.Join(c.dir, kind, e.Name())
			fi, err := e.Info()
			if err != nil || c.used[p] {
				continue
			}
			age := time.Since(fi.ModTime())
			if age > secCacheUnused || strings.HasSuffix(e.Name(), ".tmp") && age > time.Hour {
				if os.Remove(p) == nil && kind == "mod" {
					gone = append(gone, strings.TrimSuffix(e.Name(), fmt.Sprintf("-v%d.json", modsec.Version)))
				}
			}
		}
	}
}

// securityKey names a Mod's content for the report cache: its snapshot.
func securityKey(m *store.Mod) string {
	if len(m.SnapHash) == 0 {
		return ""
	}
	return hex.EncodeToString(m.SnapHash)
}

// SecurityStamp changes whenever a scan writes reports (part of the problem cache key).
func (a *App) SecurityStamp() string {
	if a.Home == "" {
		return ""
	}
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
	levels map[string]modsec.Level // the level index, read on first need
	copies *copyIndex              // built on first need (copyFinding)
}

// secReports reads reports for one pass: the stamp is read once, not per Mod (a check of
// 450 Mods against 1,300 installed once stat'ed the stamp per pair, 05 §5.7).
type secReports struct {
	a *App
	c *secCache
	m *secMemo
}

func (a *App) securityReports() *secReports {
	c := a.securityCache()
	if c == nil {
		return &secReports{a: a}
	}
	st := a.SecurityStamp()
	a.secMu.Lock()
	defer a.secMu.Unlock()
	if a.secMemo == nil || a.secMemo.stamp != st {
		a.secMemo = &secMemo{stamp: st, r: map[string]*modsec.Report{}}
	}
	return &secReports{a: a, c: c, m: a.secMemo}
}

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

// level is the level stored for key in the level index (false when the index lacks it).
func (s *secReports) level(key string) (modsec.Level, bool) {
	if key == "" || s.c == nil {
		return "", false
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
	return a.securityReports().of(securityKey(m))
}

// SecurityScan reads the Mods in mods that have no report for their current content (all of
// them with rescan), until deadline (zero: no limit). It returns how many it read and how
// many are left. It runs in children and the CLI, never in an interface process (05 §5.7).
func (a *App) SecurityScan(ix *Index, mods []*store.Mod, rescan bool, deadline time.Time, progress func(done, total int)) (scanned, left int, err error) {
	stop := func() bool { return !deadline.IsZero() && time.Now().After(deadline) }
	return a.securityScanUntil(ix, mods, rescan, stop, securityWorkers, progress)
}

// securityWorkers read Mods at once: reading is mostly waiting for the disk (a first check
// after an update on a cold disk read 425 Mods in 2 min 55 s one at a time).
var securityWorkers = 4

// securityScanUntil is SecurityScan that stops starting Mods once stop says so; the Mods it
// is reading finish.
func (a *App) securityScanUntil(ix *Index, mods []*store.Mod, rescan bool, stop func() bool, workers int, progress func(done, total int)) (scanned, left int, err error) {
	c := a.securityCache()
	if c == nil {
		return 0, 0, nil
	}
	defer c.stamp()
	index := c.readLevels()
	var todo []*store.Mod
	for _, m := range mods {
		key := securityKey(m)
		if key == "" || m.Status != "live" {
			continue
		}
		if !rescan {
			if r, ok := modsec.Cached(key, c); ok { // with its DLLs: a pruned DLL report is read again
				if lv, in := index[key]; !in || lv != r.Level {
					c.indexed(key, r.Level) // a report from before the index
				}
				continue
			}
		}
		todo = append(todo, m)
	}
	var (
		mu         sync.Mutex
		next, done int
		wg         sync.WaitGroup
	)
	for w := 0; w < max(1, min(workers, len(todo))); w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for {
				mu.Lock()
				if next == len(todo) || stop() {
					mu.Unlock()
					return
				}
				m := todo[next]
				next++
				mu.Unlock()
				key := securityKey(m)
				if rescan {
					os.Remove(c.path("mod", key))
				}
				if securityScanHook != nil {
					securityScanHook()
				}
				_, err := modsec.ScanMod(ix.ModDir(m), key, c)
				mu.Lock()
				done++
				if err == nil {
					scanned++
				}
				if progress != nil {
					progress(done, len(todo))
				}
				mu.Unlock()
			}
		}()
	}
	wg.Wait()
	return scanned, len(todo) - next, nil
}

// SecurityScanBudget is how long a scan spends reading Mods for the security scan.
var SecurityScanBudget = 60 * time.Second

// SecurityScanLibrary scans every installed Mod without a report, within budget: what a scan
// does after it finds new or updated Mods (05 §5.7 "When it runs").
func (a *App) SecurityScanLibrary(budget time.Duration) (scanned, left int, err error) {
	ix, err := a.Index()
	if err != nil {
		return 0, 0, err
	}
	var deadline time.Time
	if budget > 0 {
		deadline = time.Now().Add(budget)
	}
	scanned, left, err = a.SecurityScan(ix, ix.Mods, false, deadline, nil)
	if left == 0 && err == nil {
		if c := a.securityCache(); c != nil {
			for _, m := range ix.Mods {
				if k := securityKey(m); k != "" {
					modsec.Cached(k, c) // mark as used
				}
			}
			c.prune()
		}
	}
	return scanned, left, err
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
	var out []*finding.Finding
	for _, e := range st.List {
		m := st.Ix.ByID[e.Instance]
		if m == nil {
			continue
		}
		key := securityKey(m)
		// The index says most Mods meet no rule: their reports are not read, unless the
		// known-bad list names files.
		if lv, ok := rs.level(key); ok && !lv.AtLeast(modsec.Medium) && len(bad.bySHA) == 0 {
			if f := knownBadFinding(m, nil, bad); f != nil {
				out = append(out, f)
			}
			continue
		}
		r := rs.of(key)
		if f := knownBadFinding(m, r, bad); f != nil {
			out = append(out, f)
		}
		// Most Mods meet no rule: nothing below (a database read, the copy comparison)
		// runs for them.
		if r == nil || !r.Level.AtLeast(modsec.Medium) {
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

// copyFinding: a DLL of m nearly identical to another installed Mod's DLL, with risky
// capabilities the other lacks (05 §5.7 "Modified copies"); nil when there is none.
func (a *App) copyFinding(rs *secReports, st *LoadoutState, m *store.Mod, r *modsec.Report) *finding.Finding {
	var ci *copyIndex
	if !rs.dlls(r) {
		return nil
	}
	for i := range r.DLLs {
		d := r.DLLOf(i)
		if d == nil || d.Library != "" || len(d.MinHash) == 0 {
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
	return nil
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

// SecurityCheckWait is how long a check waits for the security scan after its analysis is
// done (05 §5.7): the Mods not read by then are read by the next check or scan.
var SecurityCheckWait = 10 * time.Second

// securityScanHook runs before each Mod is read (tests: a slow disk).
var securityScanHook func()

// securityCheckWorkers read Mods during a check, beside the analysis's own workers.
var securityCheckWorkers = 2
