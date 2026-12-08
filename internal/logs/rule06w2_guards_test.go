package logs

import (
	"fmt"
	"strings"
	"testing"
)

// 06 §1: a gap between the kept head and tail windows ends the current entry and clears the
// phase; exact repeats keep 5 samples per phase but every occurrence is counted.
func TestRule06GapAndRepeats(t *testing.T) {
	head := "Exception in head\nSystem.NullReferenceException: x\n  at Ns.A.M () [0x00000] in <x>:0 \n"
	tail := "  at Ns.B.N () [0x00000] in <x>:0 \nException in tail\n"
	f, err := ParseSections(strings.NewReader(head), strings.NewReader(tail), 100)
	if err != nil {
		t.Fatal(err)
	}
	if len(f.Entries) < 2 {
		t.Fatalf("%d entries, want the head entry closed at the gap and a tail entry", len(f.Entries))
	}
	for _, fr := range f.Entries[0].Frames {
		if fr.Type == "Ns.B" {
			t.Errorf("a frame after the gap joined the head entry")
		}
	}
	last := f.Entries[len(f.Entries)-1]
	if last.Phase != UnknownPhase {
		t.Errorf("phase after the gap %v, want unknown", last.Phase)
	}

	var b strings.Builder
	for range 8 {
		b.WriteString("Exception in repeated thing\n\n")
	}
	f, err = ParseSections(strings.NewReader(b.String()), nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(f.Entries) != 5 {
		t.Errorf("%d samples kept, want 5", len(f.Entries))
	}
	cs := Clusters(f)
	if len(cs) != 1 || cs[0].Count != 8 {
		t.Fatalf("clusters %+v, want one counting all 8 occurrences", cs)
	}
}

// 06 §1: `[Ref X] Duplicate stacktrace` takes the stack of the original entry with the same
// Ref.
func TestRule06DuplicateStacktraceRef(t *testing.T) {
	f := rule06Parse(t, "Exception ticking A: System.Exception: x\n[Ref 1A2B]\n  at Ns.T.M () [0x00000] in <x>:0\n\n"+
		"Exception ticking B: System.Exception: x\n[Ref 1A2B] Duplicate stacktrace, see ref for original\n\n")
	if len(f.Entries) != 2 || !f.Entries[1].Dup {
		t.Fatalf("%d entries, want the original and a duplicate", len(f.Entries))
	}
	if fr := f.Entries[1].Frames; len(fr) != 1 || fr[0].Type != "Ns.T" {
		t.Errorf("duplicate frames %+v, want the original's", fr)
	}
}

// 06 §1: clusters normalise only the first 300 characters of a message: messages that
// differ only after them are one cluster.
func TestRule06ClusterKeyFirst300(t *testing.T) {
	head := "Exception in thing: " + strings.Repeat("a", 300)
	k1, _, _ := ClusterKey(&Entry{Message: head + " first tail"})
	k2, _, _ := ClusterKey(&Entry{Message: head + " other tail"})
	if k1 != k2 {
		t.Errorf("keys differ after 300 characters:\n%q\n%q", k1, k2)
	}
}

// 06 §1: an entry's location frame is its first exception frame, else its first caller frame.
func TestRule06TopFrame(t *testing.T) {
	e := &Entry{Frames: []Frame{{Type: "Log", Caller: true}, {Type: "Caller2", Caller: true}, {Type: "Exc"}, {Type: "Exc2"}}}
	if top := e.Top(); top == nil || top.Type != "Exc" {
		t.Errorf("Top = %+v, want the first exception frame", top)
	}
	e = &Entry{Frames: []Frame{{Type: "First", Caller: true}, {Type: "Second", Caller: true}}}
	if top := e.Top(); top == nil || top.Type != "First" {
		t.Errorf("Top = %+v, want the first caller frame", top)
	}
	if (&Entry{}).Top() != nil {
		t.Error("Top of an entry without frames is not nil")
	}
}

// 06 §7: invalid companion lines are skipped and counted; each companion entry table is
// capped at 20000 entries, after which only existing entries update.
func TestRule06CompanionBadLinesAndCap(t *testing.T) {
	c := NewCompanion("x.jsonl")
	var b strings.Builder
	b.WriteString("not json\n{\"level\":\"ERROR\"}\n")
	word := func(i int) string {
		return string([]byte{byte('a' + i%26), byte('a' + i/26%26), byte('a' + i/676%26), byte('a' + i/17576%26)})
	}
	for i := range 20001 {
		fmt.Fprintf(&b, "{\"level\":\"ERROR\",\"message\":\"Failure %s\"}\n", word(i))
	}
	fmt.Fprintf(&b, "{\"level\":\"ERROR\",\"message\":\"Failure %s\"}\n", word(0))
	c.Feed([]byte(b.String()), true)
	if c.BadLines != 2 {
		t.Errorf("bad lines %d, want 2", c.BadLines)
	}
	if len(c.Entries) != 20000 {
		t.Errorf("%d entries, want the 20000 cap", len(c.Entries))
	}
	if len(c.Entries) > 0 && c.Entries[0].Count != 2 {
		t.Errorf("first entry count %d after the cap, want 2 (existing entries still update)", c.Entries[0].Count)
	}
}
