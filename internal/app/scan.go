package app

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"
	"time"

	"github.com/ToumanLin/RimArcho/internal/env"
	"github.com/ToumanLin/RimArcho/internal/identity"
	"github.com/ToumanLin/RimArcho/internal/oplog"
	"github.com/ToumanLin/RimArcho/internal/perftrace"
	"github.com/ToumanLin/RimArcho/internal/scan"
	"github.com/ToumanLin/RimArcho/internal/source"
	"github.com/ToumanLin/RimArcho/internal/store"
)

// SourceStat is the per-source part of a scan report.
type SourceStat struct {
	Label          string `json:"label"`
	Kind           string `json:"kind"`
	Status         string `json:"status"`
	Folders        int    `json:"folders"`
	Mods           int    `json:"mods"`
	Residue        int    `json:"residue,omitempty"`
	Disabled       int    `json:"disabled,omitempty"`
	NoAbout        int    `json:"no_about,omitempty"`
	ResidueNoAbout int    `json:"residue_no_about,omitempty"`
	Aliases        int    `json:"aliases,omitempty"`
	HasACF         bool   `json:"acf,omitempty"`
	Err            string `json:"error,omitempty"`
}

// ScanStats is stored with each scan and printed by `scan`.
type ScanStats struct {
	Sources    []SourceStat   `json:"sources"`
	Events     map[string]int `json:"events"`
	Questions  int            `json:"questions"`
	Live       int            `json:"live"`
	Tombstones int            `json:"tombstones"`
	Files      int            `json:"files"`
	Bytes      int64          `json:"bytes"`
	Hashed     int            `json:"hashed"`
	Reused     int            `json:"reused"`
	Snapshots  int            `json:"snapshots"`
	DurationMS int64          `json:"duration_ms"`
	// Partial: some sources were left out (GameOnly, Sources). The first scan that is not
	// partial is the one that finds the library already installed (NewSince).
	Partial bool `json:"partial,omitempty"`
}

// ScanReport is the result of Scan.
type ScanReport struct {
	GameLinks []*GameLink
	Env       *env.Environment
	ScanID    int64
	Full      bool
	GameOnly  bool // only the game's own Data/ and Mods/ were read
	Stats     ScanStats
	Notices   []string // Loadout sync messages
	// Followed: the folders Steam moved that this scan followed first (03 §3.2 item 4).
	Followed []string
}

// ScanOptions choose what a scan reads.
type ScanOptions struct {
	deferLoadout bool // environment creation supplies its own initial plan
	Full         bool // ignore cached hashes and read every semantic file again
	// GameOnly reads only the environment's own Data/ and Mods/, not the shared mod folders
	// (a game just added, 03 §2 item 8).
	GameOnly bool
	// Progress, when set, hears how far the scan is: the mod folders read, then saving.
	Progress func(ScanProgress)
	// Sources, when set, limits the scan to these source IDs (with GameOnly: the game's own
	// folders and these). Like GameOnly, the sources left out keep their instances: Archo
	// Monitor's folder just installed is read alone (19 §6).
	Sources []string
	// Unchanged reads only the Mod folders that changed since the last scan (04 §1.6): a
	// folder whose signature (folderEntries) is the one the last scan recorded keeps its
	// stored fingerprint. The window's automatic rescans; not after a game update, and not
	// before a scan has recorded the signatures.
	Unchanged bool
	// Trigger says why the scan runs, for its operation-log row (13 §1.3): "by hand",
	// "window start", "window focus", "Steam download"; "" is a scan another action ran.
	Trigger string
}

// scanRun is what a scan's operation-log row reports beyond ScanStats.
type scanRun struct {
	read, kept int // Mod folders walked, and kept from the last scan unwalked
	keptN      atomic.Int64
	background bool
	changed    []string // folders that changed since the last scan's record
	full       bool     // the last scan's record was not used
	why        string   // why every folder was read, when Unchanged was asked
}

