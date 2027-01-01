package app

import (
	"bytes"
	"errors"
	"fmt"
	"github.com/ToumanLin/RimArcho/internal/perftrace"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/ToumanLin/RimArcho/internal/env"
	"github.com/ToumanLin/RimArcho/internal/finding"
	"github.com/ToumanLin/RimArcho/internal/identity"
	"github.com/ToumanLin/RimArcho/internal/loadout"
	"github.com/ToumanLin/RimArcho/internal/oplog"
	"github.com/ToumanLin/RimArcho/internal/order"
	"github.com/ToumanLin/RimArcho/internal/rules"
	"github.com/ToumanLin/RimArcho/internal/source"
	"github.com/ToumanLin/RimArcho/internal/store"
)

// LoadoutState is the current plan's workspace with everything needed to interpret it.
type LoadoutState struct {
	Ix     *Index
	Plan   *store.Plan // the environment's current plan (07 §1.1)
	Reg    *loadout.Registry
	WS     *store.Workspace
	List   loadout.List
	Groups loadout.Groups // the list's groups (07 §2.6); an edit's callback changes them here
	// withGroups: the edit under way brings a list and its groups together (a version, a
	// RimArcho list): they are taken as they are (editGroups).
	withGroups bool
	Latest     *store.Version // newest version: what ModsConfig.xml holds as far as RimArcho knows
	File       *loadout.ModsConfig
	FilePath   string
	FileErr    error
	Notices    []string // what Sync did (import, external change, conflict)
	Aliases    map[string][]store.Alias
	// MM overrides the game's major.minor for analysis (--game-version, 05 §3).
	MM string

	cands  []loadout.Candidate // what Reg was built from, deployed instances included
	deploy map[string]bool     // instances linked into Mods/ by RimArcho (09 §3)
	// ownLinks: the links in a game's Mods/ this home's link ledger made and that stand,
	// by env.PathKey; a write removes no other _Archo_ link it does not want (another home
	// on the same game folder made it). Each with the target the ledger recorded. nil: not
	// read, every _Archo_ link counts as own.
	ownLinks map[string]string
	// workshopLinks: this write is a launch without the Steam client, so the list's
	// Workshop Mods are linked into Mods/ too (09 §3 "Workshop Mods without Steam").
	workshopLinks bool
	// testNoSteam: a test run without the Steam client: its game cannot see the Workshop,
	// so the run links the list's Workshop Mods into Mods/ like such a launch (20 §2).
	testNoSteam bool
	// testOffline: an offline test run's Mods folder, the only one besides Data/ its game sees.
	testOffline string
	// keepWorkshopLinks: a save while the game runs keeps the Workshop links it may have
	// started with, adding none (09 §3).
	keepWorkshopLinks bool
	// savedInRun: a save while a game whose data folder is this list's runs (06 §4): the
	// write is marked, so that run's log stays with its launch.
	savedInRun bool
	// op: this write's operation-log state (13 §1.3): the parent row (a launch) and whether
	// anything was changed yet. Never carried by the cached copy.
	op *opWrite
	// localize reads another game's own entries by packageId (nil: as stored).
	localize func(loadout.List) loadout.List
	// leaveOut: instances this write to the game leaves out of ModsConfig.xml and Mods/
	// although the list has them (RimArcho Looks Preference when its rebuild failed, 21 §4). Never
	// carried by the cached copy.
	leaveOut map[string]bool
	// leftOut: the packageIds (normPkg) a performance report's side runs without on purpose
	// (perfwithout.go); they are not in List.
	leftOut map[string]bool
	// inTheWay: deployable instances of the list whose packageId a plain Mods/ folder
	// already holds (09 §3). This write links none of them and removes their old link, so
	// the game loads that folder in their place; the list still names them. Never carried
	// by the cached copy.
	inTheWay map[string]bool
	// envBroken: broken _Archo_env_ links planLinks left as they are (09 §3 "Warnings, not
	// refusals"); the write warns that the game does not see their Mods.
	envBroken []GameLink
	// gone: list Mods whose folder went since the last scan; planLinks links nothing for
	// them and the write warns (09 §2).
	gone []*store.Mod
}

// readList is a stored list as this game reads it: another game's Core, DLCs and Mods/
// folders become their packageIds (lists are shared by every game, 07 §1.1), then every
// packageId this game has resolves to its instance.
func (st *LoadoutState) readList(entries string) loadout.List {
	l := loadout.Decode(entries)
	if st.localize != nil {
		l = st.localize(l)
	}
	l, _ = st.Reg.OneCopy(st.Reg.Heal(l))
	return l
}

// followGone reads an entry whose Mod is gone from the disk as the copy the game loads in
// its place: the record of the same folder, else another copy of the packageId in Data/,
// Mods/ or the Workshop. The game's own list names packageIds, so it loads that copy too. The
// stored list keeps its entry until the next edit: a Mod that comes back has its place again.
func followGone(ix *Index, l loadout.List) loadout.List {
	if ix == nil {
		return l
	}
	gone := map[string]bool{}
	for _, e := range l {
		if m := ix.ByID[e.Instance]; m != nil && m.Status != identity.Live && m.PackageID != "" {
			gone[packageBase(strings.ToLower(m.PackageID))] = true
		}
	}
	if len(gone) == 0 {
		return l
	}
	live := map[string][]*store.Mod{}
	for _, m := range ix.Mods {
		if p := packageBase(strings.ToLower(m.PackageID)); gone[p] && m.Status == identity.Live && !m.Residue && m.Unloadable == "" {
			live[p] = append(live[p], m)
		}
	}
	out := l.Clone()
	for i, e := range l {
		m := ix.ByID[e.Instance]
		if m == nil || m.Status == identity.Live {
			continue
		}
		var to *store.Mod
		for _, c := range live[packageBase(strings.ToLower(m.PackageID))] {
			if out.Index(c.ID) >= 0 {
				to = nil // the list has the other copy already
				break
			}
			if c.SourceID == m.SourceID && strings.EqualFold(c.Rel, m.Rel) {
				to = c
				break
			}
			if gameVisible(c.Kind) && (to == nil || c.Kind != source.Workshop && to.Kind == source.Workshop) {
				to = c
			}
		}
		if to != nil {
			out[i] = loadout.Entry{Instance: to.ID}
		}
	}
	return out
}

// listIndex is m's place in l; a Mod gone from the disk has the place of the copy that is
// read for it (followGone), so a command that names it still finds it.
func (st *LoadoutState) listIndex(l loadout.List, m *store.Mod) int {
	if i := l.Index(m.ID); i >= 0 || m.Status == identity.Live {
		return i
	}
	return l.Index(followGone(st.Ix, loadout.List{{Instance: m.ID}})[0].Instance)
}

// localizer reads the entries of a list that are another game's own instances as this
// game sees them: this game's own Mods/ copy of the package when it has one; else the
// instance at the same folder (a link it made, or the other game's Mods/ copy in ix,
// linked in on save); else a missing entry naming the packageId, so Heal can find this
// game's copy (Core and DLCs always go this way). ix may be nil.
func (a *App) localizer(gameID string, reg *loadout.Registry, ix *Index) func(loadout.List) loadout.List {
	return func(l loadout.List) loadout.List {
		l = followGone(ix, l)
		var ids []string
		own := false
		for _, e := range l {
			if e.Instance != "" && !reg.Known(e.Instance) && (ix == nil || ix.ByID[e.Instance] == nil) {
				ids = append(ids, e.Instance)
			}
			if ix != nil && e.Instance != "" {
				if m := ix.ByID[e.Instance]; m != nil && ix.Elsewhere(m) != m {
					own = true
				}
			}
		}
		if own { // another game's Mods/ copy of a mod this game has in its own Mods/
			l = l.Clone()
			for i, e := range l {
				if m := ix.ByID[e.Instance]; m != nil {
					if o := ix.Elsewhere(m); o != m && l.Index(o.ID) < 0 {
						l[i] = loadout.Entry{Instance: o.ID}
					}
				}
			}
		}
		if len(ids) == 0 {
			return l
		}
		db := a.Store
		if ix != nil && ix.store != nil {
			db = ix.store
		}
		fs, err := db.ForeignInstances(gameID, ids)
		if err != nil || len(fs) == 0 {
			return l
		}
		var byReal map[string]string
		if ix != nil {
			byReal = map[string]string{}
			for _, m := range ix.Mods {
				if m.Status == identity.Live && m.RealPath != "" && m.Kind != source.Official {
					byReal[env.PathKey(m.RealPath)] = m.ID
				}
			}
		}
		out := l.Clone()
		for i, e := range out {
			f, ok := fs[e.Instance]
			if !ok {
				continue
			}
			if id := byReal[env.PathKey(f.RealPath)]; id != "" && !f.Official && f.RealPath != "" {
				if o := ix.Elsewhere(ix.ByID[id]); o != nil && out.Index(o.ID) < 0 {
					out[i] = loadout.Entry{Instance: o.ID}
				}
			} else if f.PackageID != "" {
				out[i] = loadout.Entry{Missing: f.PackageID}
			}
		}
		return out
	}
}

// GameMM is the environment's game major.minor version.
func (st *LoadoutState) GameMM() string {
	if st.MM != "" {
		return st.MM
	}
	return env.MajorMinor(st.Ix.Env.GameVersion)
}

// Baseline is the list of the newest version (empty if none).
func (st *LoadoutState) Baseline() loadout.List {
	if st.Latest == nil {
		return nil
	}
	return st.readList(st.Latest.Entries)
}

// Changes is the diff from the newest version to the workspace.
func (st *LoadoutState) Changes() []loadout.Change {
	return loadout.Diff(st.Baseline(), st.List, st.LineageOf)
}

// LineageOf maps an instance to its lineage.
func (st *LoadoutState) LineageOf(id string) string {
	if m := st.Ix.ByID[id]; m != nil {
		return m.LineageID
	}
	return ""
}

// Position returns the 1-based position of an instance in the workspace (0 = disabled).
func (st *LoadoutState) Position(id string) int { return st.List.Index(id) + 1 }

// FileVersionMismatch reports the ModsConfig.xml version when its major.minor differs from
// the game's: the game resets such a list on load (07 §4.1 rule 6).
func (st *LoadoutState) FileVersionMismatch() string {
	if st.File == nil {
		return ""
	}
	fv, gv := env.MajorMinor(st.File.Version), st.GameMM()
	if fv != "" && gv != "" && fv != gv {
		return st.File.Version
	}
	return ""
}

