package cmds

import (
	"slices"
	"testing"
)

// 15 §7.2: agent.api takes the four model API formats with openai-completions as the default,
// and agent.thinking takes high (the default), medium, low or off.
func TestRule15AgentSettingValues(t *testing.T) {
	for k, want := range map[string][]string{
		"agent.api":      {"openai-completions", "anthropic-messages", "openai-responses", "google-generative-ai"},
		"agent.thinking": {"high", "medium", "low", "off"},
	} {
		if got := configKeys[k]; !slices.Equal(got, want) {
			t.Errorf("configKeys[%q] = %q, want %q (the first is the default)", k, got, want)
		}
	}
}
