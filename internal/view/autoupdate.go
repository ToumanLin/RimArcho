package view

import (
	"time"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/cmds"
	"github.com/ToumanLin/RimArcho/internal/selfupdate"
)

func AutomaticName(kind string) string {
	return T(map[string]string{"mods": "mods", "tools": "External tools", "session": "LoversLab session", "data": "community data", "self": "RimArcho updates"}[kind])
}

func AutomaticNotice(a *app.App, before, after app.AutomaticStatus) string {
	if after.Kind == "self" {
		return selfNotice(a, before, after)
	}
	if after.Pending <= 0 || after.Pending == before.Pending {
		return ""
	}
	switch after.Kind {
	case "mods":
		return Tf("%d mod updates available", after.Pending)
	case "tools":
		return Tf("%d tool updates available · see Settings", after.Pending)
	case "session":
		return T("LoversLab needs a new login. See Settings → Accounts.")
	}
	return ""
}

// selfNotice: once per new version, not on every check that still finds it.
func selfNotice(a *app.App, before, after app.AutomaticStatus) string {
	if after.Pending <= 0 || after.Latest == "" || before.Pending > 0 && before.Latest == after.Latest {
		return ""
	}
	if !a.SelfUpdateInstallable() {
		return SelfCheckResult(a)
	}
	return Tf("RimArcho %s can be updated · see Settings", after.Latest)
}

// AboutGroup keeps RimArcho's version and checks together (16 §2.14).
func AboutGroup(a *app.App) SettingGroup {
	self := SelfUpdateItem(a)
	g := SettingGroup{Key: GroupAbout, Title: T("about"), Summary: facts(self.Value), Attention: AttentionNone, Items: []SettingItem{
		self,
		{Label: T("Automatically check for updates"), Value: cmds.Setting(a, "updates.auto"), Edit: "choice", Choices: []string{"on", "off"}, ChoiceLabels: []string{T("On"), T("Off")}, Argv: []string{"config", "set", "updates.auto", "{}"}},
		// the community links moved to the Feedback page (16 §2.14, 2026-11-22)
	}}
	// "1.1.4  1.1.5 available" with an accent dot, or "1.1.4  up to date"
	if _, ok := selfupdate.Compare(self.Value, self.Value); !ok {
		g.Summary = facts(T("Development version"))
	} else if r := a.SelfUpdatePending(); r != nil {
		g.Summary, g.Attention = facts(self.Value, Tf("%s available", r.Version)), AttentionAccent
	} else if info := a.SelfUpdateInfo(); info.State == "check unavailable offline" {
		g.Summary = facts(self.Value, T("Check unavailable offline")) // a failed check is not "up to date"
	} else if !info.Checked.IsZero() {
		g.Summary = facts(self.Value, T("Up to date"))
	}
	return g
}

func AutomaticGroup(a *app.App) SettingGroup {
	note := Tf("While RimArcho is open: check mods, community data and RimArcho %s, tools %s.", checkInterval(a.AutomaticInterval("mods")), checkInterval(a.AutomaticInterval("tools")))
	if a.Store.Meta("account:loverslab:enabled") == "true" {
		note += " " + Tf("Check the LoversLab login %s.", checkInterval(a.AutomaticInterval("session")))
	}
	install := T("Mod, tool and RimArcho updates install only on click.")
	if a.AutomaticEnabled() && (a.NetworkBetaChosen() || a.BetaRestoreChosen()) {
		install = T("RimArcho updates automatically on exit. You still choose when to update mods and tools.")
	}
	g := SettingGroup{Key: GroupUpdates, Title: T("Updates"), Attention: AttentionNone, Note: note + " " + install}
	// Version and automatic checks live in AboutGroup.
	g.Items = []SettingItem{
		{Label: T("Update source"), Value: cmds.Setting(a, "updates.source"), Edit: "choice", Choices: cmds.SettingChoices("updates.source"), ChoiceLabels: []string{T("Automatic"), "GitHub"}, Argv: []string{"config", "set", "updates.source", "{}"}},
		{Label: T("Check interval"), Value: cmds.Setting(a, "updates.interval"), Edit: "choice", Choices: []string{"normal", "frequent", "relaxed"}, ChoiceLabels: []string{T("Standard intervals"), T("Half the interval"), T("Twice the interval")}, Argv: []string{"config", "set", "updates.interval", "{}"}},
	}
	g.Summary = choicesSummary(g, "updates.interval", "updates.source")
	return g
}

func checkInterval(d time.Duration) string {
	switch {
	case d == 24*time.Hour:
		return T("daily")
	case d == 7*24*time.Hour:
		return T("weekly")
	case d == 7*12*time.Hour:
		return T("twice a week")
	case d%(7*24*time.Hour) == 0:
		return Tf("every %d weeks", int(d/(7*24*time.Hour)))
	case d%(24*time.Hour) == 0:
		return Tf("every %d days", int(d/(24*time.Hour)))
	default:
		return Tf("every %d hours", int(d/time.Hour))
	}
}

func lastChecked(a *app.App, t time.Time) string {
	if t.IsZero() {
		return ""
	}
	return Tf("Last checked %s", a.FormatTime(t))
}

// withInterrupted adds to a check's row that its last run was cut off, and when that run
// began, as `archo status` says it (a window closed or killed mid-check); the check runs
// again when due (16 §2.14).
func withInterrupted(a *app.App, kind, note string) string {
	s := a.AutomaticStatus(kind)
	if s.State != "check interrupted" {
		return note
	}
	text := T("Check interrupted")
	if at := s.Started(); !at.IsZero() {
		text = Tf("Check interrupted (started %s)", a.FormatTime(at))
	}
	if note == "" {
		return text
	}
	return note + "  " + text
}

// UpdateCheckResult also renders persisted checks made by earlier releases.
func UpdateCheckResult(pending int, state string) string {
	if state == "check complete" || state == "up to date" {
		if pending == 1 {
			return T("1 update available")
		}
		if pending > 0 {
			return Tf("%d updates available", pending)
		}
		return T("Everything is up to date")
	}
	return Text(state)
}

func AutomaticResult(s app.AutomaticStatus) string { return UpdateCheckResult(s.Pending, s.State) }
