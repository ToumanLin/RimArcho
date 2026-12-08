package identity

import (
	"fmt"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/scan"
	"github.com/ToumanLin/RimArcho/internal/source"
)

// rule04Set is a semantic set of n files f0…f(n-1) with distinct hashes, plus extra ones.
func rule04Set(n int, extra ...string) scan.SemanticSet {
	s := scan.SemanticSet{}
	for i := 0; i < n; i++ {
		s[fmt.Sprintf("defs/f%d.xml", i)] = scan.Hash{byte(i + 1)}
	}
	for i, p := range extra {
		s[p] = scan.Hash{0xf0, byte(i)}
	}
	return s
}

// rule04IDs returns a NewID that counts up.
func rule04IDs() func() string {
	n := 0
	return func() string { n++; return fmt.Sprintf("new%02d", n) }
}

func rule04Obs(src string, kind source.Kind, rel, pkg string, sem scan.SemanticSet) *scan.Observation {
	return &scan.Observation{Loc: scan.Location{SourceID: src, Kind: kind, Label: src, Rel: rel}, Decl: scan.Decl{PackageID: pkg}, FP: scan.Fingerprint{Semantic: sem}}
}

// 04 §2.1: when R3 (or R4) has several candidates, the one with the highest similarity wins.
func TestRule04HighestSimilarityWins(t *testing.T) {
	t.Parallel()
	obs := rule04Set(10)
	best, close := rule04Set(10), rule04Set(10, "defs/extra.xml") // 1.0 and 10/11
	known := []*Known{
		{ID: "best", LineageID: "Lb", SourceID: "l", Kind: source.Local, Rel: "Best", Status: Live, Snap: &Snap{Decl: scan.Decl{PackageID: "tester.m"}}},
		{ID: "close", LineageID: "Lc", SourceID: "l", Kind: source.Local, Rel: "Close", Status: Live, Snap: &Snap{Decl: scan.Decl{PackageID: "tester.m"}}},
	}
	sems := map[string]scan.SemanticSet{"best": best, "close": close}
	res := Reconcile(Input{
		Obs:      []*scan.Observation{rule04Obs("l", source.Local, "Moved", "tester.m", obs)},
		Known:    known,
		NewID:    rule04IDs(),
		Semantic: func(k *Known) scan.SemanticSet { return sems[k.ID] },
	})
	if a := res.Assignments[0]; a.Rule != "R3" || a.InstanceID != "best" {
		t.Fatalf("R3 chose %s by %s, want best", a.InstanceID, a.Rule)
	}
	// R4: two unrelated Mods present in this scan, each matching the copy's declaration
	// (one by packageId, one by Workshop ID); the copy joins the closer one's Lineage.
	one, two := rule04Obs("w", source.Workshop, "1", "tester.m", best), rule04Obs("w", source.Workshop, "2", "tester.other", close)
	one.WorkshopID, two.WorkshopID = "1", "2"
	cp := rule04Obs("l", source.Local, "Copy", "tester.m", rule04Set(10))
	cp.WorkshopID = "2"
	res = Reconcile(Input{Obs: []*scan.Observation{one, two, cp}, NewID: rule04IDs()})
	if res.Assignments[0].LineageID == res.Assignments[1].LineageID {
		t.Fatal("setup: the two Workshop Mods share a Lineage")
	}
	if a := res.Assignments[2]; a.Rule != "R4" || a.LineageID != res.Assignments[0].LineageID {
		t.Fatalf("R4 joined %s by %s, want the Lineage of the identical copy %s", a.LineageID, a.Rule, res.Assignments[0].LineageID)
	}
}

// 04 §2.1 R5: a marker's origin_lineage when it exists, else origin_instance's current
// Lineage, else a new Lineage; copied is emitted in every case.
func TestRule04OriginLineageFallbacks(t *testing.T) {
	t.Parallel()
	known := []*Known{{ID: "orig", LineageID: "Lnow", SourceID: "w", Kind: source.Workshop, Rel: "9", Status: Live, Snap: &Snap{}}}
	for _, c := range []struct {
		name   string
		origin scan.Origin
		want   string // "" = a new Lineage
	}{
		{"marker lineage", scan.Origin{InstanceID: "orig", LineageID: "Lold"}, "Lold"},
		{"instance lineage", scan.Origin{InstanceID: "orig", LineageID: "Lgone"}, "Lnow"},
		{"neither", scan.Origin{InstanceID: "gone", LineageID: "Lgone"}, ""},
	} {
		ob := rule04Obs("l", source.Local, "Locked", "tester.m", rule04Set(3))
		ob.Origin = &c.origin
		k := *known[0]
		res := Reconcile(Input{
			Obs:      []*scan.Observation{rule04Obs("w", source.Workshop, "9", "tester.m", rule04Set(3)), ob},
			Known:    []*Known{&k},
			Lineages: map[string]bool{"Lold": true, "Lnow": true},
			NewID:    rule04IDs(),
		})
		a := res.Assignments[1]
		if a.Rule != "R5" || a.LineageBasis != BasisConfirmed && c.want != "" {
			t.Errorf("%s: rule %s basis %q", c.name, a.Rule, a.LineageBasis)
		}
		if c.want != "" && a.LineageID != c.want || c.want == "" && (!a.NewLineage || a.LineageID == "Lnow" || a.LineageID == "Lgone") {
			t.Errorf("%s: lineage %s (new %v), want %q", c.name, a.LineageID, a.NewLineage, c.want)
		}
		copied := 0
		for _, ev := range res.Events {
			if ev.InstanceID == a.InstanceID && ev.Kind == EvCopied {
				copied++
			}
		}
		if copied != 1 {
			t.Errorf("%s: %d copied events, want 1", c.name, copied)
		}
	}
}
