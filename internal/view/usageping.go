package view

// The daily usage count (16 §2.14 "Usage count"): its Settings row, the preview of what is
// sent, the first-run guide's row and the one-time card for installs that never chose.

import (
	"net/url"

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
	return a.BuildUsagePing(surface).Body() + "\n\n" +
		Tf("sent once a day to %s with the header RimArcho/%s; the relay keeps each day's record under the ID for %d days, then only totals without it; it sees your IP address and uses it only to allow at most 50 a day from one address", host, a.SelfVersionNow(), feedback.PingRetentionDays)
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
	return T("not chosen")
}

// UsagePingItem is the Settings › accounts and network › privacy row of the usage count (16 §2.14 "Privacy"): one
// short line; what is sent, why and for how long fold under "what is sent".
func UsagePingItem(a *app.App) SettingItem {
	value := switchState(a, "usage.ping")
	full := Tf("Once a day while RimArcho is open: a random ID made on this computer, version, interface and system language, system, game versions. The relay keeps them %d days.", feedback.PingRetentionDays)
	if last := a.UsagePingState().Last; last != "" {
		full += " " + Tf("Last sent %s.", last[5:])
	}
	it := SettingItem{Key: "usage.ping", Label: T("daily usage count"), Value: value, Edit: "choice",
		Choices: []string{"on", "off"}, ChoiceLabels: []string{T("on"), T("off")}, Argv: []string{"config", "set", "usage.ping", "{}"},
		Note:    T("once a day: a random ID, the version and the languages"),
		Details: &SettingDetails{Summary: T("what is sent"), Text: full + "\n\n" + UsagePingPreview(a)}}
	if value == "" {
		it.ValueNote = T("not chosen")
	}
	if !a.AutomaticEnabled() {
		it.Note = T("Nothing is sent while automatic checks are off.")
	}
	return it
}

// UsageIDItem is the privacy section's last row (16 §2.14 "Privacy"): the install's ID, short,
// and what the player can do with it, drawn as quiet links.
func UsageIDItem(a *app.App) SettingItem {
	id := a.UsageID()
	short := id
	if len(id) > 8 {
		short = id[:4] + "…" + id[len(id)-3:]
	}
	return SettingItem{Key: "usage.id", Label: T("your ID"), Value: short, Hover: id, Quiet: true,
		Actions: []SettingAction{
			{Label: T("what the relay holds"), Argv: []string{"usage", "held"}},
			{Label: T("delete my data"), Argv: []string{"usage", "forget"},
				Confirm: T("Delete everything the feedback relay holds under this install's ID? This install then gets a new ID.")},
			{Label: T("new ID"), Argv: []string{"usage", "reset-id"}},
		}}
}

// PrivacyGroup is Settings › accounts and network › privacy (16 §2.14 "Privacy"): what RimArcho sends on its own,
// each a switch on one line, then the install's ID.
func PrivacyGroup(a *app.App) SettingGroup {
	usage, share := UsagePingItem(a), FactsShareItem(a)
	replies := SettingItem{Key: "feedback.replies", Label: T("check for replies to my reports"), Value: cmds.Setting(a, "feedback.replies"), Edit: "choice", Choices: []string{"on", "off"}, ChoiceLabels: []string{T("on"), T("off")},
		Argv:  []string{"config", "set", "feedback.replies", "{}"},
		Note:  T("when RimArcho starts and when Feedback opens"),
		Hover: T("asks the feedback relay when RimArcho starts and when Feedback opens; nothing else is sent")}
	// 16 §2.14 "Slow checks": the prompt's "always send" sets always
	timings := SettingItem{Key: "feedback.timings", Label: T("send the timings of slow checks"), Value: cmds.Setting(a, "feedback.timings"), Edit: "choice", Choices: []string{"ask", "always", "off"}, ChoiceLabels: []string{T("ask"), T("always"), T("never")},
		Argv:    []string{"config", "set", "feedback.timings", "{}"},
		Note:    T("after a check over 30 s, to a public GitHub issue"),
		Details: &SettingDetails{Summary: T("what is sent"), Text: T("after a check over 30 s, to a public GitHub issue: versions, Mod counts, hardware, how long each step took, the slowest patches and DLLs with their Mods' IDs, sleep, and whether the game ran; no local paths or accounts")}}
	return SettingGroup{Key: GroupPrivacy, Title: T("privacy"), Attention: AttentionNone,
		Summary: facts(Tf("usage count %s", stateWord(usage.Value)), Tf("Mod facts %s", stateWord(share.Value))),
		Items:   []SettingItem{usage, share, replies, timings, UsageIDItem(a)}}
}

