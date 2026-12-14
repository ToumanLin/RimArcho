package view

import "testing"

// TestFragment: a joined second piece lowers its first letter unless its first word is a
// name (GitHub #78).
func TestFragment(t *testing.T) {
	for in, want := range map[string]string{
		"Not in Steam's subscription list": "not in Steam's subscription list",
		"Steam's subscription list":        "Steam's subscription list",
		"RimWorld is running":              "RimWorld is running",
		"DLLs only":                        "DLLs only",
		"XML errors":                       "XML errors",
		"Player.log is large":              "Player.log is large",
		"A game config":                    "a game config",
		"I see":                            "I see",
		"Mod \u672a\u5b89\u88c5":           "Mod \u672a\u5b89\u88c5",
		"\u7f3a\u5c11\u524d\u7f6e":         "\u7f3a\u5c11\u524d\u7f6e",
		"Не установлен":                    "не установлен",
		"About.xml is renamed":             "About.xml is renamed",
		"D:\\Mods is full":                 "D:\\Mods is full",
		"":                                 "",
		"already lower":                    "already lower",
	} {
		if got := Fragment(in); got != want {
			t.Errorf("Fragment(%q) = %q, want %q", in, got, want)
		}
	}
}
