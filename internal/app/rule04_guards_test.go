package app_test

import (
	"path/filepath"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/identity"
	"github.com/ToumanLin/RimArcho/internal/testkit"
)

// 04 §2.3 "Field events": when the snapshot hash changes, each declaration difference is
// its own event: renamed ("old" → "new"), version-support-changed (space-separated),
// dependencies-changed (+pkg:x -pkg:y) and load-rules-changed, beside updated.
func TestRule04FieldEvents(t *testing.T) {
	t.Parallel()
	e := setup(t, false)
	m := testkit.Sample("tester.fields", "Fields")
	m.Deps = []string{"tester.olddep"}
	dir := e.AddWorkshop("4401", m)
	scanNow(t, e)
	m.Name = "Fields Renamed"
	m.Supported = []string{"1.6", "1.7"}
	m.Deps = []string{"tester.newdep"}
	m.LoadAfter = []string{"tester.other"}
	e.WriteFile(filepath.Join(dir, "About", "About.xml"), m.AboutXML())
	sid := scanNow(t, e)
	evs := eventsOf(t, e, sid)
	wantKinds(t, evs, map[string]int{identity.EvUpdated: 1, identity.EvRenamed: 1, identity.EvVersionSupport: 1, identity.EvDependencies: 1, identity.EvLoadRules: 1})
	want := map[string]string{
		identity.EvRenamed:        `"Fields" → "Fields Renamed"`,
		identity.EvVersionSupport: "1.6 → 1.6 1.7",
		identity.EvDependencies:   "+pkg:tester.newdep -pkg:tester.olddep",
	}
	for _, ev := range evs {
		if w, ok := want[ev.Kind]; ok && ev.Detail != w {
			t.Errorf("%s detail %q, want %q", ev.Kind, ev.Detail, w)
		}
	}
	// A touch that changes no file content emits nothing, field events included.
	sid = scanNow(t, e)
	wantKinds(t, eventsOf(t, e, sid), map[string]int{})
}
