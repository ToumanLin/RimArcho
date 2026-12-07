package app_test

import (
	"context"
	"testing"
)

// 18 §2 (missing parent templates) and 05 §4.3: the provider search runs only on an explicit
// detail request, and that request can be cancelled: a cancelled one reads nothing.
func TestRule18ParentSearchCancelled(t *testing.T) {
	t.Parallel()
	e, ps, p, _ := parentFixture(t)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if h, err := e.App.FindParentHelp(ctx, ps, p); err == nil {
		t.Fatalf("a cancelled search answered: %+v", h)
	}
	if h, err := e.App.FindParentHelp(context.Background(), ps, p); err != nil || h == nil {
		t.Fatalf("the search itself: %v", err)
	}
}
