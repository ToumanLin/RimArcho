package cmds

import (
	"strings"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/logs"
)

// TestRule16SecretNotPrinted: 16 §2.9, the command line and MCP say a key is filled in and
// never print it.
func TestRule16SecretNotPrinted(t *testing.T) {
	const v = "synthetic-value"
	for _, s := range []string{
		settingText(app.SettingValue{Key: "apiKey", Kind: "text", Value: v}),
		settingText(app.SettingValue{Key: "k", Kind: "text", Value: v}, "API key"),
		windowText(logs.SettingsControl{Kind: "text", Label: "API key", Value: v}, true),
	} {
		if strings.Contains(s, v) || !strings.Contains(s, "filled in") {
			t.Errorf("%q", s)
		}
	}
	if s := settingText(app.SettingValue{Key: "model", Kind: "text", Value: v}); !strings.Contains(s, v) {
		t.Errorf("an ordinary value is covered: %q", s)
	}
}
