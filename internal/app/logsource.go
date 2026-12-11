package app

import (
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/ToumanLin/RimArcho/internal/env"
	"github.com/ToumanLin/RimArcho/internal/loadout"
	"github.com/ToumanLin/RimArcho/internal/store"
)

// RunSource is what wrote a log or plays a running game (06 §4, 09 §4): the newest launch
// record that started no later than the moment, unless RimArcho wrote ModsConfig.xml after
// that launch started and before the moment while no game ran (a game started from Steam
// plays what was last written); else that write record; else unknown.
type RunSource struct {
	Launch  *store.LaunchRecord // the launch it maps to (nil: none)
	ByWrite bool                // no launch: attributed through the write record (07 §4.3)
	At      time.Time           // the launch's start or the write's time
	EnvID   string              // the launch's environment ("" when attributed by the write)
	PlanID  int64               // the plan played or written (0: a pack, or unknown)
	Plan    string              // its name ("" when the plan is gone)
	Pack    string              // the pack played
	// Fingerprint is the played list's ListFingerprint ("" when not known).
	Fingerprint string
	// VersionN is the plan version played or written (0: not known).
	VersionN int
	Unknown  bool // neither a launch nor a write matches
}

// sharedEnvs are the environments whose game writes into e's user data folder: e and
// every environment sharing that folder (03 §3.4).
func (a *App) sharedEnvs(e *env.Environment) []string {
	ids := []string{e.ID}
	if e.UserDataRoot == "" {
		return ids
	}
	envs, err := a.Store.Envs()
	if err != nil {
		return ids
	}
	key := store.UserDataKey(e.UserDataRoot)
	for _, o := range envs {
		if o.ID != e.ID && store.UserDataKey(o.UserDataRoot) == key {
			ids = append(ids, o.ID)
		}
	}
	return ids
}

// sourceAt says which launch or write of e's user data folder a moment t belongs to.
// plansOnly leaves pack launches out: on 1.7 a pack's game writes its own Logs/, never the
// environment's (10 §3). reg reads a written version's list for its fingerprint (nil:
// not needed).
func (a *App) sourceAt(e *env.Environment, reg *loadout.Registry, t time.Time, plansOnly bool) *RunSource {
	return a.sourceAtIDs(e, reg, t, plansOnly, a.sharedEnvs(e), true)
}

func (a *App) sourceAtIDs(e *env.Environment, reg *loadout.Registry, t time.Time, plansOnly bool, ids []string, matchRoot bool) *RunSource {
	src := &RunSource{}
	var l *store.LaunchRecord
	for at := t; ; {
		r, err := a.Store.LaunchRecordBefore(ids, at)
		if err != nil || r == nil {
			break
		}
		cmd := strings.ToLower(r.Command)
		redirectedElsewhere := (strings.Contains(cmd, "-logfile") || strings.Contains(cmd, "-nofilelog")) && !samePath(r.UserDataRoot, e.UserDataRoot)
		if (!plansOnly || r.Pack() == "") && !redirectedElsewhere && (!matchRoot || r.UserDataRoot == "" || samePath(r.UserDataRoot, e.UserDataRoot)) {
			l = r
			break
		}
		at = r.Started.Add(-time.Second)
	}
	w, werr := a.Store.ModsConfigStateAt(e.UserDataRoot)
	written := werr == nil && w.WriterPlan != 0 && !w.WrittenAt.IsZero() && !w.WrittenAt.After(t)
	if l != nil && written && w.WrittenAt.After(l.Started) && !a.writtenInRun(e.UserDataRoot, w.WrittenAt) {
		// Saved after that launch started, with no game running: a game started since
		// (from Steam, without a record) plays what was written, not what was launched
		// (VM round V1 bug 10). A save while the launched game ran changes nothing it plays.
		l = nil
	}
	if l != nil {
		src.Launch, src.At, src.EnvID, src.PlanID, src.Pack, src.Fingerprint = l, l.Started, l.EnvID, l.PlanID, l.Pack(), l.Fingerprint
		src.VersionN = l.VersionN
	} else if written {
		src.ByWrite, src.At, src.PlanID = true, w.WrittenAt, w.WriterPlan
		if p, _ := a.Store.PlanByID(w.WriterPlan); p != nil {
			src.EnvID = w.WriterEnv
			if reg != nil && (w.WriterEnv == "" || w.WriterEnv == e.ID) && w.WriterVersion > 0 {
				src.VersionN = w.WriterVersion
				// The written version's list, read as this environment reads it.
				if v, _ := a.Store.Version(p.ID, w.WriterVersion); v != nil {
					src.Fingerprint = ListFingerprint(reg.Heal(loadout.Decode(v.Entries)))
				}
			}
		}
	} else {
		src.Unknown = true
		return src
	}
	if src.PlanID != 0 {
		if p, _ := a.Store.PlanByID(src.PlanID); p != nil {
			src.Plan = p.Name
		}
	}
	return src
}

