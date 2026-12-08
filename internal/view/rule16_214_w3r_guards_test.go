package view

import (
	"os"
	"strings"
	"testing"
	"time"

	"github.com/ToumanLin/RimArcho/internal/feedback"
)

// 16 §2.14 F32, F42: a check over 30 s wall time (SlowCheckAfter) prompts; at most one
// prompt or send per 24 h per install (SlowCheckEvery).
func TestRule16214SlowCheckNumbers(t *testing.T) {
	if os.Getenv("RIMARCHO_SLOWCHECK_AFTER") == "" && SlowCheckAfter != 30*time.Second {
		t.Fatalf("SlowCheckAfter %v, want 30s", SlowCheckAfter)
	}
	if SlowCheckEvery != 24*time.Hour {
		t.Fatalf("SlowCheckEvery %v, want 24h", SlowCheckEvery)
	}
}

// 16 §2.14 F6: a blank title takes the first answer's first line, up to 60 characters.
func TestRule16214BlankTitleTakesFirstLine60(t *testing.T) {
	long := strings.Repeat("a", 70)
	p := FeedbackProblem{Kind: feedback.KindBug, Answers: map[string]string{"did": "  " + long + "\nsecond line", "expected": "other"}}
	got := p.TitleOrFirst()
	if []rune(got)[0] != 'a' || strings.Contains(got, "second") || len([]rune(strings.TrimRight(got, "…"))) > 60 || len([]rune(got)) < 59 {
		t.Fatalf("title %q (%d runes), want the first line cut to 60", got, len([]rune(got)))
	}
	if p.Title = "  given  "; p.TitleOrFirst() != "given" {
		t.Fatalf("a given title: %q", p.TitleOrFirst())
	}
}