// Candidates derives the game-loadable instances (04 §1.2, 07 §4.2): live, subscribed,
// not unloadable, and located in Data/, Mods/ or the workshop — directly or via an alias.
// RimArcho's own Mods/ links do not count here; deployed instances are added separately.
func Candidates(ix *Index, aliases map[string][]store.Alias) []loadout.Candidate {
	visible := gameVisible
	kindOf := map[string]source.Kind{}
	for _, s := range ix.Sources {
		kindOf[s.ID] = s.Kind
	}
	var out []loadout.Candidate
	for _, m := range ix.Mods {
		if m.Status != identity.Live || m.Residue || m.Unloadable != "" {
			continue
		}
		c := loadout.Candidate{ID: m.ID, PackageID: m.PackageID, Lineage: m.LineageID}
		switch {
		case visible(m.Kind):
			c.Kind, c.Folder = m.Kind, m.Rel
		default:
			for _, al := range aliases[m.ID] {
				if k := kindOf[al.SourceID]; visible(k) && !managedLink(al.Rel) {
					c.Kind, c.Folder = k, al.Rel
					if k == source.Local {
						c.PackageID = gameID(m, al.Rel)
					}
					break
				}
			}
		}
		if c.Kind != "" {
			out = append(out, c)
		}
	}
	return out
}

// Loadout loads the workspace, first syncing it with ModsConfig.xml (07 §4.3). Like Index,
// the result is cached until the database or ModsConfig.xml (size, mtime) changes; a cached
// state carries no notices (they were reported when the sync happened).
func (a *App) Loadout() (*LoadoutState, error) {
	ix, err := a.Index()
	if err != nil {
		return nil, err
	}
	a.followCurrent(ix.Env.ID)
	key := a.Store.ChangeKey() + "|" + ix.Env.ID + fmt.Sprintf("|open=%d|%s", a.OpenPlan, a.PlanName)
	if ix.Env.UserDataRoot != "" {
		if fi, err := os.Stat(env.ModsConfigPath(ix.Env.UserDataRoot)); err == nil {
			key += fmt.Sprintf("|%d|%d", fi.Size(), fi.ModTime().UnixNano())
		}
	}
	if a.storedWorkspace && a.stKey != key {
		key += "|stored"
	}
	if a.stCache != nil && a.stKey == key && a.stCache.Ix == ix {
		c := *a.stCache
		c.op = nil
		c.leaveOut = nil
		c.inTheWay = nil
		c.envBroken, c.gone = nil, nil
		c.MM = a.GameVersion
		c.Notices = nil
		c.List, c.Groups = c.List.Clone(), c.Groups.Clone()
		ws := *c.WS
		c.WS = &ws
		a.Store.MM = c.GameMM()
		return &c, nil
	}
	st, err := a.loadLoadout()
	if err != nil {
		return nil, err
	}
	st.MM = a.GameVersion
	a.Store.MM = st.GameMM() // fact queries read this game version's analysis
	// Syncing may have written; key the cache on the state after it.
	key = a.Store.ChangeKey() + key[strings.Index(key, "|"):]
	if ix2, err := a.Index(); err == nil && ix2 == ix {
		a.stCache, a.stKey = st, key
	} else {
		a.stCache = nil
	}
	return st, nil
}

// LoadoutKey validates the cached state, including ModsConfig.xml changes. Views
// can retain derived rows without hiding an external edit to the game file.
func (a *App) LoadoutKey() (string, error) {
	if _, err := a.Loadout(); err != nil {
		return "", err
	}
	return a.stKey + "|" + a.GameVersion, nil
}

func (a *App) loadLoadout() (*LoadoutState, error) {
	if a.storedWorkspace {
		st, err := a.storedLoadout()
		if st == nil && err == nil {
			err = errors.New("no list")
		}
		return st, err
	}
	if a.workspaceSnapshot {
		st, err := a.storedLoadout()
		if err != nil {
			return nil, err
		}
		if st != nil {
			mcs, err := a.Store.ModsConfigStateAt(st.Ix.Env.UserDataRoot)
			if err != nil {
				return nil, err
			}
			if st.File == nil || bytes.Equal(loadout.Hash(st.File.Raw), mcs.Seen) {
				return st, nil
			}
			// External changes still import through guarded sync. Ordinary page
			// reads of persisted state never take a writer or launch lock.
		}
		// First use has no persisted list yet; initialise it through normal sync.
	}
	st := &LoadoutState{}
	if err := a.sync(st); err != nil {
		return nil, err
	}
	return st, nil
}

func (a *App) storedLoadout() (*LoadoutState, error) {
	now := a.Now().UTC()
	ix, err := a.Index()
	if err != nil {
		return nil, err
	}
	plan, err := a.planFor(ix.Env.ID)
	if err != nil || plan == nil {
		return nil, err
	}
	reg, aliases, all, deploy, err := a.registry(ix)
	if err != nil {
		return nil, err
	}
	ws, err := a.Store.Workspace(plan.ID)
	if err != nil {
		return nil, err
	}
	latest, err := a.Store.LatestVersion(plan.ID)
	if err != nil {
		return nil, err
	}
	if ws == nil {
		ws = &store.Workspace{PlanID: plan.ID, Entries: loadout.List(nil).Encode(), Updated: now}
		if latest != nil {
			ws.Entries, ws.Groups, ws.OriginVersion, ws.OriginKind = latest.Entries, latest.Groups, latest.N, latest.Source
		}
	}
	st := &LoadoutState{Ix: ix, Plan: plan, Reg: reg, Aliases: aliases, cands: all, deploy: deploy, WS: ws, Latest: latest, localize: a.localizer(ix.Env.GameID, reg, ix)}
	st.List, st.Groups = st.readList(ws.Entries), loadout.DecodeGroups(ws.Groups)
	if ix.Env.UserDataRoot != "" {
		st.FilePath = env.ModsConfigPath(ix.Env.UserDataRoot)
		st.File, st.FileErr = loadout.ReadModsConfig(st.FilePath)
		if errors.Is(st.FileErr, os.ErrNotExist) {
			st.FileErr = nil
		}
	}
	return st, nil
}

// registry builds the environment's instance registry (07 §4.2): the game-loadable
// instances plus the ones RimArcho deploys into Mods/.
func (a *App) registry(ix *Index) (*loadout.Registry, map[string][]store.Alias, []loadout.Candidate, map[string]bool, error) {
	aliases, err := a.Store.AllAliases(ix.Env.GameID)
	if err != nil {
		return nil, nil, nil, nil, err
	}
	deploy, err := a.deploySet(ix, aliases)
	if err != nil {
		return nil, nil, nil, nil, err
	}
	all := Candidates(ix, aliases)
	for _, m := range ix.Mods { // index order keeps the registry deterministic
		if deploy[m.ID] {
			all = append(all[:len(all):len(all)], deployCandidate(m))
		}
	}
	reg := sharedRegistry(all)
	return reg, aliases, reg.Given(), deploy, nil
}

func (a *App) sync(st *LoadoutState) error {
	// Readers may spend time measuring before they need a write. Do not hold the
	// handoff lock across that work. Rebuild the registry and reread ModsConfig
	// under the guard, so a read overtaken by replacement cannot sync old IDs back.
	now := a.Now().UTC()
	lock := a.lockLaunch
	if a.tryWorkspaceSync {
		lock = a.tryLaunch
	}
	unlock, err := lock()
	if err != nil {
		return err
	}
	defer unlock()
	ix, err := a.Index()
	if err != nil {
		return err
	}
	reg, aliases, all, deploy, err := a.registry(ix)
	if err != nil {
		return err
	}
	*st = LoadoutState{Ix: ix, Reg: reg, Aliases: aliases, cands: all, deploy: deploy, localize: a.localizer(ix.Env.GameID, reg, ix)}
	return a.syncLocked(st, now)
}

func (a *App) syncLocked(st *LoadoutState, now time.Time) error {
	e := st.Ix.Env
	if e.UserDataRoot != "" {
		st.FilePath = env.ModsConfigPath(e.UserDataRoot)
		st.File, st.FileErr = loadout.ReadModsConfig(st.FilePath)
		if errors.Is(st.FileErr, os.ErrNotExist) {
			st.FileErr = nil
		}
	}
	var h []byte
	var fileList loadout.List
	otherCopies := ""
	if st.File != nil {
		h = loadout.Hash(st.File.Raw)
		var res []loadout.Resolution
		fileList, res = st.Reg.FromTokens(st.File.Active)
		otherCopies = leftOutCopies(st.Ix, st.Reg, res)
	}
	mcs, err := a.Store.ModsConfigStateAt(e.UserDataRoot)
	if err != nil {
		return err
	}
	if err := a.finishGameWrite(e.UserDataRoot, mcs, h, now); err != nil {
		return err
	}
	// A game without a current list gets its own first (07 §1.4) before the list this
	// session has open counts: a new Game Config's copied ModsConfig.xml is its first list,
	// never an outside change of the open one (VM 2026-12-03).
	var plan *store.Plan
	firstUse := a.Store.CurrentPlanID(e.ID) == 0
	if !firstUse {
		if plan, err = a.planFor(e.ID); err != nil {
			return err
		}
	} else if a.OpenPlan == 0 && a.PlanName != "" {
		// --plan is resolved before anything is written: a mistyped name creates no list.
		if _, err := a.findPlan(a.PlanName); err != nil {
			return err
		}
	}
	if plan == nil {
		if plan, err = a.adoptPlan(st, mcs, h); err != nil {
			return err
		}
	}
	if plan == nil {
		// No ModsConfig.xml: the game would load Core and the installed DLC, so that is the
		// first list, for any saves folder (a new player who never started the game, VM
		// 2026-11-23: an empty list launched without Core).
		if st.File == nil {
			fileList = emptyEnvironmentList(st.Ix)
		}
		// First use (07 §1.4): ModsConfig.xml becomes a new list, current in this game.
		name := a.firstPlanName(e)
		p, err := a.Store.CreatePlan(e.ID, name, now)
		if err != nil {
			// Another process may have just made it.
			if p, _ = a.Store.PlanByName(name); p == nil {
				return err
			}
			plan = p
		} else {
			plan = p
			if err := a.Store.SetCurrentPlan(e.ID, plan.ID); err != nil {
				return err
			}
			v := &store.Version{Created: now, Source: "import", Entries: fileList.Encode()}
			if st.File != nil {
				v.GameVersion = st.File.Version
				v.Note = "ModsConfig.xml"
			} else {
				v.Note = "no ModsConfig.xml"
			}
			n, err := a.Store.AddVersion(plan.ID, v)
			if err != nil {
				return err
			}
			ws := &store.Workspace{PlanID: plan.ID, Entries: fileList.Encode(), OriginVersion: n, OriginKind: "import", Updated: now}
			if err := a.Store.SetWorkspace(ws); err != nil {
				return err
			}
			// The file is not marked as seen here: the check below finds it equal to this
			// import, or — when another plan sharing the folder wrote it and it changed
			// since — an external change of that plan (07 §4.3).
			st.Notices = append(st.Notices, fmt.Sprintf("imported ModsConfig.xml as v%d: %d entries", n, len(fileList))+otherCopies)
		}
	}
	st.Plan = plan
	if st.File != nil && !bytes.Equal(h, mcs.Seen) {
		if bytes.Equal(h, mcs.Written) { // none after a reset (holdReset)
			mcs.Seen = h
		} else if err := a.attributeExternal(st, mcs, h, now); err != nil {
			return err
		}
		if err := a.Store.SetModsConfigStateAt(e.UserDataRoot, mcs); err != nil {
			return err
		}
	}
	if firstUse { // the game has its list now: the session's open list again
		if p, err := a.planFor(e.ID); err != nil {
			return err
		} else if p != nil {
			plan, st.Plan = p, p
		}
	}
	ws, err := a.planWorkspace(plan)
	if err != nil {
		return err
	}
	st.WS = ws
	st.List, st.Groups = st.readList(ws.Entries), loadout.DecodeGroups(ws.Groups)
	st.Latest, err = a.Store.LatestVersion(plan.ID)
	return err
}

