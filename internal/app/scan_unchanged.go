package app

import (
	"github.com/ToumanLin/RimArcho/internal/env"
	"github.com/ToumanLin/RimArcho/internal/scan"
	"github.com/ToumanLin/RimArcho/internal/source"
)

// keepUnchanged makes an Unchanged scan keep the stored fingerprint of every Mod folder whose
// signature is the one the last scan recorded (04 §1.6): only the folders that changed are
// walked. It also lists the changed folders for the scan's row. Every folder is read when
// the game's version changed, when the scan is full, and for a source the last scan did not
// record.
func (a *App) keepUnchanged(e *env.Environment, o ScanOptions, set *scanSourceSet, entries map[string]map[string]string, collect *scan.Options, run *scanRun) error {
	unchanged := map[string]bool{}
	for _, s := range set.active {
		before := a.storedFolderEntries(s.ID)
		if before == nil {
			run.full = true
			continue
		}
		now := entries[s.ID]
		for _, name := range changedFolders(before, now) {
			label := name
			if len(set.active) > 1 && !s.Kind.WorkshopLike() {
				label = s.Label + "/" + name
			}
			run.changed = append(run.changed, label)
		}
		for name, sig := range now {
			if before[name] == sig {
				unchanged[scan.LocKey(s.ID, name)] = true
			}
		}
	}
	switch {
	case !o.Unchanged:
		return nil
	case o.Full:
		run.why = "full scan"
		return nil
	case gameUpdated(e):
		run.why = "the game was updated"
		return nil
	case run.full:
		run.why = "first scan of a Mod folder"
	}
	kept, err := a.Store.CurrentKept(e.GameID)
	if err != nil {
		return err
	}
	// the previous file lists the scan's options already hold (scanCollectOptions): loading
	// them again took a third of an automatic rescan of 5,319 Mods (345,000 files)
	prevFiles := collect.PrevFiles
	if prevFiles == nil {
		prev, err := a.Store.CurrentFiles(e.GameID)
		if err != nil {
			return err
		}
		prevFiles = func(l scan.Location) map[string]scan.File { return prev[l.Key()] }
	}
	collect.Reuse = func(l scan.Location) (scan.Kept, bool) {
		key := l.Key()
		k, ok := kept[key]
		if !ok || k.FP.Count == 0 || !unchanged[key] || k.Decl.Stale(l.Kind == source.Official) {
			return scan.Kept{}, false // a declaration from before GitHub #50 is read again (04 §1.5)
		}
		sem := scan.SemanticSet{}
		for rel, f := range prevFiles(l) {
			if f.HasHash {
				sem[rel] = f.Hash
			}
		}
		k.FP.Semantic, k.FP.Reused = sem, len(sem)
		run.keptN.Add(1)
		return k, true
	}
	return nil
}

// gameUpdated reports whether the game folder names another version than the last scan
// recorded.
func gameUpdated(e *env.Environment) bool {
	v := env.ReadGameVersion(e.GameRoot)
	return v != "" && e.GameVersion != "" && v != e.GameVersion
}
