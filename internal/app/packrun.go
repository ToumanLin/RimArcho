package app

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/ToumanLin/RimArcho/internal/env"
	"github.com/ToumanLin/RimArcho/internal/fileop"
	"github.com/ToumanLin/RimArcho/internal/source"
	"github.com/ToumanLin/RimArcho/internal/store"
)

// A pack run takes the Game Config's own links out of Mods/ (the _Archo_ links of Mods the
// pack carries too) and puts its !ArchoPack_ links in (10 §3). When the run ends, by an
// exit, a crash or a kill, RimArcho puts the Game Config's links back and takes the pack's
// out, so a game started next from Steam loads the Game Config's Mods, not the pack's
// (09 §3). The run is recorded in packruns.json in the data directory when the game starts;
// whichever RimArcho sees first that the game is gone restores it: the window while it
// follows the game, every archo process as it starts (RimArcho restarted while the pack
// ran), and the next launch or save before it writes Mods/.

// packRunsFile holds the pack runs whose Mods/ has not been restored yet.
const packRunsFile = "packruns.json"

// packRunWait is how long a pack run started through Steam may go unseen before its game
// counts as gone: Steam may take a while to start it, and links taken back before then would
// start the pack without its Mods.
const packRunWait = 10 * time.Minute

// packRun is one pack run's record: where it changed Mods/ and what it took out.
type packRun struct {
	Mods    string    `json:"mods"`
	Game    string    `json:"game"`
	Pack    string    `json:"pack"`
	EnvID   string    `json:"env"`
	Started time.Time `json:"started"`
	// Seen: the game was seen running (a direct start is seen as it starts).
	Seen bool `json:"seen"`
	// Starting: the launch has begun to change Mods/ and its game has not started. Left by a
	// RimArcho that ended there, it is due as soon as no RimArcho holds the launch lock.
	Starting bool `json:"starting,omitempty"`
	// Removed: the Game Config's links the run took out, to put back.
	Removed []packRunLink `json:"removed,omitempty"`
}

type packRunLink struct {
	Name   string `json:"name"`
	Target string `json:"target"`
	Mod    string `json:"mod,omitempty"`
}

// PackRestore is what putting a Game Config's links back did in one Mods/ folder.
type PackRestore struct {
	Mods, Pack string
	Removed    int      // the pack's links taken out
	Restored   int      // the Game Config's links put back
	Skipped    []string // links not put back: the name is taken or the folder is gone
}

// packRunsMu keeps one process's restores and records apart; processes keep apart by
// lockGameLinks and by reading the file again before each write.
var packRunsMu sync.Mutex

func (a *App) packRunsPath() string { return filepath.Join(a.Home, packRunsFile) }

func (a *App) readPackRuns() ([]packRun, error) {
	b, err := os.ReadFile(a.packRunsPath())
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var runs []packRun
	if err := json.Unmarshal(b, &runs); err != nil {
		return nil, fmt.Errorf("%s: %w", a.packRunsPath(), err)
	}
	return runs, nil
}

// updatePackRuns reads the file again, lets change edit it and writes it (removed when empty).
func (a *App) updatePackRuns(change func([]packRun) []packRun) error {
	runs, err := a.readPackRuns()
	if err != nil {
		return err
	}
	runs = change(runs)
	path := a.packRunsPath()
	if len(runs) == 0 {
		if err := fileop.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
		return nil
	}
	b, err := json.MarshalIndent(runs, "", "  ")
	if err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := fileop.WriteFile(tmp, b, 0o644); err != nil {
		return err
	}
	return renameRead(tmp, path)
}

// PackRunPending reports whether a pack run's Mods/ waits to be restored (a file check).
func (a *App) PackRunPending() bool {
	_, err := os.Stat(a.packRunsPath())
	return err == nil
}

