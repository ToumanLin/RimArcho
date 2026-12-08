package source

import (
	"runtime"
	"testing"
)

// 17 §3: on Windows same-volume means the same volume name (letters compared without case);
// two drives are never one volume, so a move between them copies, verifies and recycles.
func TestRule17w3rSameVolumeByVolumeName(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "windows" {
		t.Skip("volume names are Windows paths")
	}
	if SameVolume(`C:\Games\Mods`, `D:\Mods`) {
		t.Fatal(`C: and D: read as one volume`)
	}
	if !SameVolume(`C:\Games\Mods`, `c:\Other`) {
		t.Fatal(`C: and c: read as two volumes`)
	}
}
