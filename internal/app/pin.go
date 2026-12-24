package app

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/ToumanLin/RimArcho/internal/identity"
	"github.com/ToumanLin/RimArcho/internal/loadout"
	"github.com/ToumanLin/RimArcho/internal/scan"
	"github.com/ToumanLin/RimArcho/internal/source"
	"github.com/ToumanLin/RimArcho/internal/store"
)

// Locked is a locked version RimArcho created (07 §5.1): a copy in the local (or an extra) source with
// .rimarcho/origin.json whose origin instance (the upstream) is still installed and not
// hidden. RimCrow-style locks (a hidden workshop copy) are Hidden with HiddenPinned.
type Locked struct {
	Copy     *store.Mod
	Upstream *store.Mod
	Origin   scan.Origin
	// Updated: the upstream's current snapshot differs from origin_snapshot (07 §5.3).
	Updated bool
}

// Locked lists the environment's RimArcho-created locked versions.
func (st *LoadoutState) Locked() []*Locked {
	var out []*Locked
	for _, m := range st.Ix.Mods {
		if l := st.lockedCopy(m); l != nil {
			out = append(out, l)
		}
	}
	return out
}

// lockedCopy returns the lock m is the copy of (nil if m is not one).
func (st *LoadoutState) lockedCopy(m *store.Mod) *Locked {
	if m.Origin == "" || m.Status != identity.Live || m.Unloadable != "" || !m.Kind.Managed() {
		return nil
	}
	var og scan.Origin
	if json.Unmarshal([]byte(m.Origin), &og) != nil || og.InstanceID == "" || og.InstanceID == m.ID {
		return nil
	}
	up := st.Ix.ByID[og.InstanceID]
	if up == nil || up.Status != identity.Live || up.Unloadable != "" {
		return nil // upstream gone, or hidden (then the RimCrow-style rule applies)
	}
	return &Locked{Copy: m, Upstream: up, Origin: og,
		Updated: og.SnapshotHash != "" && !strings.EqualFold(hex.EncodeToString(up.SnapHash), og.SnapshotHash)}
}

// lockFor finds the lock a reference names: the copy itself, or an upstream (preferring
// the copy the current plan uses).
func (st *LoadoutState) lockFor(m *store.Mod) (*Locked, error) {
	if l := st.lockedCopy(m); l != nil {
		return l, nil
	}
	var cands []*Locked
	for _, l := range st.Locked() {
		if l.Upstream.ID == m.ID {
			if st.List.Index(l.Copy.ID) >= 0 {
				return l, nil
			}
			cands = append(cands, l)
		}
	}
	switch len(cands) {
	case 0:
		return nil, nil
	case 1:
		return cands[0], nil
	}
	mods := make([]*store.Mod, len(cands))
	for i, l := range cands {
		mods[i] = l.Copy
	}
	return nil, &Ambiguous{Ref: st.Ix.Ref(m.ID), Mods: mods}
}

// PinResult is the outcome of Pin and PinUpdate (07 §5.2, §5.4).
type PinResult struct {
	From *store.Mod  // the instance copied
	Copy *CopyResult // the files copied (counted only on a dry run)
	// CopyMod is the new instance after the rescan (nil on a dry run).
	CopyMod *store.Mod
	// Replaced is the instance the copy replaces in the current plan (nil: the plan is
	// unchanged because neither it nor the old copy is enabled).
	Replaced *store.Mod
	Swap     *EditResult
	Scan     *ScanReport
	// Update only: the previous copy (left where it is) and the semantic files that differ
	// from it to the upstream.
	Old    *store.Mod
	Diff   []string
	DryRun bool
	// Blocked: why the copy is not swapped in although Replaced is enabled (the game
	// would not load it). A dry run judges it for the copy it would make.
	Blocked string
	// Moved: update only, the old copy was in Mods/ and moves to the lock library first.
	Moved *MoveResult
	// OnlyPaused: the chosen Workshop version was installed already; only its updates paused.
	OnlyPaused bool
	// Reason: why the player (or an agent) made it, kept in the copy's note (16 §2.9).
	Reason string
	// IntoMods: the copy is a real folder in the game's Mods/ (PinOpts.IntoMods).
	IntoMods bool
	// Game: the Game Config whose game's Mods/ got the copy when that is not the current
	// game's (PinOpts.Game); its lists are not changed, so Replaced and Swap stay nil.
	Game string
	// Kept: the original is enabled but the current plan keeps it, because the player
	// chose not to switch to the copy (PinOpts.Swap, setting backup.swap; GitHub #71).
	Kept *store.Mod
}

