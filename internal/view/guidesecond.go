package view

import (
	"errors"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/env"
)

// The first-run guide's last step (16 §2.15): a second Mod list and a second Game Config,
// each beside what the player uses now, which stays in use.

// GuideSecond is what the step shows: what is in use, and a free name for each new one.
type GuideSecond struct {
	Config    string `json:"config"`
	List      string `json:"list"`
	NewList   string `json:"newList"`
	NewConfig string `json:"newConfig"`
}

// SecondOf reads the Game Config and the Mod list in use and proposes the names.
func SecondOf(a *app.App) (*GuideSecond, error) {
	if _, err := a.Loadout(); err != nil { // a config's first list is made by its first read
		return nil, err
	}
	e, err := a.Env()
	if err != nil {
		return nil, err
	}
	g := &GuideSecond{Config: e.Name, NewList: FreePlanName(a, ""), NewConfig: a.FreeEnvName(env.MajorMinor(e.GameVersion))}
	p, err := a.Store.CurrentPlan(e.ID)
	if err != nil {
		return nil, err
	}
	if p != nil {
		g.List = p.Name
	}
	return g, nil
}

// AddSecondList copies the list in use under a new name. The list in use and the one open
// in the editor stay as they were.
func AddSecondList(a *app.App, name string) (err error) {
	open, err := a.CurrentPlan()
	if err != nil {
		return err
	}
	e, err := a.Env()
	if err != nil {
		return err
	}
	if id := a.Store.CurrentPlanID(e.ID); id != 0 && id != open.ID {
		if _, err := OpenPlan(a, id); err != nil {
			return err
		}
		defer func() {
			_, back := OpenPlan(a, open.ID)
			err = errors.Join(err, back)
		}()
	}
	if _, err := a.NewPlan(name, "current"); err != nil {
		return planErr(err)
	}
	return nil
}

// AddSecondConfig adds a Game Config for the game in use, as Add Game Config does with
// "Game defaults" and an own saves folder: the same game folder and Mod list, with Mod
// options, game settings and saves of its own that start empty. It is not selected.
func AddSecondConfig(a *app.App, name string) error {
	g, err := SecondOf(a)
	if err != nil {
		return err
	}
	e, err := a.Env()
	if err != nil {
		return err
	}
	_, err = CreateGames(a, []GameFound{{Name: name, Game: e.GameRoot, Launch: e.Launch, Env: e.Name,
		AddConfig: true, Saves: app.SavesOwn, List: g.List}})
	return err
}
