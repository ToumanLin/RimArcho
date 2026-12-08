package app_test

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/subscribe"
	"github.com/ToumanLin/RimArcho/internal/testkit"
)

// 19 §6: a pending SteamCMD update of an Archo Monitor subscription cannot be told apart
// (corpus data or code) before download, so it still counts under Updates.
func TestRule19PMonitorSteamCMDUpdateStillPending(t *testing.T) {
	t.Parallel()
	e := testkit.New(t)
	e.AddEnv(true)
	folder := filepath.Join(e.SteamCMD, "1003")
	e.WriteMod(folder, testkit.Sample("toumanlin.archomonitor", "Archo Monitor"))
	if err := subscribe.Write(folder, &subscribe.Record{Kind: "steamcmd", WorkshopID: "1003", InstalledAt: e.Now()}); err != nil {
		t.Fatal(err)
	}
	e.MustRun("scan")
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprintf(w, `{"response":{"publishedfiledetails":[{"publishedfileid":"1003","result":1,"time_updated":%d,"hcontent_file":"9"}]}}`, e.Now().Add(time.Hour).Unix())
	}))
	defer server.Close()
	e.App.SteamAPI = server.URL
	if err := e.App.CheckSubscriptionSource(app.LibSteamCMD); err != nil {
		t.Fatal(err)
	}
	if n, err := e.App.PendingSubscriptionUpdates(); err != nil || n != 1 {
		t.Fatalf("Monitor's SteamCMD update: %d pending (%v), want 1", n, err)
	}
}
