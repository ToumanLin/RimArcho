package view

// The daily usage count (16 §2.14 "Usage count"): its Settings row, the preview of what is
// sent and the first-run guide's disclosure under the fallback switch.

import (
	"errors"
	"net/url"
	"strings"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/cmds"
	"github.com/ToumanLin/RimArcho/internal/feedback"
)

// usageSurface is the surface the preview names: the process's origin, tui or else gui.
func usageSurface(a *app.App) string {
	if a.Ops != nil && a.Ops.Origin() == "tui" {
		return "tui"
	}
	return "gui"
}

// UsagePingPreview is exactly what the next count would send, then where it goes and what
// the relay keeps.
func UsagePingPreview(a *app.App) string { return usagePingPreview(a, usageSurface(a)) }

// usagePingPreview is UsagePingPreview for surface (gui or tui).
func usagePingPreview(a *app.App, surface string) string {
	host := "-"
	if u, err := url.Parse(feedback.PingURL()); err == nil && u.Host != "" {
		host = u.Host + u.Path
	}
	// JSON writes the placeholder's <> as \u003c and \u003e; the player reads the characters
	body := strings.NewReplacer(`\u003c`, "<", `\u003e`, ">").Replace(a.PreviewUsagePing(surface).Body())
	return body + "\n\n" +
		Tf("Sent once a day to %s with the header RimArcho/%s. The relay keeps each day's record under the ID for %d days, then only totals without it. It sees the IP address and uses it only to allow at most 50 a day from one address.", host, a.SelfVersionNow(), feedback.PingRetentionDays)
}

// switchState is a privacy switch's value: on, off, or "" (not chosen) with "ask" stored.
func switchState(a *app.App, key string) string {
	if v := cmds.Setting(a, key); v != "ask" {
		return v
	}
	return ""
}

// stateWord is a privacy switch's state in words, for the group's summary.
func stateWord(v string) string {
	switch v {
	case "on":
		return T("on")
	case "off":
		return T("off")
	}
	return T("Not chosen")
}

// usagePingDetails is the count disclosure under the shared network switch.
func usagePingDetails(a *app.App) *SettingDetails {
	full := Tf("Once a day while RimArcho is open: a random ID made on this computer, version, interface and system language, system, game versions. The relay keeps them %d days.", feedback.PingRetentionDays)
	if last := a.UsagePingState().Last; last != "" {
		full += " " + Tf("Last sent %s.", last[5:])
	}
	if !a.AutomaticEnabled() {
		full = T("Nothing is sent while automatic checks are off.") + "\n\n" + full
	}
	return &SettingDetails{Summary: T("What is sent"), Text: full + "\n\n" + UsagePingPreview(a)}
}

// UsageIDItem is the privacy section's last row (16 §2.14 "Privacy"): the install's ID, short,
// and what the player can do with it, drawn as quiet links.
func UsageIDItem(a *app.App) SettingItem {
	id := a.UsageID()
	short := id
	if len(id) > 8 {
		short = id[:4] + "…" + id[len(id)-3:]
	}
	return SettingItem{Key: "usage.id", Label: T("Your ID"), Value: short, Hover: id, Quiet: true,
		Actions: []SettingAction{
			{Label: T("What the relay holds"), Argv: []string{"usage", "held"}},
			{Label: T("Delete my data"), Argv: []string{"usage", "forget"},
				Confirm: T("Delete everything the feedback relay holds under this install's ID? This install then gets a new ID.")},
			{Label: T("New ID"), Argv: []string{"usage", "reset-id"}},
		}}
}

// PrivacyGroup is Settings › accounts and network › privacy (16 §2.14 "Privacy"): what RimArcho sends on its own,
// each a switch on one line, then the install's ID.
func PrivacyGroup(a *app.App) SettingGroup {
	share := FactsShareItem(a)
	replies := SettingItem{Key: "feedback.replies", Label: T("Check for replies to my reports"), Value: cmds.Setting(a, "feedback.replies"), Edit: "choice", Choices: []string{"on", "off"}, ChoiceLabels: []string{T("On"), T("Off")},
		Argv:  []string{"config", "set", "feedback.replies", "{}"},
		Note:  T("When RimArcho starts and when Feedback opens"),
		Hover: T("Asks the feedback relay when RimArcho starts and when Feedback opens. Nothing else is sent.")}
	// 16 §2.14 "Slow checks": the prompt's "Always send" sets always
	timings := SettingItem{Key: "feedback.timings", Label: T("Send the timings of slow checks"), Value: cmds.Setting(a, "feedback.timings"), Edit: "choice", Choices: []string{"ask", "always", "off"}, ChoiceLabels: []string{T("Ask"), T("Always"), T("Never")},
		Argv:    []string{"config", "set", "feedback.timings", "{}"},
		Note:    T("After a check over 30 s, to a public GitHub issue"),
		Details: &SettingDetails{Summary: T("What is sent"), Text: T("After a check over 30 s, to a public GitHub issue: versions, mod counts, hardware, how long each step took, the slowest patches and DLLs with their mods' IDs, sleep, and whether the game ran; no local paths or accounts")}}
	return SettingGroup{Key: GroupPrivacy, Title: T("Privacy"), Attention: AttentionNone,
		Summary: facts(Tf("Mod facts %s", lowerFirst(stateWord(share.Value)))),
		Items:   []SettingItem{share, researchItem(a), networkBetaItem(a), replies, timings, UsageIDItem(a)}}
}

