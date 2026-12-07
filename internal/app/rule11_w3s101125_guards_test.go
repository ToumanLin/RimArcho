package app

import "testing"

// 11 §3 "Account management": a hidden signed-in SteamCMD run is ended at once when its log
// says "Cached credentials not found" (the line before the password prompt), as on a
// password prompt; ordinary progress lines never end it.
func TestRule11HiddenRunEndsOnNoCachedLogin(t *testing.T) {
	t.Parallel()
	for line, want := range map[string]bool{
		"[2026-12-01 10:00:00] Cached credentials not found.": true,
		"Cached credentials not found.":                       true,
		"password: ":                                          true,
		"[2026-12-01 10:00:00] Logging in user 'fixture-player' to Steam Public...OK": false,
		"Waiting for user info...OK":                                                  false,
	} {
		if got := steamAsks(line); got != want {
			t.Errorf("steamAsks(%q) = %v, want %v", line, got, want)
		}
	}
}