// adoptPlan picks the current list of a game that has none yet, from the lists other
// games already have (they are shared, 07 §1.4): the list that last wrote this game's
// ModsConfig.xml when the file is still what it wrote, else — with no ModsConfig.xml —
// the most recently changed list. nil: import the file as a new list.
func (a *App) adoptPlan(st *LoadoutState, mcs *store.ModsConfigState, h []byte) (*store.Plan, error) {
	e := st.Ix.Env
	var p *store.Plan
	switch {
	case st.File != nil:
		if mcs.WriterPlan == 0 || !bytes.Equal(h, mcs.Written) {
			return nil, nil
		}
		var err error
		if p, err = a.Store.PlanByID(mcs.WriterPlan); err != nil || p == nil {
			return nil, err
		}
	default:
		if a.Saves(e) == SavesOwn {
			return nil, nil
		}
		ps, err := a.Store.Plans()
		if err != nil {
			return nil, err
		}
		for _, q := range ps {
			if p == nil || q.Updated.After(p.Updated) {
				p = q
			}
		}
		if p == nil {
			return nil, nil
		}
	}
	return p, a.Store.SetCurrentPlan(e.ID, p.ID)
}

// firstPlanName names the list imported on a game's first use: "default", else the
// game's name, else that name numbered.
func (a *App) firstPlanName(e *env.Environment) string {
	taken := func(n string) bool { p, _ := a.Store.PlanByName(n); return p != nil && strings.EqualFold(p.Name, n) }
	if !taken(store.DefaultPlanName) {
		return store.DefaultPlanName
	}
	return store.UniquePlanName(e.Name, taken)
}

// planWorkspace returns a plan's workspace; a plan without one (only versions) starts
// from its newest version.
func (a *App) planWorkspace(p *store.Plan) (*store.Workspace, error) {
	ws, err := a.Store.Workspace(p.ID)
	if err != nil || ws != nil {
		return ws, err
	}
	ws = &store.Workspace{PlanID: p.ID, Updated: a.Now().UTC()}
	latest, err := a.Store.LatestVersion(p.ID)
	if err != nil {
		return nil, err
	}
	if latest != nil {
		ws.Entries, ws.Groups, ws.OriginVersion, ws.OriginKind = latest.Entries, latest.Groups, latest.N, latest.Source
	} else {
		ws.Entries = loadout.List(nil).Encode()
	}
	return ws, a.Store.SetWorkspace(ws)
}

// EditResult describes a workspace edit.
type EditResult struct {
	State   *LoadoutState // after the edit
	Before  loadout.List
	Changes []loadout.Change // before → after
	Notes   []string
	// LeftOut: what a batch enable could not enable, each with the reason (Enable).
	LeftOut []LeftOut
	// Elsewhere: an undo or redo of a step another RimArcho process made while this one was
	// open (07 §3.1); the surfaces say so.
	Elsewhere bool
}

// previewEdit runs f on the open plan as edit would and reports the result without storing
// anything: State is a copy whose List is the edited one. The after-sort steps show it
// before the player applies them (16 §6.1).
func (a *App) previewEdit(f func(st *LoadoutState, l loadout.List) (loadout.List, []string, error)) (*EditResult, error) {
	st, err := a.Loadout()
	if err != nil {
		return nil, err
	}
	before := st.List.Clone()
	state := *st // st can be the state kept for the next reader (Loadout)
	after, notes, err := editGroups(&state, f)
	if err != nil {
		return nil, err
	}
	state.List = after
	return &EditResult{State: &state, Before: before, Notes: notes, Changes: loadout.Diff(before, after, st.LineageOf)}, nil
}

// editOrPreview is edit, or previewEdit when dry.
func (a *App) editOrPreview(dry bool, op string, f func(st *LoadoutState, l loadout.List) (loadout.List, []string, error)) (*EditResult, error) {
	if dry {
		return a.previewEdit(f)
	}
	return a.edit(op, f)
}

// edit applies f to the workspace, recording an undo step.
func (a *App) edit(op string, f func(st *LoadoutState, l loadout.List) (loadout.List, []string, error)) (*EditResult, error) {
	return a.editStaged(op, nil, f)
}

func (a *App) editStaged(op string, staged *string, f func(st *LoadoutState, l loadout.List) (loadout.List, []string, error)) (*EditResult, error) {
	return a.editOrigin(op, staged, nil, f)
}

// editOrigin is editStaged with origin, when set, adjusting the workspace's origin in the
// same transaction as the edit.
func (a *App) editOrigin(op string, staged *string, origin func(ws *store.Workspace), f func(st *LoadoutState, l loadout.List) (loadout.List, []string, error)) (*EditResult, error) {
	unlock, err := a.lockLaunch()
	if err != nil {
		return nil, err
	}
	defer unlock()

	st, err := a.Loadout()
	if err != nil {
		return nil, err
	}
	before, groups := st.List.Clone(), st.Groups
	stored := false
	defer func() { // st can be the state kept for the next reader (Loadout): a refused edit leaves it
		if !stored {
			st.Groups = groups
		}
	}()
	after, notes, err := editGroups(st, f)
	if err != nil {
		return nil, err
	}
	r := &EditResult{Before: before, Notes: notes}
	if groups := st.Groups.Encode(); !after.Equal(before) || staged != nil || groups != st.WS.Groups {
		ws := *st.WS
		ws.Entries, ws.Groups, ws.Updated = after.Encode(), groups, a.Now().UTC()
		if ws.OriginKind == "checkout" {
			ws.OriginKind = "edited"
		}
		if origin != nil {
			origin(&ws)
		}
		// History keeps stored identities; before is localized to the current game.
		if err := a.editWorkspace(&ws, st.WS.Entries, op, staged); err != nil {
			return nil, err
		}
		st.WS, st.List = &ws, after
	}

	stored = true
	r.State = st
	r.Changes = loadout.Diff(before, st.List, st.LineageOf)
	return r, nil
}

// Placement says where enable/move put an entry.
type Placement struct {
	At     int    // 1-based position; 0 = unset
	Before string // reference
	After  string
	Delta  int // move only: -n up, +n down
	// Group: the group the Mod goes into there (0: none); nil: what the position says
	// (joinAt).
	Group *int
}

func (p Placement) set() bool { return p.At > 0 || p.Before != "" || p.After != "" || p.Delta != 0 }

// target computes the insertion index (0-based, in l without the moving entry).
func (p Placement) target(st *LoadoutState, l loadout.List, cur int) (int, error) {
	anchor := func(ref string) (int, error) {
		m, err := st.Ix.ResolveOne(ref)
		if err != nil {
			return 0, err
		}
		i := st.listIndex(l, m)
		if i < 0 {
			return 0, fmt.Errorf("%s is not enabled", st.Ix.Ref(m.ID))
		}
		return i, nil
	}
	switch {
	case p.At > 0:
		return min(p.At-1, len(l)), nil
	case p.Before != "":
		return anchor(p.Before)
	case p.After != "":
		i, err := anchor(p.After)
		return i + 1, err
	case p.Delta != 0:
		return max(0, min(cur+p.Delta, len(l))), nil
	}
	return len(l), nil
}

func remove(l loadout.List, i int) loadout.List { return append(l[:i:i], l[i+1:]...) }

func insert(l loadout.List, i int, e loadout.Entry) loadout.List {
	l = append(l, loadout.Entry{})
	copy(l[i+1:], l[i:])
	l[i] = e
	return l
}

// whyNotLoadable explains why an instance cannot go into a Loadout ("" if it can).
func whyNotLoadable(st *LoadoutState, m *store.Mod) string {
	cause, winner := UnloadableCause(st, m)
	switch cause {
	case CauseGone:
		return "it is a tombstone (no longer on disk)"
	case CauseAboutRenamed:
		return "unloadable: " + m.Unloadable + " (About.xml was renamed; the game cannot load it)"
	case CauseUnsubscribed:
		return "residue: the workshop folder is no longer subscribed, the game ignores it"
	case CauseNotInSubscriptions:
		return "residue (unconfirmed): Steam's workshop manifest does not list it as subscribed, and the Steam client was not running to ask"
	case CauseNotRead:
		return fmt.Sprintf("the game does not load mods from src:%s; link or copy it into Mods/", m.SourceLabel)
	case CauseDuplicate:
		why := "pkg.duplicate-installed: another copy with packageId " + m.PackageID + " in the same place wins (the game ignores this one)"
		if winner != "" {
			why += "; it loads " + finding.Inst(winner)
		}
		return why
	}
	return ""
}

// unloadableNext is what to do about a Mod the game cannot load, for an enable refusal
// ("" when nothing helps): a Workshop folder Steam's manifest does not list yet is most often
// a fresh subscription Steam has not finished, where resubscribing changes nothing.
func unloadableNext(st *LoadoutState, m *store.Mod) string {
	switch c, _ := UnloadableCause(st, m); c {
	case CauseUnsubscribed, CauseNotInSubscriptions:
		return "if Steam is still downloading it, let it finish, then rescan (archo scan)"
	case CauseGone:
		return "rescan (archo scan)"
	}
	return ""
}

