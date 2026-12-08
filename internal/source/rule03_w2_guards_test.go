package source

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

// 03 §4.2: rebinding samples up to 20 Mod folders evenly spaced over the name-sorted list;
// a sample matches an old Instance at the same relative path (case-insensitive) with
// similarity >= 0.9; a match rate >= 80% rebinds; an old source with no Instances binds
// directly.
func TestRule03RebindSamplingAndThresholds(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	var names []string
	for i := 0; i < 40; i++ {
		n := fmt.Sprintf("M%02d", i)
		names = append(names, n)
		if err := os.MkdirAll(filepath.Join(root, n, "About"), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(root, n, "About", "About.xml"), []byte("<ModMetaData/>"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	old := map[string]SemanticSet{}
	for _, n := range names {
		old[fmt.Sprintf("m%02d", len(old))] = SemanticSet{n: {1}}
	}
	// Similarity by sample: the first 16 samples score exactly 0.9, the rest just under.
	sim := map[string]float64{}
	var want []string
	for i := 0; i < 20; i++ {
		n := names[i*2]
		want = append(want, n)
		sim[n] = 0.9
		if i >= 16 {
			sim[n] = 0.8999
		}
	}
	fp := func(dir string) (SemanticSet, error) { return SemanticSet{filepath.Base(dir): {}}, nil }
	similarity := func(_, cur SemanticSet) float64 {
		for k := range cur {
			return sim[k]
		}
		return 0
	}
	r := EvaluateRebind(root, old, fp, similarity)
	var got []string
	for _, s := range r.Samples {
		got = append(got, s.Name)
	}
	if !slices.Equal(got, want) {
		t.Fatalf("samples %v, want %v", got, want)
	}
	if r.Matched != 16 || r.Rate != 0.8 || !r.Accept {
		t.Fatalf("matched %d rate %v accept %v, want 16, 0.8, accepted", r.Matched, r.Rate, r.Accept)
	}
	sim[want[15]] = 0.8999
	if r := EvaluateRebind(root, old, fp, similarity); r.Matched != 15 || r.Accept {
		t.Fatalf("15 of 20: matched %d accept %v, want refused", r.Matched, r.Accept)
	}
	if r := EvaluateRebind(root, map[string]SemanticSet{}, fp, similarity); !r.Accept {
		t.Fatal("an empty old source did not bind directly")
	}
}
