package app

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/ToumanLin/RimArcho/internal/source"
)

// The workspace lock serializes swaps. Record the two sibling renames before
// detaching the original; the next scan must not tombstone a copy interrupted
// between them. Only sibling basenames are accepted from this journal.
const revisionJournalKey = "workshop:replacement"

type revisionJournal struct {
	ID, Source, Name, Stage             string
	Before, After, Pause                string
	Item, BeforeManifest, AfterManifest string
}

func (a *App) beginRevision(t *revisionTarget, stage, digest, paused string) error {
	j := revisionJournal{
		ID: t.mod.ID, Source: t.mod.SourceID, Name: t.mod.Rel, Stage: filepath.Base(stage),
		Before: t.digest, After: digest, Pause: paused,
		Item: t.ws, BeforeManifest: t.old, AfterManifest: t.manifest,
	}
	data, err := json.Marshal(j)
	if err != nil {
		return err
	}
	return a.Store.UpdateMeta(revisionJournalKey, func(previous string) (string, error) {
		if previous != "" {
			return previous, fmt.Errorf("unfinished Workshop replacement; scan first")
		}
		return string(data), nil
	})
}

// A committed recycle removes the rollback directory. An interrupted swap
// retains it. Refuse changed paths; never delete a folder during recovery.
func (a *App) recoverRevision() error {
	raw := a.Store.Meta(revisionJournalKey)
	if raw == "" {
		return nil
	}
	if a.launchHeld() {
		return fmt.Errorf("unfinished Workshop replacement; scan first")
	}
	var j revisionJournal
	if err := json.Unmarshal([]byte(raw), &j); err != nil {
		return err
	}
	m, err := a.Store.Mod(j.ID)
	if err != nil {
		return err
	}
	if m == nil || !m.Kind.Managed() || m.SourceID != j.Source || m.Rel != j.Name || !strings.HasPrefix(j.Stage, ".archo-revision-") || plainName(j.Stage) != nil || plainName(j.Name) != nil {
		return fmt.Errorf("unexpected Workshop recovery target")
	}
	// A scan racing a live replacement must not wait on the writer from
	// inside a progress callback. Probe first, without holding the workspace
	// while waiting for the provider.
	probe, err := a.tryLaunch()
	if err != nil {
		return err
	}
	probe()
	unlock := a.lockRevisionProvider(m.Kind, m.RealPath)
	defer unlock()
	release, err := a.tryLaunch()
	if err != nil {
		return err
	}
	defer release()
	if current := a.Store.Meta(revisionJournalKey); current == "" {
		return nil
	} else if current != raw {
		return fmt.Errorf("Workshop recovery target changed")
	}
	now, err := a.Store.Mod(j.ID)
	if err != nil {
		return err
	}
	if now == nil || now.Kind != m.Kind || now.RealPath != m.RealPath || now.SourceID != m.SourceID || now.Rel != m.Rel {
		return fmt.Errorf("Workshop recovery path changed")
	}
	sources, err := a.Store.AllSources()
	if err != nil {
		return err
	}
	for _, s := range sources {
		if s.ID != j.Source || s.Status != source.StatusOK || !s.Kind.Managed() {
			continue
		}
		root, err := source.RealPath(s.Root)
		if err != nil {
			return err
		}
		target := filepath.Join(root, j.Name)
		if !samePath(target, m.RealPath) || source.IsLink(target) {
			return fmt.Errorf("Workshop recovery path changed")
		}
		if err = a.restoreRevision(j, target, filepath.Join(root, j.Stage), s.Kind); err != nil {
			return err
		}
		return a.Store.SetMeta(revisionJournalKey, "")
	}
	return fmt.Errorf("Workshop recovery source missing")
}

// copyDigest excludes .rimarcho. With equal content only the selected
// copy's own recorded manifest separates a rollback from a committed recycle.
func (j revisionJournal) original(target, digest string, kind source.Kind) (bool, error) {
	before, after := digest == j.Before, digest == j.After
	if before && after && j.AfterManifest != "" {
		var manifest string
		if kind == source.SteamCMD {
			if pin, err := localRevision(target, j.Item); err == nil {
				manifest = strconv.FormatUint(pin, 10)
			} else if j.BeforeManifest != "" {
				return false, err
			}
		} else if o, err := backupOrigin(target); err == nil {
			if o.WorkshopID != "" && o.WorkshopID != j.Item {
				return false, fmt.Errorf("Workshop recovery item changed")
			}
			manifest = o.WorkshopManifest
		} else if !os.IsNotExist(err) {
			return false, err
		}
		before, after = manifest == j.BeforeManifest, manifest == j.AfterManifest
	}
	if !before && !after {
		return false, fmt.Errorf("Workshop recovery target changed")
	}
	return before && !after, nil
}

func (a *App) restoreRevision(j revisionJournal, target, stage string, kind source.Kind) error {
	old := stage + ".archo-old"
	if _, err := os.Lstat(old); os.IsNotExist(err) {
		// No rename yet, already rolled back, or recycle committed.
		_, digest, err := copyDigest(target)
		if err != nil {
			return err
		}
		original, err := j.original(target, digest, kind)
		if err != nil {
			return err
		}
		if original {
			return a.Store.SetMeta(pausePrefix+j.ID, j.Pause)
		}
		return nil
	}
	if err := a.checkNoGame(); err != nil {
		return err
	}
	if _, digest, err := copyDigest(old); err != nil || digest != j.Before {
		return fmt.Errorf("Workshop rollback folder changed: %s", old)
	}
	if _, err := os.Lstat(target); !os.IsNotExist(err) {
		if _, digest, err := copyDigest(target); err != nil || digest != j.After {
			return fmt.Errorf("Workshop recovery target changed: %s", target)
		}
		if err := renameNoReplace(target, stage); err != nil {
			return err
		}
	}
	if err := renameNoReplace(old, target); err != nil {
		return err
	}
	delete(a.subscriptionCache, target)
	return a.Store.SetMeta(pausePrefix+j.ID, j.Pause)
}
