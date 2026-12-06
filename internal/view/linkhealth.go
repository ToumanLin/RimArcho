package view

import (
	"fmt"
	"path/filepath"
	"slices"
	"strings"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/env"
	"github.com/ToumanLin/RimArcho/internal/source"
)

// codeLinkHealth is the game links item's code when no link operation waits for recovery.
const codeLinkHealth = "mods.link-health"

func linkNeeds(a *app.App, links []*app.GameLink) []Need {
	var issues []*app.GameLink
	var probs []*app.Problem // what Ignore covers: every issue but an unfinished link operation
	ignored := a.IgnoredLinks()
	recovery := false
	for _, l := range links {
		if l.Code == "" {
			continue
		}
		if l.Code == app.CodeLinkRecovery {
			recovery = true
		} else {
			if ignored[l.Code+"|"+env.PathKey(l.Path)] {
				continue // ignored (16 §2.4): the launch goes past it without a word too
			}
			f := l.Finding()
			probs = append(probs, &app.Problem{Finding: f, Ref: app.ProblemRef(f, "")})
		}
		issues = append(issues, l)
	}
	if len(issues) == 0 {
		return nil
	}
	groups, lines := linkRows(a, issues)
	actions := []Action{}
	makeAction := func(include string) Action {
		plan := &app.LinkRepairPlan{Links: []*app.GameLink{}, Removed: []string{}}
		for _, l := range issues {
			copy := *l
			if l.Path == include && l.Action == "include explicitly to remove link" {
				copy.Action = "remove link"
			}
			plan.Links = append(plan.Links, &copy)
		}
		previewGroups, preview := linkRows(a, plan.Links)
		recovery, removes, copies := false, false, false
		for _, l := range plan.Links {
			recovery = recovery || l.Code == app.CodeLinkRecovery
			removes = removes || l.Action == "remove link"
			copies = copies || l.Action == "recycle copy"
		}
		label := T("remove the broken or wrong links")
		switch {
		case recovery:
			label = T("repair the previewed links")
		case include != "":
			label = Tf("include unproven link: %s in %s", filepath.Base(include), linkGame(a, include))
		case removes && copies:
			label = T("repair the previewed links")
		case copies:
			label = T("move the copies to the recycle bin")
		}
		return Action{Kind: ActRepairLinks, Key: "R", Label: label, Refs: []string{a.RememberLinkRepair(plan)}, Confirm: T("press R again to apply the previewed link repair"), Warn: strings.Join(preview, "\n\n"), Lines: preview, LinkGroups: previewGroups, Done: T("applied the previewed link repair")}
	}
	owned := false
	for _, l := range issues {
		if l.Action == "remove link" || l.Action == "recycle copy" || l.Action == "recover link" || l.Action == "complete recovery" {
			owned = true
		}
	}
	if owned {
		actions = append(actions, makeAction(""))
	}
	for _, l := range issues {
		if l.Action == "include explicitly to remove link" {
			act := makeAction(l.Path)
			act.Key = fmt.Sprint(len(actions) + 1)
			act.Confirm = Tf("press %s again to remove the previewed links", act.Key)
			actions = append(actions, act)
		}
	}
	// what the item is about, for a dismissal (dismissKey): the broken links, not the repair's token
	var which []string
	for _, l := range issues {
		which = append(which, l.Code+" "+l.Path)
	}
	slices.Sort(which)
	// A broken link is a warning the launch goes past (the game does not see the Mod behind
	// it, 09 §2); only an unfinished link operation still stops a launch (cannot start).
	code, status := codeLinkHealth, StatusWarn
	if recovery {
		code, status = app.CodeLinkRecovery, StatusErr
	}
	return []Need{{code: code, DismissKey: strings.Join(which, "|"), Group: GroupList, Counted: true, Status: status, Title: T("game mod links need attention"), Text: T("game mod links need attention"), Why: strings.Join(lines, "\n\n"), Actions: actions, Parts: lines, LinkGroups: groups, linkProblems: probs}}
}

// LinkGroup is shared by the needs panel and its repair confirmation.
type LinkGroup struct {
	Game string    `json:"game"`
	Path string    `json:"path"`
	Rows []LinkRow `json:"rows"`
	// Current: the current environment's game (Can it run shows it first, 16 §2.4).
	Current bool `json:"current,omitempty"`
}
type LinkRow struct {
	Name   string `json:"name"`
	Path   string `json:"path"`
	Target string `json:"target"`
	Reason string `json:"reason"`
	Action string `json:"action"`
}

func LinkReason(l *app.GameLink) string { return T(l.ShortReason()) }

func linkRows(a *app.App, links []*app.GameLink) ([]LinkGroup, []string) {
	var groups []LinkGroup
	var lines []string
	es, _ := a.Store.Envs()
	for _, l := range links {
		at := -1
		for i := range groups {
			if env.PathKey(groups[i].Path) == env.PathKey(l.Game) {
				at = i
				break
			}
		}
		if at < 0 {
			name := filepath.Base(l.Game)
			for _, e := range es {
				if env.PathKey(realViewPath(e.GameRoot)) == env.PathKey(l.Game) {
					name = e.Name
					if e.GameVersion != "" {
						name += "  " + e.GameVersion
					}
					break
				}
			}
			groups = append(groups, LinkGroup{Game: name, Path: l.Game})
			at = len(groups) - 1
			lines = append(lines, name+"  "+l.Game)
		}
		action := T("keep")
		switch l.Action {
		case "remove link":
			action = T("will delete")
		case "recycle copy":
			action = T("to the recycle bin")
		case "recover link", "complete recovery":
			action = T(l.Action)
		}
		if l.Player { // not RimArcho's: the repair keeps it, the next start moves it aside
			action = T("moved beside Mods/ at the next start")
		}
		row := LinkRow{Name: filepath.Base(l.Path), Path: l.Path, Target: l.Target, Reason: LinkReason(l), Action: action}
		if l.Copy != "" {
			row.Target = l.Copy // the folder the link points at again once the copy is gone
		}
		groups[at].Rows = append(groups[at].Rows, row)
		lines = append(lines, fmt.Sprintf("%s → %s  %s [%s]", l.Path, row.Target, row.Reason, row.Action))
	}
	return groups, lines
}
func realViewPath(p string) string {
	if real, err := source.RealPath(p); err == nil {
		return real
	}
	return filepath.Clean(p)
}

// linkGame is the name of the Game Config whose Mods/ holds link path (its game folder's
// name when none does): two games may hold links of one name.
func linkGame(a *app.App, path string) string {
	game := filepath.Dir(filepath.Dir(path))
	es, _ := a.Store.Envs()
	for _, e := range es {
		if env.PathKey(realViewPath(e.GameRoot)) == env.PathKey(realViewPath(game)) {
			return e.Name
		}
	}
	return filepath.Base(game)
}
