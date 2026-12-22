package app_test

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/steamworks"
)

// TestRule11SeedSubscription: 11 §2 explicit subscription never replays
// already owned items, and checks the entire batch before a single write.
func TestRule11SeedSubscription(t *testing.T) {
	for _, tc := range []struct {
		name           string
		state          int
		apply, partial bool
		calls          int
		fail           bool
	}{
		{"preview", 4, false, false, 0, false}, {"uninstalled", 0, true, false, 0, true},
		{"downloading", 20, true, false, 0, true}, {"cached", 4, true, false, 1, false},
		{"already", 5, true, false, 0, false}, {"pending", 4, true, true, 1, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e := setup(t, false)
			steamDLL(e)
			e.App.SteamRunning = func() bool { return true }
			writes := 0
			e.App.SteamWorker = func(_ string, args []string) (string, error) {
				switch args[0] {
				case steamworks.State:
					state := tc.state
					if writes > 0 {
						state = 5
						if tc.partial {
							state = 9
						}
					}
					return fmt.Sprintf("STATE 8100 5\nSTATE 8101 %d\nDONE state 2", state), nil
				case steamworks.Subscribe:
					writes++
					if strings.Join(args[1:], ",") != "8101" {
						t.Fatal(args)
					}
					return "ITEM 8101 ok 5\nDONE subscribe 1", nil
				}
				t.Fatal(args)
				return "", nil
			}
			msg, err := e.App.SubscribeSeededWorkshop(t.Context(), []string{"8100", "8101"}, tc.apply)
			if (err != nil) != tc.fail || writes != tc.calls {
				t.Fatalf("%s %v calls=%d", msg, err, writes)
			}
		})
	}
}

// Only the preflight state read can retry when Steam starts late.
func TestWaitSeededWorkshop(t *testing.T) {
	e := setup(t, false)
	steamDLL(e)
	e.App.SteamRunning = func() bool { return true }
	reads, writes := 0, 0
	e.App.SteamWorker = func(_ string, args []string) (string, error) {
		if args[0] == steamworks.State {
			reads++
			if reads == 1 {
				return "ERROR not signed in", nil
			}
			return "STATE 8100 4\nDONE state 1", nil
		}
		writes++
		return "", fmt.Errorf("lost receipt")
	}
	if _, err := e.App.WaitSubscribeSeededWorkshop(t.Context(), []string{"8100"}); err == nil || reads != 2 || writes != 1 {
		t.Fatal(reads, writes, err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := e.App.WaitSubscribeSeededWorkshop(ctx, []string{"8100"}); err == nil || writes != 1 {
		t.Fatal(err)
	}
}