// PinOpts is how pin makes its copy (07 §5.2).
type PinOpts struct {
	Name   string // the folder name ("": the default for where it goes)
	Git    bool
	DryRun bool
	Reason string // kept in the copy's note
	// IntoMods copies into the current game's Mods/ as a real folder named
	// "<Mod name>-<Workshop ID>" (ModsCopyName) instead of the lock library, for a player
	// who edits the copy there by hand (GitHub #54, #63). The game reads it directly, so no
	// _Archo_ link; another copy of the package in Mods/ or a taken name is refused.
	IntoMods bool
	// Game, with IntoMods: the Game Config (name or ID) whose game's Mods/ gets the copy;
	// "" or one on the current game's folder is the current game. Another game's lists are
	// not changed: the player enables the copy there (07 §5.2).
	Game string
	// Swap: whether the current plan switches to the copy when it uses the original; nil
	// follows the setting backup.swap (on unless the player turned it off; GitHub #71).
	Swap *bool
	// WasUsed: the current plan used the original when the player confirmed the backup. One
	// that waited behind another backup of the same Mod finds that backup in the plan
	// instead, and still switches the plan as its confirmation said.
	WasUsed bool
}

// BackupSwapSetting: after a backup, the current plan uses the copy (on, the default) or
// keeps the original (off) (07 §5.2, GitHub #71).
const BackupSwapSetting = "backup.swap"

// BackupSwapOn: the setting backup.swap is on (the default).
func (a *App) BackupSwapOn() bool { return a.Store.Meta("cfg:"+BackupSwapSetting) != "off" }

// swaps is whether a backup made with o switches the current plan to its copy.
func (o PinOpts) swaps(a *App) bool {
	if o.Swap != nil {
		return *o.Swap
	}
	return a.BackupSwapOn()
}

// enabledCopyOf is the copy in the plan that RimArcho made from up (its origin marker names
// it); nil when there is none.
func (st *LoadoutState) enabledCopyOf(up *store.Mod) *store.Mod {
	for _, m := range st.Ix.Mods {
		var og scan.Origin
		if m.Origin != "" && st.List.Index(m.ID) >= 0 && json.Unmarshal([]byte(m.Origin), &og) == nil && og.InstanceID == up.ID {
			return m
		}
	}
	return nil
}

// Pin creates a locked version (07 §5.2): copy into the lock library with an origin
// marker, rescan, and swap the copy in for the original in the current plan when the
// original is enabled. The game sees the copy only through an _Archo_ link (09 §3).
func (a *App) Pin(ref, name string, git, dryRun bool) (*PinResult, error) {
	return a.PinFor(ref, name, git, dryRun, "")
}

// PinFor is Pin with the reason it is made for, kept in the copy's note.
func (a *App) PinFor(ref, name string, git, dryRun bool, reason string) (*PinResult, error) {
	return a.PinWith(ref, PinOpts{Name: name, Git: git, DryRun: dryRun, Reason: reason})
}

