package app

import (
	"crypto/sha1"
	"fmt"
	"regexp"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/finding"
)

// 05 §4.2: a finding reference is p:<6 hex digits>, the first 3 bytes of
// sha1(code|key|subject Lineage): the same for the same finding in any run, another for
// another Lineage, code or key.
func TestRule05ProblemRefFromCodeKeyLineage(t *testing.T) {
	t.Parallel()
	f := &finding.Finding{Code: "dep.missing", Key: "a.b>c.d", Claim: "claims do not count"}
	got := ProblemRef(f, "L7")
	h := sha1.Sum([]byte("dep.missing|a.b>c.d|L7"))
	if want := fmt.Sprintf("p:%x", h[:3]); got != want {
		t.Errorf("ProblemRef = %s, want %s", got, want)
	}
	if !regexp.MustCompile(`^p:[0-9a-f]{6}$`).MatchString(got) {
		t.Errorf("ProblemRef %q is not p:<6 hex>", got)
	}
	g := *f
	g.Claim, g.Severity = "other words", finding.Error
	if ProblemRef(&g, "L7") != got {
		t.Error("claim or severity changed the reference")
	}
	for _, other := range []string{ProblemRef(f, "L8"), ProblemRef(&finding.Finding{Code: "dep.inactive", Key: f.Key}, "L7"), ProblemRef(&finding.Finding{Code: f.Code, Key: "x"}, "L7")} {
		if other == got {
			t.Errorf("another lineage, code or key gives the same reference %s", got)
		}
	}
}

// 05 §4.2: log finding keys reduce absolute paths to their final three segments, lower
// case, so references and ignores survive a move of the Mod library.
func TestRule05LogKeysSurviveLibraryMove(t *testing.T) {
	t.Parallel()
	a := findingKey(`exception|Could not load C:\Games\Steam\steamapps\workshop\content\294100\123\Assemblies\Mod.dll|x`)
	b := findingKey(`exception|Could not load D:\Other\Library\294100\123\ASSEMBLIES\Mod.dll|x`)
	if a != b {
		t.Errorf("keys differ after a library move:\n%s\n%s", a, b)
	}
	if want := "exception|Could not load 123/assemblies/mod.dll|x"; a != want {
		t.Errorf("key %q, want %q", a, want)
	}
}
