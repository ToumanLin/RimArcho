package view

import (
	"slices"
	"strings"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/l10ndata"
)

// GroupIgnored is Settings › ignored warnings (16 §2.14).
const GroupIgnored = "ignored"

// IgnoredGroup lists everything the player stopped on Can it run and elsewhere (app.Ignored:
// ignored findings, hidden items, muted version reminders, ignore rules), newest first, each
// with restore, and restore all on top. A restored warning is back on Can it run at once.
func IgnoredGroup(a *app.App, st *app.LoadoutState) SettingGroup {
	g := SettingGroup{Key: GroupIgnored, Title: T("Ignored warnings"), Attention: AttentionNone}
	es, err := a.Ignored()
	if err != nil {
		g.Note = err.Error()
		return g
	}
	if len(es) == 0 {
		g.Summary = facts(T("Nothing ignored"))
		g.Note = T("Warnings ignored or hidden in Diagnostics are listed here and can be restored.")
		return g
	}
	g.Summary = facts(Tf("%d ignored", len(es)))
	g.Items = append(g.Items, SettingItem{Key: "ignored.all", Label: Tf("%d ignored", len(es)),
		Actions: []SettingAction{{Label: T("Restore all"), Argv: []string{"problems", "unignore", "--all"}}}})
	said := ignoredTitles(a)
	for _, e := range es {
		it := ignoredRow(st, e)
		if t := said[e.Mod+"|"+e.Key]; t != "" && e.Kind == app.IgnoredProblem && e.Format == "" {
			it.Value, it.Emph = t, nil
			for _, n := range e.Names { // the Mods the title names
				if strings.Contains(t, n) {
					it.Emph = append(it.Emph, n)
				}
			}
		}
		g.Items = append(g.Items, it)
	}
	return g
}

// ignoredTitles: the titles Can it run gave the current list's ignored findings, in the
// interface language, by Mod name and "code key". A finding's own claim is English only (VM
// V1 2026-12-23: an ignored missing dependency stood in English among Chinese rows).
func ignoredTitles(a *app.App) map[string]string {
	out := map[string]string{}
	p, err := a.CurrentPlan()
	if err != nil || p == nil {
		return out
	}
	ps, err := a.PlanProblems(p)
	if err != nil || ps.State == nil {
		return out
	}
	for _, pr := range ps.Ignored {
		one := *ps
		one.List, one.Ignored, one.Muted, one.Confirmed = []*app.Problem{pr}, nil, nil, nil
		name := ""
		if m := ps.State.Ix.ByID[pr.SubjectInstance()]; m != nil {
			name = m.Name
		}
		for _, it := range buildItems(a, ps.State, &one, nil) {
			if slices.Contains(it.linkProblems, pr) && it.Title != "" {
				out[name+"|"+pr.Code+" "+pr.Key] = it.Title
				break
			}
		}
	}
	return out
}

// ignoredRow is one entry: who (the Mod, or what kind of item), what it said, when and where.
// What it is stored by (a rule's target, a finding's code and key) is only its hover.
func ignoredRow(st *app.LoadoutState, e app.IgnoredEntry) SettingItem {
	label, what := e.Mod, e.What
	var names []string
	switch e.Kind {
	case app.IgnoredProblem:
		what, names = Humanize(st, e.What), e.Names // app.Ignored names the Mods already
		if len(e.Mods) > 0 {
			what, names = ignoredModsText(e)
		} else if e.Format != "" { // a game link, a pack's warning, what Mods/ holds: in the interface language
			args := make([]any, len(e.Args))
			for i, v := range e.Args {
				args[i] = Text(v) // a pack check's reason; names and paths stay as they are
			}
			what = Tf(e.Format, args...)
		}
		switch {
		case label != "":
		case e.About == "link":
			label = T("Game link")
		case e.About == "pack":
			label = T("Pack")
		default:
			label = T("This list")
		}
	case app.IgnoredDismissed:
		label = T("Diagnostics item")
		if e.Format != "" { // said in the interface language, whatever it was hidden in
			what = wordingText(e.Format, e.Args, e.Keys)
		}
	case app.IgnoredVersion:
		what = Tf("Does not list %s as supported", e.What)
	case app.IgnoredBehind, app.IgnoredSaveLoss: // "N updates behind" (GitHub #80); 12 §4.9
		what = T(e.What)
	case app.IgnoredRule:
		label = T("Load-order rule")
		if len(e.Mods) > 0 { // in Can it run's words: "<A> should load after <B>"
			what, names = ignoredModsText(e)
		} else {
			what = T("Ignore") + " " + e.What
		}
	}
	it := SettingItem{Key: "ignored." + e.ID, Label: label, Value: what, Emph: names, Hover: e.Key,
		Actions: []SettingAction{{Label: T("Restore"), Argv: []string{"problems", "unignore", e.ID}}}}
	var when []string
	if !e.At.IsZero() {
		when = append(when, Tf("Ignored %s", ShortDate(e.At)))
	}
	if e.Env != "" {
		when = append(when, e.Env)
	}
	if e.Gone {
		when = append(when, T("No longer reported"))
	}
	for i, w := range when {
		if i > 0 {
			it.ValueNote += "  "
		}
		it.ValueNote += w
	}
	return it
}

// ignoredModsText is an entry's Format with its Mods in the interface language: a Mod no
// longer installed says so (never its id). names are the Mods' names as Value has them.
func ignoredModsText(e app.IgnoredEntry) (string, []string) {
	args := make([]any, len(e.Mods))
	var names []string
	for i, m := range e.Mods {
		switch {
		case m.Installed && m.Name != "":
			args[i] = m.Name
		case m.Name != "":
			args[i] = m.Name + T(" (not installed)")
		default:
			args[i] = T("a Mod that is not installed")
			continue
		}
		names = append(names, m.Name)
	}
	return Tf(e.Format, args...), names
}

// wordingText is a stored wording (l10ndata.Wording) in the interface language: an argument
// that is an interface text of its own (keys) is translated too; names and paths stay.
func wordingText(format string, args []string, keys []int) string {
	if len(args) == 0 {
		return T(format)
	}
	out := l10ndata.FormatArgs(format, args)
	for _, i := range keys {
		if i < len(args) {
			out[i] = T(args[i])
		}
	}
	return Tf(format, out...)
}