// inWords names the copies s refers to by @{id} in words, for a message that is not a
// finding (findings keep the tokens for each surface to render): the reference, the name and
// where the copy is, so two copies of one name can be told apart.
func (st *LoadoutState) inWords(s string) string {
	return finding.Expand(s, func(id string) string { return CopyWords(st.Ix, id) })
}

// CopyWords is a copy of a Mod in words: "#ref name (Workshop id)", or with its source and
// folder, "#ref name (monitor, ArchoMonitor-0.14.1)".
func CopyWords(ix *Index, id string) string {
	m := ix.ByID[id]
	if m == nil {
		return "another copy"
	}
	where := m.SourceLabel + ", " + m.Rel
	if w := m.WorkshopID(); w != "" && m.Kind == source.Workshop {
		where = "Workshop " + w
	}
	return ix.Ref(id) + " " + m.DisplayName() + " (" + where + ")"
}

// Why the game cannot load a Mod (UnloadableCause, mod.unloadable): each item names its own
// cause (GitHub #59).
const (
	CauseGone               = "gone"           // the folder is no longer on disk
	CauseAboutRenamed       = "about-renamed"  // About.xml renamed (hidden, or a backup version)
	CauseUnsubscribed       = "unsubscribed"   // Steam says it is no longer subscribed
	CauseNotInSubscriptions = "not-subscribed" // only the manifest says so; Steam was not running to ask
	CauseNotRead            = "not-read"       // a folder the game does not read, not linked into Mods/
	CauseDuplicate          = "duplicate"      // another copy with the same packageId wins
)

// UnloadableCause is why the game cannot load m ("" when it can), and for a duplicate the
// copy the game loads instead ("" when it is not known).
func UnloadableCause(st *LoadoutState, m *store.Mod) (cause, winner string) {
	switch {
	case m.Status != identity.Live:
		return CauseGone, ""
	case m.Unloadable != "":
		return CauseAboutRenamed, ""
	case m.Residue && m.ResidueUnconfirmed:
		return CauseNotInSubscriptions, ""
	case m.Residue:
		return CauseUnsubscribed, ""
	case !st.Reg.Known(m.ID) && !st.Deployable(m):
		return CauseNotRead, ""
	case !st.regWith(m.ID).Loadable(m.ID):
		return CauseDuplicate, st.regWith(m.ID).Winner(m.ID)
	}
	return "", ""
}

// Enable adds instances to the workspace (07 §2.1). One Mod the game cannot load, or a
// second copy of an enabled package, is refused with the reason. Several at once (select all)
// enable what can be enabled, one copy per package, and leave the others out: EditResult's
// LeftOut names each with the reason a single enable gives; when none can be, the first
// reason is the error.
func (a *App) Enable(refs []string, p Placement) (*EditResult, error) {
	var left []LeftOut
	r, err := a.edit("enable", func(st *LoadoutState, l loadout.List) (loadout.List, []string, error) {
		out, notes, lo, err := a.enableListLeaving(st, l, refs, p, len(refs) > 1)
		left = lo
		return out, notes, err
	})
	if r != nil {
		r.LeftOut = left
	}
	return r, err
}

// LeftOut is a Mod a batch enable left out, and why.
type LeftOut struct {
	ID, Ref, Name, Why string
}

// leftOut is m with the reason a single enable gives for refusing it.
func leftOut(st *LoadoutState, m *store.Mod, err error) LeftOut {
	ref := st.Ix.Ref(m.ID)
	why := strings.TrimPrefix(strings.TrimPrefix(err.Error(), "cannot enable "+ref+": "), "Can't enable "+ref+": ")
	return LeftOut{ID: m.ID, Ref: ref, Name: m.DisplayName(), Why: why}
}

func (x LeftOut) note() string { return "left out " + x.Ref + " " + x.Name + ": " + x.Why }

func (a *App) enableList(st *LoadoutState, l loadout.List, refs []string, p Placement) (loadout.List, []string, error) {
	out, notes, _, err := a.enableListLeaving(st, l, refs, p, false)
	return out, notes, err
}

// enableListLeaving is enableList; with leave, a Mod it cannot enable is left out (and named)
// instead of refusing the whole batch, unless it can enable none.
func (a *App) enableListLeaving(st *LoadoutState, l loadout.List, refs []string, p Placement, leave bool) (loadout.List, []string, []LeftOut, error) {
	var notes []string
	var left []LeftOut
	var first error
	at := -1
	placed := 0 // without a position: appended here, then placed by the constraints
	refuse := func(m *store.Mod, err error) error {
		if !leave {
			return err
		}
		if first == nil {
			first = err
		}
		lo := leftOut(st, m, err)
		left, notes = append(left, lo), append(notes, lo.note())
		return nil
	}
	enabled, inserted := 0, 0
	for _, ref := range refs {
		m, err := st.Ix.ResolveOne(ref)
		if err != nil {
			return nil, nil, nil, err
		}
		if why := whyNotLoadable(st, m); why != "" {
			if next := unloadableNext(st, m); next != "" {
				why += "; " + next
			}
			if err := refuse(m, fmt.Errorf("Can't enable %s: %s", st.Ix.Ref(m.ID), st.inWords(why))); err != nil {
				return nil, nil, nil, err
			}
			continue
		}
		if l.Index(m.ID) >= 0 {
			notes = append(notes, st.Ix.Ref(m.ID)+" is already enabled")
			continue
		}
		if o := twinOf(st, l, m); o != nil {
			if err := refuse(m, twinRefusal(st, m, o)); err != nil {
				return nil, nil, nil, err
			}
			continue
		}
		enabled++
		if p.set() && at < 0 {
			if at, err = p.target(st, l, len(l)); err != nil {
				return nil, nil, nil, err
			}
		}
		var in bool
		if l, at, in = takeMissing(st, l, m, at); in {
			continue
		}
		if !p.set() {
			l = append(l, loadout.Entry{Instance: m.ID})
			placed++
			continue
		}
		l = insert(l, at, loadout.Entry{Instance: m.ID})
		at++
		inserted++
	}
	if inserted > 0 {
		st.joinAt(l, at-inserted, at, p.Group)
	}
	if first != nil && enabled == 0 {
		return nil, nil, nil, first // nothing could be enabled: the first reason
	}
	if placed > 0 {
		if len(st.Groups) > 0 {
			slices.SortStableFunc(l[len(l)-placed:], func(x, y loadout.Entry) int {
				return st.Groups.Behind(st.EntryKey(x)) - st.Groups.Behind(st.EntryKey(y))
			})
		}
		// The latest position the sort constraints allow (07 §2.1, order.Place), in its group.
		in, err := a.SortInput(st, l)
		if err != nil {
			return nil, nil, nil, err
		}
		out := make(loadout.List, 0, len(l))
		for _, i := range order.PlaceIn(in, len(l)-placed, st.Groups) {
			out = append(out, l[i])
		}
		l = out
	}
	return l, notes, left, nil
}

// twinOf is the enabled Mod with m's packageId (nil: none): the game keeps only one of the two.
// The list is asked too, not only the registry, which does not know a copy that a batch
// enabled just now and that only a save links into Mods/.
func twinOf(st *LoadoutState, l loadout.List, m *store.Mod) *store.Mod {
	for _, o := range st.regWith(m.ID).SamePackage(m.ID) {
		if l.Index(o.ID) >= 0 {
			return st.Ix.ByID[o.ID]
		}
	}
	for _, e := range l {
		if o := st.Ix.ByID[e.Instance]; o != nil && o.ID != m.ID && m.PackageID != "" && strings.EqualFold(o.PackageID, m.PackageID) {
			return o
		}
	}
	return nil
}

func twinRefusal(st *LoadoutState, m, o *store.Mod) error {
	return fmt.Errorf("cannot enable %s: %s with the same packageId %s is enabled; the game keeps only one (archo swap %s %s)",
		st.Ix.Ref(m.ID), st.Ix.Ref(o.ID), m.PackageID, st.Ix.Ref(o.ID), st.Ix.Ref(m.ID))
}

// HasPlace: the list keeps a place for a Mod that is not enabled, in its group or as the
// entry that stands for its package while no copy is installed: enabling it goes there.
func (st *LoadoutState) HasPlace(id string) bool {
	m := st.Ix.ByID[id]
	if m == nil {
		return false
	}
	x, _ := st.Groups.Of(st.EntryKey(loadout.Entry{Instance: id}))
	return x != nil || len(missingOf(st, st.List, m)) > 0
}

// missingOf are the places of the entries without an installed copy that name m's package.
func missingOf(st *LoadoutState, l loadout.List, m *store.Mod) (at []int) {
	for i, e := range l {
		if e.Missing != "" && st.Reg.Resolve(e.Missing).Instance == "" && strings.TrimSuffix(e.Missing, "_steam") == m.PackageID {
			at = append(at, i)
		}
	}
	return at
}

// takeMissing puts m in place of the missing entry of its package (in: it did). With a place
// of its own (at, 0-based; negative: none) m is still to go there, and the missing entry only
// leaves; at is then that place in the list returned. A list names a package once.
func takeMissing(st *LoadoutState, l loadout.List, m *store.Mod, at int) (out loadout.List, to int, in bool) {
	gone := missingOf(st, l, m)
	if at < 0 && len(gone) > 0 {
		l[gone[0]], gone, in = loadout.Entry{Instance: m.ID}, gone[1:], true
	}
	for _, i := range slices.Backward(gone) {
		l = remove(l, i)
		if i < at {
			at--
		}
	}
	return l, at, in
}

// Disable removes instances (or missing entries named by a packageId) from the workspace.
func (a *App) Disable(refs []string) (*EditResult, error) {
	return a.edit("disable", func(st *LoadoutState, l loadout.List) (loadout.List, []string, error) {
		var notes []string
		was := st.packageKeys(l)
		for _, ref := range refs {
			ms, err := st.Ix.Resolve(ref)
			pkg, isPkg := PackageRef(ref)
			if err != nil && isPkg {
				ms, err = nil, nil
			}
			if err != nil {
				return nil, nil, err
			}
			found := false
			for _, m := range ms {
				if i := l.Index(m.ID); i >= 0 {
					l, found = remove(l, i), true
				}
			}
			if isPkg && pkg != "" {
				for i := len(l) - 1; i >= 0; i-- {
					if l[i].Missing == pkg || l[i].Missing == pkg+"_steam" {
						l, found = remove(l, i), true
					}
				}
			}
			if !found {
				notes = append(notes, ref+" was not enabled")
			}
		}
		st.Groups.Leave(was, st.packageKeys(l))
		return l, notes, nil
	})
}

