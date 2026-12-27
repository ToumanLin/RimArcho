package view_test

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/deps"
	"github.com/ToumanLin/RimArcho/internal/feedback"
	"github.com/ToumanLin/RimArcho/internal/netcfg"
	"github.com/ToumanLin/RimArcho/internal/selfupdate"
	"github.com/ToumanLin/RimArcho/internal/testkit"
	"github.com/ToumanLin/RimArcho/internal/view"
)

// rule16214Section is the Settings section with key, wherever it sits.
func rule16214Section(t *testing.T, groups []view.SettingGroup, key string) view.SettingGroup {
	t.Helper()
	for _, s := range view.SettingSections(groups) {
		if s.Key == key {
			return s
		}
	}
	t.Fatalf("no section %q", key)
	return view.SettingGroup{}
}

// rule16214Item is the section's row whose argv sets key, or whose Key or Label is key.
func rule16214Item(t *testing.T, g view.SettingGroup, key string) (int, view.SettingItem) {
	t.Helper()
	for i, it := range g.Items {
		if it.Key == key || it.Label == key || len(it.Argv) > 2 && it.Argv[0] == "config" && it.Argv[2] == key {
			return i, it
		}
	}
	t.Fatalf("section %q has no row %q", g.Key, key)
	return -1, view.SettingItem{}
}

// 16 §2.14: per-Game-Config settings are on the Game Config page, never in Settings; that
// page holds only the per-game rows (name, game folder and version, saves folder, list, Steam
// or exe start, extra arguments) and removing the config; Settings runs no `env` command but
// keeps the Mod folders every Game Config shares.
func TestRule16214PerConfigSettingsLiveOnTheGameConfigPage(t *testing.T) {
	view.SetLang("en")
	e := testkit.New(t)
	e.AddEnv(false)
	b, err := json.Marshal(view.SettingsPage(e.App, nil))
	if err != nil {
		t.Fatal(err)
	}
	if s := string(b); strings.Contains(s, `rgv":["env"`) {
		i := strings.Index(s, `rgv":["env"`)
		t.Fatalf("Settings runs a per-config command: …%s…", s[i:min(len(s), i+60)])
	}
	st, err := e.App.Loadout()
	if err != nil {
		t.Fatal(err)
	}
	var remove bool
	var labels []string
	for _, g := range view.EnvGroups(e.App, st) {
		for _, it := range g.Items {
			labels = append(labels, it.Label)
			for _, a := range it.Actions {
				remove = remove || len(a.Argv) == 3 && a.Argv[0] == "env" && a.Argv[1] == "remove"
			}
		}
	}
	if !remove {
		t.Fatal("the Game Config page has no remove")
	}
	// only per-game rows: name, game folder (and version), saves, list, start, extra arguments, remove
	if got := strings.Join(labels, "|"); got != "Name|Game folder|Saves folder|Mod list|Start the game through|Extra arguments|Remove game config" {
		t.Fatalf("Game Config page rows: %s", got)
	}
	folders := rule16214Section(t, view.SettingsPage(e.App, nil), view.GroupFolders)
	rule16214Item(t, folders, "Add another mod folder")
}

