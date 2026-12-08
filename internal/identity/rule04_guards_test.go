package identity

import "testing"

// 04 §2.1: blank, 0 and nonnumeric Workshop IDs never match (declarations, and R2's
// directory names); a positive number does.
func TestRule04WorkshopIDsThatNeverMatch(t *testing.T) {
	for id, want := range map[string]bool{
		"": false, "0": false, "00": false, "abc": false, "12a": false, " 12": false, "-5": false,
		"Some Mod": false, "1": true, "2009463077": true,
	} {
		if got := ValidWorkshopID(id); got != want {
			t.Errorf("ValidWorkshopID(%q) = %v, want %v", id, got, want)
		}
	}
}
