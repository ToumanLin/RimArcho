package app

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/ToumanLin/RimArcho/internal/env"
	"github.com/ToumanLin/RimArcho/internal/identity"
	"github.com/ToumanLin/RimArcho/internal/loadout"
	"github.com/ToumanLin/RimArcho/internal/source"
	"github.com/ToumanLin/RimArcho/internal/store"
)

// ReplaceCreditItem switches only the recorded SteamCMD instance. Current lists,
// staging and restorable history follow the client copy. Every side effect
// is idempotent or journalled so a crash between plans, deployments or recycling resumes.
func (a *App) ReplaceCreditItem(it store.CreditItem) (string, error) {
	if err := a.checkNoGame(); err != nil {
		return "", err
	}
	if pending := a.Store.Meta("credit.recycle:" + it.InstanceID); pending != "" {
		return a.finishCreditRecycle(it, pending)
	}
	old, err := a.Store.Mod(it.InstanceID)
	if err != nil {
		return "", err
	}
	if old == nil || old.Kind != source.SteamCMD || old.WorkshopID() != it.WorkshopID {
		return "retained: recorded SteamCMD instance is unavailable or has changed", nil
	}
	if old.Status != identity.Live {
		if it.TargetID != "" {
			return "already replaced with Workshop", nil
		}
		return "retained: SteamCMD copy is no longer live", nil
	}
	if _, err := a.Scan(false); err != nil {
		return "", err
	}
	ix, err := a.Index()
	if err != nil {
		return "", err
	}
	var target *store.Mod
	for _, m := range ix.Mods {
		if m.Kind == source.Workshop && m.Status == identity.Live && !m.Residue && m.Unloadable == "" && m.WorkshopID() == it.WorkshopID && (it.TargetID == "" || m.ID == it.TargetID) {
			if _, err := os.ReadFile(filepath.Join(ix.ModDir(m), "About", "About.xml")); err == nil {
				target = m
				break
			}
		}
	}
	if target == nil {
		return "", CreditWait(fmt.Sprintf("waiting for scanned Workshop instance %s with readable About.xml", it.WorkshopID))
	}
	if target.LineageID != old.LineageID || target.PackageID == "" {
		return "retained: Workshop instance identity needs review", nil
	}
	// Scanning does not hold the launch/edit lock. Revalidate under it before handoff.
	unlock, err := a.lockLaunch()
	if err != nil {
		return "", CreditWait(err.Error())
	}
	unlock = sync.OnceFunc(unlock)
	defer unlock()
	result, err := a.replaceCreditLocked(it, old, target, unlock)
	unlock()
	if err == nil && (strings.HasPrefix(result, "switched to Workshop;") || strings.HasPrefix(result, "Switched to Workshop")) {
		if _, scanErr := a.Scan(false); scanErr != nil {
			return "", scanErr
		}
	}
	return result, err
}