// recordPackRun notes a pack run before it changes Mods/ (starting), and again once its game
// started: removed are the launch's link changes;
// the Game Config's links among them are what a restore puts back. A run not yet restored
// in the same Mods/ keeps what it took out.
func (a *App) recordPackRun(e *env.Environment, mods, pack, method string, removed []LinkChange, starting bool) error {
	run := packRun{Mods: realOrAbs(mods), Game: e.GameRoot, Pack: pack, EnvID: e.ID, Started: a.Now().UTC(), Seen: method == "direct" && !starting, Starting: starting}
	for _, c := range removed {
		if c.Op == "remove" && !packLink(c.Name) && c.Target != "" {
			run.Removed = append(run.Removed, packRunLink{Name: c.Name, Target: c.Target, Mod: c.Mod})
		}
	}
	packRunsMu.Lock()
	defer packRunsMu.Unlock()
	return a.updatePackRuns(func(runs []packRun) []packRun {
		out := runs[:0]
		for _, r := range runs {
			if env.PathKey(r.Mods) != env.PathKey(run.Mods) {
				out = append(out, r)
				continue
			}
			have := map[string]bool{}
			for _, l := range run.Removed {
				have[strings.ToLower(l.Name)] = true
			}
			for _, l := range r.Removed {
				if !have[strings.ToLower(l.Name)] {
					run.Removed = append(run.Removed, l)
				}
			}
		}
		return append(out, run)
	})
}

// forgetPackRun drops the record of mods: a write of the Game Config's list made Mods/ its
// own again.
func (a *App) forgetPackRun(mods string) {
	if !a.PackRunPending() {
		return
	}
	packRunsMu.Lock()
	defer packRunsMu.Unlock()
	_ = a.updatePackRuns(func(runs []packRun) []packRun {
		out := runs[:0]
		for _, r := range runs {
			if env.PathKey(r.Mods) != env.PathKey(realOrAbs(mods)) {
				out = append(out, r)
			}
		}
		return out
	})
}

// RestorePackRuns puts the Game Config's links back in every Mods/ whose pack run ended
// (09 §3): its !ArchoPack_ links go, the _Archo_ links the run took out come back where
// their folder is still there and the name is free. A run whose game still runs, or one
// started through Steam less than packRunWait ago and not yet seen running, is left. Where
// running games cannot be detected, nothing is restored.
func (a *App) RestorePackRuns() ([]PackRestore, error) {
	if !a.packRunsDetectable() {
		return nil, nil
	}
	packRunsMu.Lock()
	defer packRunsMu.Unlock()
	due, seen, err := a.packRunStates()
	if err != nil {
		return nil, err
	}
	done := map[string]bool{}
	var out []PackRestore
	var errs []error
	for _, r := range due {
		res, err := a.restorePackRun(r)
		if err != nil {
			errs = append(errs, fmt.Errorf("Could not restore links in %s. I’ll retry: %w", r.Mods, err))
			continue
		}
		done[env.PathKey(r.Mods)] = true
		out = append(out, res)
	}
	errs = append(errs, a.settlePackRuns(seen, done))
	return out, errors.Join(errs...)
}

// PackRunsDue notes the pack runs whose game is seen running and reports whether one has
// ended (RestorePackRuns would restore it): the window asks this at each game poll and
// restores only then.
func (a *App) PackRunsDue() bool {
	if !a.packRunsDetectable() {
		return false
	}
	packRunsMu.Lock()
	defer packRunsMu.Unlock()
	due, seen, err := a.packRunStates()
	if err != nil {
		return false
	}
	_ = a.settlePackRuns(seen, nil)
	return len(due) > 0
}

// packRunsDetectable: a run is pending and running games can be detected here (09 §4).
func (a *App) packRunsDetectable() bool {
	if !a.PackRunPending() {
		return false
	}
	return a.GameProbe != nil || runtime.GOOS == "windows" || runtime.GOOS == "linux" || runtime.GOOS == "darwin"
}

