package app

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/ToumanLin/RimArcho/internal/source"
)

// The workspace lock serializes swaps. Record the two sibling renames before
// detaching the original; the next scan must not tombstone a copy interrupted
// between them. Only sibling basenames are accepted from this journal.
const revisionJournalKey = "workshop:replacement"

type revisionJournal struct {
	ID, Source, Name, Stage string
	Before, After, Pause    string
}

func (a *App) beginRevision(t *revisionTarget, stage, digest, paused string) error {
	j := revisionJournal{ID: t.mod.ID, Source: t.mod.SourceID, Name: t.mod.Rel, Stage: filepath.Base(stage), Before: t.digest, After: digest, Pause: paused}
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
	if a.Store.Meta(revisionJournalKey) == "" {
		return nil
	}
	release, err := a.tryLaunch()
	if err != nil {
		return err
	}
	defer release()
	raw := a.Store.Meta(revisionJournalKey)
	if raw == "" {
		return nil
	}
	var j revisionJournal
	if err = json.Unmarshal([]byte(raw), &j); err != nil {
		return err
	}
	m, err := a.Store.Mod(j.ID)
	if err != nil {
		return err
	}
	if m == nil || !m.Kind.Managed() || m.SourceID != j.Source || m.Rel != j.Name || !strings.HasPrefix(j.Stage, ".archo-revision-") || plainName(j.Stage) != nil || plainName(j.Name) != nil {
		return fmt.Errorf("unexpected Workshop recovery target")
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
		if err = a.restoreRevision(j, target, filepath.Join(root, j.Stage)); err != nil {
			return err
		}
		return a.Store.SetMeta(revisionJournalKey, "")
	}
	return fmt.Errorf("Workshop recovery source missing")
}

func (a *App) restoreRevision(j revisionJournal, target, stage string) error {
	old := stage + ".archo-old"
	if _, err := os.Lstat(old); os.IsNotExist(err) {
		// No rename yet, already rolled back, or recycle committed.
		_, digest, err := copyDigest(target)
		if err != nil {
			return err
		}
		if digest == j.Before && digest != j.After {
			return a.Store.SetMeta(pausePrefix+j.ID, j.Pause)
		}
		if digest != j.After && digest != j.Before {
			return fmt.Errorf("Workshop recovery target changed")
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
