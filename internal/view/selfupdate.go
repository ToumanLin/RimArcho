package view

import (
	"strings"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/lanzou"
	"github.com/ToumanLin/RimArcho/internal/selfupdate"
)

// RimArcho's own update (17 §5.1): a row in settings › about, a line on the launch
// page and a quiet notice when a new version is found.

const (
	TaskSelfUpdate = "self-update"
	TaskSelfCheck  = "self-check"
)

// SelfUpdateLine is the launch page's line (16 §2.3) and the navigation's update button
// (16 §2.1): nil when nothing is to install.
type SelfUpdateLine struct {
	Title   string `json:"title"`   // "RimArcho"
	Text    string `json:"text"`    // "0.9.1 can be updated"
	Version string `json:"version"` // "0.9.1": the button's × hides it until a newer one
}

func SelfUpdateHome(a *app.App) *SelfUpdateLine {
	r := a.SelfUpdatePending()
	if r == nil {
		return nil
	}
	if !a.SelfUpdateInstallable() {
		// what to do, without the release page's address: the card's arrow opens Settings ›
		// about, which links it; the address split the sentence around itself, its "; " on
		// lines of their own (VM 2026-12-10 recheck-r1)
		return &SelfUpdateLine{Title: "RimArcho", Text: selfUpdateHomeText(r.Version, a.SelfUpdateInstructions()), Version: r.Version}
	}
	return &SelfUpdateLine{Title: "RimArcho", Text: Tf("%s can be updated", r.Version), Version: r.Version}
}

// selfUpdateHomeText is Start's card for a release this install cannot take itself: the
// version and what to do, one sentence.
func selfUpdateHomeText(version, instructions string) string {
	return Tf("RimArcho %s available", version) + T("; ") + T(instructions)
}

// SelfUpdateItem is the first row of the About group (16 §2.14): the running
// version, what the last check found, its notes folded under the row, and its one button:
// "check for updates", or "install update" once a check found an installable release.
func SelfUpdateItem(a *app.App) SettingItem {
	cur := a.SelfVersionNow()
	it := SettingItem{Key: "archo.version", Label: T("version"), Value: cur}
	if _, ok := selfupdate.Compare(cur, cur); !ok {
		it.ValueNote = T("a development build is not updated")
		return it
	}
	info := a.SelfUpdateInfo()
	it.Note = lastChecked(a, info.Checked)
	if src := SelfUpdateSources(info); src != "" && it.Note != "" {
		it.Note += "  " + src
	}
	it.Note = withInterrupted(a, "self", it.Note)
	check := SettingAction{Label: T("check for updates"), Argv: []string{"update", "--check"}, Task: TaskSelfCheck, Pending: TaskPending(TaskSelfCheck)}
	r := a.SelfUpdatePending()
	if r == nil {
		if !info.Checked.IsZero() {
			it.ValueNote = selfCheckText(info.State)
			if info.FallbackOff && info.State == "check unavailable offline" {
				it.ValueNote = fallbackOffAdvice()
			}
		}
		it.Actions = []SettingAction{check}
		return it
	}
	it.ValueNote = Tf("new version available: %s", r.Version)
	it.Details = &SettingDetails{Summary: T("release notes"), Text: strings.TrimSpace(r.Notes), Link: r.Page}
	if !a.SelfUpdateInstallable() {
		it.ValueNote += "  " + T(a.SelfUpdateInstructions())
		it.Actions = []SettingAction{check}
		return it
	}
	if err := r.Installable(); err != nil {
		it.ValueNote += "  " + T("download it from the release page")
		it.Actions = []SettingAction{check}
		return it
	}
	confirm := Tf("Download RimArcho %s, verify the archive and replace the program files, then restart RimArcho. Your data is not changed.", r.Version)
	if r.Zip.Size > 0 {
		confirm = Tf("Download RimArcho %s (%s), verify the archive and replace the program files, then restart RimArcho. Your data is not changed.", r.Version, SizeText(r.Zip.Size))
	}
	install := SettingAction{Label: T("install update"), Argv: []string{"update"}, Task: TaskSelfUpdate, Pending: TaskPending(TaskSelfUpdate), Confirm: confirm}
	if program, err := a.SelfProgramDir(); err == nil {
		if n := len(a.OtherArchoIn(program)); n > 0 {
			install.Confirm += " " + Tf("%d other RimArcho are open: the files are replaced once they close.", n)
		}
	}
	// One button: "check for updates" becomes "install update" once a check found one.
	it.Actions = []SettingAction{install}
	if info.Manual == r.Version {
		// Neither GitHub nor Lanzou gave the zip: the player downloads it in the browser.
		it.ValueNote += "  " + T("automatic download failed")
		install.Label = T("try again")
		it.Actions = append([]SettingAction{install}, SelfUpdateManual(r.Version)...)
	}
	return it
}

