package app

import (
	"path/filepath"

	"github.com/ToumanLin/RimArcho/internal/scan"
	"github.com/ToumanLin/RimArcho/internal/source"
)

// WorkshopRecoverySource checks live folders, not cached instances: a subscription
// alone may simply be waiting for its first download.
func (a *App) WorkshopRecoverySource() string {
	e, err := a.Env()
	if err != nil || e == nil {
		return ""
	}
	srcs, err := a.watchedSources(e)
	if err != nil {
		return ""
	}
	for _, s := range srcs {
		if s.Kind != source.Workshop {
			continue
		}
		acf := scan.ReadACF(s.Root)
		if acf == nil || !acf.Emptied || acf.NeedsDownload || acf.NeedsUpdate {
			continue
		}
		for id, item := range acf.Items {
			if item.Subscribed && numericWorkshopID(id) != "" && source.AboutState(filepath.Join(s.Root, id)) == source.AboutPresent {
				return s.ID
			}
		}
	}
	return ""
}
