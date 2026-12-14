package view

import (
	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/store"
)

// Suggest is what Mod details show of m's suggested name and summary (07 §6.1): nil when
// there is none; the name left out when the player gave m an alias (theirs wins), the
// summary left out when the Workshop page shows Steam's own translation (the author's
// words come before a machine's).
func Suggest(ix *app.Index, m *store.Mod, d *DetailData) *app.ModText {
	t := ix.ModText(m)
	if t == nil {
		return nil
	}
	c := *t
	c.Name = ix.SuggestedName(m)
	if d != nil && d.Desc != nil && d.Desc.WorkshopLang != "" {
		c.Summary = ""
	}
	if c.Name == "" && c.Summary == "" {
		return nil
	}
	return &c
}