func (a *App) replaceCreditLocked(it store.CreditItem, old, target *store.Mod, unlock func()) (string, error) {
	if err := a.checkNoGame(); err != nil {
		return "", err
	}
	fresh, err := a.Store.Mod(old.ID)
	if err != nil {
		return "", err
	}
	if fresh != nil && fresh.Status != identity.Live && it.TargetID == target.ID {
		return "already replaced with Workshop", nil
	}
	if fresh == nil || fresh.Status != identity.Live || fresh.RealPath != old.RealPath {
		return "", CreditWait("SteamCMD instance changed during scan")
	}
	envName, openPlan, planName := a.EnvName, a.OpenPlan, a.PlanName
	defer func() { a.EnvName, a.OpenPlan, a.PlanName = envName, openPlan, planName }()
	if retained, err := a.creditLoadableEverywhere(old, target); err != nil || retained != "" {
		return retained, err
	}
	if retained, err := a.creditStagingReadable(); err != nil || retained != "" {
		return retained, err
	}
	if it.State != "switching" {
		if err := a.recordCreditDeployments(&it, old, target); err != nil {
			return "", err
		}
	}
	deployments, err := a.Store.CreditDeployments(it)
	if err != nil {
		return "", err
	}
	sw, err := a.switchCreditDeployments(it, old, target, deployments)
	if err != nil {
		return "", err
	}
	if len(sw.unfinished) > 0 {
		why := fmt.Sprintf("%d of %d games switched to Workshop; %s", sw.switched, len(deployments), strings.Join(sw.unfinished, "; "))
		if sw.gone == len(sw.unfinished) {
			// nothing left can change by waiting: keep the SteamCMD copy for good
			return "retained: " + why, nil
		}
		return "", errors.New(why)
	}
	if err := a.checkNoGame(); err != nil {
		return "", err
	}
	plans, err := a.Store.Plans()
	if err != nil {
		return "", err
	}
	planIDs := make([]int64, 0, len(plans))
	for _, p := range plans {
		planIDs = append(planIDs, p.ID)
	}
	// Deployment snapshots above still need the old identity to disambiguate
	// _steam tokens. Only after handoff, atomically remap every restorable list state.
	if err := a.Store.RemapCreditPlans(planIDs, old.ID, target.ID, a.Now()); err != nil {
		return "", err
	}
	if retained, err := a.creditStillHeld(it, old, sw.blocked); err != nil || retained != "" {
		return retained, err
	}
	staged, err := a.recycleCreditCopy(it, old)
	if err != nil {
		return "", err
	}
	unlock()
	return a.finishCreditRecycle(it, staged)
}

// creditLoadableEverywhere checks that every game able to use the old copy can also use
// the new one: lists are global, even if a game never wrote that list to ModsConfig. It
// returns the "retained:" result of a game that cannot ("" all can).
func (a *App) creditLoadableEverywhere(old, target *store.Mod) (string, error) {
	envs, err := a.Store.Envs()
	if err != nil {
		return "", err
	}
	for _, e := range envs {
		a.EnvName, a.OpenPlan, a.PlanName = e.Name, 0, ""
		ix, err := a.Index()
		if err != nil {
			return "", err
		}
		reg, aliases, cands, _, err := a.registry(ix)
		if err != nil {
			return "", err
		}
		st := &LoadoutState{Ix: ix, Reg: reg, Aliases: aliases, cands: cands}
		if st.regWith(old.ID).Loadable(old.ID) && !reg.Loadable(target.ID) {
			return fmt.Sprintf("retained: Workshop copy cannot be loaded in %s; shared lists unchanged", e.Name), nil
		}
	}
	return "", nil
}

// creditStagingReadable validates every list's staging, even when another reference would
// short-circuit the search. It returns the "retained:" result of one that is unreadable.
func (a *App) creditStagingReadable() (string, error) {
	plans, err := a.Store.Plans()
	if err != nil {
		return "", err
	}
	for _, p := range plans {
		var staged []StageItem
		if raw := a.Store.Meta(store.StageKey(p.ID)); raw != "" {
			if err := json.Unmarshal([]byte(raw), &staged); err != nil {
				return fmt.Sprintf("retained: staging list %s is unreadable; repair it before replacing", p.Name), nil
			}
		}
	}
	return "", nil
}

// recordCreditDeployments records, per user data folder, the game and list whose
// ModsConfig.xml holds the old copy, then marks the item switching. The actual writer is
// captured before workspace edits; the deployment obligations outlive the task and keep an
// interrupted switch from forgetting a game.
func (a *App) recordCreditDeployments(it *store.CreditItem, old, target *store.Mod) error {
	envs, err := a.Store.Envs()
	if err != nil {
		return err
	}
	seen := map[string]bool{}
	for _, e := range envs {
		if e.UserDataRoot == "" || seen[store.UserDataKey(e.UserDataRoot)] {
			continue
		}
		seen[store.UserDataKey(e.UserDataRoot)] = true
		if err := a.recordCreditDeployment(*it, e, old); err != nil {
			return err
		}
	}
	it.State, it.TargetID = "switching", target.ID
	return a.Store.SaveCreditItem(*it)
}