// ScanProgress is how far a scan is.
type ScanProgress struct {
	Listing bool // listing the Mod folders and what the last scan kept, before any is read
	Saving  bool // every folder is read; reconciling, writing the index, comparing with the game
	// Security: reading the Mods without a security report for what they can do (05 §5.7),
	// Done of Total, after the scan itself.
	Security    bool
	Done, Total int // mod folders read of all of them (Security: Mods read)
}

// reads reports whether a scan with o reads source s of installation gameID.
func (o ScanOptions) reads(s *source.Source, gameID string) bool {
	if slices.Contains(o.Sources, s.ID) {
		return true
	}
	if o.GameOnly {
		return s.EnvID == gameID
	}
	return len(o.Sources) == 0
}

// Scan runs 04 §1.1 for the current environment: the shared mod folders and the game's own
// Data/ and Mods/, each read once. full ignores cached hashes.
func (a *App) Scan(full bool) (*ScanReport, error) { return a.ScanWith(ScanOptions{Full: full}) }

// ScanWith is Scan with options: enumerate → observe → reconcile → persist.
func (a *App) ScanWith(o ScanOptions) (*ScanReport, error) {
	if err := a.recoverRevision(); err != nil {
		return nil, err
	}
	e, err := a.Env()
	if err != nil {
		return nil, err
	}
	return a.scanEnvironment(e, o)
}

// scanEnvironment runs a scan and records it in the operation log (13 §1.3): its trigger,
// the folders that changed, how many it read and how long it took.
func (a *App) scanEnvironment(e *env.Environment, o ScanOptions) (rep *ScanReport, err error) {
	h := a.Ops.Begin(oplog.Row{Op: oplog.Scan, EnvID: a.opEnv(), Subject: e.Name})
	run := &scanRun{background: a.Background > 0}
	defer func() {
		if h == nil {
			return
		}
		result := oplog.OK
		if err != nil {
			result = oplog.Failed
		}
		h.End(result, joinDetail(run.detail(o), errText(err)))
	}()
	return a.scanEnvironmentRun(e, o, run)
}

// detail is the operation-log row's detail: "window focus, 3 of 1,900 Mod folders read
// (1,897 unchanged), changed: 1001, 1002, @local".
func (r *scanRun) detail(o ScanOptions) string {
	var parts []string
	if o.Trigger != "" {
		parts = append(parts, o.Trigger)
	}
	if o.Full {
		parts = append(parts, "full")
	}
	if r.background {
		parts = append(parts, "background")
	}
	total := r.read + r.kept
	if r.kept > 0 {
		parts = append(parts, fmt.Sprintf("%d of %d Mod folders read (%d unchanged)", r.read, total, r.kept))
	} else {
		parts = append(parts, fmt.Sprintf("%d Mod folders read", total))
	}
	if r.why != "" {
		parts = append(parts, "all read: "+r.why)
	}
	if n := len(r.changed); n > 0 && !r.full {
		shown := r.changed[:min(n, 5)]
		s := "changed: " + strings.Join(shown, ", ")
		if n > len(shown) {
			s += fmt.Sprintf(" (+%d)", n-len(shown))
		}
		parts = append(parts, s)
	}
	return strings.Join(parts, ", ")
}