// Move repositions one enabled instance.
func (a *App) Move(ref string, p Placement) (*EditResult, error) {
	if !p.set() {
		return nil, errors.New("say where: --to <n>, --before <ref>, --after <ref>, --up or --down")
	}
	return a.edit("move", func(st *LoadoutState, l loadout.List) (loadout.List, []string, error) {
		m, err := st.Ix.ResolveOne(ref)
		if err != nil {
			return nil, nil, err
		}
		cur := st.listIndex(l, m)
		if cur < 0 {
			return nil, nil, fmt.Errorf("%s is not enabled (archo enable %s)", st.Ix.Ref(m.ID), st.Ix.Ref(m.ID))
		}
		rest := remove(l.Clone(), cur)
		at, err := p.target(st, rest, cur)
		if err != nil {
			return nil, nil, err
		}
		out := insert(rest, at, l[cur])
		st.joinAt(out, at, at+1, p.Group)
		return out, nil, nil
	})
}

// Swap replaces an enabled instance by another instance of the same lineage, or by another
// Workshop item with the same package id (07 §2.1; 04 §2.1 since 2026-12-10).
func (a *App) Swap(ref, with string) (*EditResult, error) {
	return a.edit("swap", func(st *LoadoutState, l loadout.List) (loadout.List, []string, error) {
		m, err := st.Ix.ResolveOne(ref)
		if err != nil {
			return nil, nil, err
		}
		i := st.listIndex(l, m)
		var other *store.Mod
		if with != "" {
			if other, err = st.Ix.ResolveOne(with); err != nil {
				return nil, nil, err
			}
		}
		if i < 0 && other != nil && l.Index(other.ID) >= 0 {
			m, other, i = other, m, l.Index(other.ID) // either order works
		}
		if i < 0 {
			return nil, nil, fmt.Errorf("%s is not enabled", st.Ix.Ref(m.ID))
		}
		if other == nil {
			var cands []*store.Mod
			for _, o := range st.Ix.ByLineage[m.LineageID] {
				if o.ID != m.ID && whyNotLoadable(st, o) == "" {
					cands = append(cands, o)
				}
			}
			switch len(cands) {
			case 0:
				return nil, nil, fmt.Errorf("%s has no other loadable instance in %s", st.Ix.Ref(m.ID), st.Ix.LRef(m.LineageID))
			case 1:
				other = cands[0]
			default:
				return nil, nil, &Ambiguous{Ref: st.Ix.LRef(m.LineageID), Mods: cands}
			}
		}
		if err := swapRefusal(st, m, other); err != nil {
			return nil, nil, err
		}
		l[i] = loadout.Entry{Instance: other.ID}
		return l, nil, nil
	})
}

// TakePlace puts a Mod that is not enabled in the place of an enabled one with its package
// ID, whatever their lineages: disable + enable as one step. The game loads only one of the two.
func (a *App) TakePlace(id, with string) (*EditResult, error) {
	return a.edit("swap", func(st *LoadoutState, l loadout.List) (loadout.List, []string, error) {
		old, m, i := st.Ix.ByID[id], st.Ix.ByID[with], l.Index(id)
		if old == nil || m == nil || i < 0 || l.Index(with) >= 0 || m.PackageID == "" || !strings.EqualFold(old.PackageID, m.PackageID) {
			return nil, nil, fmt.Errorf("%s cannot take the place of %s", st.Ix.Ref(with), st.Ix.Ref(id))
		}
		if why := swapBlocker(st, m, old); why != "" {
			return nil, nil, fmt.Errorf("cannot swap in %s: %s", st.Ix.Ref(with), st.inWords(why))
		}
		l[i] = loadout.Entry{Instance: with}
		return l, nil, nil
	})
}

// samePackageWorkshopItems: two Workshop items with one package id, which the game treats as
// interchangeable but RimArcho keeps as two Mods (04 §2.1).
func samePackageWorkshopItems(m, other *store.Mod) bool {
	return m.Kind.WorkshopLike() && other.Kind.WorkshopLike() && m.PackageID != "" &&
		strings.EqualFold(m.PackageID, other.PackageID) && identity.OtherWorkshopItem(m.WorkshopID(), other.WorkshopID())
}

// swapRefusal is why Swap does not put other in m's place (nil: it does).
func swapRefusal(st *LoadoutState, m, other *store.Mod) error {
	if other.LineageID != m.LineageID && !samePackageWorkshopItems(m, other) {
		return fmt.Errorf("%s and %s are not in the same lineage (archo lineage merge, or disable + enable)", st.Ix.Ref(m.ID), st.Ix.Ref(other.ID))
	}
	if why := swapBlocker(st, other, m); why != "" {
		return fmt.Errorf("cannot swap in %s: %s", st.Ix.Ref(other.ID), st.inWords(why))
	}
	return nil
}

// SortResult is the outcome of Sort.
type SortResult struct {
	SortNotices
	State  *LoadoutState
	Input  order.Input
	Result order.Result
	Sorted loadout.List
	// Groups are the list's groups after the sort: which Mods it put outside theirs, and why.
	Groups  loadout.Groups `json:"-"`
	Changes []loadout.Change
	Applied bool
	// Before is the list as it was before an applied sort: what "View changes" sets beside
	// the sorted one (GitHub #82). Nil for a dry run.
	Before loadout.List `json:"-"`
	// MonitorSkipped says why the sort did not add Archo Monitor although monitor.default
	// is on and it is installed (no Harmony, Mods/ cannot hold links); "" otherwise.
	MonitorSkipped string `json:"monitorSkipped,omitempty"`
	// Contests: same-target XML patches among the list's Mods (08 §1.6), information only:
	// the sort does not order for them. ContestNote says why there are none to read
	// (ContestNoAnalysis); "" otherwise.
	Contests    []PatchContest `json:"-"`
	Unsorted    loadout.List   `json:"-"` // the list sorted, with what the sort added (Core, Archo Monitor)
	ContestNote string         `json:"contestNote,omitempty"`
}

// sortMonitor puts the newest installed Archo Monitor right after Harmony when
// monitor.default is on and the list has none (07 §1.5, 08 §1.1): a sort applies the setting
// every time, also after the player took the monitor out. why says why it could not go in.
func (a *App) sortMonitor(st *LoadoutState, l loadout.List) (loadout.List, string) {
	if !a.MonitorDefault() {
		return l, ""
	}
	for _, e := range l {
		if IsMonitor(st.Ix.ByID[e.Instance]) {
			return l, ""
		}
	}
	ms := monitorInstances(st.Ix)
	if len(ms) == 0 {
		return l, ""
	}
	at, why := a.monitorSlot(st.Ix, l, ms[0].Mod)
	switch {
	case why == "":
		return insert(l.Clone(), at, loadout.Entry{Instance: ms[0].Mod.ID}), ""
	case at < 0 && strings.HasPrefix(why, "no Harmony"):
		return l, MonitorNoHarmony
	default:
		return l, MonitorNoLinks
	}
}

// Why a sort could not add Archo Monitor (SortResult.MonitorSkipped; view translates them).
const (
	MonitorNoHarmony = "the list has no Harmony, which it needs"
	MonitorNoLinks   = "Mods/ is on a FAT or exFAT drive, which cannot hold the link it needs"
)

// Community loads community rules from <home>/cache/communityRules.json (08 §2.3).
func (a *App) Community() order.Community {
	c, err := loadCommunity(filepath.Join(a.Home, "cache", "communityRules.json"))
	if err != nil {
		return nil
	}
	return c
}

// SortInput builds the constraint input for a list.
func (a *App) SortInput(st *LoadoutState, l loadout.List) (order.Input, error) {
	in := order.Input{GameMM: st.GameMM(), Community: a.Community(), Observed: st.Ix.Observed()}
	var enabled []*store.Mod
	for _, e := range l {
		if m := st.Ix.ByID[e.Instance]; m != nil {
			enabled = append(enabled, m)
		}
	}
	if err := a.Store.LoadDecls(enabled); err != nil {
		return in, err
	}
	for _, e := range l {
		if e.Instance == "" {
			in.Nodes = append(in.Nodes, order.Node{PackageID: strings.TrimSuffix(e.Missing, "_steam")})
			continue
		}
		m := st.Ix.ByID[e.Instance]
		if m == nil {
			in.Nodes = append(in.Nodes, order.Node{Instance: e.Instance})
			continue
		}
		d := m.Decl()
		in.Nodes = append(in.Nodes, order.Node{Instance: m.ID, PackageID: m.PackageID, Lineage: m.LineageID, Decl: &d})
	}
	in.Replacements = a.sortReplacements(st, in.Nodes, enabled)
	tr, err := a.sortTranslations(st, in.Nodes)
	if err != nil {
		return in, err
	}
	in.Translations = tr
	rules, err := a.Store.Rules(st.Ix.Env.ID)
	if err != nil {
		return in, err
	}
	for _, r := range rules {
		in.Rules = append(in.Rules, order.Rule{ID: r.ID, Kind: r.Kind, A: r.A, B: r.B, Target: r.Target})
	}
	return in, nil
}

// sortReplacements: for each required package no list entry has, the enabled mods the
// player's replaces rules or Use This Instead name as its replacement (order.Input.Replacements,
// 08 §1.1).
func (a *App) sortReplacements(st *LoadoutState, nodes []order.Node, enabled []*store.Mod) map[string][]string {
	inList := map[string]bool{}
	for _, nd := range nodes {
		inList[dependencyPackage(nd.PackageID)] = true
	}
	activeByPkg := map[string][]*store.Mod{}
	for _, m := range enabled {
		p := dependencyPackage(m.PackageID)
		activeByPkg[p] = append(activeByPkg[p], m)
	}
	ix := a.newDependencyIndex(st, activeByPkg)
	var out map[string][]string
	for _, nd := range nodes {
		if nd.Decl == nil {
			continue
		}
		for _, dep := range toDeps(nd.Decl.DependenciesFor(st.GameMM())) {
			p := dependencyPackage(dep.pkg)
			if p == "" || inList[p] || out[p] != nil {
				continue
			}
			dep.alts = nil // the sort reads alternatives from the declaration itself
			if ms, how := ix.standIns(dep); how == StandInReplacement || how == StandInRule {
				if out == nil {
					out = map[string][]string{}
				}
				for _, m := range ms {
					out[p] = append(out[p], m.PackageID)
				}
			}
		}
	}
	return out
}

