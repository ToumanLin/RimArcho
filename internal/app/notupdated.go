package app

import (
	"encoding/json"
	"strings"
	"time"

	"github.com/ToumanLin/RimArcho/internal/scan"
	"github.com/ToumanLin/RimArcho/internal/store"
	"github.com/ToumanLin/RimArcho/internal/subscribe"
)

// LibNotUpdated are the notupdated: values (16 §2.9): the author's last update is at least
// half a year, a year or two years ago. They nest: a Mod of three years is in all of them.
// Old is not broken, so nothing warns of it.
var LibNotUpdated = []string{"half-year", "year", "two-years"}

// NotUpdatedValues are the notupdated: values of a Mod whose author last updated it at t;
// none when t is unknown (zero).
func NotUpdatedValues(t, now time.Time) []string {
	if t.IsZero() {
		return nil
	}
	n := 0
	for _, days := range []int{183, 365, 730} {
		if now.Sub(t) >= time.Duration(days)*24*time.Hour {
			n++
		}
	}
	return LibNotUpdated[:n:n]
}

// AuthorDates tells when a Mod's author last updated it, from what this computer already
// knows; it asks no server.
type AuthorDates struct {
	workshop map[string]int64 // Workshop ID → the newest time_updated known
	lineage  map[string][]*store.Mod
}

// AuthorDates reads what is known of ix's Mods: Steam's and SteamCMD's appworkshop files
// (timeupdated there is the author's upload that is installed, not the download) and the
// newer times the last subscription check found.
func (a *App) AuthorDates(ix *Index) *AuthorDates {
	d := &AuthorDates{workshop: map[string]int64{}, lineage: ix.ByLineage}
	for _, m := range ix.Mods {
		if id := m.WorkshopID(); m.Kind.WorkshopLike() && isDigits(id) {
			d.workshop[id] = max(d.workshop[id], m.ACFTimeUpdated)
		}
	}
	for _, kind := range []string{LibWorkshop, LibSteamCMD} {
		for inst, t := range a.SubscriptionSourceCheck(kind).Latest {
			if m := ix.ByID[inst]; m != nil && isDigits(m.WorkshopID()) {
				d.workshop[m.WorkshopID()] = max(d.workshop[m.WorkshopID()], t)
			}
		}
	}
	return d
}

// Of is when the author last updated m (r: its subscription record, or nil); zero when that
// is unknown. A Workshop or SteamCMD copy and a local copy of one have the item's
// date, a page subscription the page's "date modified". A Git subscription's record holds a
// commit without its date, and a folder's own time is when it was copied or downloaded:
// both are unknown.
func (d *AuthorDates) Of(m *store.Mod, r *subscribe.Record) time.Time {
	if m == nil {
		return time.Time{}
	}
	if r != nil && r.Kind == "page" {
		return d.known(max(pageStampTime(r.Installed), pageStampTime(r.Latest)))
	}
	id := notesWorkshopID(m, r)
	if id == "" && r == nil && m.Kind.Managed() {
		id = d.copyWorkshop(m)
	}
	return d.known(max(d.workshop[id], m.ACFTimeUpdated))
}

func (d *AuthorDates) known(t int64) time.Time {
	if t <= 0 {
		return time.Time{}
	}
	return time.Unix(t, 0).UTC()
}

// copyWorkshop is the Workshop item of the Mod that m, a copy in Mods/ or the lock library,
// is a copy of ("" none): the one its origin names, else an installed copy's of the same Mod.
func (d *AuthorDates) copyWorkshop(m *store.Mod) string {
	var o scan.Origin
	if m.Origin != "" && json.Unmarshal([]byte(m.Origin), &o) == nil && isDigits(o.WorkshopID) {
		return o.WorkshopID
	}
	for _, c := range d.lineage[m.LineageID] {
		if c.Kind.WorkshopLike() && isDigits(c.WorkshopID()) {
			return c.WorkshopID()
		}
	}
	return ""
}

// pageStampTime is the date in a page subscription's version ("1.2 @ 2026-01-02T15:04:05Z",
// subscribe.PageInfo.Stamp); 0 when it has none.
func pageStampTime(stamp string) int64 {
	t, err := time.Parse(time.RFC3339, strings.TrimSpace(stamp[strings.LastIndex(stamp, "@")+1:]))
	if err != nil {
		return 0
	}
	return t.Unix()
}
