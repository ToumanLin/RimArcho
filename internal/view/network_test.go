package view_test

import (
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/netcfg"
	"github.com/ToumanLin/RimArcho/internal/testkit"
	"github.com/ToumanLin/RimArcho/internal/view"
)

// 16 §2.14, 17 §2.2: Settings › network holds the proxy and the GitHub mirror; config set
// checks them and the process's requests follow at once.
func TestNetworkSettings(t *testing.T) {
	e := testkit.New(t)
	t.Cleanup(func() { netcfg.Configure(netcfg.Settings{}) })
	// Never set: system proxy with fallback, automatic mirrors (17 §2.2).
	if out := e.MustRun("config", "get", "network.github_mirror"); !strings.Contains(out, "auto") {
		t.Fatalf("default mirror: %s", out)
	}
	if m := networkGroup(t, e).Items[1]; m.Value != "automatic" || *m.EditValue != "auto" || !strings.Contains(m.Hover, "gh-proxy.com") {
		t.Fatalf("default mirror row: %+v", m)
	}
	// The proxy reads in the interface's language, and its box still edits the setting's own word.
	view.SetLang("zh")
	g := view.NetworkGroup(e.App)
	view.SetLang("en")
	if p := g.Items[0]; p.Value != "\u8ddf\u968f\u7cfb\u7edf" || *p.EditValue != "system" || g.Summary[0] != "\u4ee3\u7406\uff1a\u8ddf\u968f\u7cfb\u7edf" {
		t.Fatalf("proxy in Chinese: %+v, %q", p, g.Summary)
	}
	for _, bad := range [][]string{{"network.proxy", "on"}, {"network.proxy", "ftp://x:1"}, {"network.github_mirror", "gh-proxy.org"}} {
		if _, code := e.Run(append([]string{"config", "set"}, bad...)...); code != 2 {
			t.Errorf("config set %v: exit %d", bad, code)
		}
	}
	e.MustRun("config", "set", "network.proxy", "socks5://127.0.0.1:7891")
	e.MustRun("config", "set", "network.github_mirror", "https://gh-proxy.org/")
	if got := netcfg.Describe("https://github.com/"); got != "127.0.0.1:7891" {
		t.Fatalf("the proxy is not in use: %q", got)
	}
	net := networkGroup(t, e)
	count := 3
	if runtime.GOOS == "windows" && runtime.GOARCH == "amd64" {
		count++
		status := view.WorkshopEngineStatus(e.App)
		if status == "" || net.Items[3].Note != status || net.Items[0].Key != "network.proxy" {
			t.Fatalf("the engine row does not say whether RSC runs: %q %+v", status, net.Items)
		}
		if row := net.Items[3]; row.Key != "workshop.engine" || row.Details == nil || !strings.Contains(row.Details.Text, "system") || row.Value != "connector" || !slices.Equal(row.Choices, []string{"steamcmd", "connector"}) {
			t.Fatal(row)
		}
		e.MustRun("config", "set", "workshop.engine", "steamcmd")
		if row := networkGroup(t, e).Items[3]; row.Value != "steamcmd" || row.Note != "" {
			t.Fatal("connector choice lost")
		}
	}
	if len(net.Items) != count {
		t.Fatalf("network group: %+v", net)
	}
	if p := net.Items[0]; p.Value != "socks5://127.0.0.1:7891" || !strings.Contains(p.ValueNote, "through 127.0.0.1:7891") {
		t.Errorf("proxy row: %+v", p)
	}
	if m := net.Items[1]; m.Value != "https://gh-proxy.org/" || strings.Join(m.Argv, " ") != "config set network.github_mirror {}" {
		t.Errorf("mirror row: %+v", m)
	}
	// off never uses one; empty goes back to the default, auto.
	e.MustRun("config", "set", "network.github_mirror", "off")
	if m := networkGroup(t, e).Items[1]; m.Value != "off" {
		t.Fatalf("off: %+v", m)
	}
	e.MustRun("config", "set", "network.github_mirror", "")
	if out := e.MustRun("config", "get", "network.github_mirror"); strings.Contains(out, "gh-proxy") || !strings.Contains(out, "auto") {
		t.Fatalf("mirror not cleared: %s", out)
	}
	e.MustRun("config", "set", "network.proxy", "off")
	if got := netcfg.Describe("https://github.com/"); got != "direct" {
		t.Fatalf("off: %q", got)
	}
}

