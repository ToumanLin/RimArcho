package app

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/ToumanLin/RimArcho/internal/env"
	"github.com/ToumanLin/RimArcho/internal/identity"
	"github.com/ToumanLin/RimArcho/internal/loadout"
	"github.com/ToumanLin/RimArcho/internal/scan"
	"github.com/ToumanLin/RimArcho/internal/source"
	"github.com/ToumanLin/RimArcho/internal/store"
)

// CreateLink makes a Mods/ link (09 §3); tests replace it to act out a volume without
// junctions (FAT, exFAT).
var CreateLink = source.CreateLink

// DeployPrefix marks the Mods/ links RimArcho manages (09 §3). It only ever creates or
// removes entries with this prefix.
const DeployPrefix = source.DeployLinkPrefix

// DeployName is the Mods/ link name of a deployed instance.
func DeployName(m *store.Mod) string {
	if m.Kind == source.Elsewhere { // another game's Mods/ (07 §1.7), named as on switching games
		return envLinkPrefix + m.ID
	}
	if g := genOf(m); g != nil { // a generated Mod has one fixed name (21 §4, §5)
		return g.Link
	}
	r := strings.NewReplacer("/", "_", `\`, "_", ":", "_")
	return DeployPrefix + r.Replace(m.SourceLabel) + "_" + r.Replace(m.Rel)
}

func managedLink(name string) bool {
	return strings.HasPrefix(strings.ToLower(name), strings.ToLower(DeployPrefix))
}

func gameVisible(k source.Kind) bool {
	return k == source.Official || k == source.Local || k == source.Workshop
}

// deployable reports whether m lives where the game does not look (SteamCMD, an extra
// folder or another game's Mods/) and could be linked into Mods/ (09 §3). An instance the game already sees
// through someone else's link is not deployable: it is an ordinary candidate.
func deployable(ix *Index, aliases map[string][]store.Alias, m *store.Mod) bool {
	if m.Status != identity.Live || m.Residue || m.Unloadable != "" || (m.Kind != source.SteamCMD && m.Kind != source.Extra && m.Kind != source.Elsewhere) {
		return false
	}
	kinds := map[string]source.Kind{}
	for _, s := range ix.Sources {
		kinds[s.ID] = s.Kind
	}
	for _, al := range aliases[m.ID] {
		if gameVisible(kinds[al.SourceID]) && !managedLink(al.Rel) {
			return false
		}
	}
	return true
}

// Deployable reports whether m can be enabled through a link RimArcho creates on save.
func (st *LoadoutState) Deployable(m *store.Mod) bool { return deployable(st.Ix, st.Aliases, m) }

// Deployed reports whether m is enabled through a RimArcho link (existing or due on save).
func (st *LoadoutState) Deployed(m *store.Mod) bool { return st.deploy[m.ID] }

// regWith is the registry as it would be with id deployed as well, for asking about id
// (Loadable, SamePackage). It holds only the candidates whose packageId can share a token
// with id's: tokens differ only by an added "_steam", so those are the packageIds with the
// same base. Building it from every installed mod made the list page take seconds, as the
// followed-collection check asks this for every mod installed more than once.
//
// Another copy the game sees only through RimArcho's own link (left in Mods/ by an earlier
// list) does not count: the write that deploys id removes that link, as the list does not
// hold it, so the game loads id. Counting it named the wrong copy as the one the game loads
// (1.1.11 VM: Archo Monitor 0.14.1's old link "won" over the 0.15.0 being enabled).
func (st *LoadoutState) regWith(id string) *loadout.Registry {
	if st.Reg.Known(id) {
		return st.Reg
	}
	m := st.Ix.ByID[id]
	if m == nil || !st.Deployable(m) {
		return st.Reg
	}
	base := packageBase(m.PackageID)
	var group []loadout.Candidate
	for _, c := range st.cands {
		if packageBase(c.PackageID) == base && !(managedLink(c.Folder) && st.Position(c.ID) == 0) {
			group = append(group, c)
		}
	}
	return loadout.NewRegistry(append(group, deployCandidate(m)))
}

// packageBase is a packageId without any "_steam" suffixes.
func packageBase(p string) string {
	for strings.HasSuffix(p, "_steam") {
		p = strings.TrimSuffix(p, "_steam")
	}
	return p
}

// envLinkHave marks the list's Mods a _Archo_env_ link serves. A broken one links nothing in
// its place, with a warning that the game does not see that Mod (09 §3): one whose target is
// gone was taken out of Mods/ before this (clearBrokenLinks) unless this is a dry run.
//
// wantAt maps the resolved folder of each wanted Mod to its keys in want. A Mods/ folder
// holds hundreds of these links on a large home, so each wanted Mod is resolved once per
// write, not once per link: comparing every link with every Mod took two file system
// calls per pair, about 11 s of a 1,143-Mod list's save (18 §2 "Common operations").
func envLinkHave(st *LoadoutState, mods, name string, wantAt func() map[string][]string, have map[string]bool) {
	path := filepath.Join(mods, name)
	l, err := source.ReadLink(path)
	if err != nil || l.State != source.TargetPresent || (l.Kind != "junction" && l.Kind != "symlink") {
		g := GameLink{Path: path, Code: CodeLinkDangling, Reason: "target is missing"}
		if err != nil {
			g.Code, g.Reason = CodeLinkUnknown, err.Error()
		} else if l.State != source.TargetMissing {
			g.Code, g.Reason = CodeLinkUnknown, "the link cannot be read"
		}
		st.envBroken = append(st.envBroken, g)
		have[strings.ToLower(name)] = true
		return
	}
	real, err := source.RealPath(path)
	if err != nil {
		return
	}
	for _, key := range wantAt()[env.PathKey(real)] {
		have[key] = true
	}
}

// wantByFolder is envLinkHave's wantAt for want, computed on first use.
func wantByFolder(want map[string]*store.Mod) func() map[string][]string {
	var at map[string][]string
	return func() map[string][]string {
		if at != nil {
			return at
		}
		at = make(map[string][]string, len(want))
		for key, m := range want {
			if real, err := source.RealPath(m.RealPath); err == nil {
				k := env.PathKey(real)
				at[k] = append(at[k], key)
			}
		}
		return at
	}
}

func deployCandidate(m *store.Mod) loadout.Candidate {
	name := DeployName(m)
	return loadout.Candidate{ID: m.ID, PackageID: gameID(m, name), Lineage: m.LineageID, Kind: source.Local, Folder: name}
}

// namedByFolder: m has neither <packageId> nor <name>, so the game derives its ID from the
// folder it sees it in (scan.Decl.IDUnder, GitHub #50).
func namedByFolder(m *store.Mod) bool {
	return m.Kind != source.Official && m.PackageIDRaw == "" && m.Name == ""
}

// gameID is the packageId the game gives m in a Mods/ folder named folder: m's own, or for
// a Mod named after its folder, the one derived from that name. Only such Mods load their
// declaration here.
func gameID(m *store.Mod, folder string) string {
	if !namedByFolder(m) {
		return m.PackageID
	}
	d := m.Decl()
	if d.PackageID == "" || d.DerivedPrefix == "" { // a planned copy not read yet, or a stored declaration from before the prefix
		return m.PackageID
	}
	return d.IDUnder(folder)
}

// deploySet picks the deployable instances the registry should treat as present in Mods/:
// those in the workspace (they will be linked on save) and those whose RimArcho link is on
// disk now (the game sees them until the next save removes the link). A link on disk whose
// packageId the workspace already holds through another instance is left out: the save that
// writes the list removes it, so it never competes with the list's copy (an Archo Monitor
// update while the old version's link is still in Mods/, 19 §6).
func (a *App) deploySet(ix *Index, aliases map[string][]store.Alias) (map[string]bool, error) {
	var ws *store.Workspace
	plan, err := a.planFor(ix.Env.ID)
	if err != nil {
		return nil, err
	}
	if plan != nil {
		if ws, err = a.Store.Workspace(plan.ID); err != nil {
			return nil, err
		}
	}
	set := map[string]bool{}
	listed := map[string]bool{} // package bases of the workspace's instances
	if ws != nil {
		for _, e := range followGone(ix, loadout.Decode(ws.Entries)) {
			m := ix.Elsewhere(ix.ByID[e.Instance])
			if m == nil {
				continue
			}
			listed[packageBase(strings.ToLower(m.PackageID))] = true
			if deployable(ix, aliases, m) {
				set[m.ID] = true
			}
		}
	}
	if mods := modsDir(ix); mods != "" {
		// Enumerate the directory once. Probing a missing link for every library
		// instance otherwise makes a cold workspace perform thousands of syscalls.
		entries, _ := os.ReadDir(mods)
		present := make(map[string]bool, len(entries))
		for _, entry := range entries {
			present[env.PathKey(filepath.Join(mods, entry.Name()))] = true
		}
		for _, m := range ix.Mods {
			if !set[m.ID] && !listed[packageBase(strings.ToLower(m.PackageID))] && deployable(ix, aliases, m) {
				if present[env.PathKey(filepath.Join(mods, DeployName(m)))] {
					set[m.ID] = true
				}
			}
		}
	}
	return set, nil
}

// workshopDeploy is the list's Workshop Mods a launch without the Steam client links into
// Mods/ (09 §3 "Workshop Mods without Steam"): the game cannot list subscriptions then.
// Left out: a Mod the game already sees in Mods/ through another tool's link, and one
// whose packageId another Mods/ copy holds (the Workshop copy plays as "_steam"; a link
// would make two copies in Mods/).
func (st *LoadoutState) workshopDeploy() []*store.Mod {
	if !st.workshopLinks {
		return nil
	}
	return st.workshopMods()
}

// workshopMods is what workshopDeploy links when the launch is without Steam.
func (st *LoadoutState) workshopMods() []*store.Mod {
	kinds := map[string]source.Kind{}
	for _, s := range st.Ix.Sources {
		kinds[s.ID] = s.Kind
	}
	var out []*store.Mod
	for _, e := range st.List {
		m := st.Ix.ByID[e.Instance]
		if m == nil || m.Kind != source.Workshop || m.Status != identity.Live || m.Residue || m.Unloadable != "" || !st.Reg.Loadable(m.ID) {
			continue
		}
		if !strings.EqualFold(st.Reg.Token(m.ID), m.PackageID) {
			continue
		}
		inMods := false
		for _, al := range st.Aliases[m.ID] {
			inMods = inMods || kinds[al.SourceID] == source.Local && !managedLink(al.Rel)
		}
		if !inMods {
			out = append(out, m)
		}
	}
	return out
}

// modsDir is the game's Mods/ folder: the root of the environment's local source.
func modsDir(ix *Index) string {
	for _, s := range ix.Sources {
		if s.Kind == source.Local {
			return s.Root
		}
	}
	if ix.Env.GameRoot != "" {
		return filepath.Join(ix.Env.GameRoot, "Mods")
	}
	return ""
}

// LinkChange is one Mods/ link a save creates or removes (09 §3).
type LinkChange struct {
	Op     string // "add" or "remove"
	Name   string // link name in Mods/
	Target string // the instance's real folder ("" for a dangling link)
	Mod    string // instance ID ("" for a link to nothing RimArcho knows)
}

// deployWant is the instances a write links into Mods/, by lower-case link name: the
// list's deployable ones, except those this write leaves out, and the Workshop Mods of a
// launch without Steam.
func deployWant(st *LoadoutState) map[string]*store.Mod {
	want := map[string]*store.Mod{}
	for _, e := range st.List {
		if m := st.Ix.ByID[e.Instance]; m != nil && st.Deployable(m) && !st.leaveOut[m.ID] && !st.inTheWay[m.ID] {
			want[strings.ToLower(DeployName(m))] = m
		}
	}
	for _, m := range st.workshopDeploy() {
		want[strings.ToLower(DeployName(m))] = m
	}
	return want
}

// planLinks compares the RimArcho links in Mods/ with the deployed instances of the list.
func planLinks(st *LoadoutState, copies []ModsCopy) (string, []LinkChange, []DuplicateMove, error) {
	mods := modsDir(st.Ix)
	want := deployWant(st)
	st.envBroken, st.gone = nil, nil
	goneLink := map[string]bool{}
	for key, m := range want {
		// a list Mod whose folder went since the last scan: nothing to link, its link (if
		// any) is left as it is, and the write warns (09 §2 "Warnings, not refusals")
		if !dirExists(m.RealPath) {
			st.gone = append(st.gone, m)
			goneLink[key] = true
			delete(want, key)
		}
	}
	keep := map[string]*store.Mod{} // Workshop links a running game may use (save only)
	if st.keepWorkshopLinks {
		for _, m := range st.workshopMods() {
			keep[strings.ToLower(DeployName(m))] = m
		}
	}
	// An instance this write leaves out keeps the link it has and gets none (21 §4): a link
	// change is refused while that game runs, and the next write links or unlinks it.
	for id := range st.leaveOut {
		if m := st.Ix.ByID[id]; m != nil {
			keep[strings.ToLower(DeployName(m))] = m
		}
	}
	if mods == "" {
		if len(want) > 0 {
			return "", nil, nil, fmt.Errorf("the Game Config has no Mods/ folder to link %d mod(s) into; set the game folder with archo env set --game <dir>", len(want))
		}
		return "", nil, nil, nil
	}
	var out []LinkChange
	have := map[string]bool{}
	wantAt := wantByFolder(want)
	ents, err := os.ReadDir(mods)
	if err != nil && !os.IsNotExist(err) {
		return "", nil, nil, err
	}
	for _, d := range ents {
		name := d.Name()
		if packLink(name) && source.IsLink(filepath.Join(mods, name)) {
			// A pack's link (10 §3): saving the normal list ends the pack's run.
			tgt, _ := source.RealPath(filepath.Join(mods, name))
			out = append(out, LinkChange{Op: "remove", Name: name, Target: tgt})
			continue
		}
		if !managedLink(name) {
			continue
		}
		if envLink(name) && source.IsLink(filepath.Join(mods, name)) {
			if st.otherMonitorLink(mods, name) {
				tgt, _ := source.RealPath(filepath.Join(mods, name))
				out = append(out, LinkChange{Op: "remove", Name: name, Target: tgt})
				continue
			}
			envLinkHave(st, mods, name, wantAt, have)
			continue // healthy local mods stay installed across plan changes
		}
		p := filepath.Join(mods, name)
		if !source.IsLink(p) {
			if m := want[strings.ToLower(name)]; m != nil && sameFiles(p, m.RealPath) {
				return "", nil, nil, copiedLinkError(p)
			}
			// A copy of a link the list no longer uses (VM 2026-11-10: the scan had moved the
			// list to the Workshop Monitor) is still one the link repair can recycle.
			if m := linkedInstance(st.Ix, name); m != nil && sameFiles(p, m.RealPath) {
				return "", nil, nil, copiedLinkError(p)
			}
			return "", nil, nil, fmt.Errorf("%s starts with %s but is not a link; RimArcho does not touch it (rename or remove it yourself)", p, DeployPrefix)
		}
		if goneLink[strings.ToLower(name)] {
			continue
		}
		c, served := st.planManagedLink(mods, name, want[strings.ToLower(name)], keep[strings.ToLower(name)])
		if served {
			have[strings.ToLower(name)] = true
		}
		if c != nil {
			out = append(out, *c)
		}
	}
	// A link next to another copy of the same packageId in Mods/ makes the game report an
	// error and ignore one of them (09 §3): refuse instead of making the pair.
	if dups := deployDuplicates(st, want, copies); len(dups) > 0 {
		return "", nil, dups, nil
	}
	for key, m := range want {
		if !have[key] {
			if p := filepath.Join(mods, DeployName(m)); !source.IsLink(p) {
				if _, err := os.Lstat(p); err == nil {
					if sameFiles(p, m.RealPath) {
						return "", nil, nil, copiedLinkError(p)
					}
					return "", nil, nil, fmt.Errorf("%s already exists and is not a link; RimArcho does not touch it", p)
				}
			}
			out = append(out, LinkChange{Op: "add", Name: DeployName(m), Target: m.RealPath, Mod: m.ID})
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Op != out[j].Op {
			return out[i].Op > out[j].Op // removals first
		}
		return out[i].Name < out[j].Name
	})
	return mods, out, nil, nil
}

// planManagedLink decides about RimArcho's link name in mods (not an env or pack link):
// served when it already gives the game want's files; a removal when it must go; nil and
// false to leave it. want is the Mod the write links under that name, keep one whose link
// stays as it is.
func (st *LoadoutState) planManagedLink(mods, name string, want, keep *store.Mod) (*LinkChange, bool) {
	p := filepath.Join(mods, name)
	m := want
	if m != nil && sameDir(p, m.RealPath) {
		return nil, true
	}
	if keep != nil && sameDir(p, keep.RealPath) {
		return nil, false
	}
	// Another home on this game links the same Mod under the same name to its own copy
	// with the same files (its Monitor folder, its lock library): the game loads the same
	// thing either way, so this write leaves it. Replacing it made the two homes take the
	// link from each other on every save (VM 2026-12-14).
	if m != nil && linkedSameFiles(p, m.RealPath) {
		return nil, true
	}
	// An Archo Monitor link this list does not use (an older version, an older home's)
	// goes when the list has a Monitor, whoever made it: the game would load it instead of
	// the list's copy (VM 2026-12-14).
	staleMonitor := m == nil && monitorLinkName(name) && st.listHasMonitor()
	if m == nil && !staleMonitor && !st.ownsLink(mods, name) {
		return nil, false // another home's link on this game folder (V3 Bug 6): its own writes manage it
	}
	tgt, _ := source.RealPath(p)
	c := &LinkChange{Op: "remove", Name: name, Target: tgt}
	if m != nil {
		c.Mod = m.ID
	}
	return c, false
}

// monitorLinkName: name is RimArcho's link name for an Archo Monitor copy in its Monitor
// folder (_Archo_monitor_ArchoMonitor-<version>).
func monitorLinkName(name string) bool {
	return strings.HasPrefix(strings.ToLower(name), strings.ToLower(DeployPrefix+MonitorLabel+"_"))
}

// otherMonitorLink: name is a link in mods to an Archo Monitor copy the list does not use,
// while the list has a Monitor: one of a Monitor folder, or a _Archo_env_ link made when a
// list used the Monitor another game's Mods/ held (pre-release run of 2026-12-23: the game
// ran that 0.16.0 instead of the list's 0.19.0).
func (st *LoadoutState) otherMonitorLink(mods, name string) bool {
	if !st.listHasMonitor() || !monitorLinkName(name) && !(envLink(name) && envLinkedMonitor(st.Ix, name)) {
		return false
	}
	for _, e := range st.List {
		if m := st.Ix.ByID[e.Instance]; IsMonitor(m) && sameDir(filepath.Join(mods, name), m.RealPath) {
			return false
		}
	}
	return true
}

// envLinkedMonitor: the last scan read an Archo Monitor through this game's link name.
func envLinkedMonitor(ix *Index, name string) bool {
	for _, m := range ix.Mods {
		if m.Kind == source.Local && m.TombstoneAt.IsZero() && strings.EqualFold(m.Rel, name) && IsMonitor(m) {
			return true
		}
	}
	return false
}

// listHasMonitor: the list enables an Archo Monitor copy (any source).
func (st *LoadoutState) listHasMonitor() bool {
	for _, e := range st.List {
		if IsMonitor(st.Ix.ByID[e.Instance]) {
			return true
		}
	}
	return false
}

// ownsLink: this home's link ledger made the link name in mods and it stands (always, when
// the ledger was not read). Not when the link now leads to another home's copy with the same
// files as the one the ledger recorded: that home linked the same Mod under the same name,
// and its writes manage the link (VM 2026-12-14).
func (st *LoadoutState) ownsLink(mods, name string) bool {
	if st.ownLinks == nil {
		return true
	}
	p := filepath.Join(realOrAbs(mods), name)
	target, ok := st.ownLinks[env.PathKey(p)]
	if !ok {
		return false
	}
	return target == "" || sameDir(p, target) || !linkedSameFiles(p, target)
}

// ownLinks is the links this home's ledger made that stand (09 §3), by path, with the
// target the ledger recorded.
func (a *App) ownLinks() (map[string]string, error) {
	ledger, err := a.Store.ManagedLinks()
	if err != nil {
		return nil, err
	}
	own := map[string]string{}
	for k, l := range registeredLinks(ledger) {
		own[k] = l.NextTarget
	}
	return own, nil
}

// linkedSameFiles: the folder the link leads to holds the same files as target, and is not
// target itself.
func linkedSameFiles(link, target string) bool {
	real, err := source.RealPath(link)
	return err == nil && sameFiles(real, target)
}

func sameDir(link, target string) bool {
	a, err1 := source.RealPath(link)
	b, err2 := source.RealPath(target)
	return err1 == nil && err2 == nil && env.PathKey(a) == env.PathKey(b)
}

// applyLinks carries out a link plan: removals first (a stale link of the same name is
// replaced), then additions. Only links are deleted; their targets are never entered.
func applyLinks(mods string, plan []LinkChange) error {
	for _, c := range plan {
		p := filepath.Join(mods, c.Name)
		switch c.Op {
		case "remove":
			if err := source.RemoveLink(p); err != nil {
				return err
			}
		case "add":
			if _, err := os.Stat(c.Target); err != nil {
				return fmt.Errorf("cannot link %s: %v", c.Name, err)
			}
			if err := CreateLink(p, c.Target); err != nil {
				if d := scan.ReadDecl(c.Target, false); strings.EqualFold(d.PackageID, MonitorPackage) {
					// 19 §6: the monitor never falls back to a copy.
					return fmt.Errorf("this Archo Monitor copy needs a link, and %s cannot hold one: %v (the Mods/ volume must support junctions, e.g. NTFS; FAT and exFAT cannot). Disable it in this plan: archo disable pkg:%s", mods, err, MonitorPackage)
				}
				return fmt.Errorf("cannot link %s into %s: %v (the Mods/ volume must support junctions, e.g. NTFS)", c.Target, mods, err)
			}
		}
	}
	return nil
}

// deployDuplicates lists the plain Mods/ entries in the way of instances to deploy: a
// folder, or another tool's link, with the packageId of one (RimArcho's own links are
// replaced anyway).
func deployDuplicates(st *LoadoutState, want map[string]*store.Mod, copies []ModsCopy) []DuplicateMove {
	byPkg := map[string][]ModsCopy{}
	for _, c := range copies {
		if c.By == CopyPlayer {
			byPkg[c.PackageID] = append(byPkg[c.PackageID], c)
		}
	}
	var out []DuplicateMove
	for _, m := range want {
		link := DeployName(m)
		for _, c := range byPkg[gameID(m, link)] { // the ID the game gives it under its link
			out = append(out, DuplicateMove{Copy: c, For: st.Ix.Ref(m.ID) + " " + m.DisplayName(), Link: link, Want: m})
		}
	}
	return out
}

// copiedLinkError: a folder where RimArcho's link belongs, holding the same files as the
// link's target, as Explorer leaves it when a game folder is copied. The link repair can
// move it to the recycle bin (09 §3).
func copiedLinkError(p string) error {
	return fmt.Errorf("%s is a copy of the folder RimArcho links there (was the game folder copied?); repair it in Can it run, or run archo links repair --dry-run", p)
}

// linkedInstance is the live deployable instance whose link name is name (nil if none).
func linkedInstance(ix *Index, name string) *store.Mod {
	for _, m := range ix.Mods {
		if m.TombstoneAt.IsZero() && strings.EqualFold(DeployName(m), name) {
			return m
		}
	}
	return nil
}
