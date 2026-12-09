//go:build windows || cgo

package gui

import (
	"sync"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/identity"
)

// looksWarm reads the open list's looks in the background after its first edit, when the
// list has RimArcho Looks or Styles Preference: a save rebuilds them and needs every Mod's
// textures and Defs, which the first save of a window read cold (1.8 s of 2.9 s on a
// 1,143-Mod list) and each later one took from looks.ScanCache (0.4 s; 18 §2 "Common
// operations"). The cache drops its scans after readerIdle without a build, as after a save.
type looksWarm struct {
	running bool
	jobs    sync.WaitGroup
}

// warmLooksLocked starts the background read unless the scans are kept already or one is
// on its way; call with s.mu held, after an edit.
func (s *API) warmLooksLocked() {
	w := &s.looksWarm
	if w.running || s.needsClosed || s.a.LooksScans == nil || s.a.LooksScans.Len() > 0 {
		return
	}
	st := s.boardState()
	if st == nil || st.Ix == nil || !hasGenerated(st) {
		return
	}
	r, err := s.readInventorySession()
	if err != nil {
		return
	}
	w.running = true
	w.jobs.Add(1)
	go func() {
		defer w.jobs.Done()
		defer s.free.soon()
		defer func() {
			s.mu.Lock()
			w.running = false
			s.mu.Unlock()
		}()
		defer r.Close()
		st, err := r.LoadoutSnapshot()
		if err != nil || st == nil {
			return
		}
		job, err := r.LooksIndexJob(st)
		if err != nil {
			return
		}
		_, _ = job(s.branchCtx, nil) // fills r.LooksScans, the window's ScanCache
	}()
}

// hasGenerated: the list has a live generated Mod (app.IsGenerated), which a save rebuilds.
func hasGenerated(st *app.LoadoutState) bool {
	for _, e := range st.List {
		if m := st.Ix.ByID[e.Instance]; m != nil && app.IsGenerated(m) && m.Status == identity.Live {
			return true
		}
	}
	return false
}
