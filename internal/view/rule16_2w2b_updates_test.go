package view_test

import (
	"strings"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/view"
)

// TestRule162W2ModCheckNotice: an automatic Mod check that finds updates gives one notice
// with the count; a check that finds nothing new, or nothing, gives none (16 §2.9 Updates:
// automatic checks fill the waiting list with a quiet notification when updates are found).
func TestRule162W2ModCheckNotice(t *testing.T) {
	t.Parallel()
	mods := func(n int) app.AutomaticStatus { return app.AutomaticStatus{Kind: "mods", Pending: n} }
	if got := view.AutomaticNotice(nil, mods(0), mods(3)); !strings.Contains(got, "3") {
		t.Fatalf("updates found: %q", got)
	}
	for _, c := range [][2]int{{3, 3}, {2, 0}, {0, 0}} {
		if got := view.AutomaticNotice(nil, mods(c[0]), mods(c[1])); got != "" {
			t.Fatalf("%d → %d updates: notice %q", c[0], c[1], got)
		}
	}
}
