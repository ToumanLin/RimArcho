package app

import "testing"

// 13 §5: a log finding's key keeps only the last three segments of each absolute path in
// it (lower case), so its reference survives another install location or log.
func TestRule13FindingKeyKeepsLastThreeSegments(t *testing.T) {
	for in, want := range map[string]string{
		`Could not load D:\Games\Steam\Mods\X\Defs\Things\A.xml`:       `Could not load defs/things/a.xml`,
		`Could not load E:\SteamLibrary\other\place\Defs\Things\A.xml`: `Could not load defs/things/a.xml`,
		`err in /home/p/mods/X/Defs/B.xml here`:                        `err in x/defs/b.xml here`,
		`err in /mnt/data/content/294100/X/Defs/B.xml here`:            `err in x/defs/b.xml here`,
	} {
		if got := findingKey(in); got != want {
			t.Errorf("findingKey(%q) = %q, want %q", in, got, want)
		}
	}
}
