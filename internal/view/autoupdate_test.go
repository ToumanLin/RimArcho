package view_test

import (
	"encoding/json"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/deps"
	"github.com/ToumanLin/RimArcho/internal/modchanges"
	"github.com/ToumanLin/RimArcho/internal/view"
)

func TestAutomaticSettingsOnlyControlsAndHumanIntervals(t *testing.T) {
	defer view.SetLang("en")
	e, _, _ := shellEnv(t)
	for _, lang := range []string{"en", "zh"} {
		view.SetLang(lang)
		for _, preset := range []struct {
			value  string
			en, zh [3]string
		}{
			{"normal", [3]string{"daily", "weekly", "every 4 hours"}, [3]string{"每天", "每周", "每 4 小时"}},
			{"frequent", [3]string{"every 12 hours", "twice a week", "every 2 hours"}, [3]string{"每 12 小时", "每周两次", "每 2 小时"}},
			{"relaxed", [3]string{"every 2 days", "every 2 weeks", "every 8 hours"}, [3]string{"每 2 天", "每 2 周", "每 8 小时"}},
		} {
			intervals := preset.en
			if lang == "zh" {
				intervals = preset.zh
			}
			e.MustRun("config", "set", "updates.interval", preset.value)
			g := view.AutomaticGroup(e.App)
			if len(g.Items) != 2 || g.Items[0].Label != view.T("Update source") || g.Items[1].Label != view.T("Check interval") || strings.Contains(g.Note, "LoversLab") {
				t.Fatal(g)
			}
			if !reflect.DeepEqual(g.Items[0].Choices, []string{"auto", "github"}) || g.Items[0].Value != "auto" || g.Items[0].Note != "" {
				t.Fatal(g.Items[0])
			}
			want := view.Tf("While RimArcho is open: check mods, community data and RimArcho %s, tools %s.", intervals[0], intervals[1]) + " " + view.T("Mod, tool and RimArcho updates install only on click.")
			if g.Note != want {
				t.Fatalf("%s/%s: %s, want %s", lang, preset.value, g.Note, want)
			}
			if err := e.App.Store.SetMeta("account:loverslab:enabled", "true"); err != nil {
				t.Fatal(err)
			}
			if note := view.AutomaticGroup(e.App).Note; !strings.Contains(note, view.Tf("Check the LoversLab login %s.", intervals[2])) {
				t.Fatal(note)
			}
			if err := e.App.Store.SetMeta("account:loverslab:enabled", "false"); err != nil {
				t.Fatal(err)
			}
		}
	}
	view.SetLang("zh")
	if got := view.AboutGroup(e.App).Items[1].ChoiceLabels; !reflect.DeepEqual(got, []string{"开", "关"}) {
		t.Fatal(got)
	}
	for _, g := range view.SettingSections(view.SettingsPage(e.App, nil)) {
		for _, it := range g.Items {
			if reflect.DeepEqual(it.Choices, []string{"on", "off"}) && !reflect.DeepEqual(it.ChoiceLabels, []string{"开", "关"}) {
				t.Fatal(it)
			}
		}
	}
}

func TestAutomaticDatesBelongToTheirSubjects(t *testing.T) {
	defer view.SetLang("en")
	e, _, _ := shellEnv(t)
	e.App.SteamCMDNoPath = true
	e.WriteFile(filepath.Join(e.App.LocalDir(), deps.SteamCMD, deps.SteamCMDExecutable()), "synthetic tool")
	seed := func(key string, value any) {
		b, err := json.Marshal(value)
		if err != nil {
			t.Fatal(err)
		}
		if err := e.App.Store.SetMeta(key, string(b)); err != nil {
			t.Fatal(err)
		}
	}
	for _, kind := range app.AutomaticKinds {
		seed("automatic:"+kind, app.AutomaticStatus{Kind: kind, Checked: e.Now(), Completed: e.Now(), Pending: 1})
	}
	seed("tool-update:"+deps.SteamCMD, app.ToolUpdate{Name: deps.SteamCMD, Checked: e.Now(), Latest: "2345", Pending: true, Compatible: true})
	for _, lang := range []string{"zh", "en"} {
		view.SetLang(lang)
		date := view.Tf("Last checked %s", e.App.FormatTime(e.Now()))
		for _, g := range view.SettingSections(view.SettingsPage(e.App, nil)) {
			switch g.Title {
			case view.T("Updates"):
				if strings.Contains(g.Note, date) || len(g.Items) != 2 {
					t.Fatal(g)
				}
			case view.T("External tools"), view.T("Community data"):
				if g.Note != date {
					t.Fatal(g)
				}
			}
		}
		found := false
		for _, it := range view.DependencyGroup(e.App).Items {
			if it.Label == "SteamCMD" {
				found = true
				if it.ValueNote != view.Tf("New version available: %s", "2345") {
					t.Fatal(it)
				}
			}
		}
		if !found {
			t.Fatal("missing SteamCMD")
		}
		if line, signedIn := view.LoversLabLine(e.App); line != "" || signedIn || view.AccountGroup(e.App).Items[1].Note != "" {
			t.Fatal("unconfigured account status", line, signedIn)
		}
		st, err := e.App.Loadout()
		if err != nil {
			t.Fatal(err)
		}
		p, err := view.BuildSubscriptions(e.App, st, modchanges.Opts{})
		if err != nil || p.Sources[3].Account != "" {
			t.Fatal(p, err)
		}
		if err := e.App.Store.SetMeta("account:loverslab:enabled", "true"); err != nil {
			t.Fatal(err)
		}
		if note := view.AccountGroup(e.App).Items[1].Note; !strings.Contains(note, date) {
			t.Fatal(note)
		}
		if err := e.App.Store.SetMeta("account:loverslab:enabled", "false"); err != nil {
			t.Fatal(err)
		}
	}
}

