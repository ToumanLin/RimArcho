// Package scan enumerates source roots and records one observation per mod folder:
// location, declarations, external state and layered content fingerprint (04 §1).
package scan

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"sync/atomic"

	"github.com/ToumanLin/RimArcho/internal/env"
	"github.com/ToumanLin/RimArcho/internal/fsscan"
	"github.com/ToumanLin/RimArcho/internal/source"
)

// Origin is the content of .rimarcho/origin.json, written by copy-local (00a §4.2).
type Origin struct {
	InstanceID   string `json:"origin_instance"`
	LineageID    string `json:"origin_lineage,omitempty"`
	WorkshopID   string `json:"workshop_id,omitempty"`
	SnapshotHash string `json:"origin_snapshot,omitempty"`
	CopiedAt     string `json:"copied_at,omitempty"`
	// Textures: a pack's copy whose PNGs were converted to DDS ("dds", "dds 50%"; 10 §2).
	Textures string `json:"textures,omitempty"`
}

// UnloadableAboutDisabled marks a folder with only About/About.xml.disabled (04 §1.2).
const UnloadableAboutDisabled = "about-disabled"

// OriginFile is the marker's path relative to a mod folder.
const OriginFile = ".rimarcho/origin.json"

// Location is where a mod folder was seen: a source plus a path relative to its root.
type Location struct {
	SourceID string
	Kind     source.Kind
	Label    string
	Rel      string
	Path     string
	IsLink   bool
}

// Key identifies a location; relative paths compare case-insensitively (Windows).
func (l Location) Key() string { return LocKey(l.SourceID, l.Rel) }

// LocKey builds a location key.
func LocKey(sourceID, rel string) string { return sourceID + "\x00" + strings.ToLower(rel) }

// Observation is everything one scan learned about one mod folder (04 §1.3).
type Observation struct {
	Loc        Location
	Aliases    []Location // other locations resolving to the same real directory
	RealPath   string
	Decl       Decl
	WorkshopID string // folder name for workshop-like sources, else PublishedFileId.txt
	FP         Fingerprint
	Origin     *Origin
	ACF        *ACFItem
	GitHead    string
	Residue    bool   // workshop folder that Steam no longer lists as subscribed
	Unloadable string // why the game cannot load the folder at all, e.g. "about-disabled"
	Err        string

	// ResidueUnknown: the workshop manifest exists but could not be read, so Residue is
	// only a guess and the stored value is kept.
	ResidueUnknown bool
	// ResidueUnconfirmed: Residue rests on the manifest alone; the Steam client could not
	// be asked (GitHub #59), so it is reported as a warning, not an error.
	ResidueUnconfirmed bool
}

// SourceStats counts what a scan saw under one source.
type SourceStats struct {
	Folders        int
	Mods           int
	Residue        int
	Disabled       int // mods with only About.xml.disabled
	NoAbout        int // folders without About/About.xml (not mods)
	ResidueNoAbout int // unsubscribed workshop folders without About.xml: counted only
	Aliases        int
	HasACF         bool
	Err            string
}

// Options tune a collection run.
type Options struct {
	// PrevFiles returns the previous semantic files of a location (lower-cased Rel → File)
	// for incremental hashing; nil or a nil result means hash everything.
	PrevFiles func(loc Location) map[string]File
	// PrevHash returns the previous snapshot hash of a location. When the folder is
	// unchanged and nothing had to be re-hashed, the manifest is released right away: the
	// stored one is still valid, which keeps no-change rescans small.
	PrevHash func(loc Location) (Hash, bool)
	// Known reports whether a location already belongs to an Instance; alias groups keep
	// a known location as primary so R1 keeps matching (a real folder still beats a link).
	Known func(loc Location) bool
	// Generated lists the files RimArcho wrote into a mod folder (by its real path; lower-
	// cased paths relative to it), left out of the fingerprint.
	Generated func(realDir string) map[string]bool
	Workers   int // per-source concurrency; default fsscan.Workers(source root)
	// Readers, when above zero, caps the mod folders read at once across all sources: a
	// background scan's few threads (04 §1.6). Goroutines blocked in a file system call do
	// not count against GOMAXPROCS, so the per-source pools alone do not bound the CPU the
	// system spends opening files.
	Readers int
	// Reuse, when set, may hand over what the last scan stored for a location: the caller
	// knows the folder has not changed since (04 §1.6), so nothing in it is read.
	Reuse func(loc Location) (Kept, bool)
	// Progress is called once before reading (0, total) and after each mod folder is read,
	// from the reading goroutines; it must be cheap and safe for concurrent use.
	Progress func(done, total int)
}