func (a *App) scanEnvironmentRun(e *env.Environment, o ScanOptions, run *scanRun) (*ScanReport, error) {
	defer a.forgetCorpus() // a Workshop Monitor may have come or gone (05 §4.6)
	if o.Progress == nil {
		o.Progress = a.ScanProgress
	}
	full := o.Full
	started := a.Now()
	if o.Progress != nil {
		o.Progress(ScanProgress{Listing: true})
	}
	endPrep := perftrace.Span("scan: prepare")
	// Steam moved the game or its Workshop folder (a reinstall into another library):
	// follow it before reading, so nothing turns into a tombstone (03 §3.2 item 4).
	followed, err := a.FollowSteam()
	if err != nil {
		return nil, err
	}
	if len(followed) > 0 {
		if moved, err := a.Store.EnvByID(e.ID); err != nil {
			return nil, err
		} else if moved != nil {
			e = moved
		}
	}
	if err := a.adoptGameWorkshops(); err != nil {
		return nil, err
	}
	srcs, err := a.Store.Sources(e.GameID)
	if err != nil {
		return nil, err
	}
	var roots []string
	for _, s := range srcs {
		roots = append(roots, s.Root)
	}
	if err := a.checkRoots(roots...); err != nil {
		return nil, err
	}
	set, err := a.scanSources(srcs, o, e.GameID)
	if err != nil {
		return nil, err
	}
	endPrep()
	prints, entries := a.folderRecords(set)
	endKnown := perftrace.Span("scan: known and previous files")
	known, err := a.Store.Known(e.GameID)
	if err != nil {
		return nil, err
	}
	collect, err := a.scanCollectOptions(e.GameID, full, known, o)
	if err != nil {
		return nil, err
	}
	scanID, err := a.Store.BeginScan(e.GameID, started, full)
	if err != nil {
		return nil, err
	}
	if a.Background > 0 {
		collect.Readers = a.Background // background work reads few folders at once (04 §1.6)
	}
	if err := a.keepUnchanged(e, o, set, entries, &collect, run); err != nil {
		return nil, err
	}
	endKnown()
	endCollect := perftrace.Span("scan: read folders")
	obs, sstats := scan.Collect(set.active, collect)
	endCollect()
	run.kept = int(run.keptN.Load())
	run.read = len(obs) - run.kept
	if o.Progress != nil {
		o.Progress(ScanProgress{Saving: true, Done: len(obs), Total: len(obs)})
	}
	if set.partial {
		sharedLinkObservations(obs, known, srcs, set.present, sstats)
	}
	a.confirmResidue(obs)
	collect = scan.Options{} // release the caches before reconciliation
	if err := a.renameOriginAliases(obs); err != nil {
		return nil, err
	}
	var scanned []string
	for _, s := range set.active {
		scanned = append(scanned, s.ID)
	}
	res, err := a.reconcileScan(e.GameID, scanID, obs, known, set, scanned)
	if err != nil {
		return nil, err
	}
	endApply := perftrace.Span("scan: finish write")
	for _, src := range set.active {
		if src.Kind == source.Workshop {
			a.rememberWorkshop(src.Root)
		}
	}
	if v := env.ReadGameVersion(e.GameRoot); v != "" && v != e.GameVersion {
		e.GameVersion = v
		a.Store.UpdateGame(&store.Game{ID: e.GameID, Name: e.Name, GameRoot: e.GameRoot, GameVersion: e.GameVersion})
	}
	if err := a.indexGameTypes(e); err != nil {
		return nil, err
	}
	endApply()
	st := newScanStats(set, sstats, res, obs)
	if err := a.finishScan(e.GameID, scanID, started, &st, prints, entries); err != nil {
		return nil, err
	}
	defer perftrace.Span("scan: loadout and links")()
	rep := &ScanReport{Env: e, ScanID: scanID, Full: full, GameOnly: o.GameOnly, Stats: st, Followed: followed}
	// 07 §4.3: every scan compares ModsConfig.xml with what RimArcho last wrote.
	if !o.deferLoadout {
		if ls, err := a.Loadout(); err == nil {
			rep.Notices = ls.Notices
		} else {
			rep.Notices = []string{"loadout: " + strings.TrimPrefix(err.Error(), "loadout: ")}
		}
	}
	rep.GameLinks, err = a.InspectGameLinks()
	return rep, err
}

