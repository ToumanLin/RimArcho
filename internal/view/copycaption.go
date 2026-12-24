package view

import (
	"encoding/json"
	"slices"
	"time"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/scan"
	"github.com/ToumanLin/RimArcho/internal/source"
	"github.com/ToumanLin/RimArcho/internal/store"
	"github.com/ToumanLin/RimArcho/internal/subscribe"
)

// CopyCaption is shared by the editor and the inventory. It never contains a path.
func CopyCaption(a *app.App, st *app.LoadoutState, m *store.Mod) string {
	s := st.Ix.Source(m.SourceID)
	return copyCaption(a, m, s, a.DirectoryRole(s), a.DirectoryValues(s), a.SubscriptionOf(m))
}

// copyCaption is CopyCaption with the directory's role and values already read.
func copyCaption(a *app.App, m *store.Mod, s *source.Source, role string, values []string, sub *subscribe.Record) string {
	i := &app.LibInstance{Mod: m, Source: role, DirectoryValues: slices.Clone(values), DirectoryName: app.DirectoryName(s), Created: m.FirstSeen, Subscription: sub}
	if s != nil && s.Kind == source.Extra {
		switch s.Label {
		case app.MonitorLabel:
			i.Source = app.LibMonitor
		case app.LooksLabel:
			i.Source = app.LibLooks
		}
	}
	if i.Subscription != nil && (i.Subscription.Kind == app.LibGit || i.Subscription.Kind == app.LibPage) {
		i.Source = i.Subscription.Kind
	}
	return libLabel(i)
}

func copyCreated(m *store.Mod, fallback time.Time) (bool, time.Time) {
	var origin scan.Origin
	if m.Origin != "" {
		_ = json.Unmarshal([]byte(m.Origin), &origin)
	}
	if t, err := time.Parse(time.RFC3339, origin.CopiedAt); err == nil {
		fallback = t
	}
	return origin.InstanceID != "" || origin.CopiedAt != "", fallback
}
