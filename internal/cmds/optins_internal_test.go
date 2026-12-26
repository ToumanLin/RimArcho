package cmds

import (
	"slices"
	"testing"
)

// TestRule16OptInsListed: every switch only the player turns on is in OptIns, so the
// window's "not decided yet" popup asks it of players who installed RimArcho before it
// existed (16 §2.15). A versioned consent is such a switch unless it asks each time
// (feedback.timings: ask) or folds into another (usage.ping: network.fallback).
func TestRule16OptInsListed(t *testing.T) {
	notOptIn := map[string]string{
		"network.beta":     "optional update channel in settings only; requires research",
		"feedback.timings": "its default asks at each slow check",
		"usage.ping":       "part of network.fallback",
	}
	var listed []string
	for _, o := range OptIns {
		if o.Key == "" || o.Icon == "" || o.Label == "" || o.Note == "" {
			t.Errorf("incomplete opt-in %+v", o)
		}
		if slices.Contains(listed, o.Key) {
			t.Errorf("%s listed twice", o.Key)
		}
		listed = append(listed, o.Key)
		if _, ok := consents[o.Key]; !ok {
			t.Errorf("%s is listed but not a consent: its on would not carry its terms' version", o.Key)
		}
		if vs := configKeys[o.Key]; !slices.Contains(vs, "on") || !slices.Contains(vs, "off") {
			t.Errorf("%s does not take on and off: %v", o.Key, vs)
		}
	}
	for k := range consents {
		if _, ok := notOptIn[k]; !ok && !slices.Contains(listed, k) {
			t.Errorf("consent %s is not in OptIns: add its line there", k)
		}
	}
}
