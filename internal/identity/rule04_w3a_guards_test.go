package identity

import (
	"fmt"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/scan"
	"github.com/ToumanLin/RimArcho/internal/source"
)

// rule04w3aSet is a semantic set of n Defs files whose hashes start at seed.
func rule04w3aSet(seed byte, n int) scan.SemanticSet {
	s := scan.SemanticSet{}
	for i := 0; i < n; i++ {
		s[fmt.Sprintf("defs/w3a%d.xml", i)] = scan.Hash{seed, byte(i + 1)}
	}
	return s
}

func rule04w3aIDs() func() string {
	n := 0
	return func() string { n++; return fmt.Sprintf("w3a%02d", n) }
}

func rule04w3aObs(src string, kind source.Kind, rel, pkg string, sem scan.SemanticSet) *scan.Observation {
	return &scan.Observation{Loc: scan.Location{SourceID: src, Kind: kind, Label: src, Rel: rel}, Decl: scan.Decl{PackageID: pkg}, FP: scan.Fingerprint{Semantic: sem}}
}

func rule04w3aKnown(id, lineage, src string, kind source.Kind, rel, status, pkg string) *Known {
	return &Known{ID: id, LineageID: lineage, SourceID: src, Kind: kind, Label: src, Rel: rel, Status: status, Snap: &Snap{ID: 1, Decl: scan.Decl{PackageID: pkg}}}
}

func rule04w3aEvents(res *Result, id string) map[string]int {
	m := map[string]int{}
	for _, ev := range res.Events {
		if ev.InstanceID == id {
			m[ev.Kind]++
		}
	}
	return m
}

// 04 §2.1 R2: a Workshop-type observation whose directory ID names an unseen Workshop-type
// Instance of another source is that Instance, moved, whatever its content: tombstones
// count, and a live Instance is preferred over a tombstone.
func TestRule04W3aWorkshopDirectoryID(t *testing.T) {
	t.Parallel()
	sems := map[string]scan.SemanticSet{"live": rule04w3aSet(1, 5), "dead": rule04w3aSet(2, 5)}
	semantic := func(k *Known) scan.SemanticSet { return sems[k.ID] }
	// Content and packageId differ entirely, so only the directory ID can match.
	ob := rule04w3aObs("cmd", source.SteamCMD, "2009463077", "tester.changed", rule04w3aSet(9, 5))
	res := Reconcile(Input{
		Obs: []*scan.Observation{ob},
		Known: []*Known{
			rule04w3aKnown("dead", "Ld", "w", source.Workshop, "2009463077", Tombstone, "tester.old"),
			rule04w3aKnown("live", "Ll", "w2", source.Workshop, "2009463077", Live, "tester.old"),
		},
		NewID: rule04w3aIDs(), Semantic: semantic,
	})
	if a := res.Assignments[0]; a.Rule != "R2" || a.InstanceID != "live" {
		t.Fatalf("got %s by %s, want the live Instance by R2", a.InstanceID, a.Rule)
	}
	if ev := rule04w3aEvents(res, "live"); ev[EvMoved] != 1 {
		t.Fatalf("events %v, want moved", ev)
	}
	res = Reconcile(Input{
		Obs:   []*scan.Observation{rule04w3aObs("cmd", source.SteamCMD, "2009463077", "tester.changed", rule04w3aSet(9, 5))},
		Known: []*Known{rule04w3aKnown("dead", "Ld", "w", source.Workshop, "2009463077", Tombstone, "tester.old")},
		NewID: rule04w3aIDs(), Semantic: semantic,
	})
	if a := res.Assignments[0]; a.Rule != "R2" || a.InstanceID != "dead" {
		t.Fatalf("tombstone: got %s by %s, want dead by R2", a.InstanceID, a.Rule)
	}
	if ev := rule04w3aEvents(res, "dead"); ev[EvMoved] != 1 || ev[EvReappeared] != 1 {
		t.Fatalf("tombstone: events %v, want moved and reappeared", ev)
	}
}

