package app

import (
	"fmt"
	"slices"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/logs"
	"github.com/ToumanLin/RimArcho/internal/store"
)

// rule20Cluster is a log cluster of class with message msg.
func rule20Cluster(class, msg string) *LogCluster {
	return &LogCluster{Cluster: &logs.Cluster{Class: class, Count: 1, First: &logs.Entry{Message: msg}}}
}

// 20 §2 "Report": within a severity rank the listed clusters are the log's first ones (an
// exception still comes before 30 failed patches); the cap is 30.
func TestRule20ListedKeepLogOrderWithinRank(t *testing.T) {
	var cs []*LogCluster
	for i := range 40 {
		cs = append(cs, rule20Cluster(logs.ClassPatchFailed, fmt.Sprintf("patch %d failed", i)))
	}
	exc := rule20Cluster(logs.ClassException, "boom")
	cs = append(cs, exc)
	listed := testRunListed(cs)
	if len(listed) != testRunClusterLimit || !listed[exc] {
		t.Fatalf("%d listed, exception %v", len(listed), listed[exc])
	}
	var got []int
	for i, lc := range cs[:40] {
		if listed[lc] {
			got = append(got, i)
		}
	}
	want := make([]int, 29)
	for i := range want {
		want[i] = i
	}
	if !slices.Equal(got, want) {
		t.Fatalf("listed patches %v, want the first 29", got)
	}
}

// 20 §2 "Report" (06 §3): a listed cluster's mods are its candidates except those only
// mentioned by the message or a lower frame, and listed-only ones.
func TestRule20ClusterModsLeaveOutMentioned(t *testing.T) {
	ix := &Index{ByID: map[string]*store.Mod{
		"s": {ID: "s", Name: "Source"}, "p": {ID: "p", Name: "Patcher"}, "m": {ID: "m", Name: "Mentioned"}, "l": {ID: "l", Name: "Listed"},
	}}
	lc := rule20Cluster(logs.ClassException, "boom")
	lc.Attr = []*Attribution{{Instance: "m", Role: RoleMentioned}, {Instance: "s", Role: RoleSource}, {Instance: "l", Role: RoleListed}, {Instance: "p", Role: RolePatcher}}
	if got := testRunMods(&LoadoutState{Ix: ix}, lc); !slices.Equal(got, []string{"Source", "Patcher"}) {
		t.Fatalf("mods %v", got)
	}
}
