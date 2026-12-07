package app_test

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/steamworks"
	"github.com/ToumanLin/RimArcho/internal/testkit"
)

// TestRule11PStallsShareOneDetailsRequest: 11 §2.3: items that stall within 300 ms of each
// other look for their reason with one shared Workshop details request, reported while the
// watch goes on.
func TestRule11PStallsShareOneDetailsRequest(t *testing.T) {
	t.Parallel()
	e, requests, _ := stallFixture(t, map[string]int{"8101": 9, "8201": 9}, nil)
	reported := make(chan string, 4)
	e.App.SteamWorkerStream = func(ctx context.Context, _ string, args []string, line func(string)) error {
		line(steamworks.ItemLine(8101, "failed:download-stalled", 0))
		time.Sleep(50 * time.Millisecond)
		line(steamworks.ItemLine(8201, "failed:download-stalled", 0))
		for range 2 {
			select {
			case <-reported:
			case <-time.After(5 * time.Second):
				t.Error("a stall was not reported while the watch went on")
			}
		}
		line(steamworks.ItemLine(8301, "ok", 5))
		line(steamworks.DoneLine(steamworks.Watch, len(args)-1))
		return nil
	}
	_, _ = e.App.Workshop(steamworks.Resubscribe, []string{"ws:8101", "ws:8201", "ws:8301"}, false, app.BatchCalls{
		Done: func(i int, err error) {
			if err != nil {
				reported <- err.Error()
			}
		},
	})
	if len(*requests) != 1 || (*requests)[0] != "2" {
		t.Fatalf("details requests (item counts): %v, want one request for both", *requests)
	}
}

// TestRule11PInstallRescansOnlyWorkshop: 11 §2.2: when a subscribed item installs, only the
// Workshop source is rescanned: a folder that appeared in Mods/ meanwhile stays unknown
// until the next full scan.
func TestRule11PInstallRescansOnlyWorkshop(t *testing.T) {
	t.Parallel()
	e := loadoutEnv(t)
	scanNow(t, e)
	noDetails(t, e)
	fakeSteamDownload(e, map[string]testkit.Mod{"1003": testkit.Sample("tester.e", "E")})
	e.WriteMod(filepath.Join(e.Game, "Mods", "LateLocal"), testkit.Sample("tester.latelocal", "LateLocal"))
	op, err := e.App.SubscribeWorkshop([]string{"1003"}, false, false, app.WorkshopCalls{AddTo: "default"})
	if err != nil || op.Items[0].Result != "ok" {
		t.Fatalf("subscribe: %+v %v", op, err)
	}
	ix, err := e.App.Index()
	if err != nil {
		t.Fatal(err)
	}
	seen := map[string]bool{}
	for _, m := range ix.Mods {
		seen[m.PackageID] = true
	}
	if !seen["tester.e"] {
		t.Fatal("the installed Workshop item was not scanned")
	}
	if seen["tester.latelocal"] {
		t.Fatal("the install rescanned Mods/ too")
	}
}