// TestRule16214InterruptedCheckNamed: a Settings row that shows when an automatic check last
// ran also says when its last run was cut off (a window closed or killed mid-check, the
// record's lease over 30 minutes old), as `archo status` does; a check still running says
// nothing more (16 §2.14).
func TestRule16214InterruptedCheckNamed(t *testing.T) {
	defer view.SetLang("en")
	e, _, _ := shellEnv(t)
	seed := func(kind string, lease time.Time) {
		b, err := json.Marshal(app.AutomaticStatus{Kind: kind, Checked: e.Now().Add(-48 * time.Hour), State: "checking", Lease: lease.Format(time.RFC3339Nano)})
		if err != nil {
			t.Fatal(err)
		}
		if err := e.App.Store.SetMeta("automatic:"+kind, string(b)); err != nil {
			t.Fatal(err)
		}
	}
	if err := e.App.Store.SetMeta("account:loverslab:enabled", "true"); err != nil {
		t.Fatal(err)
	}
	started := e.Now().Add(-time.Hour)
	for _, kind := range []string{"data", "tools", "session"} {
		seed(kind, started)
	}
	for _, lang := range []string{"zh", "en"} {
		view.SetLang(lang)
		last := view.Tf("Last checked %s", e.App.FormatTime(e.Now().Add(-48*time.Hour)))
		cut := view.Tf("Check interrupted (started %s)", e.App.FormatTime(started))
		for _, note := range []string{view.CommunityDataGroup(e.App).Note, view.DependencyGroup(e.App).Note} {
			if note != last+"  "+cut {
				t.Fatalf("%s: %q, want %q", lang, note, last+"  "+cut)
			}
		}
		if note := view.AccountGroup(e.App).Items[1].Note; !strings.HasSuffix(note, last+"  "+cut) {
			t.Fatalf("%s: LoversLab %q", lang, note)
		}
	}
	// a check another window is running now is not interrupted
	seed("data", e.Now().Add(-5*time.Minute))
	if note := view.CommunityDataGroup(e.App).Note; strings.Contains(note, "interrupted") {
		t.Fatal(note)
	}
}

func TestCheckResultsShowUpdates(t *testing.T) {
	view.SetLang("en")
	if got := view.UpdateCheckResult(0, "stored data kept"); got != "Data update failed. Kept existing data." {
		t.Fatal(got)
	}
	defer view.SetLang("en")
	for _, lang := range []string{"zh", "en"} {
		view.SetLang(lang)
		for _, state := range []string{"check complete", "up to date"} {
			if got := view.AutomaticResult(app.AutomaticStatus{State: state, Pending: 1}); got != view.T("1 update available") {
				t.Fatal(got)
			}
			if got := view.AutomaticResult(app.AutomaticStatus{State: state, Pending: 3}); got != view.Tf("%d updates available", 3) {
				t.Fatal(got)
			}
			if got := view.AutomaticResult(app.AutomaticStatus{State: state}); got != view.T("Everything is up to date") {
				t.Fatal(got)
			}
		}
		if got := view.AutomaticResult(app.AutomaticStatus{State: "check unavailable offline", Pending: 3}); got != view.T("check unavailable offline") {
			t.Fatal("failure hidden", got)
		}
		const path = `D:\synthetic\cache\backup`
		message := "community data rollback failed; backups kept at " + path + ": synthetic failure"
		want := message
		if lang == "zh" {
			want = "未能恢复社区数据，旧文件保留在 " + path + "：synthetic failure"
		}
		if got := view.Text(message); got != want {
			t.Fatal(got)
		}
	}
}

func TestAboutSettingsOrderAndUniqueControls(t *testing.T) {
	e, _, _ := shellEnv(t)
	defer view.SetLang("en")
	for _, lang := range []string{"en", "zh"} {
		view.SetLang(lang)
		groups := view.SettingSections(view.SettingsPage(e.App, nil))
		if groups[0].Key != view.GroupAbout || groups[0].Title != "RimArcho" || len(groups[0].Items) != 2 { // version, automatic checks (16 §2.14); the usage count and Mod facts are on Settings › accounts and network › privacy; feedback moved to the sidebar (16 §2.1), community to Feedback (§2.14)
			t.Fatal(groups[0])
		}
		counts := map[string]int{}
		for _, g := range groups {
			if g.Title == view.T("community") {
				t.Fatal("duplicate community group", g)
			}
			for _, it := range g.Items {
				if it.Key == "archo.version" {
					counts["version"]++
				}
				if strings.Join(it.Argv, " ") == "config set updates.auto {}" {
					counts["auto"]++
					if g.Key != view.GroupAbout {
						t.Fatal(g)
					}
				}
				for _, action := range it.Actions {
					if strings.Join(action.Argv, " ") == "update --check" {
						counts["check"]++
					}
				}
			}
		}
		if counts["version"] != 1 || counts["auto"] != 1 || counts["check"] > 1 {
			t.Fatal(counts)
		}
		// the community links are the Feedback page's; Chinese adds the QQ group to copy
		links := view.CommunityLinks()
		if len(links) < 2 || links[0].Label != "Discord" || links[0].URL != "https://discord.gg/HF2GVyurQs" || links[1].Label != "GitHub" {
			t.Fatal(links)
		}
		if qq := len(links) == 3 && links[2].Copy == "1042873484" && links[2].URL == ""; qq != (lang == "zh") {
			t.Fatal(lang, links)
		}
	}
}