// 16 §2.14 "Layout": each group's line states its facts: About the version, Interface the
// language, theme and size, Updates the community data and interval, Accounts and network
// SteamCMD, the proxy and the Mod facts switch, Folders and storage the folder count and
// database size, Tools Archo Monitor and each tool's version.
func TestRule16214GroupFacts(t *testing.T) {
	view.SetLang("en")
	e, _, _ := shellEnv(t)
	e.MustRun("config", "set", "ui.theme", "dark")
	e.MustRun("config", "set", "ui.zoom", "125")
	want := map[string][]string{
		view.GroupAbout:     {"Development version"},
		view.GroupInterface: {"English", "Dark", "125%"},
		view.GroupUpdates:   {"Community data", "intervals"},
		view.GroupAccounts:  {"SteamCMD:", "Proxy:", "Mod facts"},
		view.GroupFolders:   {"folders", "Database "},
		view.GroupTools:     {"Archo Monitor", "todds", "SteamCMD"},
	}
	seen := 0
	for _, g := range view.SettingsPage(e.App, nil) {
		facts, ok := want[g.Key]
		if !ok {
			continue
		}
		seen++
		if len(g.Summary) != len(facts) {
			t.Errorf("%s: %d facts %q, want %d", g.Key, len(g.Summary), g.Summary, len(facts))
			continue
		}
		for i, f := range facts {
			if !strings.Contains(g.Summary[i], f) {
				t.Errorf("%s fact %d: %q lacks %q", g.Key, i, g.Summary[i], f)
			}
		}
	}
	if seen != len(want) {
		t.Fatalf("%d of %d groups", seen, len(want))
	}
}

// 16 §2.14 "About": the install confirmation names the version and size, that the program
// files are replaced, RimArcho restarts and the data is unchanged; a check that found nothing
// says "RimArcho is up to date"; a release without checksums says "download it from the
// release page" and offers no automatic install; a development build says it is not updated and has no
// buttons.
func TestRule16214SelfUpdateRowWording(t *testing.T) {
	view.SetLang("en")
	e := testkit.New(t)
	e.App.SelfVersion = "dev"
	if it := view.SelfUpdateItem(e.App); it.ValueNote != "Development builds are not updated" || len(it.Actions) != 0 {
		t.Fatalf("dev build: %+v", it)
	}
	e.App.SelfVersion = "1.0.0"
	rule16214Record := func(r *selfupdate.Release, state string) {
		b, err := json.Marshal(app.SelfUpdate{Checked: time.Now(), Release: r, State: state})
		if err != nil {
			t.Fatal(err)
		}
		if err := e.App.Store.SetMeta("self-update", string(b)); err != nil {
			t.Fatal(err)
		}
	}
	rule16214Record(nil, "up to date")
	if it := view.SelfUpdateItem(e.App); it.ValueNote != "RimArcho is up to date" || len(it.Actions) == 0 || it.Actions[0].Argv[1] != "--check" {
		t.Fatalf("up to date: %+v", it)
	}
	if !e.App.SelfUpdateInstallable() {
		t.Skip("this test program cannot be updated in place (macOS: not inside RimArcho.app); the row says how to update")
	}
	zip := selfupdate.Asset{Name: selfupdate.ZipName("1.0.1", "windows", "amd64"), URL: "https://example.invalid/r.zip", Size: 12 << 20}
	rule16214Record(&selfupdate.Release{Version: "1.0.1", Zip: zip}, "new version available")
	it := view.SelfUpdateItem(e.App)
	if !strings.Contains(it.ValueNote, "Download it from the release page") {
		t.Fatalf("no checksums: %+v", it)
	}
	for _, a := range it.Actions {
		if a.Pick != "zip" && (a.Confirm != "" || len(a.Argv) == 1 && a.Argv[0] == "update") {
			t.Fatalf("no checksums still offers an install: %+v", it.Actions)
		}
	}
	rule16214Record(&selfupdate.Release{Version: "1.0.1", Zip: zip, Sum: selfupdate.Asset{Name: "sums", URL: "https://example.invalid/sums"}}, "new version available")
	it = view.SelfUpdateItem(e.App)
	if len(it.Actions) == 0 {
		t.Fatalf("no install: %+v", it)
	}
	c := it.Actions[0].Confirm
	for _, part := range []string{"1.0.1", view.SizeText(12 << 20), "replace the program files", "restart RimArcho", "User data is not changed"} {
		if !strings.Contains(c, part) {
			t.Errorf("the install confirmation lacks %q: %q", part, c)
		}
	}
}

