package view

import (
	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/cmds"
)

func networkBetaItem(a *app.App) SettingItem {
	note := T("Try smoother Steam, GitHub and LoversLab connections. Updates install automatically on exit.")
	switch {
	case a.LeavingNetworkBeta():
		note = T("Check for updates to install the regular version.")
		if a.BetaRestoreChosen() {
			note = T("The regular version will be restored on exit once it’s ready.")
		}
	case !a.ResearchChosen():
		note = T("Smoother Steam, GitHub and LoversLab access. Enable Improve network stability. Auto-install on exit.")
	case !a.AutomaticEnabled():
		note = T("Automatic updates are paused. Turn on automatic checks to install updates on exit.")
	}
	return SettingItem{
		Key: "network.beta", Label: T("Try Network Beta"), Note: note,
		Value: cmds.Setting(a, "network.beta"), Edit: "choice",
		Choices: []string{"on", "off"}, ChoiceLabels: []string{T("On"), T("Off")},
		Argv: []string{"config", "set", "network.beta", "{}"},
		Details: &SettingDetails{
			Summary: T("How does it work?"),
			Text:    T("Try the next version’s download improvements early, especially where sites are hard to reach, such as mainland China. Beta versions may have bugs.\n\nRimArcho downloads updates in the background and installs them when you quit. Turn this off to go back to the regular version. Keep automatic checks on until the switch is complete."),
		},
	}
}