// packRunStates reads the runs: due are those whose game is gone, seen the Mods/ keys of
// runs whose game runs now and was not seen before.
func (a *App) packRunStates() (due []packRun, seen map[string]bool, err error) {
	runs, err := a.readPackRuns()
	if err != nil {
		return nil, nil, err
	}
	probe := a.probe()
	seen = map[string]bool{}
	for _, r := range runs {
		if r.Starting {
			unlock, err := a.tryLaunch()
			if err != nil {
				continue // its launch is at work
			}
			unlock()
			due = append(due, r)
			continue
		}
		if probe(r.Game) != nil {
			if !r.Seen {
				seen[env.PathKey(r.Mods)] = true
			}
			continue
		}
		if r.Seen || a.Now().Sub(r.Started) >= packRunWait {
			due = append(due, r)
		}
	}
	return due, seen, nil
}

// settlePackRuns marks the runs in seen as seen and drops those in done.
func (a *App) settlePackRuns(seen, done map[string]bool) error {
	if len(seen) == 0 && len(done) == 0 {
		return nil
	}
	return a.updatePackRuns(func(runs []packRun) []packRun {
		kept := runs[:0]
		for _, r := range runs {
			k := env.PathKey(r.Mods)
			if done[k] {
				continue
			}
			if seen[k] {
				r.Seen = true
			}
			kept = append(kept, r)
		}
		return kept
	})
}

// dropRunSteps closes the link ledger's unfinished steps on the links r changes: a RimArcho
// that ended while it started or restored the run left them. The restore reads Mods/ as it is
// and makes every one of these links what the Game Config has, so nothing is left to finish.
// Any other unfinished step stays for the confirmed repair.
func (a *App) dropRunSteps(r packRun) error {
	rows, err := a.Store.ManagedLinks()
	if err != nil {
		return err
	}
	var mine []store.ManagedLink
	for _, row := range rows {
		ours := packLink(row.Name) || slices.ContainsFunc(r.Removed, func(l packRunLink) bool { return strings.EqualFold(l.Name, row.Name) })
		if !store.LinkFinished(row.Phase) && row.From == "" && row.To == "" && ours && env.PathKey(row.Mods) == env.PathKey(r.Mods) {
			mine = append(mine, row)
		}
	}
	if len(mine) == 0 {
		return nil
	}
	unlock, err := lockGameLinks(realOrAbs(r.Mods))
	if err != nil {
		return err
	}
	defer unlock()
	for _, row := range mine {
		if p := filepath.Join(row.Mods, row.Name); emptyShell(p) {
			if err := fileop.Remove(p); err != nil {
				return err
			}
		}
		if err := a.Store.LinkEntryPhase(row.Operation, row.Mods, row.Name, "rolled-back"); err != nil {
			return err
		}
	}
	return nil
}

// restorePackRun puts r's Mods/ back as the Game Config had it.
func (a *App) restorePackRun(r packRun) (PackRestore, error) {
	res := PackRestore{Mods: r.Mods, Pack: r.Pack}
	if err := a.dropRunSteps(r); err != nil {
		return res, err
	}
	links, err := a.packLinksIn(r.Mods)
	if errors.Is(err, os.ErrNotExist) {
		return res, nil
	}
	if err != nil {
		return res, err
	}
	changes := links.Links
	res.Removed = len(changes)
	gone := map[string]bool{}
	for _, c := range changes {
		gone[strings.ToLower(c.Name)] = true
	}
	for _, l := range r.Removed {
		path := filepath.Join(r.Mods, l.Name)
		if _, err := os.Lstat(path); err != nil && !errors.Is(err, os.ErrNotExist) {
			return res, err
		} else if err == nil && !gone[strings.ToLower(l.Name)] {
			if source.IsLink(path) && sameDir(path, l.Target) {
				continue // already back
			}
			res.Skipped = append(res.Skipped, l.Name)
			continue
		}
		if fi, err := os.Stat(l.Target); err != nil && !errors.Is(err, os.ErrNotExist) {
			return res, err
		} else if err != nil || !fi.IsDir() {
			res.Skipped = append(res.Skipped, l.Name)
			continue
		}
		changes = append(changes, LinkChange{Op: "add", Name: l.Name, Target: l.Target, Mod: l.Mod})
		res.Restored++
	}
	if len(changes) == 0 {
		return res, nil
	}
	if err := a.checkRoots(r.Mods); err != nil {
		return res, err
	}
	return res, a.applyLinks(r.Mods, changes)
}