// reconcileScan matches what a scan saw with the known Mods and writes the result. When
// another scan (the window and archo.exe, or two of the window's) recorded some of the same new
// folders since known was read, it reads the known Mods again, so a folder never gets two
// records.
func (a *App) reconcileScan(gameID string, scanID int64, obs []*scan.Observation, known []*identity.Known, set *scanSourceSet, scanned []string) (*identity.Result, error) {
	for try := 0; ; try++ {
		endRec := perftrace.Span("scan: reconcile")
		lineages, err := a.Store.LineageIDs(gameID)
		if err != nil {
			return nil, err
		}
		res := identity.Reconcile(identity.Input{
			Obs: obs, Known: known, Skip: set.skip, Present: set.present, Lineages: lineages, NewID: a.NewID,
			Semantic: func(k *identity.Known) scan.SemanticSet {
				if k.Snap == nil {
					return nil
				}
				s, _ := a.Store.SemanticSet(k.Snap.ID)
				return s
			},
		})
		endRec()
		endApply := perftrace.Span("scan: write")
		err = a.Store.ApplyScan(gameID, scanID, a.Now(), res, scanned)
		endApply()
		if err == nil {
			return res, nil
		}
		if !errors.Is(err, store.ErrScannedMeanwhile) || try == 3 {
			return nil, err
		}
		if known, err = a.Store.Known(gameID); err != nil {
			return nil, err
		}
	}
}

// folderRecords is what the folders look like as a scan starts (04 §1.6), recorded once it
// succeeds: each source's print and its folders' signatures.
func (a *App) folderRecords(set *scanSourceSet) (prints map[string]string, entries map[string]map[string]string) {
	defer perftrace.Span("scan: folder signatures")()
	prints, entries = map[string]string{}, map[string]map[string]string{}
	signers := 8 // folder listings, mostly waiting for the disk
	if a.Background > 0 {
		signers = a.Background
	}
	for _, s := range set.listed {
		if s.Status != source.StatusRetired && s.Status != source.StatusRebindPending {
			prints[s.ID] = folderPrint(s)
			entries[s.ID] = folderEntries(s, signers)
		}
	}
	return prints, entries
}

// finishScan counts the live Mods and tombstones into st, ends scan scanID with it and
// records the folders as the scan found them.
func (a *App) finishScan(gameID string, scanID int64, started time.Time, st *ScanStats, prints map[string]string, entries map[string]map[string]string) error {
	defer perftrace.Span("scan: finish")()
	mods, err := a.Store.Mods(gameID)
	if err != nil {
		return err
	}
	if _, err := a.splitOtherWorkshopItems(mods); err != nil {
		return err
	}
	for _, m := range mods {
		if m.Status == identity.Live {
			st.Live++
		} else {
			st.Tombstones++
		}
	}
	st.DurationMS = a.Now().Sub(started).Milliseconds()
	if err := a.Store.FinishScan(scanID, a.Now(), *st); err != nil {
		return err
	}
	a.recordFolderPrints(prints)
	a.recordFolderEntries(entries)
	if st.Snapshots > 0 {
		a.Store.TruncateWAL() // new snapshots wrote their file lists through the WAL (04 §4)
	}
	return a.tagOfficial(gameID)
}

// scanSourceSet is how a scan treats the installation's sources.
type scanSourceSet struct {
	skip    map[string]bool
	present map[string]bool  // left out of this scan, not lost (identity.Input.Present)
	active  []*source.Source // the sources read
	listed  []*source.Source // the sources this scan reports on
	partial bool             // some sources are left out
}

