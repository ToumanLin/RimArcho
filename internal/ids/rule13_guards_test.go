package ids

import "testing"

// 13 §2: an Instance reference `#<id>` is the shortest prefix unique among the IDs given,
// never shorter than 4 characters, even when one character would already be unique.
func TestRule13InstancePrefixAtLeastFour(t *testing.T) {
	s := NewShortener([]string{"aaaaaaaaaaaaaaaaaaaaaaaaaa", "baaaaaaaaaaaaaaaaaaaaaaaaa", "aaaaabaaaaaaaaaaaaaaaaaaaa"})
	for id, want := range map[string]string{
		"baaaaaaaaaaaaaaaaaaaaaaaaa": "baaa",   // unique from its first letter: still 4
		"aaaaaaaaaaaaaaaaaaaaaaaaaa": "aaaaaa", // shares 5 characters with its neighbour
		"aaaaabaaaaaaaaaaaaaaaaaaaa": "aaaaab",
	} {
		if got := s.Short(id); got != want {
			t.Errorf("Short(%s) = %q, want %q", id, got, want)
		}
	}
	if Valid("baa") {
		t.Error("a 3-character prefix is accepted as a reference")
	}
}
