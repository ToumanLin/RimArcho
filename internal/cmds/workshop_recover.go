package cmds

import (
	"errors"
	"os"

	"github.com/ToumanLin/RimArcho/internal/oplog"
	"github.com/ToumanLin/RimArcho/internal/render"
)

func init() {
	register(&Command{Name: "workshop recover", Args: "<source-id>", MinArgs: 1, MaxArgs: 1,
		Summary: "preview Workshop recovery from backup (direct player CLI only); both modes verify installed files via RSC",
		Notes:   []string{"Windows: exit Steam and RimWorld first. Use the src:label shown by archo folder list. Only an empty installation list can be restored. --apply saves a rollback file before replacing the ACF."},
		Flags: []Flag{
			{Name: "apply", Help: "apply recovery instead of previewing it"},
			{Name: "rebuild", Help: "verify the subscribed manifest via RSC without a backup"},
		}, Run: workshopRecoverCmd})
}

func workshopRecoverCmd(c *Ctx, a *Args) (*render.Doc, error) {
	origin := os.Getenv(oplog.EnvVar)
	if !IsShell(c.Context) || IsMCP(c.Context) || (origin != "" && origin != oplog.CLI) {
		return nil, errors.New("only the player can recover Workshop files directly from the CLI")
	}
	msg, err := c.App.RecoverWorkshop(c.Context, a.Pos[0], a.Bool("rebuild"), a.Bool("apply"))
	if err != nil {
		return nil, err
	}
	d, _ := render.New(msg)
	return d, nil
}
