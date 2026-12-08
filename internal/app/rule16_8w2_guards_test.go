package app_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/ToumanLin/RimArcho/internal/machine"
	"github.com/ToumanLin/RimArcho/internal/testkit"
)

// 16 §8.9: a stored memory estimate older than an hour is stale (the page measures again);
// within the hour it stands.
func TestRule168MemoryEstimateStaleAfterAnHour(t *testing.T) {
	e := testkit.New(t)
	e.AddEnv(false)
	e.AddWorkshop("3101", testkit.Sample("tester.memory", "Memory"))
	e.WriteModsConfig("1.6.4633", "ludeon.rimworld", "tester.memory")
	e.MustRun("scan")
	e.App.MemoryProbe = func() machine.Memory {
		return machine.Memory{TotalRAM: 16 << 30, AvailableRAM: 8 << 30, SampledAt: time.Now()}
	}
	st, err := e.App.Loadout()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := e.App.PlanLoadCost(context.Background(), st.Plan.ID, nil); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		age   time.Duration
		stale bool
	}{{59 * time.Minute, false}, {61 * time.Minute, true}} {
		key := fmt.Sprintf("memory-estimate:%s:%d", st.Ix.Env.ID, st.Plan.ID) // the stored estimate (app.memoryMeta)
		var saved map[string]any
		if err := json.Unmarshal([]byte(e.App.Store.Meta(key)), &saved); err != nil {
			t.Fatal(err)
		}
		saved["at"] = time.Now().Add(-c.age)
		b, _ := json.Marshal(saved)
		if err := e.App.Store.SetMeta(key, string(b)); err != nil {
			t.Fatal(err)
		}
		if got := e.App.CachedMemoryAssessment(st); !got.Estimated || got.Stale != c.stale {
			t.Fatalf("an estimate %v old: estimated %v stale %v, want stale %v", c.age, got.Estimated, got.Stale, c.stale)
		}
	}
}

// 16 §8.9 (07 §7.6): a followed collection is read again only when its last read is at
// least ten minutes old (app.CheckEvery); within that the stored items stand.
func TestRule168FollowedCollectionReadEveryTenMinutes(t *testing.T) {
	e := loadoutEnv(t)
	scanNow(t, e)
	var reads atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/collection":
			reads.Add(1)
			w.Write([]byte(`{"response":{"result":1,"resultcount":1,"collectiondetails":[{"publishedfileid":"3000000009","result":1,"children":[{"publishedfileid":"1001","sortorder":1,"filetype":0}]}]}}`))
		case "/api":
			w.Write([]byte(`{"response":{"publishedfiledetails":[{"publishedfileid":"3000000009","result":1,"title":"Pack of Mods"}]}}`))
		}
	}))
	t.Cleanup(srv.Close)
	e.App.SteamAPI, e.App.SteamCollectionAPI = srv.URL+"/api", srv.URL+"/collection"
	e.MustRun("plan", "follow", "default", "3000000009")
	now := time.Now().UTC()
	e.App.Now = func() time.Time { return now }
	check := func(after time.Duration, want int32) {
		t.Helper()
		now = now.Add(after)
		reads.Store(0)
		if _, err := e.App.CheckFollowed("default", "", false); err != nil {
			t.Fatal(err)
		}
		if got := reads.Load(); got != want {
			t.Fatalf("%v later: %d reads of the collection, want %d", after, got, want)
		}
	}
	check(11*time.Minute, 1)
	check(9*time.Minute, 0)
	check(time.Minute, 1)
}
