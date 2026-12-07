package logs

import (
	"strings"
	"testing"
)

// 06 §1: a `Subnode:` line continues the entry and so does the line after it, even at
// column 0 (the XML node the game prints there).
func TestRule06W3ASubnodeTakesNextLine(t *testing.T) {
	f, err := Parse(strings.NewReader("XML error: bad node\nSubnode: li\n<li>Thing</li>\nNext message\n"))
	if err != nil {
		t.Fatal(err)
	}
	if len(f.Entries) != 2 || f.Entries[1].Message != "Next message" {
		var got []string
		for _, e := range f.Entries {
			got = append(got, e.Message)
		}
		t.Fatalf("entries %q, want the XML error (with Subnode: and its node) and Next message", got)
	}
}

// 06 §1: game boundary lines (new game, loading a save) are recorded as GameMarks and set
// no phase: the entries after them stay unphased.
func TestRule06W3AGameMarksSetNoPhase(t *testing.T) {
	log := "RimWorld 1.6.4871 rev590\n" +
		"Loading game from file Colony 1 with mods:\n  - ludeon.rimworld\n\n" +
		"Exception: after load\n\n" +
		"Initializing new game with mods:\n  - ludeon.rimworld\n\n" +
		"Exception: in new game\n"
	f, err := Parse(strings.NewReader(log))
	if err != nil {
		t.Fatal(err)
	}
	if len(f.GameMarks) != 2 {
		t.Fatalf("marks %+v, want the save load and the new game", f.GameMarks)
	}
	for _, e := range f.Entries {
		if e.Phase != nil {
			t.Errorf("entry %q has phase %q; game marks set none", e.Message, e.Phase.Name)
		}
	}
	for _, c := range Clusters(f) {
		if c.Phase != nil || len(c.Phases) != 0 {
			t.Errorf("cluster %s phased: %v %v", c.ID, c.Phase, c.Phases)
		}
	}
}

// 06 §1: templates merge messages that differ only by a name, but cluster keys keep the
// names (attribution needs them).
func TestRule06W3AKeysKeepNamesTemplatesDoNot(t *testing.T) {
	a := &Entry{Message: "Could not load Texture2D at 'UI/Alpha' in any active mod or in base resources."}
	b := &Entry{Message: "Could not load Texture2D at 'UI/Beta' in any active mod or in base resources."}
	ka, ta, _ := ClusterKey(a)
	kb, tb, _ := ClusterKey(b)
	if ta != tb {
		t.Errorf("templates differ: %q vs %q", ta, tb)
	}
	if ka == kb || !strings.Contains(ka, "UI/Alpha") {
		t.Errorf("keys lost the name: %q vs %q", ka, kb)
	}
}

// 06 §1: an otherwise informational Unity entry counts when it contains one of the problem
// words (error, exception, failed, could not, couldn't, invalid, missing, not found).
func TestRule06W3AProblemWordsCount(t *testing.T) {
	for _, w := range []string{"error", "exception", "failed", "could not", "couldn't", "invalid", "missing", "not found"} {
		e := &Entry{Message: "Zq status: value " + w + " here"}
		if c := Classify(e); !Informational(c) {
			t.Fatalf("%q classified %s; the test needs an informational class", e.Message, c)
		}
		if !Interesting(e) {
			t.Errorf("an informational entry with %q is not counted", w)
		}
	}
	if Interesting(&Entry{Message: "Zq status: all good"}) {
		t.Errorf("an informational entry without a problem word is counted")
	}
}
