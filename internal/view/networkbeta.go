package view

import (
	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/cmds"
)

func networkBetaItem(a *app.App) SettingItem {
	note := T("Try network and Steam improvements through full app updates. Check for updates after switching.")
	if !a.ResearchChosen() {
		note = T("Turn on Improve network stability before joining Network Beta.")
	}
	if a.LeavingNetworkBeta() {
		note = T("Check for updates and install the stable release to finish leaving Network Beta.")
	}
	return SettingItem{Key: "network.beta", Label: T("Network Beta"), Note: note, Value: cmds.Setting(a, "network.beta"), Edit: "choice", Choices: []string{"on", "off"}, ChoiceLabels: []string{T("On"), T("Off")}, Argv: []string{"config", "set", "network.beta", "{}"}, Details: &SettingDetails{Summary: T("How Network Beta works"), Text: T("Preview builds may be less stable. Updates are optional. Research includes build and transfer outcomes within the same daily limit. Turning off research also leaves the beta. Check for updates to return to stable.")}}
}