// SelfUpdateManual is the manual update (17 §5.1): open the Lanzou share in the browser
// (its password beside the button), then choose the downloaded zip.
func SelfUpdateManual(version string) []SettingAction {
	return []SettingAction{
		{Label: T("open download page"), URL: lanzou.DefaultShareURL,
			Note: Tf("password %s", lanzou.DefaultPassword), Copy: lanzou.DefaultPassword},
		{Label: T("install from zip…"), Pick: "zip", Argv: []string{"update", "--from", "{}"},
			Task: TaskSelfUpdate, Pending: TaskPending(TaskSelfUpdate),
			Confirm: Tf("Install RimArcho from the chosen zip (%s), replace the program files, then restart RimArcho. Your data is not changed.", selfupdate.ZipName(version, "windows", "amd64"))},
	}
}

// SelfUpdateSources is the last check's answer from each source, in one short line:
// "GitHub 1.0.11  Lanzou 1.0.11  Workshop failed". Sources not set up are left out.
func SelfUpdateSources(info app.SelfUpdate) string {
	if len(info.Sources) == 1 && info.Sources[0].Status == "ok" && info.Sources[0].Via != "" {
		return Tf("through the GitHub mirror %s", info.Sources[0].Via) // GitHub could not be reached (17 §2.2)
	}
	if len(info.Sources) < 2 {
		return "" // GitHub alone: the row already says what it found
	}
	names := map[string]string{"github": "GitHub", "monitor": T("Workshop"), "lanzou": T("Lanzou")}
	var parts []string
	for _, s := range info.Sources {
		name := names[s.Source]
		switch {
		case name == "" || s.Status == "unconfigured":
		case s.Status == "ok":
			parts = append(parts, name+" "+s.Version)
		default:
			parts = append(parts, Tf("%s failed", name))
		}
	}
	return strings.Join(parts, "  ")
}

// fallbackOffAdvice is a failed check's line when GitHub could not be reached with fallback
// network off: it starts with turning that on (17 §2.2).
func fallbackOffAdvice() string {
	return T("GitHub could not be reached: turn on fallback network (Settings › accounts and network) to try GitHub mirrors")
}

func selfCheckText(state string) string {
	switch state {
	case "new version available", "up to date", "":
		return T("RimArcho is up to date")
	}
	if strings.HasPrefix(state, "installed ") {
		return T("RimArcho is up to date")
	}
	return Text(state)
}

// SelfUpdatePhase is the task's phase while an install runs.
func SelfUpdatePhase(s app.SelfUpdateStep) string {
	switch s.Phase {
	case "download":
		if s.Total > 0 {
			return Tf("downloading %s of %s", SizeText(s.Done), SizeText(s.Total))
		}
		return T("downloading…")
	case "unpack":
		return T("checking the download…")
	case "wait":
		return Tf("waiting for %d other RimArcho to close", len(s.Others))
	case "replace":
		return T("replacing the program files…")
	case "check":
		return T("starting the new version…")
	}
	return ""
}

// SelfCheckResult is the check task's result line.
func SelfCheckResult(a *app.App) string {
	if r := a.SelfUpdatePending(); r != nil {
		if !a.SelfUpdateInstallable() {
			return Tf("RimArcho %s available", r.Version) + T("; ") + r.Page + T("; ") + T(a.SelfUpdateInstructions())
		}
		return Tf("RimArcho %s can be updated", r.Version)
	}
	return selfCheckText(a.SelfUpdateInfo().State)
}