// Sort orders the workspace (08 §1); dryRun only computes.
func (a *App) Sort(dryRun bool) (*SortResult, error) {
	var out *SortResult

	if dryRun {
		st, err := a.Loadout()
		if err != nil {
			return nil, err
		}
		out, err = a.sortList(st, st.List)
		if err != nil {
			return nil, err
		}
		out.State = st
		return out, nil
	}
	r, err := a.edit("sort", func(st *LoadoutState, l loadout.List) (loadout.List, []string, error) {
		var err error
		out, err = a.sortList(st, l)
		if err != nil {
			return nil, nil, err
		}
		st.Groups = out.Groups
		return out.Sorted, nil, nil
	})
	if err != nil {
		return nil, err
	}
	out.State, out.Applied, out.Before = r.State, true, r.Before
	return out, nil
}

func (a *App) sortList(st *LoadoutState, l loadout.List) (*SortResult, error) {
	before := l.Clone()
	// Sorting also restores the installed, loadable base game. DLCs remain
	// the player's choice; missing Core on disk remains a missing entry.
	core := st.Reg.Resolve("ludeon.rimworld").Instance
	if core != "" && st.Reg.Loadable(core) && l.Index(core) < 0 {
		l = append(l.Clone(), loadout.Entry{Instance: core})
	}
	l, monitorSkipped := a.sortMonitor(st, l)
	// The generated Mods are no part of the order: they stay the last entries, RimArcho Looks
	// Preference last (08 §1.1, 21 §4, §5).
	l, looksEntry := takeGenerated(st, l)
	in, err := a.SortInput(st, l)
	if err != nil {
		return nil, err
	}
	gr := order.SortGroups(in, st.Groups)
	r := gr.Result
	// Same-target patches (08 §1.6): shown, never sorted for.
	contests, contestNote, err := a.PatchContests(st, l)
	if err != nil {
		return nil, err
	}
	sorted := make(loadout.List, 0, len(l))
	for _, i := range r.Order {
		sorted = append(sorted, l[i])
	}
	sorted = append(sorted, looksEntry...)
	out := &SortResult{Input: in, Result: r, Sorted: sorted, Groups: outsideOf(st.Groups, in, gr.Outside), Changes: loadout.Diff(before, sorted, st.LineageOf), MonitorSkipped: monitorSkipped, Contests: contests, ContestNote: contestNote, Unsorted: l}
	state := *st
	state.List = sorted
	out.MissingDependencies, err = a.MissingDependencies(&state)
	if err != nil {
		return nil, err
	}
	out.MissingMods = a.MissingMods(&state)
	out.Replacements = a.ReplacementSuggestions(&state)
	out.Cycles = sortCycles(&state, in, r)
	return out, nil
}

// UndoRedo steps the workspace back (undo) or forward (redo).
func (a *App) UndoRedo(redo bool) (*EditResult, string, error) {
	unlock, err := a.lockLaunch()
	if err != nil {
		return nil, "", err
	}
	defer unlock()

	st, err := a.Loadout()
	if err != nil {
		return nil, "", err
	}
	from, to := "undo", "redo"
	if redo {
		from, to = "redo", "undo"
	}
	step, err := a.Store.PeekStep(st.Plan.ID, from)
	if err != nil {
		return nil, "", err
	}
	if step == nil {
		if redo {
			return nil, "", errors.New("nothing to redo")
		}
		return nil, "", errors.New("nothing to undo")
	}
	before, elsewhere := st.List, a.stepFromElsewhere(step)
	ws := *st.WS
	ws.Entries, ws.Groups, ws.Updated = step.Entries, step.Groups, a.Now().UTC()
	if ws.OriginKind == "checkout" {
		// The list is no longer the checked-out version: saving it is not a restore.
		ws.OriginKind = "edited"
	}
	if err := a.Store.RestoreStep(&ws, st.WS.Entries, from, to, *step); err != nil {
		return nil, "", err
	}
	a.ownStep(st.Plan.ID, to)
	st.WS, st.List, st.Groups = &ws, st.readList(step.Entries), loadout.DecodeGroups(step.Groups)
	changes := loadout.Diff(before, st.List, st.LineageOf)
	if !redo {
		changes = loadout.Undone(loadout.Diff(st.List, before, st.LineageOf))
	}
	return &EditResult{State: st, Before: before, Changes: changes, Elsewhere: elsewhere}, step.Op, nil
}

// SaveResult describes a write to the game: archo save, or the writing part of a launch
// (07 §4.1, 09 §2).
type SaveResult struct {
	// Moved: plain Mods/ folders moved into the lock library first (--move-duplicates); in a
	// dry run, the ones that would move.
	Moved      []DuplicateMove
	State      *LoadoutState
	Path       string
	Backup     string
	Version    int // new version number (0 on dry run, or when Unchanged)
	Source     string
	OldVersion string // ModsConfig.xml <version> before
	NewVersion string
	Tokens     []string
	Changes    []loadout.Change // newest version → saved list
	DryRun     bool
	Restores   int // source "undo": the version the workspace was checked out from
	Missing    int
	// Unchanged: a list equal to the newest version records no new version, launched (09 §2
	// step 7) or saved; SameFile: the game's file and Mods/ already said the same.
	Unchanged, SameFile bool
	Links               []LinkChange // Mods/ links created or removed first (09 §3)
	// Warnings: what the write went past, in English, one line each (09 §2 "Warnings,
	// not refusals"): a Mods/ folder standing in for a Mod RimArcho would link, a broken
	// game link. The player's ignores are left out (05 §4.2).
	Warnings []Warning
	// Settings: Mod settings copied to the file names the Mods' folders now give them
	// (09 §3); in a dry run, the ones that would be.
	Settings []SettingsCarry
	// Launch is the game command (launch only).
	Launch *LaunchPlan
	// StoppedSessions: the resident test sessions the launch stopped first, one line each
	// (20 §2); in a dry run, the ones it would stop.
	StoppedSessions []string
	// Running is a game that reads this ModsConfig.xml and is running now (save only): it
	// reads the new list on its next start.
	Running *RunningGame
	// LooksError: why RimArcho Looks Preference was left out of this write although the list has it: its
	// rebuild failed (21 §4 "Failure"). The choices and the list entry stay.
	LooksError string
	// StylesError is the same for RimArcho Styles Preference (21 §5): its entries and the
	// list entry stay, and RimArcho Looks Preference is still written.
	StylesError string
}

// Save writes the workspace to ModsConfig.xml without starting the game (09 §2 "writegame":
// steps 1–5 and 7). It is allowed while the game runs; the game reads the file on its next
// start.
func (a *App) Save(dryRun bool) (*SaveResult, error) { return a.SaveWith(dryRun, false) }

// SaveWith is Save that, with move, first moves plain Mods/ folders in the way of a deployed
// copy into the lock library (09 §3; --move-duplicates). The dry run lists those moves.
func (a *App) SaveWith(dryRun, move bool) (*SaveResult, error) {
	defer perftrace.Span("Save")()
	lockDone := perftrace.Span("Save-lock")
	unlock, err := a.lockLaunch()
	lockDone()
	if err != nil {
		return nil, err
	}
	defer unlock()

	loadDone := perftrace.Span("Save-loadout")
	st, err := a.Loadout()
	loadDone()
	if err != nil {
		return nil, err
	}
	gameDone := perftrace.Span("Save-game-running")
	if g, _ := a.GameRunning(); g != nil {
		st.keepWorkshopLinks = true
	}
	gameDone()
	st.savedInRun = !dryRun && a.gameRunsIn(st.Ix.Env.UserDataRoot)
	r, err := a.writeGame(st, dryRun, false, move)
	if err != nil {
		return nil, err
	}
	if g, _ := a.RunningGame(); g != nil && g.What.UserData != "" &&
		env.PathKey(g.What.UserData) == env.PathKey(st.Ix.Env.UserDataRoot) {
		r.Running = g
	}
	return r, nil
}

// writeGame carries out 09 §2 steps 1 (the file checks), 3–5 and 7 for the synced state st
// (step 2 happened in Loadout): Mods/ links, ModsConfig.xml by the 07 §4.1 rules, and a
// version — source "launch" when launch is set (none when the list equals the newest
// version), else "user" or "undo". dryRun computes the same result and writes nothing.
// move: plain Mods/ folders in the way move into the lock library first (09 §3).
func (a *App) writeGame(st *LoadoutState, dryRun, launch, move bool, creditFrom ...*store.Mod) (*SaveResult, error) {
	if st.op == nil {
		st.op = &opWrite{}
	}
	r, err := a.writeGameOnce(st, dryRun, launch, move, creditFrom...)
	if !dryRun {
		a.logModsConfig(st, r, err, len(creditFrom) > 0)
	}
	return r, err
}

// opWrite is a ModsConfig.xml write's operation-log state (LoadoutState.op).
type opWrite struct {
	h     *oplog.Handle // the launch it is part of; nil for a save
	wrote bool          // a file changed: a later error is a failure, not a refusal
}

