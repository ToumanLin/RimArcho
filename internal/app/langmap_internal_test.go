package app

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

// 05 §5.8: a community data update takes the published translation map when steamDB is
// RimSort's, and builds its own otherwise or when the published one is unusable.
func TestPublishedPackMap(t *testing.T) {
	good := `{"version":1,"generated":"2026-12-06T12:00:00Z","langs":{"japanese":{"1001":["2002"]}},"titles":{"2002":"Alpha JP"}}`
	var body string
	status, hits := http.StatusOK, 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits++
		w.WriteHeader(status)
		w.Write([]byte(body))
	}))
	defer srv.Close()
	was := packMapURL
	packMapURL = srv.URL + "/translationmap.json"
	defer func() { packMapURL = was }()
	a := &App{Home: t.TempDir()}
	rimsort := Datasets[1].URL

	body = good
	if b := a.publishedPackMap(rimsort); string(b) != good {
		t.Fatalf("the published map was not taken: %q", b)
	}
	hits = 0
	if b := a.publishedPackMap(srv.URL + "/my-steamDB.json"); b != nil || hits != 0 {
		t.Fatalf("another steamDB took the published map (%d requests)", hits)
	}
	for name, bad := range map[string]string{
		"broken":     `{"version":1,`,
		"version 2":  `{"version":2,"langs":{"japanese":{"1001":["2002"]}}}`,
		"no langs":   `{"version":1,"langs":{}}`,
		"not an ID":  `{"version":1,"langs":{"japanese":{"alpha":["2002"]}}}`,
		"empty list": `{"version":1,"langs":{"japanese":{"1001":[]}}}`,
	} {
		body = bad
		if b := a.publishedPackMap(rimsort); b != nil {
			t.Errorf("%s: taken", name)
		}
	}
	body, status = good, http.StatusNotFound
	if b := a.publishedPackMap(rimsort); b != nil {
		t.Error("a 404 was taken")
	}

	// an update whose steamDB did not change still stages the published map
	status = http.StatusOK
	if err := os.MkdirAll(filepath.Join(a.Home, "cache"), 0o755); err != nil {
		t.Fatal(err)
	}
	u := &DataUpdate{Dataset: Datasets[1], Same: true, Info: &DataInfo{Key: "steamdb", Source: rimsort}}
	var ready []stagedDataFile
	if err := a.stageDataInfo([]*DataUpdate{u}, &ready); err != nil {
		t.Fatal(err)
	}
	staged := ""
	for _, f := range ready {
		defer os.Remove(f.tmp)
		if f.dst == a.packMapPath() {
			b, _ := os.ReadFile(f.tmp)
			staged = string(b)
		}
	}
	if staged != good {
		t.Fatalf("staged map %q", staged)
	}
}
