package machine

import "testing"

// GitHub #96: how far the page files can still grow, from synthetic sizes. System managed:
// 3 × RAM or 4 GB, whichever is larger, at most an eighth of the volume; a set maximum is
// the limit; never into the last 2 GB of free space.
func TestPagefileGrowth(t *testing.T) {
	const gib = int64(1 << 30)
	for _, tc := range []struct {
		name  string
		files []Pagefile
		ram   int64
		want  int64
	}{
		{"system managed, 3 × RAM", []Pagefile{{Current: 4 * gib, VolumeSize: 1000 * gib, VolumeFree: 300 * gib}}, 16 * gib, 44 * gib},
		{"system managed, 4 GB floor", []Pagefile{{Current: gib, VolumeSize: 1000 * gib, VolumeFree: 300 * gib}}, gib, 3 * gib},
		{"system managed, an eighth of the volume", []Pagefile{{Current: 4 * gib, VolumeSize: 200 * gib, VolumeFree: 100 * gib}}, 16 * gib, 21 * gib},
		{"the disk is nearly full", []Pagefile{{Current: 4 * gib, VolumeSize: 1000 * gib, VolumeFree: 3 * gib}}, 16 * gib, gib},
		{"no room at all", []Pagefile{{Current: 4 * gib, VolumeSize: 1000 * gib, VolumeFree: gib}}, 16 * gib, 0},
		{"fixed size", []Pagefile{{Current: 8 * gib, Max: 8 * gib, VolumeSize: 1000 * gib, VolumeFree: 300 * gib}}, 16 * gib, 0},
		{"initial below maximum", []Pagefile{{Current: 2 * gib, Max: 16 * gib, VolumeSize: 1000 * gib, VolumeFree: 300 * gib}}, 16 * gib, 14 * gib},
		{"two drives add up", []Pagefile{{Current: 2 * gib, Max: 4 * gib, VolumeSize: 100 * gib, VolumeFree: 50 * gib}, {Current: 2 * gib, Max: 5 * gib, VolumeSize: 100 * gib, VolumeFree: 50 * gib}}, 16 * gib, 5 * gib},
		{"none", nil, 16 * gib, 0},
	} {
		if got := PagefileGrowth(tc.files, tc.ram); got != tc.want {
			t.Errorf("%s: %d GiB, want %d GiB", tc.name, got/gib, tc.want/gib)
		}
	}
}