// PinWith is Pin with every choice, among them a copy into the game's Mods/.
func (a *App) PinWith(ref string, o PinOpts) (*PinResult, error) {
	st, err := a.Loadout()
	if err != nil {
		return nil, err
	}
	m, err := st.Ix.ResolveOne(ref)
	if err != nil {
		return nil, err
	}
	if err := generatedRefusal(st.Ix, m, "locked or copied"); err != nil {
		return nil, err
	}
	res := &PinResult{From: m, DryRun: o.DryRun, Reason: o.Reason, IntoMods: o.IntoMods}
	switch {
	case st.List.Index(m.ID) < 0:
		if o.WasUsed && o.swaps(a) {
			res.Replaced = st.enabledCopyOf(m)
		}
	case o.swaps(a):
		res.Replaced = m
	default:
		res.Kept = m
	}
	if o.IntoMods && o.Game != "" {
		te, err := a.otherGameEnv(st.Ix.Env, o.Game)
		if err != nil {
			return nil, err
		}
		if te != nil {
			res.Game, res.Replaced, res.Kept = te.Name, nil, nil
			return res, a.pinIntoOtherGame(st, res, te, o)
		}
	}
	return res, a.makeLock(st, res, o.Name, o.Git)
}

// PinUpdate remakes a locked version from the upstream's current content (07 §5.4): a
// fresh copy under a new folder name replaces the old copy (or the upstream) in the
// current plan; the old copy stays in the library. An old copy still in Mods/ (made before
// the library) is moved into the library first. ref may name the copy or the upstream.
func (a *App) PinUpdate(ref, name string, git, dryRun bool) (*PinResult, error) {
	return a.PinUpdateFor(ref, name, git, dryRun, "")
}

// PinUpdateFor is PinUpdate with the reason, kept in the new copy's note.
func (a *App) PinUpdateFor(ref, name string, git, dryRun bool, reason string) (*PinResult, error) {
	st, err := a.Loadout()
	if err != nil {
		return nil, err
	}
	m, err := st.Ix.ResolveOne(ref)
	if err != nil {
		return nil, err
	}
	if err := generatedRefusal(st.Ix, m, "locked or copied"); err != nil {
		return nil, err
	}
	l, err := st.lockFor(m)
	if err != nil {
		return nil, err
	}
	if l == nil {
		if h := st.HiddenOf(m.ID); h != nil && h.Kind == HiddenPinned || st.pinnedBy(m) != nil {
			return nil, fmt.Errorf("%s is locked by another manager (About.xml renamed); archo unpin it, then archo pin it again", st.Ix.Ref(m.ID))
		}
		return nil, fmt.Errorf("%s is not a locked version RimArcho made (archo pin %s creates one)", st.Ix.Ref(m.ID), st.Ix.Ref(m.ID))
	}
	if a.madeIntoMods(st, l.Copy) {
		return nil, fmt.Errorf("%s was copied into the game's Mods folder to be kept there; a new copy beside it would have the same package ID, which the game loads only once. Rename or move it first (archo pin %s --move-to-library), or make a copy of the upstream under another name", st.Ix.Ref(l.Copy.ID), st.Ix.Ref(l.Copy.ID))
	}
	if !l.Updated {
		return nil, fmt.Errorf("%s has not changed since %s was copied from it; nothing to update", st.Ix.Ref(l.Upstream.ID), st.Ix.Ref(l.Copy.ID))
	}
	res := &PinResult{From: l.Upstream, Old: l.Copy, DryRun: dryRun, Reason: reason}
	if res.Diff, err = a.DiffInstances(l.Copy, l.Upstream); err != nil {
		return nil, err
	}
	if l.Copy.Kind.GameMods() {
		if res.Moved, err = a.moveToLibrary(st, l.Copy, dryRun); err != nil {
			return nil, err
		}
		if !dryRun {
			if st, err = a.Loadout(); err != nil {
				return nil, err
			}
			if res.Moved.After == nil {
				return res, fmt.Errorf("moved %s to %s, but the scan did not find it there", st.Ix.Ref(l.Copy.ID), res.Moved.To)
			}
			if l = st.lockedCopy(res.Moved.After); l == nil {
				return res, fmt.Errorf("moved to %s, but it is no longer recognised as a locked version", res.Moved.To)
			}
			res.Old, res.From = l.Copy, l.Upstream
		}
	}
	switch {
	case st.List.Index(l.Copy.ID) >= 0:
		res.Replaced = l.Copy
	case st.List.Index(l.Upstream.ID) >= 0:
		res.Replaced = l.Upstream
	}
	return res, a.makeLock(st, res, name, git)
}

