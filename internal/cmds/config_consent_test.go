package cmds_test

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/cmds"
	"github.com/ToumanLin/RimArcho/internal/feedback"
	"github.com/ToumanLin/RimArcho/internal/store"
	"github.com/ToumanLin/RimArcho/internal/testkit"
)

const timingsKey = "cfg:feedback.timings"

// "Always send" counts only with the version of the fields it was given for; everything
// else that is not off is ask, and that is what config get shows (16 §2.14 "Slow checks").
func TestAlwaysSendNeedsItsVersion(t *testing.T) {
	e := testkit.New(t)
	valid := fmt.Sprintf("always:%d", feedback.TimingsSet)
	want := map[string]string{valid: "always", "off": "off", "ask": "ask"}
	for _, v := range []string{"", "always", "always:", "always:0", fmt.Sprintf("always:%d", feedback.TimingsSet-1),
		fmt.Sprintf("always:%d", feedback.TimingsSet+1), fmt.Sprintf("always:0%d", feedback.TimingsSet),
		valid + " ", valid + "x", strings.ToUpper(valid), "alw", fmt.Sprint(feedback.TimingsSet)} {
		want[v] = "ask"
	}
	for stored, applies := range want {
		if err := e.App.Store.SetMeta(timingsKey, stored); err != nil {
			t.Fatal(err)
		}
		if got := cmds.Setting(e.App, "feedback.timings"); got != applies {
			t.Errorf("stored %q applies as %q, want %q", stored, got, applies)
		}
		if out := e.MustRun("config", "get", "feedback.timings"); !strings.Contains(out, applies) || strings.Contains(out, "always") != (applies == "always") {
			t.Errorf("stored %q is shown as %q", stored, out)
		}
		if got := e.App.Store.Meta(timingsKey); got != stored {
			t.Errorf("reading changed %q to %q", stored, got)
		}
	}
}

// config set stores the version with always, in the one value, and the others as they are.
// A version cannot be typed, and a write that fails leaves the answer there was.
func TestConfigSetAlwaysSend(t *testing.T) {
	e := testkit.New(t)
	valid := fmt.Sprintf("always:%d", feedback.TimingsSet)
	for _, c := range [][2]string{{"always", valid}, {"off", "off"}, {"ask", "ask"}} {
		if out := e.MustRun("config", "set", "feedback.timings", c[0]); !strings.Contains(out, "feedback.timings = "+c[0]) || strings.Contains(out, valid) {
			t.Errorf("output %q", out)
		}
		if got := e.App.Store.Meta(timingsKey); got != c[1] || cmds.Setting(e.App, "feedback.timings") != c[0] {
			t.Errorf("%s is stored as %q", c[0], got)
		}
	}
	if _, code := e.Run("config", "set", "feedback.timings", valid); code != 2 || e.App.Store.Meta(timingsKey) != "ask" {
		t.Errorf("config set took %q (exit %d)", valid, code)
	}
	for _, before := range []string{"", "ask", "off", "always"} {
		if err := e.App.Store.SetMeta(timingsKey, before); err != nil {
			t.Fatal(err)
		}
		was := cmds.Setting(e.App, "feedback.timings")
		// fails after the row is written: what an interrupted write leaves
		if _, err := e.App.Store.DB.Exec(`CREATE TEMP TRIGGER stop AFTER UPDATE ON main.meta WHEN NEW.key='` + timingsKey + `' BEGIN SELECT RAISE(ABORT, 'stopped'); END`); err != nil {
			t.Fatal(err)
		}
		if err := cmds.SetSetting(e.App, "feedback.timings", "always"); err == nil {
			t.Fatal("the write was not stopped")
		}
		if _, err := e.App.Store.DB.Exec(`DROP TRIGGER stop`); err != nil {
			t.Fatal(err)
		}
		if got := cmds.Setting(e.App, "feedback.timings"); got != was || got == "always" {
			t.Errorf("a stopped write over %q applies as %q", before, got)
		}
	}
}

// A database put back from a backup made before always had a version asks again.
func TestRestoredAlwaysSendAsks(t *testing.T) {
	e := testkit.New(t)
	if err := e.App.Store.SetMeta(timingsKey, "always"); err != nil {
		t.Fatal(err)
	}
	backup, err := e.App.DBBackup()
	if err != nil {
		t.Fatal(err)
	}
	e.MustRun("config", "set", "feedback.timings", "always")
	if got := cmds.Setting(e.App, "feedback.timings"); got != "always" {
		t.Fatalf("before the restore: %q", got)
	}
	restored, err := store.Open(backup)
	if err != nil {
		t.Fatal(err)
	}
	defer restored.Close()
	was := e.App.Store
	e.App.Store = restored
	defer func() { e.App.Store = was }()
	if got := restored.Meta(timingsKey); got != "always" {
		t.Fatalf("the backup holds %q", got)
	}
	if got := cmds.Setting(e.App, "feedback.timings"); got != "ask" {
		t.Errorf("the restored always applies as %q", got)
	}
}

