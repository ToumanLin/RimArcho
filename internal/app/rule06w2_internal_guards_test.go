package app

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/ToumanLin/RimArcho/internal/logs"
)

// 06 §3: candidates sort by role (source, list-modifier, patcher, dependency, mentioned,
// listed); within a role the strongest evidence comes first (evidenceRank), and equal
// evidence keeps the order the rules found them.
func TestRule06CandidateOrder(t *testing.T) {
	lc := &LogCluster{Attr: []*Attribution{
		{Instance: "listed", Role: RoleListed, Evidence: []string{"x"}},
		{Instance: "mentioned", Role: RoleMentioned, Evidence: []string{"x"}},
		{Instance: "dep", Role: RoleDependency, Evidence: []string{"x"}},
		{Instance: "patcher", Role: RolePatcher, Evidence: []string{"log harmony: x"}},
		{Instance: "lister", Role: RoleListModifier, Evidence: []string{"x"}},
		{Instance: "src-other1", Role: RoleSource, Evidence: []string{"something else"}},
		{Instance: "src-frame", Role: RoleSource, Evidence: []string{"log frame 2 X.Y"}},
		{Instance: "src-top", Role: RoleSource, Evidence: []string{"log frame 1 X.Y (topmost mod code in the stack)"}},
		{Instance: "src-prefix", Role: RoleSource, Evidence: []string{"log message prefix [A]"}},
		{Instance: "src-file", Role: RoleSource, Evidence: []string{"patch a.xml:1 x"}},
		{Instance: "src-null", Role: RoleSource, Evidence: []string{"X passes null for the argument y"}},
		{Instance: "src-other2", Role: RoleSource, Evidence: []string{"another"}},
	}}
	lc.order()
	want := []string{"src-null", "src-file", "src-prefix", "src-top", "src-frame", "src-other1", "src-other2",
		"lister", "patcher", "dep", "mentioned", "listed"}
	for i, at := range lc.Attr {
		if at.Instance != want[i] {
			var got []string
			for _, a := range lc.Attr {
				got = append(got, a.Instance)
			}
			t.Fatalf("order %v, want %v", got, want)
		}
	}
}

// 06 §7: the attribution cache key includes the paired companion's path, size and mtime.
func TestRule06CompanionInCacheKey(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "RimArcho-Monitor.jsonl")
	at := time.Unix(1_800_000_000, 0)
	write := func(s string) string {
		if err := os.WriteFile(p, []byte(s), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.Chtimes(p, at, at); err != nil {
			t.Fatal(err)
		}
		return companionKey(p)
	}
	k1 := write("ab")
	if k := write("cd"); k != k1 {
		t.Errorf("same path, size and mtime: key %q, want %q", k, k1)
	}
	if k := write("abc"); k == k1 {
		t.Error("a new size keeps the key")
	}
	at = at.Add(time.Second)
	if k := write("ab"); k == k1 {
		t.Error("a new mtime keeps the key")
	}
	if companionKey(filepath.Join(dir, "other.jsonl")) == k1 || companionKey("") == k1 {
		t.Error("another path keeps the key")
	}
}

func rule06w2Live() *LiveLog {
	lv := &LiveLog{now: time.Now}
	lv.reset()
	return lv
}

func rule06w2Feed(lv *LiveLog, lines ...string) {
	for _, l := range lines {
		lv.p.Line(l)
	}
	lv.p.Close()
	lv.take(true)
}

// 06 §6: live tracking keeps clusters, not the raw log: 3 samples per cluster with every
// occurrence counted; above 2000 clusters the oldest informational ones go first; the
// classification memo clears when it reaches 10000 entries.
func TestRule06LiveLogCaps(t *testing.T) {
	lv := rule06w2Live()
	var lines []string
	for range 5 {
		lines = append(lines, "Exception in repeated: System.Exception: x", "  at Foo.Bar.Baz () [0x0] in <0>:0", "")
	}
	rule06w2Feed(lv, lines...)
	if cs := lv.Clusters(); len(cs) != 1 || cs[0].Count != 5 || len(cs[0].samples) != 3 {
		t.Fatalf("clusters %d, want one with count 5 and 3 samples", len(cs))
	}

	lv = rule06w2Live()
	lines = nil
	for i := range 2000 {
		lines = append(lines, "Exception in thing: System.Exception: x", fmt.Sprintf("  at Foo.Type%d.Run () [0x0] in <0>:0", i), "")
	}
	rule06w2Feed(lv, lines...)
	if n := len(lv.Clusters()); n != 2000 {
		t.Fatalf("%d clusters before the cap, want 2000", n)
	}
	first, info := lv.order[0], lv.order[10]
	info.Class = logs.ClassNoise
	rule06w2Feed(lv, "Exception in thing: System.Exception: x", "  at Foo.Other.Run () [0x0] in <0>:0", "")
	if n := len(lv.Clusters()); n != 2000 {
		t.Errorf("%d clusters after one more, want the 2000 cap", n)
	}
	if lv.by[info.Key] != nil || lv.order[0] != first {
		t.Error("the cap dropped another cluster than the oldest informational one")
	}

	lv = rule06w2Live()
	for i := range 10000 {
		lv.memo[fmt.Sprint(i)] = liveKey{}
	}
	lv.classify(&logs.Entry{Message: "Exception: new"})
	if n := len(lv.memo); n != 1 {
		t.Errorf("memo holds %d entries after reaching 10000, want cleared (1)", n)
	}
}
