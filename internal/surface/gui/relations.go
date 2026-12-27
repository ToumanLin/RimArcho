//go:build windows || cgo

package gui

import "github.com/ToumanLin/RimArcho/internal/app"

// Relations is which installed copies the Mod of copy id requires and which require it, for
// the marks beside the lists' scrollbars (16 §2.5).
func (s *API) Relations(id string) (*app.Relations, error) {
	w := &s.relRead
	w.mu.Lock()
	defer w.mu.Unlock()
	defer s.retainReader(w)
	s.mu.Lock()
	r, err := s.inventorySession(w)
	s.mu.Unlock()
	if err != nil {
		return nil, err
	}
	st, err := r.Loadout()
	if err != nil {
		return nil, err
	}
	return r.Relations(st, id)
}