// FactsPreview is exactly what the next facts upload would send, then where it goes.
func FactsPreview(a *app.App) string {
	host := "-"
	if u, err := url.Parse(feedback.FactsURL()); err == nil && u.Host != "" {
		host = u.Host + u.Path
	}
	return a.BuildFacts().Body() + "\n\n" +
		Tf("Sent once a day, at most %d facts, to %s under the usage count's ID. The relay keeps them %d days and deletes them with \"delete my data\".", feedback.FactsPerDay, host, feedback.PingRetentionDays)
}

// FactsShareItem is the Settings › accounts and network › privacy row of the shared Mod facts (16 §2.14): a
// separate yes, never on by default; the long text folds under "What is sent".
func FactsShareItem(a *app.App) SettingItem {
	value := switchState(a, "facts.share")
	full := Tf("Helps other players: up to %d a day, the packageId a local Workshop item declares when the community database lacks it, and which mod a translation pack translates. Only Workshop IDs, packageIds and a language. Sent with the usage count's random ID, so the relay sees which of these items this copy has.", feedback.FactsPerDay)
	it := SettingItem{Key: "facts.share", Label: T("Share public Mod facts"), Value: value, Edit: "choice",
		Choices: []string{"on", "off"}, ChoiceLabels: []string{T("On"), T("Off")}, Argv: []string{"config", "set", "facts.share", "{}"},
		Note:    T("packageIds and translation packs the database lacks"),
		Details: &SettingDetails{Summary: T("What is sent"), Text: full + "\n\n" + FactsPreview(a)}}
	if value == "" {
		it.ValueNote = T("Not chosen")
	}
	if !a.AutomaticEnabled() {
		it.Note = T("Nothing is sent while automatic checks are off.")
	}
	return it
}

// ResearchTerms is what Improve network stability sends: every place that asks for it shows
// this whole text.
func ResearchTerms() string {
	return T("Shares site names, app version, connection and download results and times, including SteamCMD. Tests GitGud. RimArcho and GitHub tests include region, provider and, if daily counts are on, installation ID. No IP kept.")
}

// ResearchGain is what the switch brings the player, "" where it would not turn RSC on
// (another system, SteamCMD chosen, a proxy of the player's own).
func ResearchGain(a *app.App) string {
	if !a.ConnectorAwaitsConsent() {
		return ""
	}
	return T("Turns on RSC: Mod downloads fetch only what changed, and you get version history and repair.")
}

// RSCOffer is what "Turn on" beside RSC asks: the reason RSC does not run now, what turning
// it on brings and the whole terms.
type RSCOffer struct {
	Issue string `json:"issue"`
	Gain  string `json:"gain"`
	Terms string `json:"terms"`
}

// BuildRSCOffer is nil unless the player's consent is the only thing RSC still needs.
func BuildRSCOffer(a *app.App) *RSCOffer {
	issue := a.ConnectorIssue()
	if !errors.Is(issue, app.ErrConnectorResearch) || !a.ConnectorAwaitsConsent() {
		return nil
	}
	return &RSCOffer{Issue: T(issue.Error()), Gain: ResearchGain(a), Terms: ResearchTerms()}
}

// ResearchNote is the gain, then the terms (16 §2.15).
func ResearchNote(a *app.App) string {
	return strings.TrimSpace(ResearchGain(a) + "\n" + ResearchTerms())
}

// researchItem says it in one short line; the whole terms fold under "What is sent", as the
// rows beside it do (maintainer 2026-12-24).
func ResearchIntro(a *app.App) string {
	note := T("Occasionally tests connections to mod sites and RimArcho to help make downloads more reliable.")
	if a.ConnectorAwaitsConsent() {
		note = T("Enables RSC and occasionally tests mod sites and RimArcho to help make downloads more reliable.")
	}
	return note
}
func researchItem(a *app.App) SettingItem {
	note := ResearchIntro(a)
	return SettingItem{Key: "network.research", Label: T("Improve network stability"),
		Value: cmds.Setting(a, "network.research"), Edit: "choice",
		Choices: []string{"on", "off"}, ChoiceLabels: []string{T("On"), T("Off")},
		Argv:    []string{"config", "set", "network.research", "{}"},
		Note:    note,
		Details: &SettingDetails{Summary: T("What is sent"), Text: ResearchTerms()}}
}