// Collect scans every source and returns the observations in reconciliation order
// (workshop, steamcmd, official, local, extra; then by relative path).
func Collect(sources []*source.Source, o Options) ([]*Observation, map[string]*SourceStats) {
	stats := map[string]*SourceStats{}
	groups := map[string][]folderCand{}
	var order []string
	for si, s := range sources {
		st := &SourceStats{}
		stats[s.ID] = st
		order = listSource(si, s, st, groups, order)
	}

	obs := make([]*Observation, 0, len(order))
	for _, k := range order {
		obs = append(obs, primaryObservation(groups[k], stats, o.Known))
	}

	readObservations(sources, obs, o)

	sort.SliceStable(obs, func(i, j int) bool {
		a, b := obs[i].Loc, obs[j].Loc
		if ra, rb := a.Kind.ReconcileRank(), b.Kind.ReconcileRank(); ra != rb {
			return ra < rb
		}
		if a.SourceID != b.SourceID {
			return sourceIndex(sources, a.SourceID) < sourceIndex(sources, b.SourceID)
		}
		return strings.ToLower(a.Rel) < strings.ToLower(b.Rel)
	})
	return obs, stats
}

// folderCand is one mod folder a source lists, before the folders reached by more than
// one path are merged into one observation.
type folderCand struct {
	loc      Location
	real     string
	residue  bool
	unknown  bool // residue unknown: the manifest could not be read
	disabled bool
	acf      *ACFItem
	srcOrder int
}

// listSource adds the mod folders of source s (index si) to groups by their real path,
// counting what it saw in st; it returns order with the new real paths appended.
func listSource(si int, s *source.Source, st *SourceStats, groups map[string][]folderCand, order []string) []string {
	if s.Kind == source.Local {
		if _, err := os.Lstat(s.Root); os.IsNotExist(err) {
			return order // a game's deleted Mods folder holds nothing (03 §4.1)
		}
	}
	entries, _, err := source.List(s.Root)
	if err != nil {
		st.Err = err.Error()
		return order
	}
	var acf *ACF
	acfErr := false
	if s.Kind.WorkshopLike() {
		var err error
		acf, err = readACF(s.Root)
		st.HasACF = acf != nil
		acfErr = err != nil && s.Kind == source.Workshop
	}
	for _, e := range entries {
		st.Folders++
		var item *ACFItem
		residue := false
		if acf != nil {
			item = acf.Items[e.Name]
			// Only the Steam client's own library decides what the game loads; SteamCMD
			// folders are never loaded directly, so residue applies to workshop only.
			residue = s.Kind == source.Workshop && (item == nil || !item.Subscribed)
		}
		about := source.AboutState(e.Path)
		if about == source.AboutNone {
			if residue {
				st.ResidueNoAbout++
			} else {
				st.NoAbout++
			}
			continue
		}
		c := folderCand{
			loc:      Location{SourceID: s.ID, Kind: s.Kind, Label: s.Label, Rel: e.Name, Path: e.Path, IsLink: e.IsLink},
			real:     e.RealPath,
			residue:  residue,
			unknown:  acfErr,
			disabled: about == source.AboutDisabled,
			acf:      item,
			srcOrder: si,
		}
		k := env.PathKey(e.RealPath)
		if _, ok := groups[k]; !ok {
			order = append(order, k)
		}
		groups[k] = append(groups[k], c)
	}
	return order
}

// primaryObservation is the observation of one real folder: its primary location, the
// others its aliases, counted in stats.
func primaryObservation(g []folderCand, stats map[string]*SourceStats, known func(Location) bool) *Observation {
	sort.SliceStable(g, func(i, j int) bool {
		a, b := g[i], g[j]
		// a real folder is the copy and a link only its alias, even when the link was
		// seen first (its target outside every source until the player added that
		// folder): 04 §1.3 "Other managers' links"
		if a.loc.IsLink != b.loc.IsLink {
			return !a.loc.IsLink
		}
		if known != nil {
			if ka, kb := known(a.loc), known(b.loc); ka != kb {
				return ka
			}
		}
		if ra, rb := a.loc.Kind.ReconcileRank(), b.loc.Kind.ReconcileRank(); ra != rb {
			return ra < rb
		}
		if a.srcOrder != b.srcOrder {
			return a.srcOrder < b.srcOrder
		}
		return a.loc.Rel < b.loc.Rel
	})
	p := g[0]
	ob := &Observation{Loc: p.loc, RealPath: p.real, Residue: p.residue, ResidueUnknown: p.unknown, ACF: p.acf}
	if p.disabled {
		ob.Unloadable = UnloadableAboutDisabled
	}
	for _, a := range g[1:] {
		ob.Aliases = append(ob.Aliases, a.loc)
		stats[a.loc.SourceID].Aliases++
	}
	st := stats[p.loc.SourceID]
	st.Mods++
	if p.residue {
		st.Residue++
	}
	if p.disabled {
		st.Disabled++
	}
	return ob
}

