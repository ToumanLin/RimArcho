package app_test

import (
	"fmt"
	"strings"
	"testing"
)

// TestRule11GUISteamSwitch: 11 §1, manual switches accept exact instances,
// short references and Workshop IDs, without answering the credit prompt.
func TestRule11GUISteamSwitch(t *testing.T) {
	e, b, items := creditEnv(t, "8100", "8200", "8300")
	creditClient(t, e, items)
	ix, err := e.App.Index()
	if err != nil {
		t.Fatal(err)
	}
	refs := []string{items[0].InstanceID, ix.Ref(items[1].InstanceID), items[2].WorkshopID}
	e.App.SteamWorker = func(_ string, args []string) (string, error) {
		if args[0] != "state" {
			t.Fatal(args)
		}
		return fmt.Sprintf("STATE %s 5\nDONE state 1", args[1]), nil
	}
	e.App.TrashFunc = func(p string) error { return creditRecycle(e, p) }
	var got []string
	_, err = e.App.GUISteamSwitch(t.Context(), refs, func(n, total int, phase string) { got = append(got, fmt.Sprintf("%s%d/%d", phase, n, total)) })
	if err != nil || strings.Join(got, " ") != "switch0/3 switch1/3 switch2/3 switch3/3" {
		t.Fatal(got, err)
	}
	if it := creditItem(t, e, b); it.State != "pending" {
		t.Fatal(it)
	}
}

// TestRule11GUISwitchGuard: 11 §1, invalid selections stop before anything starts.
func TestRule11GUISwitchGuard(t *testing.T) {
	e, _, items := creditEnv(t, "8100")
	e.App.SteamWorker = func(string, []string) (string, error) { t.Fatal("unexpected Steam call"); return "", nil }
	for _, refs := range [][]string{nil, {"8100", items[0].InstanceID}, {"8100", "9999"}} {
		_, err := e.App.GUISteamSwitch(t.Context(), refs, func(int, int, string) { t.Fatal("started invalid selection") })
		if err == nil {
			t.Fatal(refs)
		}
	}
}
