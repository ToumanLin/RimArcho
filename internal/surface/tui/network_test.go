package tui

import (
	"strings"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/netcfg"
)

func TestSettingsPanelShowsNetworkFallbackChoice(t *testing.T) {
	e, _ := fixture(t)
	t.Cleanup(func() { netcfg.Configure(netcfg.Settings{}) })
	m := direct(t, e, 120, 40)
	for _, value := range []string{"not chosen", "on", "off"} {
		if value != "not chosen" {
			e.MustRun("config", "set", "network.fallback", value)
		}
		m.settingsTextPanel()
		text := strings.Join(strings.Fields(strings.Join(m.panelText(), " ")), " ")
		note := "Also sends a daily usage count."
		if value == "not chosen" {
			note = "No diagnostics or count until you choose On."
		}
		for _, s := range []string{"fallback network: " + value, note, "archo config set network.fallback on|off"} {
			if !strings.Contains(text, s) {
				t.Errorf("%q: no %q in the terminal Settings", value, s)
			}
		}
	}
}
