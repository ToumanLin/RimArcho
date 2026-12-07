package app

import (
	"fmt"
	"strings"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/logs"
)

// 06 §3: a cluster's nearby messages are at most 4 before and 3 after it, within 30 lines,
// each clipped to 200 characters.
func TestRule06W3ANearMessagesLimits(t *testing.T) {
	var b strings.Builder
	for i := 1; i <= 6; i++ {
		fmt.Fprintf(&b, "Loading part %d\n", i)
	}
	b.WriteString("Exception: boom\n  at Foo.Bar()\n")
	for i := 1; i <= 5; i++ {
		fmt.Fprintf(&b, "Loaded part %d %s\n", i, strings.Repeat("x", 300))
	}
	lf, err := logs.Parse(strings.NewReader(b.String()))
	if err != nil {
		t.Fatal(err)
	}
	var e *logs.Entry
	for _, x := range lf.Entries {
		if strings.HasPrefix(x.Message, "Exception: boom") {
			e = x
		}
	}
	got := nearMessages(lf, e)
	before, after := 0, 0
	for _, l := range got {
		switch {
		case strings.HasPrefix(l, "before:"):
			before++
		case strings.HasPrefix(l, "after:"):
			after++
			if len(l) > 220 {
				t.Errorf("not clipped to 200 characters: %d", len(l))
			}
		}
	}
	if before != 4 || after != 3 {
		t.Fatalf("%d before, %d after, want 4 and 3:\n%s", before, after, strings.Join(got, "\n"))
	}
	if !strings.HasPrefix(got[0], "before:3 Loading part 3") {
		t.Errorf("the 4 before are the nearest ones: %q", got[0])
	}
}
