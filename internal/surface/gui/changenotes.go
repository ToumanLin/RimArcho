//go:build windows || cgo

package gui

import (
	"errors"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/view"
)

// ChangeNotes returns what the author wrote about an update of Instance id (16 §2.9):
// which is "update" (a row of already updated, from snapshot before to after), "pending"
// (the update waiting) or "latest" (the Instance's newest update, for its details). Without
// fetch only the cache and the Mod's files are read; the window asks again with fetch
// once the cursor rests when the answer is "not cached".
func (s *API) ChangeNotes(id, which string, before, after int64, fetch bool) (*view.ChangeNotes, error) {
	s.mu.Lock()
	r, err := s.readInventorySession()
	s.mu.Unlock()
	if err != nil {
		return nil, err
	}
	defer r.Close()
	switch which {
	case "behind": // the updates the copy misses (GitHub #80): View change notes
		n, err := r.BehindNotes(id, fetch)
		if err != nil {
			return nil, err
		}
		return view.BuildChangeNotes(r, n), nil
	case "pending":
		before, after = 0, 0
	case "latest":
		b, a, ok := r.LastUpdate(id)
		if !ok {
			return &view.ChangeNotes{}, nil
		}
		before, after = b, a
	}
	n, err := r.ChangeNotesOf(id, before, after, fetch)
	if err != nil {
		return nil, err
	}
	return view.BuildChangeNotes(r, n), nil
}

// Behind is copy id's "N updates behind" for its details (GitHub #80): the cache only, or
// with fetch the Workshop's change notes when the cache is out of date or does not reach
// back to the copy's own version. Ask in the answer: a read with fetch would say more.
func (s *API) Behind(id string, fetch bool) (*view.BehindAnswer, error) {
	s.mu.Lock()
	r, err := s.readInventorySession()
	s.mu.Unlock()
	if err != nil {
		return nil, err
	}
	defer r.Close()
	b, err := r.BehindOf(id, fetch)
	if err != nil {
		return nil, err
	}
	out := view.BuildBehindAnswer(r, b)
	if fetch && b != nil && !b.Stale {
		s.mu.Lock()
		s.lib = nil // the library's rows read the new count
		s.mu.Unlock()
	}
	return out, nil
}

// IgnoreBehind stops copy id's "N updates behind" until the next Workshop update (undo: shows
// it again); Settings › ignored warnings brings it back too.
func (s *API) IgnoreBehind(id string, undo bool) (string, error) {
	defer s.subRevision.Add(1)
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.a.IgnoreBehind(id, undo); err != nil {
		return "", err
	}
	s.lib = nil // the library's rows lose the tint
	if undo {
		return view.T("Shown again"), nil
	}
	return view.T("Ignored until the next Workshop update"), nil
}

// SyncUpdate queues sync update of copy id (GitHub #80) as a background task: a Workshop
// client copy asks Steam to download it, a SteamCMD copy is updated by SteamCMD, a local
// copy is backed up and then replaced with the installed Workshop copy (app.SyncUpdate).
func (s *API) SyncUpdate(id string) (string, error) {
	r, err := s.detachedReader()
	if err != nil {
		return "", err
	}
	b, err := r.BehindOf(id, false)
	ref := id
	if ix, ierr := r.Index(); ierr == nil {
		ref = ix.Ref(id)
	}
	r.Close()
	if err != nil {
		return "", err
	}
	if b == nil {
		return "", errors.New(view.T("Its Workshop version is not known"))
	}
	switch b.Sync {
	case app.SyncSteam:
		return s.WorkshopUpdate([]string{ref})
	case app.SyncSteamCMD:
		return s.submitTask(view.OpSubUpdate, []string{ref})
	case app.SyncLocal:
		return s.submitTask(view.TaskSyncUpdate, []string{ref})
	}
	return "", errors.New(view.T("No installed Workshop copy is newer"))
}

// prefetchNotes reads the newest updates' notes after a scan or a Git check (16 §2.9), on
// a session of its own; one runs at a time for the home (app.PrefetchChangeNotes).
func (s *API) prefetchNotes() {
	s.mu.Lock()
	r, err := s.readInventorySession()
	s.mu.Unlock()
	if err != nil {
		return
	}
	defer r.Close()
	r.PrefetchChangeNotes(app.NotesPrefetch)
}

// prefetchBehind reads, after a Workshop or SteamCMD update check, the counts of the copies
// the check found newer uploads for (GitHub #80), on a session of its own.
func (s *API) prefetchBehind() {
	s.mu.Lock()
	r, err := s.readInventorySession()
	s.mu.Unlock()
	if err != nil {
		return
	}
	defer r.Close()
	if r.BehindPrefetch(2*app.NotesPrefetch) > 0 {
		s.mu.Lock()
		s.lib = nil
		s.mu.Unlock()
	}
}
