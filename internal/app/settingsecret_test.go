package app

import (
	"os"
	"strings"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/logs"
)

// TestRule16SecretSettings: 16 §2.9, what Mod options, the command line and MCP cover, by the
// rules Archo Monitor keeps the same values out of its log with (19 §2).
func TestRule16SecretSettings(t *testing.T) {
	t.Parallel()
	run := strings.Repeat("a1", 14)
	for _, c := range []struct {
		value, name string
		want        bool
	}{
		{"", "apiKey", false},
		{"hello", "apiKey", true},
		{"hello", "API \u5bc6\u94a5", true},
		{"hello", "authToken", true},
		{"hello", "maxTokens", false},
		{"512", "token", false},
		{"True", "password", false},
		{"sk-" + strings.Repeat("x", 20), "note", true},
		{run, "note", true},
		{"/" + run, "note", true},
		{"/home/player/" + run, "folder", false},
		{`C:\Games\` + run, "folder", false},
		{"https://example.com", "server", false},
	} {
		if got := SecretSetting(c.value, c.name); got != c.want {
			t.Errorf("%q %q: %v, want %v", c.name, c.value, got, c.want)
		}
	}
	// the two copies of the key prefixes stay the same
	b, err := os.ReadFile("../../monitor/src/Secrets.cs")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(b), secretKnown.String()) || !strings.Contains(string(b), localPath.String()) {
		t.Error("monitor/src/Secrets.cs and settingsecret.go differ; change both")
	}
}

// The text above a field that took no label names it.
func TestRule16SecretWindowField(t *testing.T) {
	t.Parallel()
	cs := []logs.SettingsControl{{Kind: "label", Label: "API key"}, {Kind: "text", Value: "hello"}, {Kind: "text", Value: "hello"},
		{Kind: "text", Label: "Name", Value: "hello"}, {Kind: "text", Label: "Password", Value: "hello"}}
	for i, want := range []bool{false, true, false, false, true} {
		if got := SecretControl(cs, i); got != want {
			t.Errorf("control %d: %v, want %v", i, got, want)
		}
	}
}
