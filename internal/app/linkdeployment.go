package app

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"runtime"

	"github.com/ToumanLin/RimArcho/internal/fileop"
	"github.com/ToumanLin/RimArcho/internal/source"
	"github.com/ToumanLin/RimArcho/internal/store"
)

// applyLinks journals deployment independently of the scan's disposable aliases. Its rows
// in the operation log stand alone (applyLinksIn).
func (a *App) applyLinks(mods string, changes []LinkChange) error {
	return a.applyLinksIn(nil, mods, changes)
}

// applyLinkChanges carries out changes; each attempted step reports to step.
func (a *App) applyLinkChanges(mods string, changes []LinkChange, step func(LinkChange, error)) error {
	if len(changes) == 0 {
		return nil
	}
	for _, c := range changes {
		if c.Op == "add" {
			if err := EnsureModsDir(mods); err != nil {
				return err
			}
			break
		}
	}
	mods = realOrAbs(mods)
	unlock, err := lockGameLinks(mods)
	if err != nil {
		return err
	}
	defer unlock()
	probe := a.stepProbe()
	for _, c := range changes {
		if probe(filepath.Dir(mods)) != nil {
			return fmt.Errorf("Affected game running: %s", filepath.Dir(mods))
		}
		var id [16]byte
		if _, err := rand.Read(id[:]); err != nil {
			return err
		}
		row := store.ManagedLink{Operation: hex.EncodeToString(id[:]), Mods: mods, Name: c.Name, Kind: "junction", Instance: c.Mod}
		if runtime.GOOS != "windows" {
			row.Kind = "symlink"
		}
		path := filepath.Join(mods, c.Name)
		var snapshot *source.LinkInfo
		if c.Op == "remove" {
			info, err := source.ReadLink(path)
			if err != nil {
				return err
			}
			if info.Kind != "junction" && info.Kind != "symlink" {
				return fmt.Errorf("unverified deployment link: %s", path)
			}
			row.Kind, row.Target = info.Kind, info.Target
			snapshot = info
		} else {
			row.NextPath, row.NextTarget = path, c.Target
			if packLink(c.Name) {
				row.Pack = filepath.Base(filepath.Dir(filepath.Dir(c.Target)))
			}
		}
		_, statErr := os.Lstat(path)
		existed := statErr == nil
		if err := a.Store.RecordLinkIntent([]store.ManagedLink{row}); err != nil {
			return err
		}
		if snapshot != nil {
			if err := source.RemoveLinkChecked(snapshot); err != nil {
				a.settleFailedLink(row.Operation, path, snapshot, existed)
				step(c, err)
				return err
			}
		} else if err := applyLinks(mods, []LinkChange{c}); err != nil {
			a.settleFailedLink(row.Operation, path, nil, existed)
			step(c, err)
			return err
		}
		step(c, nil)
		if err := a.Store.LinkPhase(row.Operation, "complete"); err != nil {
			return err
		}
	}
	return nil
}

// settleFailedLink closes the record of a single link step that failed without changing
// the disk: a removal whose link is still the one read before (before), or a creation that
// left nothing new at path. Left at intent, it would report a recovery that blocks launch
// although there is nothing to recover (09 §3). A step whose effect is unclear stays at
// intent for the confirmed repair.
func (a *App) settleFailedLink(op, path string, before *source.LinkInfo, existed bool) {
	unchanged := false
	if before != nil {
		unchanged = source.VerifyLink(before) == nil
	} else {
		_, err := os.Lstat(path)
		unchanged = existed || os.IsNotExist(err) // CreateLink removes what it made when it fails
	}
	if unchanged {
		a.Store.LinkPhase(op, "rolled-back")
	}
}

func (p *LinkLifecyclePlan) Lines() []string {
	if p == nil {
		return nil
	}
	var out []string
	for _, l := range p.Links {
		action := "detach link"
		if l.NextTarget != "" {
			action = "detach and reattach -> " + l.NextTarget
			if l.Target == "" {
				action = "create link -> " + l.NextTarget
			}
		}
		out = append(out, fmt.Sprintf("%s: %s -> %s; %s", l.Game, filepath.Join(l.Mods, l.Name), l.Target, action))
	}
	return out
}

// EnsureModsDir creates a game's missing Mods/ folder before the first link or local Mod goes
// into it, or before the window opens it (09 §3): RimWorld 1.7 ships no Mods/, and Steam removes an empty one when it updates a game
// to 1.7. Only that folder: its game folder must already exist. Anything else at the path
// is left for the link steps to report.
func EnsureModsDir(mods string) error {
	if _, err := os.Lstat(mods); !os.IsNotExist(err) {
		return nil
	}
	game := filepath.Dir(mods)
	if fi, err := os.Stat(game); err != nil || !fi.IsDir() {
		return fmt.Errorf("cannot create %s: the game folder %s is not there", mods, game)
	}
	if err := fileop.Mkdir(mods, 0o755); err != nil && !os.IsExist(err) {
		return fmt.Errorf("cannot create the game's Mods folder %s: %v", mods, err)
	}
	return nil
}
