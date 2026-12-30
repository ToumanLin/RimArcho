//go:build windows || cgo

package gui

import (
	"cmp"
	"slices"

	"github.com/ToumanLin/RimArcho/internal/identity"
	"github.com/ToumanLin/RimArcho/internal/store"
)

// The usage guide's calls (16 §2.19); the guide itself is assets/js/usageguide.js.

// GuideShown says the usage guide shows the pages, or no longer does. While it does, opening a
// page starts no check of the Mods' files and no read of every save, as a player's own visit
// would, and a version history not saved on this machine is not asked for from Steam; the next
// visit does.
func (s *API) GuideShown(on bool) { s.guideShown.Store(on) }

// GuideSaves lists the saves in the background, so the guide's Saves stop finds their heads
// read. It returns at once, reads no save in full and sends the page nothing.
func (s *API) GuideSaves() {
	go func() {
		w := &s.saves.read
		w.mu.Lock()
		defer w.mu.Unlock()
		defer s.retainReader(w)
		if r, err := s.savesSession(); err == nil {
			_, _ = r.ListSaves() // a folder that cannot be read says so on the page
		}
	}()
}

// GuideHistory is the Instance whose Workshop version history the guide shows: one saved on this
// machine, an enabled Mod's first. "" when none is saved: the guide then shows an example.
func (s *API) GuideHistory() (string, error) {
	r, err := s.detachedReader()
	if err != nil {
		return "", err
	}
	defer r.Close()
	r.WorkspaceSnapshot() // a page read never waits for a test run
	saved := r.SavedWorkshopHistories()
	if len(saved) == 0 {
		return "", nil
	}
	st, err := r.Loadout()
	if err != nil {
		return "", err
	}
	var mods []*store.Mod
	for _, m := range st.Ix.ByID {
		if m.Status == identity.Live && !m.Residue && m.Kind.WorkshopLike() && saved[m.WorkshopID()] {
			mods = append(mods, m)
		}
	}
	off := func(m *store.Mod) int {
		if st.List.Index(m.ID) >= 0 {
			return 0
		}
		return 1
	}
	slices.SortFunc(mods, func(a, b *store.Mod) int {
		return cmp.Or(off(a)-off(b), cmp.Compare(a.DisplayName(), b.DisplayName()), cmp.Compare(a.ID, b.ID))
	})
	for _, m := range mods {
		if p, ok := r.CachedWorkshopHistory(m.WorkshopID(), 0); ok && len(p.Rows) > 1 {
			return m.ID, nil
		}
	}
	return "", nil
}

// UsageGuideSeen is the Meta key the cross on the launch page's usage guide line sets, and the
// guide once it has been shown.
const UsageGuideSeen = "ui.gui.new.usageguide"

// usageGuideNew: the launch page offers the usage guide to every player, new or upgraded,
// until the cross or the guide has been shown. It is true before there is a Game Config too: the
// window reads it once, as it starts, and a new player ends the first-run guide in that same window.
func (s *API) usageGuideNew() bool { return s.a.Store.Meta(UsageGuideSeen) == "" }