// scanSources sorts the sources into read, skipped and left out, recording a source whose
// folder went missing or came back.
func (a *App) scanSources(srcs []*source.Source, o ScanOptions, gameID string) (*scanSourceSet, error) {
	set := &scanSourceSet{skip: map[string]bool{}, present: map[string]bool{}}
	for _, s := range srcs {
		if !o.reads(s, gameID) {
			set.partial = true
			if s.Status != source.StatusRetired {
				set.skip[s.ID] = true
				set.present[s.ID] = s.Status == source.StatusOK
			}
			continue
		}
		set.listed = append(set.listed, s)
		switch s.Status {
		case source.StatusRetired:
			continue
		case source.StatusRebindPending:
			set.skip[s.ID] = true
			continue
		}
		status := source.StatusOK
		if st, err := os.Stat(s.Root); err != nil || !st.IsDir() {
			status = source.StatusMissing
			if s.Kind == source.Local && rootDeleted(s.Root) && gameDataPresent(srcs, s) {
				status = source.StatusOK // deleted with the game still there: empty (03 §4.1)
			}
		}
		if status != s.Status {
			s.Status = status
			if err := a.Store.UpdateSource(s); err != nil {
				return nil, err
			}
		}
		if status == source.StatusMissing {
			set.skip[s.ID] = true
			continue
		}
		set.active = append(set.active, s)
	}
	return set, nil
}

// rootDeleted reports whether root itself is gone. A link (junction, symbolic link) whose
// target is away, such as an unplugged drive, is not deleted (03 §4.1).
func rootDeleted(root string) bool {
	_, err := os.Lstat(root)
	return os.IsNotExist(err)
}

// gameDataPresent reports whether the official source (Data) of local source s's game is
// on disk: then a missing Mods folder was deleted, not taken away with its drive.
func gameDataPresent(srcs []*source.Source, s *source.Source) bool {
	for _, o := range srcs {
		if o.Kind == source.Official && o.EnvID == s.EnvID && o.Status != source.StatusRetired {
			if st, err := os.Stat(o.Root); err == nil && st.IsDir() {
				return true
			}
		}
	}
	return false
}

// scanCollectOptions reads what scan.Collect reuses: the known locations, the previous
// file lists and hashes (unless full), and the DDS RimArcho wrote.
func (a *App) scanCollectOptions(gameID string, full bool, known []*identity.Known, o ScanOptions) (scan.Options, error) {
	knownLoc := map[string]bool{}
	for _, k := range known {
		knownLoc[scan.LocKey(k.SourceID, k.Rel)] = true
	}
	var prev map[string]map[string]scan.File
	var prevHash map[string]scan.Hash
	var err error
	if !full {
		if prev, err = a.Store.CurrentFiles(gameID); err != nil {
			return scan.Options{}, err
		}
		if prevHash, err = a.Store.CurrentHashes(gameID); err != nil {
			return scan.Options{}, err
		}
	}
	// The DDS RimArcho wrote next to mods' PNGs are not part of the mods (Texture optimisation).
	generated, err := a.Store.GeneratedFiles()
	if err != nil {
		return scan.Options{}, err
	}
	return scan.Options{
		Generated: func(dir string) map[string]bool {
			if len(generated) == 0 {
				return nil
			}
			if g := generated[store.PathKey(dir)]; g != nil {
				return g
			}
			if real, err := source.RealPath(dir); err == nil {
				return generated[store.PathKey(real)]
			}
			return nil
		},
		PrevFiles: func(l scan.Location) map[string]scan.File { return prev[l.Key()] },
		PrevHash: func(l scan.Location) (scan.Hash, bool) {
			h, ok := prevHash[l.Key()]
			return h, ok
		},
		Known:    func(l scan.Location) bool { return knownLoc[l.Key()] },
		Progress: o.readProgress(),
	}, nil
}

// renameOriginAliases renames the IDs merged away in origin markers written before
// migration v14 (03 §2.1).
func (a *App) renameOriginAliases(obs []*scan.Observation) error {
	aliases, err := a.Store.IDAliases()
	if err != nil {
		return err
	}
	if len(aliases) == 0 {
		return nil
	}
	for _, ob := range obs {
		if og := ob.Origin; og != nil {
			if n := aliases[og.InstanceID]; n != "" {
				og.InstanceID = n
			}
			if n := aliases[og.LineageID]; n != "" {
				og.LineageID = n
			}
		}
	}
	return nil
}