// pinnedBy is the hidden workshop instance that m (a loadable copy) pins, RimCrow-style.
func (st *LoadoutState) pinnedBy(m *store.Mod) *Hidden {
	for _, h := range st.Hidden() {
		if h.Kind == HiddenPinned && h.Copy.ID == m.ID {
			return h
		}
	}
	return nil
}

// freeName is base, or base2, base3 … whichever does not exist under root.
func freeName(root, base string) string {
	name := base
	for i := 2; ; i++ {
		if _, err := os.Lstat(filepath.Join(root, name)); err != nil {
			return name
		}
		name = base + strconv.Itoa(i)
	}
}

// makeLock copies res.From, rescans and swaps the copy in for res.Replaced.
func (a *App) makeLock(st *LoadoutState, res *PinResult, name string, git bool) error {
	return a.makeVersionLock(context.Background(), st, res, name, git, "", "", "")
}

func (a *App) makeVersionLock(ctx context.Context, st *LoadoutState, res *PinResult, name string, git bool, folder, ws, manifest string) error {
	if !res.DryRun && !res.IntoMods {
		a.chooseOwnDir(lockOwn) // the library's place is fixed before the copy's is
	}
	root := a.lockRoot(st.Ix.Env)
	switch {
	case res.IntoMods:
		var err error
		if root, name, err = a.intoModsTarget(st, res.From, name); err != nil {
			return err
		}
	case !res.DryRun:
		if _, err := a.lockSource(st.Ix, true); err != nil {
			return err
		}
	}
	var err error
	if folder == "" {
		res.Copy, err = a.copyLocal(st, res.From, root, name, git, res.DryRun)
	} else {
		if err := ctx.Err(); err != nil {
			return err
		}
		res.Copy, err = a.copyLocalFrom(res.From, root, name, false, false, folder, ws, manifest)
	}
	if err != nil {
		return err
	}
	if res.DryRun {
		switch {
		case res.Replaced == nil:
		case res.IntoMods: // the game reads Mods/ itself; another copy there was refused
			if res.From.Unloadable != "" {
				res.Blocked = "unloadable: " + res.From.Unloadable
			}
		default:
			res.Blocked = st.inWords(swapBlocker(st, plannedCopy(res.From, res.Copy.Dir), res.Replaced))
		}
		return nil
	}
	// Scan so the copy has a ref (and its lineage via the origin marker) right away.
	if res.Scan, err = a.Scan(false); err != nil {
		return err
	}
	ix, err := a.Index()
	if err != nil {
		return err
	}
	res.CopyMod = ix.ModAt(res.Copy.Dir)
	if res.CopyMod != nil {
		// The copy's note starts from this (16 §2.9): made when, for which plan, why.
		made := &store.Made{Kind: "pin", At: a.Now().UTC(), Reason: res.Reason}
		switch {
		case res.Old != nil:
			made.Kind = "pin-update"
		case res.IntoMods:
			made.Kind = MadeIntoMods
		}
		if res.Replaced != nil && st.Plan != nil {
			made.Plans = []string{st.Plan.Name}
		}
		if err := a.Store.SetMade(res.CopyMod.ID, made); err != nil {
			return err
		}
	}
	if res.Replaced == nil || res.CopyMod == nil {
		return nil
	}
	if manifest != "" {
		return a.switchWorkshopCopy(ctx, st, res, ws, manifest)
	}
	// The copy is deployable (an _Archo_ link on save or launch); should the game still not
	// be able to load it, the plan is left as it is.
	st2, err := a.Loadout()
	if err != nil {
		return err
	}
	if why := swapBlocker(st2, res.CopyMod, res.Replaced); why != "" {
		res.Blocked = st2.inWords(why)
		return nil
	}
	res.Swap, err = a.Swap(ix.Ref(res.Replaced.ID), ix.Ref(res.CopyMod.ID))
	return err
}

