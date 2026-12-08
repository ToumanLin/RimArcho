package env

import "testing"

// macOS volumes (APFS, HFS+) ignore case by default, as Windows does: folders spelled in
// another case are the same folder (a SteamCMD download path, a -savedatafolder).
func TestPathKeyIgnoresCaseOnMac(t *testing.T) {
	if PathKey("/Users/a/Library/RimWorld/") != PathKey("/users/A/library/rimworld") {
		t.Fatal("paths differing only in case compare unequal")
	}
	if PathKey("/Users/a/RimWorld") == PathKey("/Users/a/RimWorld2") {
		t.Fatal("different folders compare equal")
	}
}
