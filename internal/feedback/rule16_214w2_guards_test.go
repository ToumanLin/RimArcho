package feedback

import (
	"net/url"
	"testing"
)

// 16 §2.14 "Mod facts": the client sends facts only to the RimArcho relay (its /facts beside
// /report and /ping), never to RimSort/steamDB or translationDB directly.
func TestRule16214FactsGoOnlyToTheRelay(t *testing.T) {
	t.Setenv("RIMARCHO_USAGE_PING", "")
	t.Setenv("RIMARCHO_FEEDBACK_RELAY", "https://relay.example/report")
	if got := FactsURL(); got != "https://relay.example/facts" {
		t.Fatalf("facts go to %q", got)
	}
	t.Setenv("RIMARCHO_FEEDBACK_RELAY", "")
	if Relay == "" {
		t.Skip("this build has no relay")
	}
	relay, err := url.Parse(Relay)
	if err != nil {
		t.Fatal(err)
	}
	facts, err := url.Parse(FactsURL())
	if err != nil || facts.Host != relay.Host || facts.Path != "/facts" && facts.Path != relay.Path[:len(relay.Path)-len("/report")]+"/facts" {
		t.Fatalf("built-in facts URL %q is not the relay %q", FactsURL(), Relay)
	}
}
