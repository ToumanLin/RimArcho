package feedback

import "testing"

// 16 §2.14 F10, F18, F53: a report splits into at most three problems (MaxSplit); the
// prefilled GitHub link is capped at 2000 characters (MaxURL); at most 5 unsent Mod facts
// go a day (FactsPerDay). The relay and the page rely on these numbers.
func TestRule16214FeedbackLimits(t *testing.T) {
	if MaxSplit != 3 || MaxURL != 2000 || FactsPerDay != 5 {
		t.Fatalf("MaxSplit %d MaxURL %d FactsPerDay %d, want 3, 2000, 5", MaxSplit, MaxURL, FactsPerDay)
	}
}
