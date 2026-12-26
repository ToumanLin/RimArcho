package view

import (
	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/cmds"
)

func networkBetaItem(a *app.App) SettingItem {
	note := T("Get early access to smoother GitHub and Steam connections.")
	switch {
	case a.LeavingNetworkBeta():
		note = T("Still using the beta? Check for updates and install the regular version.")
	case !a.ResearchChosen():
		note = T("Get early access to smoother GitHub and Steam connections. Turn on Improve network stability first.")
	case a.NetworkBetaChosen():
		note = T("Get early access to smoother GitHub and Steam connections. Choose Check for updates to try it.")
	}
	return SettingItem{
		Key: "network.beta", Label: T("Network Beta"), Note: note,
		Value: cmds.Setting(a, "network.beta"), Edit: "choice",
		Choices: []string{"on", "off"}, ChoiceLabels: []string{T("On"), T("Off")},
		Argv: []string{"config", "set", "network.beta", "{}"},
		Details: &SettingDetails{
			Summary: T("How do I try it or go back?"),
			Text:    T("Beta versions may have bugs. Choose Check for updates to see what’s available. You decide whether to install it.\n\nTo go back, turn this off, check for updates again and install the regular version. Turning off Improve network stability also stops beta offers."),
		},
	}
}