// logSource uses records for this data root for redirected logs. Default-folder logs
// also retain legacy shared-log attribution for launches without an explicit logfile.
func (a *App) logSource(st *LoadoutState, path string, mod time.Time) *RunSource {
	root := st.Ix.Env.UserDataRoot
	// A 1.7 log whose header names a pack's data folder is that pack's run (10 §3), whatever
	// the launch records say: 1.7 writes the default folder's Logs/ for a pack too when it
	// was started through Steam or crashed before its own log, and the newest plan launch
	// would otherwise take its errors (1.1.11 regression round W2 bug 3).
	if data, ok := waylithHeaderData(logHeader(path)); ok {
		if pack := a.packOfData(data); pack != "" && !samePath(data, root) {
			src := &RunSource{Pack: pack}
			// its launch, when one is recorded before the log was written
			at := mod
			for range 32 {
				r, err := a.Store.LaunchRecordBefore([]string{st.Ix.Env.ID}, at)
				if err != nil || r == nil {
					break
				}
				if strings.EqualFold(r.Pack(), pack) {
					src.Launch, src.At, src.EnvID = r, r.Started, r.EnvID
					break
				}
				at = r.Started.Add(-time.Second)
			}
			return src
		}
	}
	plansOnly := root != "" && path != "" && (!samePath(root, a.DefaultUserData(st.Ix.Env.GameRoot)) || samePath(filepath.Dir(path), filepath.Join(root, "Logs")) ||
		isWaylith(st.Ix.Env) && samePath(filepath.Dir(path), a.waylithLogDir(st.Ix.Env)))
	ids := a.sharedEnvs(st.Ix.Env)
	if es, err := a.Store.Envs(); err == nil {
		for _, e := range es {
			if samePath(root, a.DefaultUserData(st.Ix.Env.GameRoot)) && e.GameID == st.Ix.Env.GameID && e.ID != st.Ix.Env.ID {
				ids = append(ids, e.ID)
			}
		}
	}
	src := a.sourceAtIDs(st.Ix.Env, st.Reg, mod, plansOnly, ids, !samePath(root, a.DefaultUserData(st.Ix.Env.GameRoot)))
	if len(ids) > len(a.sharedEnvs(st.Ix.Env)) && src.Launch == nil {
		return &RunSource{Unknown: true}
	}
	if src.Launch != nil && src.EnvID == st.Ix.Env.ID && src.Launch.UserDataRoot != "" && !samePath(src.Launch.UserDataRoot, root) {
		return &RunSource{Unknown: true}
	}
	// An explicit startup path can contradict a time-matched launch (Steam/external
	// launches have no record). Do not assign that run to the recorded plan.
	if root := logGameRoot(path); root != "" && src.EnvID != "" {
		if es, err := a.Store.Envs(); err == nil {
			for _, e := range es {
				if e.ID == src.EnvID && !sameGameRoot(root, e.GameRoot) {
					return &RunSource{Unknown: true}
				}
			}
		}
	}
	return src
}

