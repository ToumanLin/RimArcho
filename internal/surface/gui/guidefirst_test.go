//go:build windows || cgo

package gui

import (
	"testing"
	"time"

	"github.com/ToumanLin/RimArcho/internal/cmds"
	"github.com/ToumanLin/RimArcho/internal/netcfg"
	"github.com/ToumanLin/RimArcho/internal/testkit"
)

// 16 §2.15: reading the choice does not apply it, and only confirming step 2
// supplies a value. An invalid confirmation keeps the hold and can be retried.
func TestGuideNetworkFallbackConfirmation(t *testing.T) {
	for _, want := range []string{"legacy", "on", "off"} {
		t.Run(want, func(t *testing.T) {
			e := testkit.New(t)
			t.Cleanup(func() { netcfg.Configure(netcfg.Settings{}) })
			api := newAPI(e.App)
			t.Cleanup(api.Close)
			api.GuideHold()
			setting := func() string { return cmds.Setting(e.App, "network.fallback") }
			if draft := api.GuideChoices(); !draft.Fallback || draft.ModFacts || draft.Research || setting() != "legacy" ||
				e.App.Store.Meta("usage:id") != "" || e.App.UsagePingChosen() {
				t.Fatalf("reading choices saved %q or didn't preselect On", setting())
			}
			if err := api.GuideChoicesDone(nil, "legacy", "off", "off", "off"); err == nil || !api.guideHold.Load() || setting() != "legacy" {
				t.Fatalf("invalid confirmation: err=%v, hold=%t, setting=%q", err, api.guideHold.Load(), setting())
			}
			choice := want
			if choice == "legacy" {
				choice = "" // the guide ends without passing step 2
			}
			modFacts := "off"
			if choice == "" {
				modFacts = ""
			} else if choice == "off" {
				modFacts = "on"
			}
			beta := ""
			research := ""
			if choice != "" {
				beta = "off"
				research = "off"
				if choice == "off" {
					research = "on"
				}
			}
			if err := api.GuideChoicesDone(nil, choice, modFacts, research, beta); err != nil {
				t.Fatal(err)
			}
			if got := setting(); got != want || api.guideHold.Load() {
				t.Fatalf("after ending: setting=%q, want %q; hold=%t", got, want, api.guideHold.Load())
			}
			if e.App.FactsChosen() != (modFacts == "on") || e.App.UsagePingChosen() != (want == "on") ||
				e.App.ResearchChosen() != (research == "on") {
				t.Fatal("fallback/count, Mod facts and research were not saved independently")
			}
			if api.GuideChoices().Fallback != (want != "off") {
				t.Fatal("an explicit Off should stay Off when the choices are read again")
			}
			if err := api.GuideChoicesDone(nil, "on", "off", "off", "off"); err != nil || setting() != want {
				t.Fatalf("a confirmation after the guide ended mutated the setting: %v, %q", err, setting())
			}
		})
	}
}

func TestGuideNetworkFallbackRetriesAfterStoreError(t *testing.T) {
	e := testkit.New(t)
	t.Cleanup(func() { netcfg.Configure(netcfg.Settings{}) })
	api := newAPI(e.App)
	t.Cleanup(api.Close)
	api.GuideHold()
	db := e.App.Store.DB
	if _, err := db.Exec(`CREATE TRIGGER fallback_write_error BEFORE INSERT ON meta
		WHEN NEW.key = 'cfg:facts.share' BEGIN SELECT RAISE(ABORT, 'test store error'); END`); err != nil {
		t.Fatal(err)
	}
	if err := api.GuideChoicesDone(nil, "on", "off", "off", "off"); err == nil {
		t.Fatal("confirmation succeeded despite the storage error")
	}
	if !api.guideHold.Load() || cmds.Setting(e.App, "network.fallback") != "legacy" {
		t.Fatal("a failed save released automatic checks or recorded the fallback choice")
	}
	if _, err := db.Exec("DROP TRIGGER fallback_write_error"); err != nil {
		t.Fatal(err)
	}
	if err := api.GuideChoicesDone(nil, "on", "off", "off", "off"); err != nil {
		t.Fatal(err)
	}
	if api.guideHold.Load() || cmds.Setting(e.App, "network.fallback") != "on" {
		t.Fatal("retry did not save the fallback choice and release the hold")
	}
}