func (a *App) writeGameOnce(st *LoadoutState, dryRun, launch, move bool, creditFrom ...*store.Mod) (*SaveResult, error) {
	span := perftrace.Span("Write-checks")
	if err := a.checkGameWritable(st, dryRun); err != nil {
		return nil, err
	}
	// Broken links out of Mods/ first: the game would not start with them (09 §3).
	// under the launch's row; a save's link rows stand alone, as applyLinksIn's
	cleared, err := a.clearBrokenLinks(st.Ix, dryRun, func() *oplog.Handle {
		if st.op == nil {
			return nil
		}
		return st.op.h
	})
	if err != nil {
		return nil, err
	}
	if cleared.changed() && st.op != nil {
		st.op.wrote = true // Mods/ changed: a later error is a failure, not a refusal
	}
	if launch {
		if err := cleared.refusal(); err != nil {
			return nil, err
		}
	}
	span()
	span = perftrace.Span("Write-generated")
	looksErr, stylesErr := a.generatedForWrite(st, dryRun)
	span()
	span = perftrace.Span("Write-plan-links")
	copies := a.ModsCopies(st.Ix)
	if st.ownLinks, err = a.ownLinks(); err != nil {
		return nil, err
	}
	mods, links, dups, err := planLinks(st, copies)
	span()
	if err != nil {
		return nil, err
	}
	var moved []DuplicateMove
	warn := a.brokenLinkWarnings(st)
	if len(dups) > 0 {
		d, err := a.writeDuplicates(st, copies, dups, dryRun, launch, move)
		if d.done || err != nil {
			if d.r != nil {
				d.r.Warnings = sameWarnings(append(cleared.Warnings, d.r.Warnings...))
			}
			return d.r, err
		}
		moved, mods, links = d.moved, d.mods, d.links
		warn = append(a.brokenLinkWarnings(st), d.warn...)
	}
	// A credit handoff projects the file already in the game, keeping unrelated
	// pending edits, links and the selected plan intact. Only the old copy's managed
	// deployment is detached. Registry tokens must describe the links that will remain.
	if len(creditFrom) > 0 {
		links = creditHandoff(st, links, creditFrom[0])
	}
	span = perftrace.Span("Write-result")
	r, data, err := newSaveResult(st, dryRun, launch, moved, links)
	span()
	if err != nil {
		return nil, err
	}
	r.LooksError, r.StylesError = looksErr, stylesErr
	r.Warnings = sameWarnings(append(append(cleared.Warnings, r.Warnings...), a.unignored(st.Ix.Env.ID, warn)...))
	span = perftrace.Span("Write-settings")
	settings := a.listSettings(st, nil, filepath.Dir(st.FilePath))
	span()
	if dryRun {
		r.Settings = planModSettings(settings)
		return r, nil
	}
	if err := a.checkUserData(filepath.Dir(st.FilePath)); err != nil { // own saves live in the data directory (03 §2)
		return nil, err
	}
	if len(links) > 0 {
		if err := a.checkRoots(mods); err != nil {
			return nil, err
		}
		st.op.wrote = true
		if err := a.applyLinksIn(st.op.h, mods, links); err != nil {
			return nil, err
		}
	}
	// Mods/ now holds the list's links and no pack's: an earlier pack run has nothing left
	// to put back (09 §3)
	a.forgetPackRun(mods)
	st.op.wrote = true
	span = perftrace.Span("Write-file")
	begun := newGameWrite(st, r, data, a.Now().UTC(), len(creditFrom) > 0)
	if err := a.beginGameWrite(st.Ix.Env.UserDataRoot, begun); err != nil {
		return nil, err
	}
	if r.Backup, err = loadout.WriteFile(st.FilePath, data); err != nil {
		return nil, err
	}
	// Settings follow the Mod (09 §3): a Mod seen under a new folder gets its settings.
	r.Settings = carryModSettings(settings, nil)
	span()
	span = perftrace.Span("Write-record")
	if err := a.recordGameWrite(st, r, begun); err != nil {
		return nil, err
	}
	span()
	return r, nil
}

// checkGameWritable refuses to write ModsConfig.xml without a readable file in a user data
// directory, or over an external change the player has not seen.
func (a *App) checkGameWritable(st *LoadoutState, dryRun bool) error {
	if err := a.recoverInstallationTestLinks(modsDir(st.Ix), dryRun); err != nil {
		return err
	}
	if st.FilePath == "" {
		return errors.New("the Game Config has no user data directory; set one with archo env set --user-data <dir>")
	}
	if st.FileErr != nil {
		return fmt.Errorf("cannot read %s: %v (fix or remove the file first)", st.FilePath, st.FileErr)
	}
	// Never over an external change the player has not seen (05 I8, 07 §4.3).
	if c, err := a.writeBlocker(st); err != nil {
		return err
	} else if c != nil {
		return conflictError(st, c)
	}
	return a.refuseOpenReset(st)
}

// dupWrite is what writeDuplicates decided: done with the result r of the write after the
// move, or, for a dry run, the moves and the links once they are made.
type dupWrite struct {
	done  bool
	r     *SaveResult
	moved []DuplicateMove
	mods  string
	links []LinkChange
	warn  []Warning
}

// writeDuplicates handles plain Mods/ folders holding the packageId of a Mod the write
// would link (09 §3): with move set and every folder movable, they move into the lock
// library and the game is written from the state after the move (in a dry run, the links
// planned without them); otherwise the write goes on without those links, the folders
// stand in for the Mods, and each is a warning (09 §2 "Warnings, not refusals").
func (a *App) writeDuplicates(st *LoadoutState, copies []ModsCopy, dups []DuplicateMove, dryRun, launch, move bool) (dupWrite, error) {
	de := &DuplicatesError{Moves: a.planMoves(st, copies, dups), Fix: "archo save --move-duplicates"}
	if launch {
		de.Fix = "archo launch --move-duplicates"
	}
	if !move || !de.Movable() {
		st.inTheWay = map[string]bool{}
		for _, m := range de.Moves {
			if m.Want != nil {
				st.inTheWay[m.Want.ID] = true
			}
		}
		mods, links, rest, err := planLinks(st, copies)
		if err != nil {
			return dupWrite{done: true}, err
		}
		if len(rest) > 0 {
			return dupWrite{done: true}, fmt.Errorf("Mods/ still holds %d folder(s) in the way after leaving their links out", len(rest))
		}
		return dupWrite{mods: mods, links: links, warn: inTheWayWarnings(de.Moves, de.Fix)}, nil
	}
	if !dryRun {
		// Move them, then write from the state after the move (the instances moved).
		st.op.wrote = true
		if _, err := a.doMoves(de.Moves); err != nil {
			return dupWrite{done: true}, err
		}
		st2, err := a.Loadout()
		if err != nil {
			return dupWrite{done: true}, err
		}
		st2.workshopLinks, st2.keepWorkshopLinks, st2.savedInRun, st2.op = st.workshopLinks, st.keepWorkshopLinks, st.savedInRun, st.op
		r, err := a.writeGameOnce(st2, false, launch, false)
		if r != nil {
			r.Moved = de.Moves
		}
		return dupWrite{done: true, r: r}, err
	}
	// The dry run: what would be linked once they have moved.
	var rest []ModsCopy
	for _, c := range copies {
		gone := false
		for _, m := range de.Moves {
			gone = gone || m.Copy.Name == c.Name
		}
		if !gone {
			rest = append(rest, c)
		}
	}
	mods, links, _, err := planLinks(st, rest)
	if err != nil {
		return dupWrite{done: true}, err
	}
	return dupWrite{moved: de.Moves, mods: mods, links: links}, nil
}

// creditHandoff keeps only the removal of old's managed link and makes the registry
// describe the links that remain.
func creditHandoff(st *LoadoutState, links []LinkChange, old *store.Mod) []LinkChange {
	filtered := []LinkChange{}
	for _, c := range links {
		if c.Op == "remove" && c.Target != "" && samePath(c.Target, old.RealPath) {
			filtered = append(filtered, c)
		}
	}
	base := Candidates(st.Ix, st.Aliases)
	seen := map[string]bool{}
	for _, c := range base {
		seen[c.ID] = true
	}
	for _, c := range st.cands {
		if c.ID != old.ID && !seen[c.ID] {
			base = append(base, c)
			seen[c.ID] = true
		}
	}
	st.Reg = loadout.NewRegistry(base)
	return filtered
}

// newSaveResult describes the write and renders the ModsConfig.xml it writes.
func newSaveResult(st *LoadoutState, dryRun, launch bool, moved []DuplicateMove, links []LinkChange) (*SaveResult, []byte, error) {
	e := st.Ix.Env
	r := &SaveResult{State: st, Path: st.FilePath, DryRun: dryRun, Changes: st.Changes(), Moved: moved}
	r.Links = links
	written := st.List
	if len(st.leaveOut) > 0 {
		written = nil
		for _, en := range st.List {
			if !st.leaveOut[en.Instance] {
				written = append(written, en)
			}
		}
	}
	r.Tokens = st.Reg.Tokens(written, func(id string) string {
		if m := st.Ix.ByID[id]; m != nil {
			return m.PackageID
		}
		return ""
	})
	for _, en := range st.List {
		if en.Instance == "" {
			r.Missing++
		}
	}
	r.NewVersion = e.GameVersion
	var orig []byte
	if st.File != nil {
		orig, r.OldVersion = st.File.Raw, st.File.Version
		if r.NewVersion == "" {
			r.NewVersion = r.OldVersion
		}
	}
	var known []string
	for _, m := range st.Ix.Mods {
		if m.Kind == source.Official && m.PackageID != "ludeon.rimworld" && m.Status == identity.Live {
			known = append(known, m.PackageID)
		}
	}
	data, err := loadout.Render(orig, r.NewVersion, r.Tokens, known)
	if err != nil {
		return nil, nil, err
	}
	r.SameFile = bytes.Equal(orig, data) && len(links) == 0
	same := st.Latest != nil && st.Latest.GameVersion == r.NewVersion && st.Baseline().Equal(st.List) && st.Latest.Groups == st.WS.Groups
	switch { // a list equal to the newest version makes no other one, saved or launched (07 §3.1)
	case launch:
		r.Source, r.Unchanged = "launch", same
	case st.WS.OriginKind == "checkout":
		r.Source, r.Restores = "undo", st.WS.OriginVersion
	default:
		r.Source, r.Unchanged = "user", same
	}
	return r, data, nil
}

// newGameWrite is the write of data, the list's ModsConfig.xml, before it happens.
func newGameWrite(st *LoadoutState, r *SaveResult, data []byte, now time.Time, credit bool) *begunWrite {
	b := &begunWrite{Hash: loadout.Hash(data), Plan: st.Plan.ID, Env: st.Ix.Env.ID, InRun: st.savedInRun, Credit: credit}
	if r.Unchanged {
		b.N = st.Latest.N
		return b
	}
	note := ""
	if r.Source == "undo" {
		note = fmt.Sprintf("restored v%d", st.WS.OriginVersion)
	}
	b.Version = &store.Version{Created: now, Source: r.Source, Entries: st.List.Encode(), Groups: st.WS.Groups, GameVersion: r.NewVersion, Note: note}
	return b
}

// recordGameWrite records a written ModsConfig.xml: the plan's new version, the write
// record and, unless it is a credit handoff, the workspace and the current plan.
func (a *App) recordGameWrite(st *LoadoutState, r *SaveResult, begun *begunWrite) error {
	e := st.Ix.Env
	now := a.Now().UTC()
	n, _, err := a.recordBegunWrite(e.UserDataRoot, begun, now)
	if err != nil {
		return err
	}
	if !r.Unchanged {
		r.Version = n
	}
	if begun.Credit {
		return a.Store.DeleteMeta(begunWriteKey(e.UserDataRoot))
	}
	if err := a.settleReset(st.Plan.ID, e.UserDataRoot); err != nil {
		return err
	}
	st.WS.OriginVersion, st.WS.OriginKind, st.WS.Conflict, st.WS.Updated = n, "save", 0, now
	if err := a.Store.SetWorkspace(st.WS); err != nil {
		return err
	}
	// Writing an opened list to the game chooses it: it becomes the current one (07 §1.3).
	if a.Store.CurrentPlanID(e.ID) != st.Plan.ID {
		if err := a.Store.SetCurrentPlan(e.ID, st.Plan.ID); err != nil {
			return err
		}
	}
	a.OpenPlan, a.PlanName = 0, ""
	return a.Store.DeleteMeta(begunWriteKey(e.UserDataRoot))
}