// recordCreditDeployment records the deployment of one user data folder when its
// ModsConfig.xml holds the old copy.
func (a *App) recordCreditDeployment(it store.CreditItem, e *env.Environment, old *store.Mod) error {
	rec, err := a.Store.ModsConfigStateAt(e.UserDataRoot)
	if err != nil {
		return err
	}
	writer := e
	if rec.WriterEnv != "" {
		writer, err = a.Store.EnvByID(rec.WriterEnv)
		if err != nil {
			return err
		}
		if writer == nil {
			return fmt.Errorf("unknown ModsConfig writer %s", rec.WriterEnv)
		}
	}
	a.EnvName, a.OpenPlan, a.PlanName = writer.Name, rec.WriterPlan, ""
	if err := a.checkNoGame(); err != nil {
		return err
	}
	st, err := a.Loadout()
	if err != nil {
		return err
	}
	if st.FileErr != nil {
		return st.FileErr
	}
	if st.File == nil {
		return nil
	}
	list, err := a.creditGameProjection(st, rec, old.ID)
	if err != nil {
		return err
	}
	if list.Index(old.ID) >= 0 {
		if err := a.Store.AddCreditDeployment(it, writer.ID, st.Plan.ID); err != nil {
			return err
		}
	}
	return nil
}

// creditSwitch is how far switching the deployed games got.
type creditSwitch struct {
	switched, gone int
	unfinished     []string // roots that cannot be switched now
	blocked        []string // games that cannot load the Workshop copy
}

// switchCreditDeployments writes each deployed game's list with the Workshop copy. A root
// that cannot be switched now keeps its obligation (done=0) and the item stays switching,
// so the next pass retries it; the roots switched meanwhile stay switched. Until every root
// is switched, lists are not remapped and the SteamCMD copy stays.
func (a *App) switchCreditDeployments(it store.CreditItem, old, target *store.Mod, deployments []store.CreditDeployment) (*creditSwitch, error) {
	sw := &creditSwitch{blocked: []string{}}
	for _, d := range deployments {
		if err := a.checkNoGame(); err != nil {
			return nil, err
		}
		a.OpenPlan, a.PlanName = d.PlanID, ""
		st, err := a.creditDeploymentState(d)
		if err != nil {
			if errors.As(err, new(creditGone)) {
				sw.gone++
			}
			sw.unfinished = append(sw.unfinished, err.Error())
			continue
		}
		e := st.Ix.Env
		if !st.Reg.Loadable(target.ID) {
			sw.blocked = append(sw.blocked, fmt.Sprintf("Workshop copy cannot be loaded in deployed game %s", e.Name))
			continue
		}
		// Save owns registry tokens, _steam, link journal, external-edit checks and backups.
		if st.File == nil {
			sw.unfinished = append(sw.unfinished, fmt.Sprintf("deployment ModsConfig is missing in %s", e.Name))
			continue
		}
		rec, err := a.Store.ModsConfigStateAt(e.UserDataRoot)
		if err != nil {
			return nil, err
		}
		if open, err := a.creditResetOpen(st, rec); err != nil {
			return nil, err
		} else if open != nil {
			sw.unfinished = append(sw.unfinished, open.Error())
			continue
		}
		projection, err := a.creditGameProjection(st, rec, old.ID)
		if err != nil {
			return nil, err
		}
		st.List, _ = creditSwap(projection, old.ID, target.ID)
		if err := a.checkNoGame(); err != nil {
			return nil, err
		}
		if _, err := a.writeGame(st, false, false, false, old); err != nil {
			return nil, err
		}
		if err := a.Store.FinishCreditRoot(it, d.RootKey); err != nil {
			return nil, err
		}
		sw.switched++
	}
	return sw, nil
}

