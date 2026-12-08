package feedback_test

import (
	"encoding/json"
	"maps"
	"slices"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/ToumanLin/RimArcho/internal/feedback"
)

// 16 §4.5: the report of a suspicious Mod is {format, workshop, app, level, rules, dlls
// sha256, note} and nothing else; the note is one line of at most 500 characters.
func TestRule164W3FSuspectPayloadAndNote(t *testing.T) {
	t.Parallel()
	note := feedback.CleanNote("first line\nsecond " + strings.Repeat("é", 600))
	if n := utf8.RuneCountInString(note); n != 500 || strings.ContainsAny(note, "\r\n") {
		t.Fatalf("the note: %d characters, %q…", n, note[:min(len(note), 30)])
	}
	s := feedback.Suspect{Format: feedback.SuspectFormat, Workshop: "123", App: "1.0", Level: "high",
		Rules: []feedback.SuspectRule{{Rule: "r", Level: "high"}}, DLLs: []string{"abc"}, Note: note}
	var body map[string]any
	if err := json.Unmarshal([]byte(s.Body()), &body); err != nil {
		t.Fatal(err)
	}
	keys := slices.Sorted(maps.Keys(body))
	if want := []string{"app", "dlls", "format", "level", "note", "rules", "workshop"}; !slices.Equal(keys, want) {
		t.Fatalf("report keys %v, want %v", keys, want)
	}
}