// rule04w3aMix is the first shared files of rule04w3aSet(1, 10) plus extra files of its own.
func rule04w3aMix(shared, extra int) scan.SemanticSet {
	base, s := rule04w3aSet(1, 10), scan.SemanticSet{}
	for i := 0; i < shared; i++ {
		p := fmt.Sprintf("defs/w3a%d.xml", i)
		s[p] = base[p]
	}
	for i := 0; i < extra; i++ {
		s[fmt.Sprintf("defs/w3aextra%d.xml", i)] = scan.Hash{0xee, byte(i + 1)}
	}
	return s
}

// 04 §2.1 R6: when one vanished candidate would answer for several new observations, the
// fan-out is ambiguous: every one of them is R7 and no question is raised.
func TestRule04W3aQuestionFanOutIsR7(t *testing.T) {
	t.Parallel()
	gone := rule04w3aKnown("gone", "Lg", "l", source.Local, "Gone", Live, "tester.gone")
	res := Reconcile(Input{
		Obs: []*scan.Observation{
			rule04w3aObs("l", source.Local, "One", "tester.one", rule04w3aSet(1, 5)),
			rule04w3aObs("l", source.Local, "Two", "tester.two", rule04w3aSet(1, 5)),
		},
		Known:    []*Known{gone},
		NewID:    rule04w3aIDs(),
		Semantic: func(*Known) scan.SemanticSet { return rule04w3aSet(1, 5) },
	})
	if len(res.Questions) != 0 {
		t.Fatalf("%d questions, want none", len(res.Questions))
	}
	for _, a := range res.Assignments {
		if a.Rule != "R7" {
			t.Errorf("%s: %s, want R7", a.Obs.Loc.Rel, a.Rule)
		}
	}
	// Control: one observation alone does raise the question.
	res = Reconcile(Input{
		Obs:      []*scan.Observation{rule04w3aObs("l", source.Local, "One", "tester.one", rule04w3aSet(1, 5))},
		Known:    []*Known{rule04w3aKnown("gone", "Lg", "l", source.Local, "Gone", Live, "tester.gone")},
		NewID:    rule04w3aIDs(),
		Semantic: func(*Known) scan.SemanticSet { return rule04w3aSet(1, 5) },
	})
	if len(res.Questions) != 1 || res.Assignments[0].Rule != "R6" {
		t.Fatalf("control: %d questions, rule %s; want one, R6", len(res.Questions), res.Assignments[0].Rule)
	}
}

// 04 §2.2: R3's rename candidates are only Instances live before the scan; a tombstone with
// identical content and the same declaration is an R6 question candidate, never moved.
func TestRule04W3aTombstoneIsNotRenamed(t *testing.T) {
	t.Parallel()
	res := Reconcile(Input{
		Obs:      []*scan.Observation{rule04w3aObs("l", source.Local, "Back Elsewhere", "tester.m", rule04w3aSet(1, 5))},
		Known:    []*Known{rule04w3aKnown("dead", "Ld", "l", source.Local, "Gone", Tombstone, "tester.m")},
		NewID:    rule04w3aIDs(),
		Semantic: func(*Known) scan.SemanticSet { return rule04w3aSet(1, 5) },
	})
	if a := res.Assignments[0]; a.Rule != "R6" || a.InstanceID == "dead" {
		t.Fatalf("got %s by %s, want a new Instance by R6", a.InstanceID, a.Rule)
	}
	if len(res.Questions) != 1 || res.Questions[0].Candidate.ID != "dead" {
		t.Fatalf("questions %v, want one about the tombstone", res.Questions)
	}
}

