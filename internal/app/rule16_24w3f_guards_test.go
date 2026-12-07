package app_test

import (
	"testing"
	"time"

	"github.com/ToumanLin/RimArcho/internal/store"
	"github.com/ToumanLin/RimArcho/internal/testkit"
)

// 16 §2.4: Settings › ignored warnings lists what the player stopped newest first.
func TestRule1624w3fIgnoredNewestFirst(t *testing.T) {
	e := testkit.New(t)
	e.AddEnv(false)
	base := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	for i, target := range []string{"decl:a:loadafter:tester.x", "decl:b:loadafter:tester.y", "decl:c:loadafter:tester.z"} {
		if _, err := e.App.Store.AddRule(store.Shared, &store.UserRule{Kind: "ignore", Target: target, Created: base.Add(time.Duration([]int{1, 3, 2}[i]) * time.Hour)}); err != nil {
			t.Fatal(err)
		}
	}
	got, err := e.App.Ignored()
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 3 {
		t.Fatalf("entries %+v", got)
	}
	for i := 1; i < len(got); i++ {
		if got[i].At.After(got[i-1].At) {
			t.Fatalf("not newest first: %v before %v", got[i-1].At, got[i].At)
		}
	}
}
