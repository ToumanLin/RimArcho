package cmds

import (
	"context"
	"errors"
	"os"

	"github.com/ToumanLin/RimArcho/internal/oplog"
	"github.com/ToumanLin/RimArcho/internal/render"
)

func init() {
	for _, step := range []struct {
		name, summary, apply string
	}{
		{"seed", "exit Steam first, then preview seeding Workshop items (direct player CLI only)", "seed the listed Workshop IDs while Steam is closed"},
		{"seed-subscribe", "restart Steam manually after seeding, then preview subscriptions (direct player CLI only)", "subscribe to the seeded items with your Steam account"},
	} {
		flags := []Flag{{Name: "apply", Help: step.apply}}
		if step.name == "seed-subscribe" {
			flags = append(flags, Flag{Name: "wait", Help: "with --apply, wait up to 90 seconds for Steam to start; subscribe with the signed-in account"})
		}
		register(&Command{Name: "workshop " + step.name, Args: "<ids...>", MinArgs: 1, MaxArgs: 50, Summary: step.summary,
			Flags: flags,
			Notes: []string{"Use the same Workshop IDs for both steps. Without --apply each step only previews changes.",
				"Exit Steam, run archo workshop seed <ids...> --apply, then run archo workshop seed-subscribe <ids...> --apply --wait and restart Steam manually within 90 seconds. Steam may remove unclaimed files or download them again. Original copies stay intact."},
			Run: func(c *Ctx, a *Args) (*render.Doc, error) {
				origin := os.Getenv(oplog.EnvVar)
				if !IsShell(c.Context) || IsMCP(c.Context) || (origin != "" && origin != oplog.CLI) {
					return nil, errors.New("only the player can run workshop " + step.name + " directly from the CLI")
				}
				run := c.App.SeedWorkshop
				if step.name == "seed-subscribe" {
					run = c.App.SubscribeSeededWorkshop
					if a.Bool("wait") {
						if !a.Bool("apply") {
							return nil, &UsageError{Msg: "--wait requires --apply"}
						}
						run = func(ctx context.Context, ids []string, _ bool) (string, error) {
							return c.App.WaitSubscribeSeededWorkshop(ctx, ids)
						}
					}
				}
				msg, err := run(c.Context, a.Pos, a.Bool("apply"))
				if err != nil {
					return nil, err
				}
				d, _ := render.New(msg)
				return d, nil
			},
		})
	}
}
