package app_test

import (
	"encoding/json"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/selfupdate"
	"github.com/ToumanLin/RimArcho/internal/store"
	"github.com/ToumanLin/RimArcho/internal/testkit"
)

// TestRule17LeavingBetaKeepsDataReadable: 17 §5.1 (GitHub #125): a test build that upgraded the
// database does not go back to the stable release before it, which could not open the data; it
// waits for the next stable release. Without an upgrade it goes back.
func TestRule17LeavingBetaKeepsDataReadable(t *testing.T) {
	e := testkit.New(t)
	a := e.App
	a.SelfVersion = "1.3.4-network.5"
	offered := func(v string) bool {
		t.Helper()
		name := selfupdate.ArchiveName(v, "windows", "amd64")
		r := &selfupdate.Release{Version: v}
		r.Zip.Name, r.Zip.URL = name, "https://example.invalid/"+name
		r.Sum.Name, r.Sum.URL = name+".sha256", "https://example.invalid/"+name+".sha256"
		info := a.SelfUpdateInfo()
		info.Release = r
		b, err := json.Marshal(info)
		if err != nil {
			t.Fatal(err)
		}
		if err := a.Store.SetMeta("self-update", string(b)); err != nil {
			t.Fatal(err)
		}
		return a.SelfUpdatePending() != nil
	}
	app.SetStableSchema(t, store.SchemaVersion-1)
	if !a.LeavingNetworkBeta() || offered("1.3.3") {
		t.Error("offers 1.3.3, which cannot open the data")
	}
	if !offered("1.3.4") {
		t.Error("does not offer the next stable release")
	}
	app.SetStableSchema(t, store.SchemaVersion)
	if !offered("1.3.3") {
		t.Error("does not go back although 1.3.3 can open the data")
	}
}
