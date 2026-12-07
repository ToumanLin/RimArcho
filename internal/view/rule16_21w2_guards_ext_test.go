package view_test

import (
	"encoding/json"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/selfupdate"
	"github.com/ToumanLin/RimArcho/internal/testkit"
	"github.com/ToumanLin/RimArcho/internal/view"
)

// 16 §2.1, §2.3: the Launch page's RimArcho line and the navigation's update button
// (view.SelfUpdateHome) exist only while a newer RimArcho than the running one waits, and
// never in a development build; the line says "X can be updated" and carries the version.
// Not parallel: the interface language is the process's.
func TestRule1621SelfUpdateLine(t *testing.T) {
	view.SetLang("en")
	e := testkit.New(t)
	rec, _ := json.Marshal(app.SelfUpdate{Release: &selfupdate.Release{Version: "0.9.1"}, State: "new version available"})
	if err := e.App.Store.SetMeta("self-update", string(rec)); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		running string
		want    bool
	}{{"0.9.0", true}, {"0.9.1", false}, {"0.9.2", false}, {"dev", false}} {
		e.App.SelfVersion = c.running
		l := view.SelfUpdateHome(e.App)
		if (l != nil) != c.want {
			t.Fatalf("running %s: line %+v, want shown %v", c.running, l, c.want)
		}
		if l == nil {
			continue
		}
		if l.Version != "0.9.1" || l.Title != "RimArcho" {
			t.Fatalf("line %+v", l)
		}
		if app.SelfUpdateSupported() && l.Text != "0.9.1 can be updated" {
			t.Fatalf("text %q", l.Text)
		}
	}
}

// 16 §2.4 "Errors from last run": API.Live sends the first items only (view.Live.Cap: 50 in
// the GUI), counting the rest in More and MoreCounted; Errors stays the whole run's count.
func TestRule1621LiveCapKeepsCounts(t *testing.T) {
	l := &view.Live{Errors: 70}
	for i := 0; i < 70; i++ {
		l.Items = append(l.Items, view.Need{Counted: i%2 == 0})
	}
	l.Cap(50)
	if len(l.Items) != 50 || l.More != 20 || l.MoreCounted != 10 || l.Errors != 70 {
		t.Fatalf("items %d more %d counted %d errors %d", len(l.Items), l.More, l.MoreCounted, l.Errors)
	}
	short := &view.Live{Items: make([]view.Need, 3)}
	short.Cap(50)
	if len(short.Items) != 3 || short.More != 0 {
		t.Fatalf("a short run is left whole: %+v", short)
	}
}
