package view

import (
	"github.com/ToumanLin/RimArcho/internal/app"
)

// GroupIgnored is Settings › ignored warnings (16 §2.14).
const GroupIgnored = "ignored"

// IgnoredGroup lists everything the player stopped on Can it run and elsewhere (app.Ignored:
// ignored findings, hidden items, muted version reminders, ignore rules), newest first, each
// with restore, and restore all on top. A restored warning is back on Can it run at once.
func IgnoredGroup(a *app.App, st *app.LoadoutState) SettingGroup {
	g := SettingGroup{Key: GroupIgnored, Title: T("ignored warnings"), Attention: AttentionNone}
	es, err := a.Ignored()
	if err != nil {
		g.Note = err.Error()
		return g
	}
	if len(es) == 0 {
		g.Summary = facts(T("nothing ignored"))
		g.Note = T("warnings you ignore or hide on Can it run are listed here, to bring back")
		return g
	}
	g.Summary = facts(Tf("%d ignored", len(es)))
	g.Items = append(g.Items, SettingItem{Key: "ignored.all", Label: Tf("%d ignored", len(es)),
		Actions: []SettingAction{{Label: T("restore all"), Argv: []string{"problems", "unignore", "--all"}}}})
	for _, e := range es {
		g.Items = append(g.Items, ignoredRow(st, e))
	}
	return g
}

// ignoredRow is one entry: who (the Mod, or what kind of item), what it said, when and where.
func ignoredRow(st *app.LoadoutState, e app.IgnoredEntry) SettingItem {
	label, what := e.Mod, e.What
	switch e.Kind {
	case app.IgnoredProblem:
		what = Humanize(st, e.What) // app.Ignored names the Mods already
		if e.Format != "" {         // a game link, a pack's warning, what Mods/ holds: in the interface language
			args := make([]any, len(e.Args))
			for i, v := range e.Args {
				args[i] = Text(v) // a pack check's reason; names and paths stay as they are
			}
			what = Tf(e.Format, args...)
		}
		switch {
		case label != "":
		case e.About == "link":
			label = T("game link")
		case e.About == "pack":
			label = T("pack")
		default:
			label = T("this list")
		}
	case app.IgnoredDismissed:
		label = T("Can it run item")
	case app.IgnoredVersion:
		what = Tf("does not list %s as supported", e.What)
	case app.IgnoredRule:
		label, what = T("load-order rule"), T("ignore")+" "+e.What
	}
	it := SettingItem{Key: "ignored." + e.ID, Label: label, Value: what,
		Actions: []SettingAction{{Label: T("restore"), Argv: []string{"problems", "unignore", e.ID}}}}
	var when []string
	if !e.At.IsZero() {
		when = append(when, Tf("ignored %s", ShortDate(e.At)))
	}
	if e.Env != "" {
		when = append(when, e.Env)
	}
	if e.Gone {
		when = append(when, T("no longer reported"))
	}
	for i, w := range when {
		if i > 0 {
			it.ValueNote += "  "
		}
		it.ValueNote += w
	}
	return it
}