func TestNetworkFallbackSettings(t *testing.T) {
	e := testkit.New(t)
	t.Cleanup(func() { netcfg.Configure(netcfg.Settings{}) })
	for _, value := range []string{"", "on", "off"} {
		if value != "" {
			e.MustRun("config", "set", "network.fallback", value)
		}
		row := networkGroup(t, e).Items[2]
		if row.Key != "network.fallback" || row.Label != "Fallback network" || row.Edit != "choice" || row.Value != value ||
			!slices.Equal(row.Choices, []string{"on", "off"}) || !slices.Equal(row.Argv, []string{"config", "set", "network.fallback", "{}"}) {
			t.Fatalf("value %q: %+v", value, row)
		}
		wantNote := "Backup route for GitHub, with diagnostics only on fallback. Also sends a daily usage count."
		if value == "" {
			wantNote = "GitHub fallback stays available. No diagnostics or count until On is chosen."
		}
		if row.Note != wantNote {
			t.Errorf("value %q: note %q, want %q", value, row.Note, wantNote)
		}
		if row.Details == nil || !strings.Contains(row.Details.Text, `"kind": "ping"`) {
			t.Fatal("missing daily usage preview under the combined switch")
		}
		if got := row.ValueNote == "Not chosen"; got != (value == "") {
			t.Errorf("value %q: state label %q", value, row.ValueNote)
		}
	}
}

func networkGroup(t *testing.T, e *testkit.Env) *view.SettingGroup {
	t.Helper()
	for _, g := range view.SettingSections(view.SettingsPage(e.App, nil)) {
		if g.Title == "Network" {
			return &g
		}
	}
	t.Fatal("no network group")
	return nil
}

// 17 §2.2: the route names in the player's words.
func TestRouteText(t *testing.T) {
	for in, want := range map[string]string{"direct": "direct", "proxy 127.0.0.1:7890": "through proxy 127.0.0.1:7890", "mirror gh-proxy.com": "through mirror gh-proxy.com"} {
		if got := view.RouteText(in); got != want {
			t.Errorf("%s: %s", in, got)
		}
	}
	got := view.Humanize(nil, `Get "https://steamcommunity.com/x": dial tcp: i/o timeout (tried direct, proxy 127.0.0.1:7890; `+netcfg.SteamHint+`; or set a proxy)`)
	if !strings.HasPrefix(got, "Couldn't reach Steam.") || !strings.HasSuffix(got, "dial tcp: i/o timeout") {
		t.Errorf("Steam hint: %s", got)
	}
}

// 17 §2.2: a Steam site no route reached gives the accelerator advice in the player's
// language wherever a Workshop page or its change notes are shown (S13, VM round 2026-12-24:
// the details showed the English advice in a Chinese window).
func TestSteamAdviceInTheDetails(t *testing.T) {
	defer view.SetLang("en")
	view.SetLang("zh")
	e := testkit.New(t)
	advice := view.T("Couldn't reach Steam. With a game accelerator (UU, Xiaoheihe, Watt Toolkit), turn on its Steam Community acceleration, or set a proxy in Settings › Network.")
	state := "Steam unreachable: no answer within 10s (" + netcfg.SteamHint + "; or set a proxy)"
	d, lang := &view.DetailData{Desc: &app.Description{}}, &view.DetailData{Desc: &app.Description{}}
	d.Desc.WorkshopState, lang.Desc.WorkshopState, lang.Desc.WorkshopLangState = state, "cached", state
	for name, got := range map[string]string{
		"page":        view.DescNote(d),
		"translation": view.DescNote(lang),
		"notes":       view.BuildChangeNotes(e.App, &app.ChangeNotes{Source: "workshop", State: state}).Say,
	} {
		if !strings.Contains(got, advice) || !strings.HasSuffix(got, "  no answer within 10s") || strings.Contains(got, "accelerator") {
			t.Errorf("%s: %s", name, got)
		}
	}
}
