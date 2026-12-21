package app

import (
	"path/filepath"

	"github.com/ToumanLin/RimArcho/internal/scan"
	"github.com/ToumanLin/RimArcho/internal/source"
)

// WorkshopInstallListEmpty checks live folders, not cached instances: a subscription
// alone may simply be waiting for its first download.
func (a *App) WorkshopInstallListEmpty() bool {
	e, err := a.Env()
	if err != nil || e == nil {
		return false
	}
	srcs, err := a.watchedSources(e)
	if err != nil {
		return false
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
				return true
			}
		}
	}
	return false
}
