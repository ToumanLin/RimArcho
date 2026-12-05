package main

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/corpus"
)

func TestWeekStart(t *testing.T) {
	for _, w := range []string{"2026-W01", "2026-W47", "2025-W53", "2026-W53", "2027-W01", "2020-W53"} {
		s, err := weekStart(w)
		if w == "2025-W53" {
			if err == nil {
				t.Fatalf("2025 has no week 53, got %v", s)
			}
			continue
		}
		if err != nil || corpus.Week(s) != w || s.Weekday() != 1 {
			t.Fatalf("%s: %v %v", w, s, err)
		}
	}
}

// The bundle carries only checked shapes of the shared Mod facts (16 §2.14 "Shared Mod facts").
func TestBundleFacts(t *testing.T) {
	p := filepath.Join(t.TempDir(), "facts.json")
	in := `{"pkg": {"200": "author.addon", "C:/Users/me": "x", "300": "Not A Pkg"}, "packs": [["500", "100", "chinesesimplified"], ["500", "500", "japanese"], ["1", "2", "Bad Lang"]], "added": {"pkg": 1, "packs": 1}}`
	if err := os.WriteFile(p, []byte(in), 0o644); err != nil {
		t.Fatal(err)
	}
	got, err := bundleFacts(p)
	if err != nil || string(got) != `{"pkg":{"200":"author.addon"},"packs":[["500","100","chinesesimplified"]]}` {
		t.Fatal(string(got), err)
	}
}
