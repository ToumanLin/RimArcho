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
	dir  string
	mu   sync.Mutex
	used map[string]bool
	put  bool // something was written: the stamp moves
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

func (c *secCache) read(kind, key string, v any) bool {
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

func (c *secCache) PutMod(key string, r *modsec.Report) { c.write("mod", key, r) }

// stamp marks that reports were written, so interface processes read them again.
func (c *secCache) stamp() {
	if c == nil || !c.put {
		return
	}
	os.MkdirAll(c.dir, 0o755)
	os.WriteFile(filepath.Join(c.dir, "stamp"), []byte(time.Now().UTC().Format(time.RFC3339Nano)), 0o644)
}

// prune removes reports nothing used for secCacheUnused and temporary files over an hour old.
func (c *secCache) prune() {
	if c == nil {
		return
	}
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
				os.Remove(p)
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

// secMemo keeps reports read from the cache in this process, by key, until the stamp moves.
type secMemo struct {
	stamp string
	r     map[string]*modsec.Report
}

// SecurityReport is m's stored report (nil when m has not been scanned in its current
// content). It never reads the Mod's files.
func (a *App) SecurityReport(m *store.Mod) *modsec.Report {
	key := securityKey(m)
	c := a.securityCache()
	if key == "" || c == nil {
		return nil
	}
	a.secMu.Lock()
	defer a.secMu.Unlock()
	if st := a.SecurityStamp(); a.secMemo == nil || a.secMemo.stamp != st {
		a.secMemo = &secMemo{stamp: st, r: map[string]*modsec.Report{}}
	}
	if r, ok := a.secMemo.r[key]; ok {
		return r
	}
	r, _ := modsec.Cached(key, c)
	a.secMemo.r[key] = r
	return r
}

// SecurityScan reads the Mods in mods that have no report for their current content (all of
// them with rescan), until deadline (zero: no limit). It returns how many it read and how
// many are left. It runs in children and the CLI, never in an interface process (05 §5.7).
func (a *App) SecurityScan(ix *Index, mods []*store.Mod, rescan bool, deadline time.Time, progress func(done, total int)) (scanned, left int, err error) {
	c := a.securityCache()
	if c == nil {
		return 0, 0, nil
	}
	defer c.stamp()
	var todo []*store.Mod
	for _, m := range mods {
		key := securityKey(m)
		if key == "" || m.Status != "live" {
			continue
		}
		if !rescan {
			if _, ok := modsec.Cached(key, c); ok {
				continue
			}
		}
		todo = append(todo, m)
	}
	for i, m := range todo {
		if !deadline.IsZero() && time.Now().After(deadline) {
			return scanned, len(todo) - i, nil
		}
		key := securityKey(m)
		if rescan {
			os.Remove(c.path("mod", key))
		}
		if _, err := modsec.ScanMod(ix.ModDir(m), key, c); err == nil {
			scanned++
		}
		if progress != nil {
			progress(i+1, len(todo))
		}
	}
	return scanned, 0, nil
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
	var out []*finding.Finding
	for _, e := range st.List {
		m := st.Ix.ByID[e.Instance]
		if m == nil {
			continue
		}
		r := a.SecurityReport(m)
		if f := knownBadFinding(m, r, bad); f != nil {
			out = append(out, f)
		}
		if r == nil {
			continue
		}
		prev := a.previousReport(m)
		for _, h := range r.Hits {
			if h.Level.AtLeast(modsec.Medium) {
				out = append(out, securityFinding(m, h, prev))
			}
		}
		if f := a.copyFinding(st, m, r); f != nil && r.Level.AtLeast(modsec.Medium) {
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
func (a *App) previousReport(m *store.Mod) *modsec.Report {
	hash, err := a.Store.PreviousSnapshotHash(m.ID, m.SnapID)
	if err != nil || len(hash) == 0 || string(hash) == string(m.SnapHash) {
		return nil
	}
	c := a.securityCache()
	r, _ := modsec.Cached(hex.EncodeToString(hash), c)
	return r
}

// copyThreshold: a DLL sharing this share of its method names with another Mod's is a copy.
const copyThreshold = 0.8

// risky are the bits whose arrival in a copy matters. A copy is context, not a finding by
// itself: it shows only for a Mod that already meets a medium or high rule (05 §5.7).
const risky = modsec.Download | modsec.Upload | modsec.LoadBytes | modsec.LoadFile | modsec.Inject | modsec.Hook |
	modsec.Credentials | modsec.SBrowser | modsec.SDiscord | modsec.SSteam | modsec.STelegram | modsec.SWallet | modsec.SWebhook |
	modsec.STelegramBot | modsec.SDefender | modsec.SAutostart

// copyFinding: a DLL of m nearly identical to another installed Mod's DLL, with risky
// capabilities the other lacks (05 §5.7 "Modified copies"); nil when there is none.
func (a *App) copyFinding(st *LoadoutState, m *store.Mod, r *modsec.Report) *finding.Finding {
	for i := range r.DLLs {
		d := r.DLLOf(i)
		if d == nil || d.Library != "" || len(d.MinHash) == 0 {
			continue
		}
		for _, o := range st.Ix.Mods {
			if o.ID == m.ID || strings.EqualFold(o.PackageID, m.PackageID) || o.Status != "live" {
				continue
			}
			or := a.SecurityReport(o)
			if or == nil {
				continue
			}
			for j := range or.DLLs {
				od := or.DLLOf(j)
				if od == nil || od.SHA256 == d.SHA256 || modsec.Similarity(d, od) < copyThreshold {
					continue
				}
				if extra := d.Bits &^ od.Bits & risky; extra != 0 {
					return &finding.Finding{Code: "security." + modsec.RuleCopy, Severity: finding.Warning, Layer: SecurityLayer, Confidence: finding.Possible,
						Key: modsec.RuleCopy, Subjects: []string{finding.Inst(m.ID), finding.Inst(o.ID)},
						Claim: fmt.Sprintf("%s is nearly a copy of %s, and can do more: %s", finding.Inst(m.ID), finding.Inst(o.ID), strings.Join(extra.Names(), ", ")),
						Evidence: []finding.Evidence{
							{Source: finding.Inferred, Ref: finding.Inst(m.ID), Text: fmt.Sprintf("%s shares %.0f%% of its method names with %s", r.DLLs[i].Rel, 100*modsec.Similarity(d, od), or.DLLs[j].Rel)},
							{Source: finding.Inferred, Ref: finding.Inst(m.ID), Text: "the copy can also: " + strings.Join(extra.Names(), ", ")}},
						Suggestions: []string{"archo security " + finding.Inst(m.ID), "archo security " + finding.Inst(o.ID)}}
				}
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
