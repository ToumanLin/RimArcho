package gui

import "testing"

// 16 §2.1: selecting a sibling Game Config in the switcher uses the scan-free core switch
// (03 §6.1): no scan runs for either Game Config.
func TestRule1621SiblingSwitchRunsNoScan(t *testing.T) {
	t.Parallel()
	e, api, events := fixture(t)
	e.MustRun("env", "add", "sibling", "--game", e.Game, "--saves", "own")
	main, err := e.App.Env()
	if err != nil {
		t.Fatal(err)
	}
	sibling, err := e.App.Store.EnvByName("sibling")
	if err != nil {
		t.Fatal(err)
	}
	rule1621w3rScans := func() int {
		t.Helper()
		n := 0
		for _, id := range []string{main.ID, sibling.ID} {
			scans, err := e.App.Store.Scans(id, 1000)
			if err != nil {
				t.Fatal(err)
			}
			n += len(scans)
		}
		return n
	}
	before := rule1621w3rScans()
	for i, name := range []string{"sibling", main.Name, "sibling"} {
		request := uint64(i + 1)
		if !api.UseEnv(request, name) {
			t.Fatal("switch refused")
		}
		if r := environmentResult(t, events, request); r.Error != "" || r.Board.EnvName != name {
			t.Fatalf("switch to %s: %+v", name, r)
		}
	}
	if after := rule1621w3rScans(); after != before {
		t.Fatalf("switching Game Config ran %d scans", after-before)
	}
}