// newScanStats sums up a scan: per source, the events, the files read and the snapshots.
func newScanStats(set *scanSourceSet, sstats map[string]*scan.SourceStats, res *identity.Result, obs []*scan.Observation) ScanStats {
	st := ScanStats{Events: map[string]int{}, Questions: len(res.Questions), Partial: set.partial}
	for _, s := range set.listed {
		ss := SourceStat{Label: s.Label, Kind: string(s.Kind), Status: s.Status}
		if x := sstats[s.ID]; x != nil {
			ss.Folders, ss.Mods, ss.Residue, ss.Disabled, ss.NoAbout, ss.ResidueNoAbout, ss.Aliases, ss.HasACF, ss.Err =
				x.Folders, x.Mods, x.Residue, x.Disabled, x.NoAbout, x.ResidueNoAbout, x.Aliases, x.HasACF, x.Err
		}
		st.Sources = append(st.Sources, ss)
	}
	for _, ev := range res.Events {
		st.Events[ev.Kind]++
	}
	for _, ob := range obs {
		st.Files += ob.FP.Count
		st.Bytes += ob.FP.TotalSize
		st.Hashed += ob.FP.Hashed
		st.Reused += ob.FP.Reused
	}
	for _, as := range res.Assignments {
		if as.NeedSnapshot {
			st.Snapshots++
		}
	}
	return st
}

func (o ScanOptions) readProgress() func(done, total int) {
	if o.Progress == nil {
		return nil
	}
	return func(done, total int) { o.Progress(ScanProgress{Done: done, Total: total}) }
}

// A game-only scan still sees links into shared folders. They are aliases of the
// shared instance, even though that source was not enumerated during this scan.
func sharedLinkObservations(obs []*scan.Observation, known []*identity.Known, sources []*source.Source, present map[string]bool, stats map[string]*scan.SourceStats) {
	byReal := map[string]*identity.Known{}
	bySource := map[string]*source.Source{}
	for _, s := range sources {
		bySource[s.ID] = s
	}
	for _, k := range known {
		if present[k.SourceID] && k.Status == identity.Live && k.RealPath != "" {
			byReal[env.PathKey(k.RealPath)] = k
		}
	}
	acfs := map[string]*scan.ACF{}
	for _, ob := range obs {
		if !ob.Loc.IsLink {
			continue
		}
		k := byReal[env.PathKey(ob.RealPath)]
		if k == nil {
			continue
		}
		s := bySource[k.SourceID]
		if s == nil {
			continue
		}
		path := filepath.Join(s.Root, k.Rel)
		if !sameDir(path, ob.RealPath) {
			continue // a moved or missing shared source does not own this link
		}
		if st := stats[ob.Loc.SourceID]; st != nil {
			st.Mods--
			st.Aliases++
		}
		ob.Aliases = append(ob.Aliases, ob.Loc)
		ob.Loc = scan.Location{SourceID: s.ID, Kind: s.Kind, Label: s.Label, Rel: k.Rel, Path: path}
		if s.Kind.WorkshopLike() {
			ob.WorkshopID = k.Rel
			acf, loaded := acfs[s.ID]
			if !loaded {
				acf = scan.ReadACF(s.Root)
				acfs[s.ID] = acf
			}
			if acf != nil {
				ob.ACF = acf.Items[k.Rel]
				ob.Residue = s.Kind == source.Workshop && (ob.ACF == nil || !ob.ACF.Subscribed)
			}
		}
	}
}

// LastScan returns the newest finished scan of the installation, or nil.
func (a *App) LastScan(gameID string) (*store.Scan, *ScanStats, error) {
	sc, err := a.Store.LastFinishedScan(gameID)
	if err != nil || sc == nil {
		return nil, nil, err
	}
	var st ScanStats
	sc.DecodeStats(&st)
	return sc, &st, nil
}

// Elapsed is a duration rounded for display.
func Elapsed(ms int64) string {
	return (time.Duration(ms) * time.Millisecond).Round(10 * time.Millisecond).String()
}
