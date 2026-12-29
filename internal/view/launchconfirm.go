package view

import (
	"errors"

	"github.com/ToumanLin/RimArcho/internal/app"
)

// Launching with a required mod not installed or not enabled (VM run B8), or without Core
// (VM 2026-11-23): the game does not load the mods that need it, or resets its mod list and
// loads Core alone, so the window asks once. The CLI and the TUI do not ask (09 §2: the pre-launch hint never blocks).

// RunAsking is Run, except that a launch without Core or with required mods missing comes back with
// Outcome.Confirm instead of starting the game; Run then launches anyway.
func RunAsking(a *app.App, what string) *Outcome {
	if what == ListLaunch {
		title, lines, asks, checkErr := launchAsk(a)
		if title != "" || checkErr != nil {
			// A launch refused anyway (an outside change, a running game …) says so first:
			// asking would be for nothing. Folders that can move are asked about after.
			if _, err := a.LaunchWith(true, false); err != nil {
				var de *app.DuplicatesError
				if !errors.As(err, &de) || !de.Movable() {
					return refused(a, &Outcome{What: what}, err)
				}
			}
			if checkErr != nil {
				return &Outcome{What: what, Text: T("Could not check mods before launch"), CheckFailed: true, Confirm: []string{Humanize(nil, checkErr.Error())}}
			}
			o := &Outcome{What: what, Text: title, Confirm: lines, Security: asks}
			if len(asks) > 0 {
				o.Disable = disableAll(asks)
			}
			return o
		}
	}
	return Run(a, what)
}

// launchAsk is the question before a launch ("" when there is none): a Mod with a high
// security finding (05 §5.7), a list without Core
// (the game resets it and loads Core alone), then required mods that are missing, one line
// each.
func launchAsk(a *app.App) (title string, lines []string, asks []SecurityAsk, err error) {
	st, err := a.Loadout()
	if err != nil {
		return "", nil, nil, err
	}
	ps, err := a.Problems(false, nil)
	if err != nil {
		return "", nil, nil, err
	}
	items := BuildNeeds(a, st, ps).Items
	if title, lines, asks := securityAsk(items); title != "" {
		return title, lines, asks, nil // a mod that can do harm comes first (05 §5.7)
	}
	var missing []string
	for _, it := range items {
		if !it.Counted || !BreakGroup(it.Group) {
			continue
		}
		switch it.code {
		case app.CodeCoreMissing:
			return T("Core is not in the list"), []string{T("The game resets its mod list when it starts and loads Core alone. Sorting adds Core.")}, nil, nil
		case "dep.missing", "dep.inactive":
			missing = append(missing, "  "+it.Text)
		}
	}
	if len(missing) == 0 {
		return "", nil, nil, nil
	}
	return T("Required mods missing"), append([]string{T("The game will not load the mods below and may reset its mod list to the base game:")}, missing...), nil, nil
}