// UsageCard is the one-time question for an install that never chose (16 §2.14).
type UsageCard struct {
	Ask     string `json:"ask"`
	Text    string `json:"text"`
	Preview string `json:"preview"`
}

// UsageCardOf is the card for surface when it is due, else nil; asking records it, so it
// never comes again for the same kinds of data.
func UsageCardOf(a *app.App, surface string) *UsageCard {
	if !a.UsageCardDue(surface) {
		return nil
	}
	if err := a.UsageCardShown(); err != nil {
		return nil
	}
	ask := T("Count this copy of RimArcho?")
	if a.UsagePingAskedBefore() {
		ask = T("RimArcho's usage count now sends more. Keep counting?")
	}
	return &UsageCard{Ask: ask,
		Text:    Tf("Once a day while it is open, RimArcho would send the author a random ID made on this computer, its version, interface and system language, Windows version and game versions. The ID only counts this copy once: it is not your Steam account, your computer or your name, and Settings can reset it or have everything deleted. No Mod list, no paths. The relay keeps the records %d days; your IP address is used only for a daily limit and not kept.", feedback.PingRetentionDays),
		Preview: usagePingPreview(a, surface)}
}

// SetUsagePing stores the player's answer (on or off), as config set does.
func SetUsagePing(a *app.App, on bool) error {
	v := "off"
	if on {
		v = "on"
	}
	return cmds.SetSetting(a, "usage.ping", v)
}

// FactsPreview is exactly what the next facts upload would send, then where it goes.
func FactsPreview(a *app.App) string {
	host := "-"
	if u, err := url.Parse(feedback.FactsURL()); err == nil && u.Host != "" {
		host = u.Host + u.Path
	}
	return a.BuildFacts().Body() + "\n\n" +
		Tf("sent once a day, at most %d facts, to %s under the same ID as the usage count; the relay keeps them %d days and deletes them with \"delete my data\"", feedback.FactsPerDay, host, feedback.PingRetentionDays)
}

// FactsShareItem is the Settings › accounts and network › privacy row of the shared Mod facts (16 §2.14): a
// separate yes, never on by default; the long text folds under "what is sent".
func FactsShareItem(a *app.App) SettingItem {
	value := switchState(a, "facts.share")
	full := Tf("Helps other players: up to %d a day, which packageId a Workshop item of yours declares when the community database lacks it, and which Mod a translation pack translates. Only Workshop ids, packageIds and a language. Sent with the usage count's random ID, so the relay sees which of these items this copy has.", feedback.FactsPerDay)
	it := SettingItem{Key: "facts.share", Label: T("share public Mod facts"), Value: value, Edit: "choice",
		Choices: []string{"on", "off"}, ChoiceLabels: []string{T("on"), T("off")}, Argv: []string{"config", "set", "facts.share", "{}"},
		Note:    T("packageIds and translation packs the database lacks"),
		Details: &SettingDetails{Summary: T("what is sent"), Text: full + "\n\n" + FactsPreview(a)}}
	if value == "" {
		it.ValueNote = T("not chosen")
	}
	if !a.AutomaticEnabled() {
		it.Note = T("Nothing is sent while automatic checks are off.")
	}
	return it
}
