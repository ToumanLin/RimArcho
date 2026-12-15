package view

import (
	"strconv"

	"github.com/ToumanLin/RimArcho/internal/app"
)

// BehindView is a copy's "N updates behind" (GitHub #80, #81-1) for the details and the Mod
// library: nil when the copy is not behind or its count is not known (no mark, never 0).
type BehindView struct {
	N    int    `json:"n"`
	More bool   `json:"more,omitempty"` // more than the pages read: "30+"
	Text string `json:"text"`           // "3 updates behind", "30+ updates behind"
	// Sync: how sync update brings it up to date (app.Behind.Sync); "" offers no sync.
	Sync string `json:"sync,omitempty"`
}

// BehindAnswer is the details' read of a copy: the mark, and whether a read with the network
// would say more (Ask: the cache is out of date or does not reach back to the copy).
type BehindAnswer struct {
	Behind *BehindView `json:"behind,omitempty"`
	Ask    bool        `json:"ask,omitempty"`
}

// BehindCount is the count as the row shows it: "3", "30+".
func BehindCount(b *app.Behind) string {
	if b.More {
		return strconv.Itoa(10*app.BehindPages) + "+"
	}
	return strconv.Itoa(b.N)
}

// BehindText words a count: "1 update behind", "3 updates behind", "30+ updates behind". A
// copy the Steam client keeps (sync "steam") is not the player's to fall behind: Steam has
// not downloaded the update yet, often because the game was started outside Steam, so it
// says so ("Steam hasn't downloaded 1 update"; maintainer, 2026-12-14).
func BehindText(b *app.Behind) string {
	if b.Sync == app.SyncSteam {
		if !b.More && b.N == 1 {
			return T("Steam hasn't downloaded 1 update")
		}
		return Tf("Steam hasn't downloaded %s updates", BehindCount(b))
	}
	if !b.More && b.N == 1 {
		return T("1 update behind")
	}
	return Tf("%s updates behind", BehindCount(b))
}

// BuildBehind is b's mark (nil: no mark).
func BuildBehind(b *app.Behind) *BehindView {
	if !b.Shown() {
		return nil
	}
	return &BehindView{N: b.N, More: b.More, Text: BehindText(b), Sync: b.Sync}
}

// BuildBehindAnswer is the details' answer for b (nil: not a copy of a Workshop item, or
// its own time is unknown).
func BuildBehindAnswer(a *app.App, b *app.Behind) *BehindAnswer {
	if b == nil {
		return &BehindAnswer{}
	}
	return &BehindAnswer{Behind: BuildBehind(b), Ask: b.Stale && b.State == "" && a.WorkshopFetch()}
}