// 16 §2.14 "Accounts": signing out of the managed SteamCMD is confirmed with a text saying
// that, if Steam is offline or the sign-out fails, the local login caches of all accounts in
// that SteamCMD are forgotten.
func TestRule16214SteamSignOutConfirmation(t *testing.T) {
	view.SetLang("en")
	e, _, _ := shellEnv(t)
	e.App.SteamCMDNoPath = true
	exe := filepath.Join(e.App.LocalDir(), "steamcmd", deps.SteamCMDExecutable())
	e.WriteFile(exe, "offline fixture")
	if err := e.App.Store.SetMeta("cfg:steamcmd.account", "dummyPlayer"); err != nil {
		t.Fatal(err)
	}
	h := sha256.Sum256([]byte(strings.ToLower(exe) + "\x00" + "dummyPlayer"))
	if err := e.App.Store.SetMeta("account:steamcmd:"+hex.EncodeToString(h[:])+":", `{"loggedIn":true,"state":"signed in"}`); err != nil {
		t.Fatal(err)
	}
	steam := view.AccountGroup(e.App).Items[0]
	var confirm string
	for _, a := range steam.Actions {
		if len(a.Argv) == 3 && a.Argv[2] == "logout" {
			confirm = a.Confirm
		}
	}
	for _, part := range []string{"offline", "forgets", "local login cache for all accounts"} {
		if !strings.Contains(confirm, part) {
			t.Fatalf("sign-out confirmation lacks %q: %q (%+v)", part, confirm, steam)
		}
	}
}

// 16 §2.14 "Network": the GitHub mirror is automatic by default; its hover names the built-in
// mirrors and says RimArcho's updates are checked against GitHub's checksum, never a mirror's.
func TestRule16214MirrorHover(t *testing.T) {
	view.SetLang("en")
	e := testkit.New(t)
	_, m := rule16214Item(t, view.NetworkGroup(e.App), "network.github_mirror")
	if m.Value != "automatic" {
		t.Fatalf("mirror default: %+v", m)
	}
	for _, mirror := range netcfg.AutoMirrors {
		if !strings.Contains(m.Hover, netcfg.MirrorHost(mirror)) {
			t.Errorf("hover lacks %s: %q", netcfg.MirrorHost(mirror), m.Hover)
		}
	}
	if !strings.Contains(m.Hover, "checked against GitHub's checksum, never one from an automatic mirror") {
		t.Fatalf("hover: %q", m.Hover)
	}
}

// 16 §2.14 "Privacy": "share public Mod facts" is unchosen (off) by default; with automatic
// checks off its line reads "Nothing is sent while automatic checks are off."
func TestRule16214FactsShareQuietWhenChecksOff(t *testing.T) {
	view.SetLang("en")
	e := testkit.New(t)
	if it := view.FactsShareItem(e.App); it.Value == "on" || strings.Contains(it.Note, "Nothing is sent") {
		t.Fatalf("default: %+v", it)
	}
	e.MustRun("config", "set", "updates.auto", "off")
	if it := view.FactsShareItem(e.App); it.Note != "Nothing is sent while automatic checks are off." {
		t.Fatalf("checks off: %+v", it)
	}
}