// readObservations reads the observations: sources in parallel, each with at most
// Workers goroutines.
func readObservations(sources []*source.Source, obs []*Observation, o Options) {
	bySource := map[string][]*Observation{}
	for _, ob := range obs {
		bySource[ob.Loc.SourceID] = append(bySource[ob.Loc.SourceID], ob)
	}
	var read atomic.Int64
	report := func() {}
	if o.Progress != nil {
		total := len(obs)
		o.Progress(0, total)
		report = func() { o.Progress(int(read.Add(1)), total) }
	}
	var gate chan struct{}
	if o.Readers > 0 {
		gate = make(chan struct{}, o.Readers)
	}
	var wg sync.WaitGroup
	for id, list := range bySource {
		workers := o.Workers
		if workers <= 0 {
			workers = fsscan.Workers(sources[sourceIndex(sources, id)].Root)
		}
		if o.Readers > 0 {
			workers = min(workers, o.Readers)
		}
		wg.Add(1)
		go func(list []*Observation, workers int) {
			defer wg.Done()
			jobs := make(chan *Observation)
			var inner sync.WaitGroup
			for w := 0; w < workers; w++ {
				inner.Add(1)
				go func() {
					defer inner.Done()
					for ob := range jobs {
						if gate != nil {
							gate <- struct{}{}
						}
						observe(ob, o)
						if gate != nil {
							<-gate
						}
						report()
					}
				}()
			}
			for _, ob := range list {
				jobs <- ob
			}
			close(jobs)
			inner.Wait()
		}(list, workers)
	}
	wg.Wait()
}

func sourceIndex(sources []*source.Source, id string) int {
	for i, s := range sources {
		if s.ID == id {
			return i
		}
	}
	return len(sources)
}

// Kept is what a scan stored for a Mod folder and a later scan takes over unread
// (Options.Reuse): its fingerprint (Files released), declaration, origin marker and git head.
type Kept struct {
	FP      Fingerprint
	Decl    Decl
	Origin  *Origin
	GitHead string
}

func observe(ob *Observation, o Options) {
	if o.Reuse != nil {
		if k, ok := o.Reuse(ob.Loc); ok {
			ob.Decl, ob.FP, ob.Origin, ob.GitHead = k.Decl, k.FP, k.Origin, k.GitHead
			ob.WorkshopID = workshopIDOf(ob)
			return
		}
	}
	dir := ob.Loc.Path
	ob.Decl = readDecl(dir, ob.Loc.Kind == source.Official, ob.Loc.Kind == source.Workshop)
	ob.WorkshopID = workshopIDOf(ob)
	var prev map[string]File
	if o.PrevFiles != nil {
		prev = o.PrevFiles(ob.Loc)
	}
	fp, err := ComputeSkip(dir, prev, o.Generated)
	if err != nil {
		ob.Err = err.Error()
	}
	if o.PrevHash != nil && fp.Hashed == 0 && err == nil {
		if h, ok := o.PrevHash(ob.Loc); ok && h == fp.SnapshotHash {
			fp.Files = nil
		}
	}
	ob.FP = fp
	if b, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(OriginFile))); err == nil {
		var og Origin
		if json.Unmarshal(b, &og) == nil && og.InstanceID != "" {
			ob.Origin = &og
		}
	}
	ob.GitHead = gitHead(dir)
}

// workshopIDOf is the folder name for Workshop-type sources, else PublishedFileId.txt.
func workshopIDOf(ob *Observation) string {
	if ob.Loc.Kind.WorkshopLike() {
		return ob.Loc.Rel
	}
	return ob.Decl.PublishedFileID
}

// gitHead returns the commit at HEAD if dir is a git work tree, else "".
func gitHead(dir string) string {
	gd := filepath.Join(dir, ".git")
	b, err := os.ReadFile(filepath.Join(gd, "HEAD"))
	if err != nil {
		return ""
	}
	head := strings.TrimSpace(string(b))
	ref, ok := strings.CutPrefix(head, "ref: ")
	if !ok {
		return head
	}
	if b, err := os.ReadFile(filepath.Join(gd, filepath.FromSlash(ref))); err == nil {
		return strings.TrimSpace(string(b))
	}
	if b, err := os.ReadFile(filepath.Join(gd, "packed-refs")); err == nil {
		for _, line := range strings.Split(string(b), "\n") {
			if f := strings.Fields(line); len(f) == 2 && f[1] == ref {
				return f[0]
			}
		}
	}
	return ""
}
