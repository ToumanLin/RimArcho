package view

import (
	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/cmds"
)

func networkBetaItem(a *app.App) SettingItem {
	note := T("Try smoother Steam, GitHub and LoversLab connections. Updates install automatically on exit.")
	switch {
	case a.LeavingNetworkBeta() && a.StableTooOld():
		note = T("The last regular version can't open data this version has upgraded. You move to the next regular version when it is out.")
	case a.LeavingNetworkBeta():
		note = T("Check for updates to install the regular version.")
		if a.BetaRestoreChosen() {
			note = T("The regular version will be restored on exit once it’s ready.")
		}
	case a.NetworkBetaChosen() && !a.AutomaticEnabled():
		note = T("Automatic updates are paused. Turn on automatic checks to install updates on exit.")
	}
	return SettingItem{
		Key: "network.beta", Label: T("Try Network Beta"), Note: note,
		Value: cmds.Setting(a, "network.beta"), Edit: "choice",
		Choices: []string{"on", "off"}, ChoiceLabels: []string{T("On"), T("Off")},
		Argv: []string{"config", "set", "network.beta", "{}"},
	}
}