// creditStillHeld returns the "retained:" result when something still references the old
// copy after the remap ("" nothing does): a blocked game, a list or fixed pack, or a link.
func (a *App) creditStillHeld(it store.CreditItem, old *store.Mod, blocked []string) (string, error) {
	if len(blocked) > 0 {
		// Report only when an unremapped reference really remains below.
		if held, err := a.creditReferenced(old.ID); err != nil {
			return "", err
		} else if held {
			return "retained: " + strings.Join(blocked, "; "), nil
		}
		if pending, err := a.Store.CreditDeployments(it); err != nil {
			return "", err
		} else if len(pending) > 0 {
			return "retained: " + strings.Join(blocked, "; "), nil
		}
	}
	held, err := a.creditReferenced(old.ID)
	if err != nil {
		return "", err
	}
	if held {
		return "retained: an unavailable game list or fixed pack still references the SteamCMD copy", nil
	}
	links, err := a.IncomingLinks(old.RealPath)
	if err != nil {
		return "", err
	}
	if len(links) > 0 {
		return "retained: links still reference the SteamCMD copy", nil
	}
	return "", nil
}

// recycleCreditCopy moves the SteamCMD copy to a non-loadable sibling, reserved under the
// handoff lock; the obligation is persisted before the rename so a crash can resume
// recycling without exposing the old copy. It returns the sibling's path.
func (a *App) recycleCreditCopy(it store.CreditItem, old *store.Mod) (string, error) {
	if err := a.trashAllowed(old.RealPath); err != nil {
		return "", err
	}
	staged := filepath.Join(filepath.Dir(old.RealPath), ".archo-credit-"+it.WorkshopID+"-"+old.ID)
	if _, err := os.Lstat(staged); !os.IsNotExist(err) {
		return "", fmt.Errorf("credit recycle destination already exists: %s", staged)
	}
	if err := a.Store.SetMeta("credit.recycle:"+it.InstanceID, staged); err != nil {
		return "", err
	}
	err := a.withIncomingLinks(old.RealPath, "", func() error {
		if err := a.checkNoGame(); err != nil {
			return err
		}
		held, err := a.creditReferenced(old.ID)
		if err != nil {
			return err
		}
		if held {
			return fmt.Errorf("SteamCMD copy acquired a reference; keeping it")
		}
		if err := a.checkNoGame(); err != nil {
			return err
		}
		if _, err := os.Lstat(old.RealPath); os.IsNotExist(err) {
			return nil
		} else if err != nil {
			return err
		}
		if err := os.Rename(old.RealPath, staged); err != nil {
			return err
		}
		return a.Store.RecordRemoved(old.ID, old.RealPath, a.Now())
	})
	if err != nil {
		return "", err
	}
	return staged, nil
}

