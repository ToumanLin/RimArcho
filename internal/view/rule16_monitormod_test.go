package view

import (
	"slices"
	"testing"
	"time"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/logs"
)

// TestRule16MonitorEntryNamesTheAttributedMod: 16 §2.10 "Companion area": an Archo Monitor
// entry that matches a Player.log error names the Mod that error is attributed to, as the
// Player.log tab and Can it run do; Archo Monitor's own related Mods are those of the files,
// so a patch's error in a Core def named Core (1.1.11 VM round V1, Bug 10). Its files stay
// the Monitor's; an entry with no attributed match keeps the Monitor's Mods.
func TestRule16MonitorEntryNamesTheAttributedMod(t *testing.T) {
	a := &app.App{Loc: time.UTC}
	c := logs.NewCompanion("x/ArchoMonitor.log")
	c.Feed([]byte(`{"timestamp":"2026-12-10 04:26:01.000","level":"ERROR","message":"XML error: <vmtestMarker> doesn't correspond to any field in type ThingDef. Context: <ThingDef ParentName=\"ResourceBase\"><defName>Steel</defName>","source":"archo-monitor","schema":1,"id":"0000abcd","count":1,"total":1,"context":{"inferredType":"XMLSyntaxError","relatedModIds":["ludeon.rimworld"],"relatedFiles":["C:/Game/Data/Core/Defs/ThingDefs_Items/Items_Resource_Stuff.xml"]}}
{"timestamp":"2026-12-10 04:26:02.000","level":"ERROR","message":"Config error in Thing_X: no label","source":"archo-monitor","schema":1,"id":"0000abce","count":1,"total":1,"context":{"inferredType":"DefConfigError","relatedModIds":["vmtest.err"]}}
`), true)
	if len(c.Entries) != 2 {
		t.Fatalf("%d entries", len(c.Entries))
	}
	links := map[string]LogLink{
		c.Entries[0].Match: {Cluster: "E1", Mod: "VM Slow Patch"},
		c.Entries[1].Match: {Cluster: "E2"},
	}
	m := MonitorOf(a, nil, c, links, false)
	if len(m.Entries) != 2 {
		t.Fatalf("%d rows", len(m.Entries))
	}
	if e := m.Entries[0]; !slices.Equal(e.Mods, []string{"VM Slow Patch"}) || e.Cluster != "E1" || len(e.Files) != 1 {
		t.Errorf("patch error: mods %q, cluster %q, files %q; want VM Slow Patch, E1, the Core file", e.Mods, e.Cluster, e.Files)
	}
	if e := m.Entries[1]; !slices.Equal(e.Mods, []string{"vmtest.err"}) || e.Cluster != "E2" {
		t.Errorf("unattributed match: mods %q, cluster %q; want the Monitor's vmtest.err", e.Mods, e.Cluster)
	}
}

// TestRule16MonitorOnlyMeansPlayerLogLacksIt: 16 §2.10: "only in ArchoMonitor.log: the game
// had stopped writing Player.log" is said of an entry Player.log lacks (its cluster comes
// from the Monitor alone), never of a line Player.log has without counting it an error, such
// as "Mod X did not load any content" (pre-release run of 2026-12-23).
func TestRule16MonitorOnlyMeansPlayerLogLacksIt(t *testing.T) {
	c := logs.NewCompanion("x/ArchoMonitor.log")
	c.Feed([]byte(`{"timestamp":"2026-12-23 17:51:48.000","level":"ERROR","message":"Mod A did not load any content.","source":"archo-monitor","schema":1,"id":"0000abcd","count":1,"total":1,"context":{}}
{"timestamp":"2026-12-23 17:55:00.000","level":"ERROR","message":"Exception ticking Thing_1","source":"archo-monitor","schema":1,"id":"0000abce","count":1,"total":1,"context":{}}
`), true)
	if len(c.Entries) != 2 {
		t.Fatalf("%d entries", len(c.Entries))
	}
	links := logLinks(nil, []*app.LogCluster{{Cluster: &logs.Cluster{ID: "E1", First: &logs.Entry{Message: "Exception ticking Thing_1"}}, OnlyCompanion: true}})
	m := MonitorOf(&app.App{Loc: time.UTC}, nil, c, links, false)
	if e := m.Entries[0]; e.Only || e.Cluster != "" {
		t.Errorf("a line Player.log has: only %v, cluster %q", e.Only, e.Cluster)
	}
	if e := m.Entries[1]; !e.Only || e.Cluster != "E1" {
		t.Errorf("an entry Player.log lacks: only %v, cluster %q", e.Only, e.Cluster)
	}
}
