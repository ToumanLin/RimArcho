package app_test

// Wave-2 guards (second round) for 08 §2.3 rows kept as text (docs/prune/rules/08.tsv).

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"slices"
	"sync/atomic"
	"testing"
	"time"

	"github.com/ToumanLin/RimArcho/internal/accounts"
	"github.com/ToumanLin/RimArcho/internal/deps"
	"github.com/ToumanLin/RimArcho/internal/updatechannel"
)

// 08 §2.3: the automatic community data check also runs Archo Monitor's anonymous fetch
// (19 §6): SteamCMD with +login anonymous.
func TestRule08AutomaticDataCheckFetchesMonitor(t *testing.T) {
	e := loadoutEnv(t)
	scanNow(t, e)
	t.Setenv(updatechannel.MonitorItemEnv, "12345")
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `{"response":{"publishedfiledetails":[{"publishedfileid":"12345","result":1,"time_updated":1790000000}]}}`)
	}))
	defer srv.Close()
	e.App.SteamAPI, e.App.HTTP = srv.URL, srv.Client()
	rule08DataSources(e, filepath.Join(e.Root, "sources", "rules.json"))
	e.WriteFile(filepath.Join(e.Root, "sources", "rules.json"), `{"timestamp":1,"rules":{}}`)
	e.WriteFile(filepath.Join(e.App.SteamCMDDir(), deps.SteamCMDExecutable()), "fake")
	e.App.SteamCMDNoPath = true
	var anon atomic.Int32
	e.App.SteamCMDRun = func(exe string, args []string) (string, error) {
		if i := slices.Index(args, "+login"); i >= 0 && args[i+1] == "anonymous" {
			anon.Add(1)
		}
		return "", errors.New("synthetic: no download")
	}
	if _, err := e.App.RunAutomaticNow(context.Background(), "data"); anon.Load() != 1 {
		t.Fatalf("the automatic data check did not run the anonymous Monitor fetch: %v", err)
	}
}

// 08 §2.3: data updates hold one lock (cache/community-data), so a manual update waits while
// another update (manual or automatic) holds it.
func TestRule08DataUpdatesShareALock(t *testing.T) {
	t.Parallel()
	e := setup(t, false)
	rule08DataSources(e, filepath.Join(e.Root, "sources", "rules.json"))
	e.WriteFile(filepath.Join(e.Root, "sources", "rules.json"), `{"timestamp":1,"rules":{}}`)
	unlock := accounts.Lock(filepath.Join(e.Home, "cache", "community-data"))
	done := make(chan error, 1)
	go func() { _, err := e.App.UpdateData(nil, false); done <- err }()
	select {
	case err := <-done:
		unlock()
		t.Fatalf("an update ran while another held the lock: %v", err)
	case <-time.After(300 * time.Millisecond):
	}
	unlock()
	if err := <-done; err != nil {
		t.Fatal(err)
	}
}