func (a *App) finishCreditRecycle(it store.CreditItem, staged string) (string, error) {
	old, err := a.Store.Mod(it.InstanceID)
	if err != nil {
		return "", err
	}
	if old == nil || old.Kind != source.SteamCMD || old.WorkshopID() != it.WorkshopID || staged != filepath.Join(filepath.Dir(old.RealPath), ".archo-credit-"+it.WorkshopID+"-"+old.ID) || source.IsLink(staged) {
		return "", fmt.Errorf("invalid credit recycle checkpoint for %s", it.InstanceID)
	}
	sources, err := a.Store.AllSources()
	if err != nil {
		return "", err
	}
	registered := false
	for _, s := range sources {
		registered = registered || s.ID == old.SourceID && s.Kind == source.SteamCMD && s.Status != source.StatusRetired && samePath(s.Root, filepath.Dir(staged))
	}
	if !registered {
		return "", fmt.Errorf("credit recycle source is no longer registered: %s", staged)
	}
	if _, err := os.Lstat(old.RealPath); err == nil {
		if _, stagedErr := os.Lstat(staged); !os.IsNotExist(stagedErr) {
			return "", fmt.Errorf("credit source reappeared while recycling is pending: %s", old.RealPath)
		}
		// A crash before rename left the source intact. Revalidate the full handoff.
		if err := a.Store.SetMeta("credit.recycle:"+it.InstanceID, ""); err != nil {
			return "", err
		}
		return "", CreditWait("retrying credit handoff before recycling")
	} else if !os.IsNotExist(err) {
		return "", err
	}
	if old.Status == identity.Live {
		if err := a.Store.RecordRemoved(old.ID, old.RealPath, a.Now()); err != nil {
			return "", err
		}
	}
	if _, err := os.Lstat(staged); err == nil {
		if err := a.trash(staged); err != nil {
			return "", err
		}
	} else if !os.IsNotExist(err) {
		return "", err
	}
	if err := a.Store.SetMeta("credit.recycle:"+it.InstanceID, ""); err != nil {
		return "", err
	}
	result := "Switched to Workshop · SteamCMD copy moved to the recycle bin"
	var textures bool
	if err := a.Store.DB.QueryRow(`SELECT EXISTS(SELECT 1 FROM texture_mod WHERE instance_id=? UNION ALL SELECT 1 FROM texture_file WHERE instance_id=?)`, old.ID, old.ID).Scan(&textures); err != nil {
		return "", err
	}
	if textures {
		result += "; texture records are bound to the old folder and content snapshot; optimise Workshop textures again"
	}
	return result, nil
}

func creditSwap(l loadout.List, old, target string) (loadout.List, int) {
	if l.Index(old) < 0 {
		return l, 0
	}
	out := loadout.List{}
	// Keep the old position, removing an already-enabled duplicate of the target.
	for _, en := range l {
		if en.Instance == target {
			continue
		}
		if en.Instance == old {
			en = loadout.Entry{Instance: target}
		}
		out = append(out, en)
	}
	return out, 1
}

// List/history references have already moved atomically. Fixed packs retain their
// physical identity and must keep the original copy.
func (a *App) creditReferenced(id string, planIDs ...int64) (bool, error) {
	for _, q := range []string{`SELECT entries FROM workspace`, `SELECT entries FROM workspace_undo`, `SELECT entries FROM loadout_version`} {
		var args []any
		if len(planIDs) > 0 {
			q += ` WHERE plan_id=?`
			args = append(args, planIDs[0])
		}
		rows, err := a.Store.DB.Query(q, args...)
		if err != nil {
			return false, err
		}
		found := false
		for rows.Next() {
			var raw string
			if err := rows.Scan(&raw); err != nil {
				rows.Close()
				return false, err
			}
			if !json.Valid([]byte(raw)) {
				rows.Close()
				return false, fmt.Errorf("cannot verify references in unreadable list")
			}
			found = found || loadout.Decode(raw).Index(id) >= 0
		}
		err = rows.Err()
		rows.Close()
		if err != nil {
			return false, err
		}
		if found {
			return true, nil
		}
	}
	// Staging-only undo steps can refer to copies absent from every entries list.
	query := `SELECT staging FROM workspace_undo WHERE staging IS NOT NULL AND staging<>''`
	var stageArgs []any
	if len(planIDs) > 0 {
		query += ` AND plan_id=?`
		stageArgs = append(stageArgs, planIDs[0])
	}
	rows, err := a.Store.DB.Query(query, stageArgs...)
	if err != nil {
		return false, err
	}
	found := false
	for rows.Next() {
		var raw string
		if err := rows.Scan(&raw); err != nil {
			rows.Close()
			return false, err
		}
		var items []StageItem
		if err := json.Unmarshal([]byte(raw), &items); err != nil {
			rows.Close()
			return false, err
		}
		for _, it := range items {
			found = found || it.Instance == id || it.After == id
		}
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return false, err
	}
	if found {
		return true, nil
	}
	plans, err := a.Store.Plans()
	if err != nil {
		return false, err
	}
	for _, p := range plans {
		if len(planIDs) > 0 && p.ID != planIDs[0] {
			continue
		}
		var staged []StageItem
		raw := a.Store.Meta(store.StageKey(p.ID))
		if raw == "" {
			continue
		}
		if err := json.Unmarshal([]byte(raw), &staged); err != nil {
			return false, err
		}
		for _, s := range staged {
			if s.Instance == id || s.After == id {
				return true, nil
			}
		}
	}
	if len(planIDs) > 0 {
		return false, nil
	}
	packs, err := a.Packs()
	if err != nil {
		return false, err
	}
	for _, p := range packs {
		for _, en := range p.Entries {
			if en.Instance == id {
				return true, nil
			}
		}
	}
	return false, nil
}