// The usage count's yes holds only for its kinds of data, and only the player gives it: an
// MCP call or archo typed by an agent may turn it off, never on (16 §2.14 "Usage count").
func TestUsagePingConsent(t *testing.T) {
	e := testkit.New(t)
	if got := cmds.Setting(e.App, "usage.ping"); got != "ask" {
		t.Fatal("not chosen reads", got)
	}
	e.MustRun("config", "set", "usage.ping", "on")
	if got := e.App.Store.Meta("cfg:usage.ping"); got != fmt.Sprintf("on:%d", feedback.PingSet) || cmds.Setting(e.App, "usage.ping") != "on" {
		t.Fatal(got)
	}
	for _, stored := range []string{"on", "on:0", fmt.Sprintf("on:%d", feedback.PingSet+1)} {
		_ = e.App.Store.SetMeta("cfg:usage.ping", stored)
		if got := cmds.Setting(e.App, "usage.ping"); got != "ask" {
			t.Errorf("stored %q reads %q", stored, got)
		}
	}
	mcp := cmds.ForMCP(context.Background())
	if out, code := cmds.ExecuteContext(mcp, e.App, []string{"config", "set", "usage.ping", "on"}); code != cmds.ExitError || !strings.Contains(out, "only the player") ||
		// the advice names the switch the player sets, never usage.ping, which is refused once
		// network.fallback is chosen (VM round 2026-12-06 V3, bug 8)
		!strings.Contains(out, "config set network.fallback on") || strings.Contains(out, "config set usage.ping") {
		t.Fatalf("MCP on: %d %s", code, out)
	}
	if out, code := cmds.ExecuteContext(mcp, e.App, []string{"config", "set", "usage.ping", "off"}); code != cmds.ExitOK || cmds.Setting(e.App, "usage.ping") != "off" {
		t.Fatalf("MCP off: %d %s", code, out)
	}
}

// Sharing Mod facts is its own yes (16 §2.14 "Shared Mod facts"); agents cannot give it.
func TestFactsShareConsent(t *testing.T) {
	e := testkit.New(t)
	if got := cmds.Setting(e.App, "facts.share"); got != "ask" {
		t.Fatal("not chosen reads", got)
	}
	mcp := cmds.ForMCP(context.Background())
	if out, code := cmds.ExecuteContext(mcp, e.App, []string{"config", "set", "facts.share", "on"}); code != cmds.ExitError || !strings.Contains(out, "only the player") {
		t.Fatalf("MCP on: %d %s", code, out)
	}
	e.MustRun("config", "set", "facts.share", "on")
	if got := e.App.Store.Meta("cfg:facts.share"); got != fmt.Sprintf("on:%d", feedback.FactSet) || cmds.Setting(e.App, "usage.ping") != "ask" {
		t.Fatal(got)
	}
}

func TestNetworkFallbackConsent(t *testing.T) {
	e := testkit.New(t)
	const key = "network.fallback"
	for _, raw := range []string{"", "on", "on:0", "on:1", "on:2"} {
		if err := e.App.Store.SetMeta("cfg:"+key, raw); err != nil {
			t.Fatal(err)
		}
		if got := cmds.Setting(e.App, key); got != "legacy" {
			t.Fatalf("stored %q reads %q", raw, got)
		}
	}
	if !e.App.UsagePingChosen() {
		t.Fatal("renewing fallback diagnostic consent must not revoke the existing daily count choice")
	}
	mcp := cmds.ForMCP(context.Background())
	if out, code := cmds.ExecuteContext(mcp, e.App, []string{"config", "set", key, "on"}); code != cmds.ExitError || !strings.Contains(out, "only the player") {
		t.Fatalf("MCP on: %d %s", code, out)
	}
	e.MustRun("config", "set", key, "on")
	if got := e.App.Store.Meta("cfg:" + key); got != "on:3" || cmds.Setting(e.App, key) != "on" {
		t.Fatalf("explicit consent: %q", got)
	}
	if cmds.Setting(e.App, "usage.ping") != "on" {
		t.Fatal("the combined choice did not enable the daily count")
	}
	if err := cmds.SetSetting(e.App, "usage.ping", "off"); err == nil {
		t.Fatal("the legacy key changed a count controlled by the combined switch")
	}
	if out, code := cmds.ExecuteContext(mcp, e.App, []string{"config", "set", key, "off"}); code != cmds.ExitOK || cmds.Setting(e.App, key) != "off" {
		t.Fatalf("MCP off: %d %s", code, out)
	}
	if cmds.Setting(e.App, "usage.ping") != "off" {
		t.Fatal("the combined choice did not disable the daily count")
	}
}