// 04 §2.3: a new snapshot is written when the git HEAD or the origin marker changes, even
// with the same content hash, and that is not an update; with all of them unchanged no
// snapshot is written.
func TestRule04W3aSnapshotOnHeadOrOrigin(t *testing.T) {
	t.Parallel()
	h := scan.Hash{7}
	for _, c := range []struct {
		name   string
		head   string
		origin *scan.Origin
		want   bool
	}{
		{"unchanged", "aaa", nil, false},
		{"git HEAD", "bbb", nil, true},
		{"origin marker", "aaa", &scan.Origin{InstanceID: "o", LineageID: "L"}, true},
	} {
		k := rule04w3aKnown("m", "L", "l", source.Local, "Mod", Live, "tester.m")
		k.Snap.Hash, k.Snap.GitHead = h, "aaa"
		ob := rule04w3aObs("l", source.Local, "Mod", "tester.m", rule04w3aSet(1, 3))
		ob.FP.SnapshotHash, ob.GitHead, ob.Origin = h, c.head, c.origin
		res := Reconcile(Input{Obs: []*scan.Observation{ob}, Known: []*Known{k}, NewID: rule04w3aIDs(),
			Lineages: map[string]bool{"L": true}})
		a := res.Assignments[0]
		if a.InstanceID != "m" || a.NeedSnapshot != c.want {
			t.Errorf("%s: %s by %s, new snapshot %v, want m by R1, %v", c.name, a.InstanceID, a.Rule, a.NeedSnapshot, c.want)
		}
		if ev := rule04w3aEvents(res, "m"); len(ev) != 0 {
			t.Errorf("%s: events %v, want none", c.name, ev)
		}
	}
}

// 04 §3: every new Instance that joins no Lineage founds its own, with an empty basis.
func TestRule04W3aNewInstanceFoundsLineage(t *testing.T) {
	t.Parallel()
	res := Reconcile(Input{
		Obs: []*scan.Observation{
			rule04w3aObs("l", source.Local, "A", "tester.a", rule04w3aSet(1, 5)),
			rule04w3aObs("l", source.Local, "B", "tester.b", rule04w3aSet(2, 5)),
		},
		NewID: rule04w3aIDs(),
	})
	seen := map[string]bool{}
	for _, a := range res.Assignments {
		if a.Rule != "R7" || !a.NewLineage || a.LineageBasis != BasisRoot || a.LineageID == a.InstanceID || seen[a.LineageID] {
			t.Errorf("%s: %s new lineage %v %s basis %q, want R7 founding its own Lineage, basis empty", a.Obs.Loc.Rel, a.Rule, a.NewLineage, a.LineageID, a.LineageBasis)
		}
		seen[a.LineageID] = true
	}
}

// 04 §2.1 R4: an observation with similarity >= 0.6 to an Instance seen in this scan and a
// matching declaration is a new Instance in that Instance's Lineage, inferred, copied;
// below 0.6, or with another declaration, it is not.
func TestRule04W3aCopyThreshold(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name   string
		sem    scan.SemanticSet
		pkg    string
		isCopy bool
	}{
		{"similarity 0.67", rule04w3aMix(8, 2), "tester.m", true},
		{"similarity 0.54", rule04w3aMix(7, 3), "tester.m", false},
		{"other declaration", rule04w3aMix(10, 0), "tester.other", false},
	} {
		orig := rule04w3aObs("w", source.Workshop, "1", "tester.m", rule04w3aSet(1, 10))
		cp := rule04w3aObs("l", source.Local, "Copy", c.pkg, c.sem)
		res := Reconcile(Input{Obs: []*scan.Observation{orig, cp}, NewID: rule04w3aIDs()})
		a, o := res.Assignments[1], res.Assignments[0]
		if !c.isCopy {
			if a.Rule == "R4" || a.LineageID == o.LineageID {
				t.Errorf("%s: joined the original's Lineage by %s", c.name, a.Rule)
			}
			continue
		}
		if a.Rule != "R4" || a.LineageID != o.LineageID || a.NewLineage || a.LineageBasis != BasisInferred || a.InstanceID == o.InstanceID {
			t.Errorf("%s: %s lineage %s basis %q, want R4 in %s inferred", c.name, a.Rule, a.LineageID, a.LineageBasis, o.LineageID)
		}
		if ev := rule04w3aEvents(res, a.InstanceID); ev[EvCopied] != 1 {
			t.Errorf("%s: events %v, want copied", c.name, ev)
		}
	}
}
