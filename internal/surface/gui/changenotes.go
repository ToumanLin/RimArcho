//go:build windows || cgo

package gui

import (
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

// prefetchNotes reads the newest updates' notes after a scan or a Git check (16 §2.9), on
// a session of its own; one runs at a time in the process (app.PrefetchChangeNotes).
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
