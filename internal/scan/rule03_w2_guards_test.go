package scan

import (
	"testing"

	"github.com/ToumanLin/RimArcho/internal/source"
)

// 03 §4.3, 04 §1.3: among locations of one real folder the primary is a location that is
// not a link, then an existing Instance's location, then source reconciliation order
// (workshop, steamcmd, official, local, extra), then source order, then relative path.
func TestRule03AliasPrimaryOrder(t *testing.T) {
	t.Parallel()
	cand := func(src string, kind source.Kind, order int, rel string, link bool) folderCand {
		return folderCand{loc: Location{SourceID: src, Kind: kind, Label: src, Rel: rel, IsLink: link}, srcOrder: order}
	}
	stats := map[string]*SourceStats{}
	for _, s := range []string{"w", "c", "l", "l2", "x"} {
		stats[s] = &SourceStats{}
	}
	for _, c := range []struct {
		name  string
		known string // the Rel an existing Instance has ("" none)
		g     []folderCand
		want  string
	}{
		{"not a link before a known link", "Link", []folderCand{cand("l", source.Local, 2, "Link", true), cand("x", source.Extra, 4, "Real", false)}, "Real"},
		{"known before source order", "Local", []folderCand{cand("w", source.Workshop, 0, "1", false), cand("l", source.Local, 2, "Local", false)}, "Local"},
		{"reconciliation order", "", []folderCand{cand("x", source.Extra, 0, "X", false), cand("c", source.SteamCMD, 3, "C", false)}, "C"},
		{"source order", "", []folderCand{cand("l2", source.Local, 3, "B", false), cand("l", source.Local, 2, "C", false)}, "C"},
		{"relative path", "", []folderCand{cand("l", source.Local, 2, "b", false), cand("l", source.Local, 2, "a", false)}, "a"},
	} {
		known := func(loc Location) bool { return c.known != "" && loc.Rel == c.known }
		if ob := primaryObservation(c.g, stats, known); ob.Loc.Rel != c.want || len(ob.Aliases) != 1 {
			t.Errorf("%s: primary %s (aliases %d), want %s", c.name, ob.Loc.Rel, len(ob.Aliases), c.want)
		}
	}
}
