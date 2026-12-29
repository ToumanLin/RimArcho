package app

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

// RimArcho's additions lie over RimSort's steamDB (08 §2.3): for one Workshop item ours win;
// between items that share a packageId the older one still does, so a re-upload never takes the
// original's place. A failed or broken download keeps the stored additions and never stops the
// update; new additions are used even when steamDB itself did not change; a steamDB the player
// chose is used without them. Not parallel: it changes additionsURL and packMapURL.
func TestRule08WorkshopAdditions(t *testing.T) {
	const steamDB = `{"version":1,"database":{
		"100":{"packageId":"author.original","name":"Original"},
		"200":{"steamName":"Workshop title"},
		"300":{"packageId":"wrong.id","name":"Corrected"},
		"400":{"packageId":"steamdb.only","name":"Kept"}}}`
	const ours = `{"version":2,"database":{
		"200":{"packageId":"Filled.Id"},
		"300":{"packageId":"Author.Original","name":"Re-upload"},
		"500":{"packageId":"Added.Id","name":"Added"}}}`
	body, status, hits := ours, http.StatusOK, 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/additions.json" {
			http.NotFound(w, r)
			return
		}
		hits++
		w.WriteHeader(status)
		w.Write([]byte(body))
	}))
	defer srv.Close()
	wasAdd, wasMap := additionsURL, packMapURL
	additionsURL, packMapURL = srv.URL+"/additions.json", srv.URL+"/map.json"
	defer func() { additionsURL, packMapURL = wasAdd, wasMap }()

	a := &App{Home: t.TempDir()}
	if err := os.MkdirAll(filepath.Join(a.Home, "cache"), 0o755); err != nil {
		t.Fatal(err)
	}
	// update stages an update and stores what it staged; index is the stored index after it
	update := func(source string, same bool) map[string][2]string {
		t.Helper()
		u := &DataUpdate{Dataset: Datasets[1], Same: same, Info: &DataInfo{Key: "steamdb", Source: source}}
		var ready []stagedDataFile
		if !same {
			f, err := stageDataFile(a.dataPath(Datasets[1]), []byte(steamDB))
			if err != nil {
				t.Fatal(err)
			}
			ready = append(ready, f)
		}
		if err := a.stageDataInfo([]*DataUpdate{u}, &ready); err != nil {
			t.Fatal(err)
		}
		if err := replaceDataFiles(ready, os.Rename, func() error { return nil }); err != nil {
			t.Fatal(err)
		}
		b, err := os.ReadFile(a.steamIndexPath())
		if err != nil {
			t.Fatal(err)
		}
		m := map[string][2]string{}
		if err := json.Unmarshal(b, &m); err != nil {
			t.Fatal(err)
		}
		return m
	}
	check := func(when string, got, want map[string][2]string) {
		t.Helper()
		if len(got) != len(want) {
			t.Errorf("%s: index %v, want %v", when, got, want)
			return
		}
		for p, v := range want {
			if got[p] != v {
				t.Errorf("%s: %s is %v, want %v", when, p, got[p], v)
			}
		}
	}
	rimsort := Datasets[1].URL
	plain := map[string][2]string{"author.original": {"100", "Original"}, "wrong.id": {"300", "Corrected"}, "steamdb.only": {"400", "Kept"}}
	merged := map[string][2]string{"author.original": {"100", "Original"}, "steamdb.only": {"400", "Kept"},
		"filled.id": {"200", "Workshop title"}, "added.id": {"500", "Added"}}

	check("another steamDB", update(srv.URL+"/mine.json", false), plain)
	if hits != 0 {
		t.Errorf("another steamDB asked for the additions (%d requests)", hits)
	}
	status = http.StatusNotFound
	check("no additions yet", update(rimsort, false), plain)
	status = http.StatusOK
	check("steamDB unchanged, additions new", update(rimsort, true), merged)
	for name, bad := range map[string]string{
		"broken":       `{"version":3,`,
		"no database":  `{"version":3}`,
		"not an ID":    `{"database":{"abc":{"packageId":"x.y"}}}`,
		"no packageId": `{"database":{"600":{"name":"x"}}}`,
	} {
		body = bad
		check(name, update(rimsort, false), merged)
	}
	body, status = ours, http.StatusBadGateway
	check("download failed", update(rimsort, false), merged)
	body, status = `{"version":4,"database":{}}`, http.StatusOK
	check("steamDB has them all", update(rimsort, true), plain)
}
