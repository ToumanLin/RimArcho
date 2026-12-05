package app_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"

	"github.com/ToumanLin/RimArcho/internal/feedback"
	"github.com/ToumanLin/RimArcho/internal/testkit"
)

// 16 §2.14 "Shared Mod facts": a separate yes; only facts steamDB lacks, packs with their
// Mod, each once, at most FactsPerDay a day, under the usage count's ID.
func TestSharedModFacts(t *testing.T) {
	relay := &pingRelay{status: http.StatusNoContent}
	srv := httptest.NewServer(relay)
	defer srv.Close()
	t.Setenv("RIMARCHO_USAGE_PING", srv.URL+"/ping")
	e := setup(t, false)
	e.App.SelfVersion = "1.2.0"
	e.WriteFile(filepath.Join(e.UserData, "Config", "Prefs.xml"),
		"<PlayerPrefs><langFolderName>ChineseSimplified (\u7b80\u4f53\u4e2d\u6587)</langFolderName></PlayerPrefs>")
	e.AddWorkshop("2001", testkit.Sample("tester.known", "Known"))
	e.AddWorkshop("2002", testkit.Sample("tester.content", "Big Content"))
	e.AddWorkshop("2003", testkit.Mod{PackageID: "tester.content.zh", Name: "Big Content " + hanzi, LoadAfter: []string{"tester.content"},
		Files: map[string]string{"Languages/ChineseSimplified/DefInjected/ThingDef/a.xml": "<LanguageData/>"}})
	for i := range 6 {
		e.AddWorkshop(fmt.Sprint(3000+i), testkit.Sample(fmt.Sprintf("tester.more%d", i), "More"))
	}
	// steamDB knows tester.known as 2001, and names another item for tester.content
	index, _ := json.Marshal(map[string][2]string{"tester.known": {"2001", "Known"}, "tester.content": {"9999", "Other"}})
	e.WriteFile(filepath.Join(e.Home, "cache", "steamDB.index.json"), string(index))
	e.WriteModsConfig("1.6.4633 rev1261", "ludeon.rimworld", "tester.content", "tester.content.zh")
	scanNow(t, e)
	ctx := context.Background()

	if e.App.FactsDue("gui") {
		t.Fatal("due without a yes")
	}
	e.MustRun("config", "set", "usage.ping", "on") // the usage count's yes is not this one
	if e.App.FactsDue("gui") {
		t.Fatal("due on the usage count's yes")
	}
	e.MustRun("config", "set", "facts.share", "on")
	if !e.App.FactsDue("gui") || e.App.FactsDue("cli") {
		t.Fatal("due")
	}

	all := e.App.ShareableFacts(100)
	keys := map[string]bool{}
	for _, f := range all {
		keys[f.Key()] = true
		if !f.Valid() {
			t.Fatalf("%+v", f)
		}
	}
	for k := range keys {
		if len(k) > 8 && k[:9] == "pkg|2001|" {
			t.Fatal("a fact steamDB already has", k)
		}
	}
	if len(all) < 9 {
		t.Fatalf("%v", keys)
	}
	var sawContent, sawPack bool
	for k := range keys {
		sawContent = sawContent || len(k) > 19 && k[:19] == "pkg|2002|tester.con"
		sawPack = sawPack || k == "pack|2003|2002|chinesesimplified"
	}
	if !sawContent || !sawPack {
		t.Fatalf("%v", keys)
	}

	n, err := e.App.SendFacts(ctx, "gui")
	if err != nil || n != feedback.FactsPerDay || relay.count() != 1 {
		t.Fatal(n, err, relay.count())
	}
	var up feedback.Facts
	if err := json.Unmarshal([]byte(relay.bodies[0]), &up); err != nil || up.ID != e.App.UsageID() || len(up.Facts) != feedback.FactsPerDay {
		t.Fatal(up, err)
	}
	if e.App.FactsDue("gui") {
		t.Fatal("twice a day")
	}
	// the next day, only what was not sent yet
	e.Advance(24 * time.Hour)
	n, _ = e.App.SendFacts(ctx, "gui")
	var second feedback.Facts
	_ = json.Unmarshal([]byte(relay.bodies[1]), &second)
	for _, f := range second.Facts {
		for _, g := range up.Facts {
			if f.Key() == g.Key() {
				t.Fatal("sent twice", f)
			}
		}
	}
	if n != len(all)-feedback.FactsPerDay {
		t.Fatal(n, len(all))
	}
	// nothing new: the day counts without an upload
	e.Advance(24 * time.Hour)
	if n, err := e.App.SendFacts(ctx, "gui"); n != 0 || err != nil || relay.count() != 2 || e.App.FactsDue("gui") {
		t.Fatal(n, err, relay.count())
	}
}

func TestFactValid(t *testing.T) {
	for _, c := range []struct {
		f  feedback.Fact
		ok bool
	}{
		{feedback.Fact{Kind: "pkg", A: "123", B: "author.mod", C: "1700000000"}, true},
		{feedback.Fact{Kind: "pkg", A: "123", B: "C:\\Users\\me", C: "1"}, false},
		{feedback.Fact{Kind: "pack", A: "1", B: "2", C: "chinesesimplified"}, true},
		{feedback.Fact{Kind: "pack", A: "1", B: "1", C: "chinesesimplified"}, false},
		{feedback.Fact{Kind: "list", A: "1", B: "2", C: "x"}, false},
	} {
		if c.f.Valid() != c.ok {
			t.Error(c.f)
		}
	}
}