// 16 §2.14 "Folders": without a Workshop folder its row comes before the add rows, offering
// "Use it" for one found in a Steam library; an added Mod folder's "remove" is confirmed and
// leaves its files; the add-a-SteamCMD and add-another-Mod-folder rows come last before
// "Game installs".
func TestRule16214FolderRows(t *testing.T) {
	view.SetLang("en")
	e := testkit.New(t)
	extra := filepath.Join(e.Root, "extra-mods")
	e.WriteMod(filepath.Join(extra, "X"), testkit.Sample("tester.x", "X"))
	e.MustRun("folder", "add", "extra", extra)
	folders := rule16214Section(t, view.SettingsPage(e.App, nil), view.GroupFolders)
	ws, w := rule16214Item(t, folders, "Workshop folder")
	if w.Value != "" || len(w.Actions) != 1 || w.Actions[0].Label != "Use it" || strings.Join(w.Actions[0].Argv, " ") != "folder add workshop "+e.Workshop {
		t.Fatalf("Workshop row: %+v", w)
	}
	n := len(folders.Items)
	if folders.Items[n-3].Label != "Add a SteamCMD folder" || folders.Items[n-2].Label != "Add another mod folder" || folders.Items[n-1].Key != "folders.game" || ws >= n-3 {
		t.Fatalf("rows: %+v", folders.Items)
	}
	var remove *view.SettingAction
	for _, it := range view.FolderGroup(e.App).Items {
		if it.Value == extra {
			remove = &it.Actions[0]
		}
	}
	if remove == nil || remove.Argv[1] != "remove" || !strings.Contains(remove.Confirm, "Its files stay where they are") {
		t.Fatalf("remove: %+v", remove)
	}
	e.MustRun(remove.Argv...)
	if _, err := os.Stat(filepath.Join(extra, "X", "About", "About.xml")); err != nil {
		t.Fatalf("removing the folder touched its files: %v", err)
	}
}

// 16 §2.14 "Game log": the rows are "Add Archo Monitor to lists", the installed Monitor (when
// one is), "Back up newest save at launch" (on by default, keeping the last 5 copies) and,
// last, "Check files automatically" (analysis.auto).
func TestRule16214GameLogRows(t *testing.T) {
	view.SetLang("en")
	e := testkit.New(t)
	log := rule16214Section(t, view.SettingsPage(e.App, nil), view.GroupLog)
	last := log.Items[len(log.Items)-1]
	if last.Argv[2] != "analysis.auto" || log.Items[0].Argv[2] != "monitor.default" {
		t.Fatalf("order: %+v", log.Items)
	}
	_, saves := rule16214Item(t, log, "saves.launch_copy")
	if saves.Value != "on" || app.LaunchCopyKeep != 5 || !strings.Contains(saves.Hover, "last 5 copies") {
		t.Fatalf("launch copy: %+v", saves)
	}
}

// 16 §2.14 "Folders": a fold's size is what the database recorded for its rows, never a walk
// of the folders; with nothing recorded there is no size.
func TestRule16214FoldSizeIsRecordedNeverWalked(t *testing.T) {
	view.SetLang("en")
	e := testkit.New(t)
	e.AddEnv(false)
	big := make([]byte, 1<<20)
	for _, dir := range []string{e.Workshop, filepath.Join(e.Game, "Mods"), e.App.LocalDir()} {
		e.WriteFile(filepath.Join(dir, "rule16214-big.bin"), string(big))
	}
	for _, f := range view.DirectoryGroup(e.App).Folds {
		if f.Size != "" {
			t.Fatalf("fold %s has a size with nothing recorded: %+v", f.Key, f)
		}
	}
}

// 16 §2.14 "My reports": feedback.replies off turns checking off; the list still shows the
// last answers, but an unseen reply no longer puts a dot anywhere.
func TestRule16214RepliesOffKeepsAnswersWithoutDot(t *testing.T) {
	view.SetLang("en")
	e := testkit.New(t)
	var down atomic.Bool
	var asked atomic.Int32
	t.Setenv("RIMARCHO_FEEDBACK_RELAY", relay(t, &down, &asked))
	view.RecordFeedbackSent(e.App, feedback.Sent{Number: 7, Token: "tok7"}, "Crash")
	if r := view.CheckFeedbackReplies(context.Background(), e.App); r.Unseen != 1 {
		t.Fatalf("on: %+v", r)
	}
	e.MustRun("config", "set", "feedback.replies", "off")
	n := asked.Load()
	r := view.CheckFeedbackReplies(context.Background(), e.App)
	if asked.Load() != n || !r.Off || r.Unseen != 0 || len(r.Reports) != 1 || len(r.Reports[0].Replies) != 1 || r.Reports[0].Unseen {
		t.Fatalf("off: %+v", r)
	}
}