// 16 §2.15: the window asks the undecided opt-ins once per start, never before a Game
// Config exists (the first-run guide asks them), not again the day of "later", and save
// decides every row shown with nothing on unless picked.
func TestOptInsAskOncePerStart(t *testing.T) {
	e := testkit.New(t)
	t.Cleanup(func() { netcfg.Configure(netcfg.Settings{}) })
	api := newAPI(e.App)
	t.Cleanup(api.Close)
	if rows := api.OptInsAsk(); rows != nil {
		t.Fatalf("asked with no Game Config: %+v", rows)
	}
	e.AddEnv(false)
	fresh := func() *API { a := newAPI(e.App); t.Cleanup(a.Close); return a }
	w := fresh()
	rows := w.OptInsAsk()
	if len(rows) != len(cmds.OptIns) || rows[0].Key != cmds.OptIns[0].Key || rows[0].Label == "" || rows[0].Note == "" || rows[0].Icon == "" {
		t.Fatalf("rows: %+v", rows)
	}
	if again := w.OptInsAsk(); again != nil {
		t.Fatal("asked twice in one start")
	}
	if err := w.OptInsLater(); err != nil {
		t.Fatal(err)
	}
	if rows := fresh().OptInsAsk(); rows != nil {
		t.Fatal("asked again the day of later")
	}
	e.Advance(24 * time.Hour)
	w = fresh()
	rows = w.OptInsAsk()
	if len(rows) != len(cmds.OptIns) {
		t.Fatalf("not asked the next day: %+v", rows)
	}
	keys := []string{}
	for _, r := range rows {
		keys = append(keys, r.Key)
	}
	if err := w.OptInsSave(keys, []string{"network.research"}); err != nil {
		t.Fatal(err)
	}
	if e.App.ResearchChosen() != true || e.App.FactsChosen() || cmds.Setting(e.App, "network.fallback") != "off" {
		t.Fatal("save did not keep exactly the picked on")
	}
	e.Advance(48 * time.Hour)
	if rows := fresh().OptInsAsk(); rows != nil {
		t.Fatalf("asked after saving: %+v", rows)
	}
}

// TestRule16MemprobeOptIns: the synthetic host skips only the automatic
// question (16 §2.15, 17 §4). No answer or deferral reaches the store.
func TestRule16MemprobeOptIns(t *testing.T) {
	e := testkit.New(t)
	t.Cleanup(func() { netcfg.Configure(netcfg.Settings{}) })
	e.AddEnv(false)
	t.Setenv("RIMARCHO_MEMPROBE", "host")
	t.Setenv("MEMPROBE_ROOT", e.Root)
	t.Setenv("RIMARCHO_HOME", e.Home)
	t.Setenv("RIMARCHO_DEVTOOLS_PORT", "19347")
	t.Setenv("RIMARCHO_PERF", "1")
	w := newAPI(e.App)
	t.Cleanup(w.Close)
	for _, event := range []string{"startup", "focus"} {
		if w.OptInsAsk() != nil {
			t.Fatalf("automatic question on %s", event)
		}
	}
	want := len(cmds.OptIns)
	if len(w.Home().OptIns) != want || len(w.OptInsUndecided()) != want {
		t.Fatal("manual choice disappeared")
	}
	if len(cmds.OptInsDue(e.App)) != want {
		t.Fatal("synthetic startup saved or deferred a choice")
	}
	for _, marker := range []string{"", "1"} {
		t.Setenv("RIMARCHO_MEMPROBE", marker)
		player := newAPI(e.App)
		t.Cleanup(player.Close)
		if len(player.OptInsAsk()) != want || player.OptInsAsk() != nil {
			t.Fatalf("marker %q changed the player's once-per-start question", marker)
		}
	}
}

// TestRule16OptInsStartPageLine: while any new feature is undecided, the start page's top
// right has a line with the dialog's question, "Turn on these new features from RimArcho
// updates?", naming them; it opens the same dialog, also on the day of a "later", and is
// gone once they are saved (16 §2.15).
func TestRule16OptInsStartPageLine(t *testing.T) {
	e := testkit.New(t)
	t.Cleanup(func() { netcfg.Configure(netcfg.Settings{}) })
	e.AddEnv(false)
	w := newAPI(e.App)
	t.Cleanup(w.Close)
	h := w.Home()
	if h == nil || len(h.OptIns) != len(cmds.OptIns) {
		t.Fatalf("start page line names %v, want every undecided opt-in", h.OptIns)
	}
	if w.OptInsAsk() == nil {
		t.Fatal("start dialog not asked")
	}
	if err := w.OptInsLater(); err != nil {
		t.Fatal(err)
	}
	rows := w.OptInsUndecided()
	if len(rows) != len(cmds.OptIns) || rows[0].Label == "" {
		t.Fatalf("the line's dialog after later: %+v", rows)
	}
	if h := w.Home(); len(h.OptIns) != len(cmds.OptIns) {
		t.Fatal("line gone after later; it stays until they are decided")
	}
	keys := []string{}
	for _, r := range rows {
		keys = append(keys, r.Key)
	}
	if err := w.OptInsSave(keys, nil); err != nil {
		t.Fatal(err)
	}
	if h := w.Home(); h.OptIns != nil {
		t.Fatalf("line still there after save: %v", h.OptIns)
	}
	if rows := w.OptInsUndecided(); rows != nil {
		t.Fatalf("undecided after save: %+v", rows)
	}
}

// TestRule16GuideBeta: the beta is a separate draft, committed only alongside research (16 §2.15).
func TestRule16GuideBeta(t *testing.T) {
	e := testkit.New(t)
	api := newAPI(e.App)
	defer api.Close()
	api.GuideHold()
	if api.GuideChoices().Beta || api.GuideChoicesDone(nil, "on", "off", "off", "on") == nil || e.App.UsagePingChosen() {
		t.Fatal("invalid choice persisted")
	}
	if err := api.GuideChoicesDone(nil, "on", "off", "on", "on"); err != nil || !e.App.NetworkBetaChosen() {
		t.Fatal(err)
	}
}
