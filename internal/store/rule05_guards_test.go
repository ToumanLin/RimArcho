package store

import "testing"

// 05 §4.2 "Muting and restoring version reminders": the mute key is the packageId trimmed,
// in lower case and without the game's _steam suffix, so every copy of a package shares it.
func TestRule05VersionMuteKeyNormalizes(t *testing.T) {
	t.Parallel()
	for in, want := range map[string]string{
		"Author.Mod":          "author.mod",
		"  author.mod  ":      "author.mod",
		"Author.Mod_steam":    "author.mod",
		" AUTHOR.MOD_STEAM\t": "author.mod",
		"author.steamtools":   "author.steamtools",
	} {
		if got := VersionMuteKey(in); got != want {
			t.Errorf("VersionMuteKey(%q) = %q, want %q", in, got, want)
		}
	}
}
