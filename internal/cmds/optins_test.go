package cmds_test

import (
	"strings"
	"testing"
	"time"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/cmds"
	"github.com/ToumanLin/RimArcho/internal/netcfg"
	"github.com/ToumanLin/RimArcho/internal/testkit"
)

func undecidedKeys(a *app.App) []string {
	var out []string
	for _, o := range cmds.UndecidedOptIns(a) {
		out = append(out, o.Key)
	}
	return out
}

func allOptInKeys() []string {
	var out []string
	for _, o := range cmds.OptIns {
		out = append(out, o.Key)
	}
	return out
}

// TestRule16OptInsUndecidedNeverTouched: a switch the player never touched is undecided;
// one already changed counts as decided, an explicit off included (16 §2.15). An on given
// for older terms reads as off and is asked again.
func TestRule16OptInsUndecidedNeverTouched(t *testing.T) {
	e := testkit.New(t)
	t.Cleanup(func() { netcfg.Configure(netcfg.Settings{}) })
	if got, want := strings.Join(undecidedKeys(e.App), ","), strings.Join(allOptInKeys(), ","); got != want {
		t.Fatalf("a new home's undecided = %q, want every opt-in %q", got, want)
	}
	for _, o := range cmds.OptIns {
		if cmds.Setting(e.App, o.Key) == "on" {
			t.Errorf("%s is on by default", o.Key)
		}
	}
	e.MustRun("config", "set", "network.fallback", "off")
	e.MustRun("config", "set", "facts.share", "on")
	if got := strings.Join(undecidedKeys(e.App), ","); got != "network.research" {
		t.Fatalf("after setting fallback off and facts on: undecided %q", got)
	}
	// on for terms this version does not ask (an older or unversioned on) is not a choice
	for _, stale := range []string{"on", "on:0", "ask", "legacy"} {
		if err := e.App.Store.SetMeta("cfg:facts.share", stale); err != nil {
			t.Fatal(err)
		}
		if cmds.OptInDecided(e.App, "facts.share") {
			t.Errorf("stored %q counts as decided", stale)
		}
	}
}

// TestRule16OptInsSaveDecidesEveryRowShown: save writes every row shown, off unless the
// player picked on, and none outside the list (16 §2.15); nothing is on without a pick.
func TestRule16OptInsSaveDecidesEveryRowShown(t *testing.T) {
	e := testkit.New(t)
	t.Cleanup(func() { netcfg.Configure(netcfg.Settings{}) })
	if err := cmds.SaveOptIns(e.App, []string{"network.fallback", "facts.share"}, []string{"facts.share"}); err != nil {
		t.Fatal(err)
	}
	if cmds.Setting(e.App, "network.fallback") != "off" || cmds.Setting(e.App, "facts.share") != "on" || !e.App.FactsChosen() {
		t.Fatalf("saved: fallback %q, facts %q", cmds.Setting(e.App, "network.fallback"), cmds.Setting(e.App, "facts.share"))
	}
	if got := strings.Join(undecidedKeys(e.App), ","); got != "network.research" {
		t.Fatalf("a row not shown was decided: undecided %q", got)
	}
	if err := cmds.SaveOptIns(e.App, allOptInKeys(), nil); err != nil {
		t.Fatal(err)
	}
	for _, o := range cmds.OptIns {
		if cmds.Setting(e.App, o.Key) != "off" || !cmds.OptInDecided(e.App, o.Key) {
			t.Errorf("%s left off: %q, decided %t", o.Key, cmds.Setting(e.App, o.Key), cmds.OptInDecided(e.App, o.Key))
		}
	}
	if cmds.SaveOptIns(e.App, []string{"ui.theme"}, nil) == nil || cmds.SaveOptIns(e.App, nil, []string{"usage.ping"}) == nil {
		t.Fatal("a key outside OptIns was accepted")
	}
	if len(cmds.OptInsDue(e.App)) != 0 {
		t.Fatal("decided switches are still asked")
	}
}

// TestRule16OptInsLaterOncePerDay: "later" asks again on a later day, never the same day
// (16 §2.15).
func TestRule16OptInsLaterOncePerDay(t *testing.T) {
	e := testkit.New(t)
	if len(cmds.OptInsDue(e.App)) == 0 {
		t.Fatal("undecided switches are not due")
	}
	if err := cmds.OptInsLater(e.App); err != nil {
		t.Fatal(err)
	}
	if len(cmds.OptInsDue(e.App)) != 0 {
		t.Fatal("asked again on the day of later")
	}
	// the next local day
	day := e.Now().Format("2006-01-02")
	for e.Now().Format("2006-01-02") == day {
		e.Advance(time.Hour)
	}
	if len(cmds.OptInsDue(e.App)) == 0 {
		t.Fatal("not asked again the next day")
	}
	if len(cmds.UndecidedOptIns(e.App)) != len(cmds.OptIns) {
		t.Fatal("later decided something")
	}
}

// TestRule16OptInsGuideDecidesThemAll: the first-run guide's confirmation decides every
// listed switch, so a new player is never asked twice (16 §2.15).
func TestRule16OptInsGuideDecidesThemAll(t *testing.T) {
	e := testkit.New(t)
	t.Cleanup(func() { netcfg.Configure(netcfg.Settings{}) })
	if err := cmds.SetGuideNetworkChoices(e.App, "off", "off", "off", "off"); err != nil {
		t.Fatal(err)
	}
	if u := undecidedKeys(e.App); len(u) != 0 {
		t.Fatalf("the guide left %v undecided: list them in SetGuideNetworkChoices or the guide", u)
	}
}

// TestStatusNamesUndecidedOptIns: archo status names the switches not chosen yet, with
// the command that sets them, and says nothing once all are chosen (16 §2.15).
func TestStatusNamesUndecidedOptIns(t *testing.T) {
	e := testkit.New(t)
	t.Cleanup(func() { netcfg.Configure(netcfg.Settings{}) })
	e.AddEnv(false)
	e.MustRun("scan")
	out := e.MustRun("status")
	if !strings.Contains(out, "undecided") || !strings.Contains(out, "network.fallback, facts.share, network.research") || !strings.Contains(out, "archo config set <key> on|off") {
		t.Fatalf("status:\n%s", out)
	}
	if err := cmds.SaveOptIns(e.App, allOptInKeys(), nil); err != nil {
		t.Fatal(err)
	}
	if out := e.MustRun("status"); strings.Contains(out, "undecided") {
		t.Fatalf("status after deciding:\n%s", out)
	}
}
