package view

import (
	"strings"

	"github.com/ToumanLin/RimArcho/internal/app"
)

// WarningTexts says what a save or a launch went past (09 §2 "Warnings, not refusals") in
// the interface language, one line each.
func WarningTexts(ws []app.Warning) []string {
	var out []string
	for _, w := range ws {
		out = append(out, warningText(w))
	}
	return out
}

func warningText(w app.Warning) string {
	s := warningBase(w)
	if w.SaveCopy {
		s = clause(s) + T("; ") + T("RimArcho copies the newest save as the game starts, so a save made now can be undone")
	}
	return s
}

func warningBase(w app.Warning) string {
	arg := func(i int) string {
		if i < len(w.Args) {
			return w.Args[i]
		}
		return ""
	}
	if linkWarning(w.Kind) {
		// One line in the status bar (16 §6): the link by its name in Mods/, where it went by
		// its name beside Mods/; the full paths are in the CLI text and the operation log.
		args := append([]string(nil), w.Args...)
		if len(args) > 0 {
			args[0] = "Mods/" + lastPart(args[0])
		}
		if len(args) > 1 && args[1] == "the Mod behind it" { // a link whose Mod is not known
			args[1] = T("the Mod behind it")
		}
		if len(args) > 2 {
			args[2] = lastPart(parentOf(args[2])) + "/" + lastPart(args[2])
		}
		w.Args = args
	}
	switch w.Kind {
	case "log-pending":
		return Tf("Game log recovery pending: %s", arg(0))
	case app.WarnInTheWay:
		return Tf("%s holds another copy of %s: the game loads that folder, not the list's copy", arg(0), arg(1))
	case app.WarnPackInTheWay:
		return Tf("%s holds another version of %s: the game loads it, not pack %s's copy", arg(0), arg(1), arg(2))
	case app.WarnLink:
		return Tf("RimArcho cannot read the link %s and leaves it. If the game does not start, move it out of Mods/. The game may not see %s.", arg(0), arg(1))
	case app.WarnLinkOut:
		return Tf("The link %s is broken and the game would not start with it. Starting takes it out of Mods/ first, and the game does not see %s.", arg(0), arg(1))
	case app.WarnLinkRemoved:
		return Tf("Removed the broken link %s because the game would not start with it. The game does not see %s.", arg(0), arg(1))
	case app.WarnLinkMoved:
		return Tf("Moved the broken link %s to %s because the game would not start with it (move it back once its target is there). The game does not see %s.", arg(0), arg(2), arg(1))
	case app.WarnGone:
		return Tf("%s is gone: the game does not see %s", arg(0), arg(1))
	case app.WarnPackUnloadable:
		return Tf("The game would not load pack %s's copy of %s; the pack plays without it", arg(0), arg(1))
	case app.WarnPackCheck:
		switch arg(1) {
		case "game":
			return Tf("Pack %s was built for %s and this game is %s; its mods may not load or may log errors", arg(0), arg(3), arg(4))
		case "dlc":
			if arg(2) != "" {
				return Tf("Pack %s needs DLC that is not installed (%s); the mods that need it will not load", arg(0), arg(2))
			}
		case "mods":
			return Tf("Pack %s: a copy could not be verified (%s); the game may fail to load it", arg(0), arg(2))
		}
	}
	return Humanize(nil, w.Text)
}

func linkWarning(kind string) bool {
	return kind == app.WarnLink || kind == app.WarnLinkOut || kind == app.WarnLinkRemoved || kind == app.WarnLinkMoved
}

// lastPart and parentOf split a path from another system too (a Windows path read on Linux).
func lastPart(p string) string { return p[strings.LastIndexAny(p, `/\`)+1:] }

func parentOf(p string) string {
	if i := strings.LastIndexAny(p, `/\`); i >= 0 {
		return p[:i]
	}
	return ""
}