// Unlike Swap, a Workshop switch has a direction. Resolve both full IDs and
// check the intended plan inside the same workspace guard as the undoable edit.
func (a *App) switchWorkshopCopy(ctx context.Context, before *LoadoutState, res *PinResult, ws, manifest string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	swap, err := a.edit("swap", func(st *LoadoutState, l loadout.List) (loadout.List, []string, error) {
		if err := ctx.Err(); err != nil {
			return nil, nil, err
		}
		if before.Plan == nil || st.Plan == nil || before.Plan.ID != st.Plan.ID || before.Ix.Env.ID != st.Ix.Env.ID {
			return nil, nil, fmt.Errorf("active plan changed; version kept as backup")
		}
		out, in := st.Ix.ByID[res.Replaced.ID], st.Ix.ByID[res.CopyMod.ID]
		item, pin := a.WorkshopBase(st.Ix, res.CopyMod.ID)
		if in == nil || item != ws || pin != manifest || !a.IsLockSource(st.Ix.Source(in.SourceID)) {
			return nil, nil, fmt.Errorf("Workshop backup changed; plan unchanged")
		}
		i := l.Index(res.Replaced.ID)
		if l.Index(in.ID) >= 0 {
			if i < 0 {
				return l, nil, nil
			}
			return nil, nil, fmt.Errorf("both Workshop copies are enabled; plan unchanged")
		}
		item, err := a.workshopVersionItem(st.Ix, out)
		if i < 0 || err != nil || item != ws || out.LineageID != res.Replaced.LineageID {
			return nil, nil, fmt.Errorf("enabled Workshop copy changed; version kept as backup")
		}
		if err := swapRefusal(st, out, in); err != nil {
			res.Blocked = err.Error()
			return nil, nil, fmt.Errorf("version saved as backup; switch blocked: %w", err)
		}
		l[i] = loadout.Entry{Instance: in.ID}
		return l, nil, ctx.Err()
	})
	if err == nil && !swap.Before.Equal(swap.State.List) {
		res.Swap = swap
	}
	return err
}

// plannedCopy is the instance the rescan would find for a copy of m made at dir in the
// lock library, with what swapBlocker reads, for judging it before it exists.
func plannedCopy(m *store.Mod, dir string) *store.Mod {
	return &store.Mod{ID: "planned copy", LineageID: m.LineageID, PackageID: m.PackageID, Status: identity.Live, Unloadable: m.Unloadable,
		Kind: source.Extra, SourceLabel: LockLabel, Rel: filepath.Base(dir), RealPath: dir}
}

// ModAt is the live instance whose folder is dir (nil if none).
func (ix *Index) ModAt(dir string) *store.Mod {
	want := []string{filepath.Clean(dir)}
	if real, err := source.RealPath(dir); err == nil {
		want = append(want, filepath.Clean(real))
	}
	for _, x := range ix.Mods {
		if !x.TombstoneAt.IsZero() {
			continue
		}
		for _, w := range want {
			if strings.EqualFold(filepath.Clean(ix.ModDir(x)), w) {
				return x
			}
		}
	}
	return nil
}

// swapBlocker is why in cannot replace out in the list (whyNotLoadable), judged as the game
// would see it after the swap: out's own registration does not count against in. Its
// _Archo_ link goes on the next save; a plain Mods/ folder is moved into the lock library by
// save or launch --move-duplicates (07 §5.2 step 6) and aside during a test run (20 §1).
// VM 2026-11-10: pinning a Mod whose original is a Mods/ folder left the plan unchanged.
func swapBlocker(st *LoadoutState, in, out *store.Mod) string {
	why := whyNotLoadable(st, in)
	if why == "" || !strings.HasPrefix(why, "pkg.duplicate-installed") {
		return why
	}
	var cs []loadout.Candidate
	for _, c := range st.cands {
		if c.ID != out.ID && c.ID != in.ID {
			cs = append(cs, c)
		}
	}
	if st.Reg.Known(in.ID) {
		for _, c := range st.cands {
			if c.ID == in.ID {
				cs = append(cs, c)
			}
		}
	} else if st.Deployable(in) {
		cs = append(cs, deployCandidate(in))
	}
	if loadout.NewRegistry(cs).Loadable(in.ID) {
		return ""
	}
	return why
}