// judge sets r's attribution and staleness against st's plan (06 §4 new rule): the log
// is stale when it was written by another game version, when its run is not st's plan
// (another plan, another environment or a pack), when the plan's enabled list changed
// since that run, or when no launch or write matches it.
func (a *App) judge(st *LoadoutState, r *LogRun) {
	r.OtherGame = r.MM != "" && r.EnvMM != "" && r.MM != r.EnvMM
	src := a.logSource(st, r.Path, r.ModTime)
	r.Source = src
	switch {
	case src.Unknown:
		r.Unknown = true
		r.UnknownGame = a.UnregisteredLogGame(st, r.Path)
	case src.Pack != "":
		r.OtherRun = true
	case src.EnvID != "" && src.EnvID != st.Ix.Env.ID:
		r.OtherRun = true
		if envs, err := a.Store.Envs(); err == nil {
			for _, o := range envs {
				if o.ID == src.EnvID {
					r.OtherEnv = o.Name
				}
			}
		}
	case st.Plan == nil || src.PlanID != st.Plan.ID:
		r.OtherRun = true
	case src.Fingerprint == "" || src.Fingerprint != ListFingerprint(st.List) && !a.monitorSwapOnly(st, src):
		// A launch from before plans had fingerprints cannot be compared: changed.
		r.Changed = true
	}
}

// monitorSwapOnly reports whether the plan's list differs from the played one only in which
// Archo Monitor version sits at the same place (19 §6 "update"): the monitor update does not
// change what the run's errors describe, so the log stays counted (06 §4). The played
// list is the version the launch or write names, checked against its fingerprint.
func (a *App) monitorSwapOnly(st *LoadoutState, src *RunSource) bool {
	if src.PlanID == 0 || src.VersionN <= 0 {
		return false
	}
	v, err := a.Store.Version(src.PlanID, src.VersionN)
	if err != nil || v == nil {
		return false
	}
	played := loadout.Decode(v.Entries)
	if ListFingerprint(played) != src.Fingerprint {
		if played = st.Reg.Heal(played); ListFingerprint(played) != src.Fingerprint {
			return false
		}
	}
	return monitorBlind(st.Ix, played) == monitorBlind(st.Ix, st.List)
}

// monitorBlind is ListFingerprint with every Archo Monitor entry counted as one key.
func monitorBlind(ix *Index, l loadout.List) string {
	keys := make([]string, 0, len(l))
	for _, e := range l {
		if IsMonitor(ix.ByID[e.Instance]) || e.Instance == "" && packageBase(e.Missing) == MonitorPackage {
			keys = append(keys, "monitor:"+MonitorPackage)
		} else {
			keys = append(keys, e.Key())
		}
	}
	return fingerprintOf(keys)
}

// writeInRunKey is the meta key holding when a save wrote root's ModsConfig.xml while the
// game ran (Unix seconds): that write is not what the running game plays.
func writeInRunKey(root string) string { return "modsconfig-write-in-run:" + store.UserDataKey(root) }

// markWriteInRun records whether the write to root's ModsConfig.xml at at happened while the
// game ran (a save during a run, 09 §3). Only the newest write counts.
func (a *App) markWriteInRun(root string, at time.Time, running bool) error {
	key := writeInRunKey(root)
	if !running {
		if a.Store.Meta(key) == "" {
			return nil
		}
		return a.Store.SetMeta(key, "")
	}
	return a.Store.SetMeta(key, strconv.FormatInt(at.Unix(), 10))
}

// writtenInRun reports whether the write at at was a save while the game ran.
func (a *App) writtenInRun(root string, at time.Time) bool {
	return a.Store.Meta(writeInRunKey(root)) == strconv.FormatInt(at.Unix(), 10)
}