// Adding a same-package local copy can change how the old token resolves before
// handoff. An unchanged file's writer snapshot still identifies the exact Instance
// selected by the player; use that identity only at the recorded old position.
func (a *App) creditGameProjection(st *LoadoutState, rec *store.ModsConfigState, old string) (loadout.List, error) {
	projection, _ := st.Reg.FromTokens(st.File.Active)
	if rec.WriterPlan == 0 || rec.WriterVersion == 0 || !bytes.Equal(rec.Written, loadout.Hash(st.File.Raw)) {
		return projection, nil
	}
	v, err := a.Store.Version(rec.WriterPlan, rec.WriterVersion)
	if err != nil {
		return nil, err
	}
	if v == nil {
		return projection, nil
	}
	recorded := loadout.Decode(v.Entries)
	if len(recorded) == len(projection) {
		for i, en := range recorded {
			if en.Instance == old {
				projection[i] = en
			}
		}
	}
	return projection, nil
}

// Read the captured root without borrowing a sibling's mutable environment settings.
func (a *App) creditDeploymentState(d store.CreditDeployment) (*LoadoutState, error) {
	if d.UserDataRoot == "" {
		return nil, creditGone{fmt.Sprintf("credit deployment %s has no captured user data root; the SteamCMD copy stays", d.EnvID)}
	}
	g, err := a.Store.GameByID(d.GameID)
	if err != nil {
		return nil, err
	}
	if g == nil {
		return nil, creditGone{fmt.Sprintf("credit deployment installation %s is unavailable; the SteamCMD copy stays for %s", d.GameID, d.UserDataRoot)}
	}
	e := &env.Environment{ID: d.EnvID, GameID: d.GameID, Name: d.EnvName, GameRoot: g.GameRoot, GameVersion: g.GameVersion, UserDataRoot: d.UserDataRoot}
	ix, err := a.loadIndex(e)
	if err != nil {
		return nil, err
	}
	reg, aliases, cands, deploy, err := a.registry(ix)
	if err != nil {
		return nil, err
	}
	p, err := a.Store.PlanByID(d.PlanID)
	if err != nil {
		return nil, err
	}
	if p == nil {
		return nil, creditGone{fmt.Sprintf("deployment plan %d no longer exists", d.PlanID)}
	}
	ws, err := a.planWorkspace(p)
	if err != nil {
		return nil, err
	}
	latest, err := a.Store.LatestVersion(p.ID)
	if err != nil {
		return nil, err
	}
	st := &LoadoutState{Ix: ix, Reg: reg, Aliases: aliases, cands: cands, deploy: deploy, Plan: p, WS: ws, Latest: latest, localize: a.localizer(e.GameID, reg, ix), FilePath: env.ModsConfigPath(e.UserDataRoot)}
	st.List, st.Groups = st.readList(ws.Entries), loadout.DecodeGroups(ws.Groups)
	st.File, st.FileErr = loadout.ReadModsConfig(st.FilePath)
	if st.FileErr != nil {
		return nil, st.FileErr
	}
	return st, nil
}

// creditGone: a captured root that waiting cannot make switchable (no captured user data
// root, its installation or deployment plan removed). When only such roots are left the
// item is retained instead of retried.
type creditGone struct{ why string }

func (e creditGone) Error() string { return e.why }
