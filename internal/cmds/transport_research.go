package cmds

import (
	"errors"
	"os"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/feedback"
	"github.com/ToumanLin/RimArcho/internal/render"
)

func init() {
	register(&Command{Name: "network research", Args: "<report.json>", Summary: "run a one-time direct comparison against RimArcho's relay and save a new local report without uploading", MinArgs: 1, MaxArgs: 1, Run: researchCmd})
	register(&Command{Name: "network research send", Args: "<report.json>", Summary: "send a selected transport research report to RimArcho's aggregate collector", MinArgs: 1, MaxArgs: 1, Run: researchSendCmd})
}

func researchCmd(c *Ctx, a *Args) (*render.Doc, error) {
	if agentOrigin(c) {
		return nil, errors.New("only the player starts a direct network research run")
	}
	if err := app.SaveTransportResearch(c.Context, a.Pos[0]); err != nil {
		return nil, err
	}
	d, _ := render.New("transport research report saved locally; nothing uploaded")
	return d, nil
}

func researchSendCmd(c *Ctx, a *Args) (*render.Doc, error) {
	if agentOrigin(c) {
		return nil, errors.New("only the player sends a transport research report")
	}
	f, err := os.Open(a.Pos[0])
	if err != nil {
		return nil, err
	}
	defer f.Close()
	if err := feedback.SendTransportStudy(c.Context, f); err != nil {
		return nil, err
	}
	d, _ := render.New("transport research report counted")
	return d, nil
}
