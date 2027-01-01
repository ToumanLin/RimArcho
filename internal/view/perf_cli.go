package view

import (
	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/cmds"
)

// archo perf export (19 §10.1) writes what the window's Export does.
func init() {
	cmds.PerfExport = func(c *cmds.Ctx, r *app.PerfReport, format string) ([]byte, error) {
		return PerfExport(c.App, c.Loadout(), r, format)
	}
}
