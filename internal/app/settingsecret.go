package app

import (
	"regexp"
	"strconv"
	"strings"

	"github.com/ToumanLin/RimArcho/internal/logs"
)

// Settings that hold an API key, a token or a password: pages show them covered, and the
// command line and MCP only say they are filled in, since screenshots and AI chats are shared.
// The rules are Archo Monitor's (monitor/src/Secrets.cs), which keeps the same values out of
// its log: change both together.
// The escapes are "key", "token" and "password" in Chinese, Japanese, Russian and Korean.
var (
	secretName = regexp.MustCompile(`(?i)(api|access|secret|private|auth|license|subscription)[ _-]?(key|token|code)|password|passwd|secret|bearer|webhook|token($|[^a-z])` +
		`|\x{5bc6}\x{94a5}|\x{91d1}\x{9470}|\x{5bc6}\x{9470}|\x{4ee4}\x{724c}|\x{6b0a}\x{6756}|\x{5bc6}\x{7801}|\x{5bc6}\x{78bc}|\x{30d1}\x{30b9}\x{30ef}\x{30fc}\x{30c9}|API\s*\x{30ad}\x{30fc}|\x{043a}\x{043b}\x{044e}\x{0447}($|[^\x{0430}-\x{044f}])|\x{043f}\x{0430}\x{0440}\x{043e}\x{043b}\x{044c}|\x{0442}\x{043e}\x{043a}\x{0435}\x{043d}|API\s*\x{d0a4}|\x{be44}\x{bc00}\x{bc88}\x{d638}|\x{d1a0}\x{d070}`)
	secretKnown = regexp.MustCompile(`\b(sk-|sk_|AIza|gsk_|ghp_|github_pat_|hf_|xai-|pplx-|AKIA)[A-Za-z0-9_\-]{12,}`)
	secretUUID  = regexp.MustCompile(`(?i)\b[0-9a-f]{8}(-[0-9a-f]{4}){3}-[0-9a-f]{12}\b`)
	secretRun   = regexp.MustCompile(`[A-Za-z0-9]{24,}`)
	localPath   = regexp.MustCompile(`^([A-Za-z]:[\\/]|~/|/(home|Users|Volumes|Applications|Library|mnt|media|run|opt|usr|var|tmp|private)/)`)
)

// SecretSetting reports whether value, a text setting's, is a secret, by one of the
// setting's names or by its look.
func SecretSetting(value string, names ...string) bool {
	if value == "" {
		return false
	}
	if secretKnown.MatchString(value) || secretUUID.MatchString(value) {
		return true
	}
	if !localPath.MatchString(value) {
		for _, run := range secretRun.FindAllString(value, -1) {
			digits := 0
			for _, c := range run {
				if c <= '9' {
					digits++
				}
			}
			if digits >= 3 && len(run)-digits >= 3 {
				return true
			}
		}
	}
	if _, err := strconv.ParseFloat(value, 64); err == nil || strings.EqualFold(value, "true") || strings.EqualFold(value, "false") {
		return false
	}
	for _, n := range names {
		if secretName.MatchString(n) {
			return true
		}
	}
	return false
}

// Secret is SecretSetting for a stored value: only text can be one.
func (v SettingValue) Secret(names ...string) bool {
	return v.Kind == "text" && SecretSetting(v.Value, append(names, v.Key)...)
}

// SecretControl is SecretSetting for control i of a recorded settings window. The text above
// a field without a label may name it; names are what else it is called.
func SecretControl(controls []logs.SettingsControl, i int, names ...string) bool {
	c := controls[i]
	if c.Kind != "text" {
		return false
	}
	above := ""
	if c.Label == "" && i > 0 && controls[i-1].Kind == "label" {
		above = controls[i-1].Label
	}
	return SecretSetting(c.Value, append(names, c.Label, c.Key, c.Field, above)...)
}