// ParseVersionRef resolves "v3", "3" or "workspace" (0) in the environment's current plan.
func (a *App) ParseVersionRef(envID, ref string) (int, error) {
	p, err := a.planFor(envID)
	if err != nil {
		return 0, err
	}
	if p == nil {
		return 0, errors.New("the Game Config has no plan yet")
	}
	return a.parsePlanVersion(p, ref)
}

func (a *App) parsePlanVersion(p *store.Plan, ref string) (int, error) {
	r := strings.ToLower(strings.TrimSpace(ref))
	if r == "workspace" || r == "ws" || r == "current" {
		return 0, nil
	}
	if n, err := strconv.Atoi(strings.TrimPrefix(r, "v")); err == nil && n > 0 {
		if v, _ := a.Store.Version(p.ID, n); v != nil {
			return n, nil
		}
		return 0, fmt.Errorf("no version v%d in plan:%s (archo loadout log)", n, p.Name)
	}
	return 0, fmt.Errorf("%q is not a version (v<n> or workspace; archo loadout log)", ref)
}

// ListAt returns the list of a version (0 = workspace).
func (a *App) ListAt(st *LoadoutState, n int) (loadout.List, error) {
	if n == 0 {
		return st.List, nil
	}
	v, err := a.Store.Version(st.Plan.ID, n)
	if err != nil || v == nil {
		return nil, fmt.Errorf("no version v%d", n)
	}
	return st.readList(v.Entries), nil
}

// Checkout loads a version into the workspace (it still has to be saved).
func (a *App) Checkout(ref string) (*EditResult, int, error) {
	unlock, err := a.lockLaunch()
	if err != nil {
		return nil, 0, err
	}
	defer unlock()

	var n int
	// The origin is written with the list, in one transaction.
	origin := func(ws *store.Workspace) {
		ws.OriginVersion, ws.OriginKind = n, "checkout"
		if ws.Conflict == n {
			ws.Conflict = 0
		}
	}
	r, err := a.editOrigin("checkout", nil, origin, func(st *LoadoutState, l loadout.List) (loadout.List, []string, error) {
		var err error
		if n, err = a.parsePlanVersion(st.Plan, ref); err != nil {
			return nil, nil, err
		}
		if n == 0 {
			return nil, nil, errors.New("checkout needs a saved version")
		}
		v, err := a.Store.Version(st.Plan.ID, n)
		if err != nil || v == nil {
			return nil, nil, fmt.Errorf("no version v%d", n)
		}
		st.Groups, st.withGroups = loadout.DecodeGroups(v.Groups), true
		return st.readList(v.Entries), nil, nil
	})
	if err != nil {
		return nil, 0, err
	}
	st := r.State
	if err := a.useOutside(st.Plan.ID, n); err != nil {
		return nil, 0, err
	}
	if r.Before.Equal(st.List) {
		// Nothing to undo; the origin stays. A conflict about this version is resolved,
		// though: the list already is that version.
		if st.WS.Conflict == n {
			st.WS.Conflict = 0
			if err := a.Store.SetWorkspace(st.WS); err != nil {
				return nil, 0, err
			}
		}
		return r, n, nil
	}
	return r, n, nil
}

// RuleSpec is a user rule as typed (08 §2.1).
type RuleSpec struct {
	Kind   string
	A, B   string // references
	Target string // ignore: constraint reference as printed by sort
	Note   string
}

// AddRule stores a user rule, resolving references to lineages.
func (a *App) AddRule(spec RuleSpec) (*store.UserRule, error) {
	ix, err := a.Index()
	if err != nil {
		return nil, err
	}
	r, err := ix.resolveRule(spec)
	if err != nil {
		return nil, err
	}
	r.Created = a.Now().UTC()
	if _, err := a.Store.AddRule(ix.Env.ID, r); err != nil {
		return nil, err
	}
	return r, nil
}

// UpdateRule replaces rule r:<id> with spec; the ID and creation time stay (08 §2.1).
func (a *App) UpdateRule(id int64, spec RuleSpec) (*store.UserRule, error) {
	ix, err := a.Index()
	if err != nil {
		return nil, err
	}
	rs, err := a.Store.Rules(ix.Env.ID)
	if err != nil {
		return nil, err
	}
	var old *store.UserRule
	for _, r := range rs {
		if r.ID == id {
			old = r
		}
	}
	if old == nil {
		return nil, fmt.Errorf("no rule r:%d (archo rule list)", id)
	}
	r, err := ix.resolveRule(spec)
	if err != nil {
		return nil, err
	}
	r.ID, r.Created = id, old.Created
	if _, err := a.Store.UpdateRule(r); err != nil {
		return nil, err
	}
	return r, nil
}

// resolveRule checks a typed rule and resolves its references to lineages.
func (ix *Index) resolveRule(spec RuleSpec) (*store.UserRule, error) {
	var err error
	r := &store.UserRule{Kind: spec.Kind, Note: spec.Note}
	switch spec.Kind {
	case order.RuleAfter, order.RuleBefore, order.RuleIncompatible, order.RuleAttach, order.RuleTranslates:
		if r.A, err = ix.ResolveLineage(spec.A); err != nil {
			return nil, err
		}
		if r.B, err = ix.ResolveLineage(spec.B); err != nil {
			return nil, err
		}
		if r.A == r.B {
			return nil, errors.New("both references are in the same lineage")
		}
	case order.RuleTop, order.RuleBottom:
		if spec.B != "" {
			return nil, fmt.Errorf("%s takes one reference", spec.Kind)
		}
		if r.A, err = ix.ResolveLineage(spec.A); err != nil {
			return nil, err
		}
	case order.RuleIgnore:
		if r.Target, err = ix.StoredConstraintRef(spec.Target); err != nil {
			return nil, err
		}
	case order.RuleReplaces:
		if r.A, err = ix.ResolveLineage(spec.A); err != nil {
			return nil, err
		}
		if r.Target, err = ix.replacedPackage(spec.B); err != nil {
			return nil, err
		}
		for _, m := range ix.ByLineage[r.A] {
			if dependencyPackage(m.PackageID) == r.Target {
				return nil, fmt.Errorf("%s is %s itself", spec.A, spec.B)
			}
		}
	default:
		return nil, fmt.Errorf("unknown rule kind %q (after, before, incompatible, attach, top, bottom, replaces, translates, ignore)", spec.Kind)
	}
	return r, nil
}

// replacedPackage is the package a replaces rule stands in for: pkg:<id>, which need not be
// installed, or a mod reference, whose packageId it takes.
func (ix *Index) replacedPackage(ref string) (string, error) {
	if p, ok := strings.CutPrefix(strings.TrimSpace(ref), "pkg:"); ok {
		if p = dependencyPackage(p); p != "" {
			return p, nil
		}
		return "", fmt.Errorf("%q names no package", ref)
	}
	m, err := ix.ResolveOne(ref)
	if err != nil {
		return "", fmt.Errorf("%w (a package that is not installed: pkg:<packageId>)", err)
	}
	return dependencyPackage(m.PackageID), nil
}

// StoredConstraintRef converts a printed constraint reference (with an instance or lineage
// reference) to its stored, lineage-keyed form:
//
//	decl:#a3f9:loadafter:brrainz.harmony   official:#a3f9   community:<pkg>:loadafter:<pkg>
//	contested:#a3f9:#b7c2 (08 §1.6: hides a pair's same-target notes)
//	translation:#a3f9 (08 §2.2: the Mod is not a translation pack, 05 §5.8)
func (ix *Index) StoredConstraintRef(ref string) (string, error) {
	parts := strings.Split(ref, ":")
	bad := fmt.Errorf("%q is not a constraint reference (decl:<ref>:<field>:<pkg>, official:<ref>, community:<pkg>:<field>:<pkg>, contested:<ref>:<ref> or translation:<ref>, as printed by archo sort or problems)", ref)
	switch strings.ToLower(parts[0]) {
	case "translation":
		if len(parts) != 2 {
			return "", bad
		}
		lin, err := ix.ResolveLineage(parts[1])
		if err != nil {
			return "", err
		}
		return TranslationRefPrefix + lin, nil
	case "decl":
		if len(parts) != 4 {
			return "", bad
		}
		lin, err := ix.ResolveLineage(parts[1])
		if err != nil {
			return "", err
		}
		return order.DeclRef(lin, parts[2], parts[3]), nil
	case "official":
		if len(parts) != 2 {
			return "", bad
		}
		lin, err := ix.ResolveLineage(parts[1])
		if err != nil {
			return "", err
		}
		return order.OfficialRef(lin), nil
	case "contested":
		if len(parts) != 3 {
			return "", bad
		}
		x, err := ix.ResolveLineage(parts[1])
		if err != nil {
			return "", err
		}
		y, err := ix.ResolveLineage(parts[2])
		if err != nil {
			return "", err
		}
		if x == y {
			return "", fmt.Errorf("%q names one Mod twice", ref)
		}
		return ContestedRef(x, y), nil
	case "community":
		if len(parts) == 3 && (strings.EqualFold(parts[2], "loadtop") || strings.EqualFold(parts[2], "loadbottom")) {
			parts = append(parts, "") // community:<pkg>:loadtop (08 §1.5)
		}
		if len(parts) != 4 {
			return "", bad
		}
		return order.CommunityRef(strings.ToLower(parts[1]), parts[2], parts[3]), nil
	}
	return "", bad
}

// DisplayConstraintRef is the inverse of StoredConstraintRef for output.
func (ix *Index) DisplayConstraintRef(stored string, primaryOf func(lineage string) string) string {
	parts := strings.Split(stored, ":")
	switch {
	case parts[0] == "decl" && len(parts) == 4:
		return "decl:" + primaryOf(parts[1]) + ":" + parts[2] + ":" + parts[3]
	case parts[0] == "official" && len(parts) == 2:
		return "official:" + primaryOf(parts[1])
	case parts[0] == "contested" && len(parts) == 3:
		return "contested:" + primaryOf(parts[1]) + ":" + primaryOf(parts[2])
	case parts[0] == "translation" && len(parts) == 2:
		return "translation:" + primaryOf(parts[1])
	}
	return stored
}

func loadCommunity(path string) (order.Community, error) {
	c, err := rules.Load(path)
	if err != nil {
		return nil, err
	}
	return c, nil
}
