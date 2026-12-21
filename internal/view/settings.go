package view

import (
	"errors"
	"fmt"
	"github.com/ToumanLin/RimArcho/internal/env"
	"runtime"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/buildinfo"
	"github.com/ToumanLin/RimArcho/internal/cmds"
	"github.com/ToumanLin/RimArcho/internal/deps"
	"github.com/ToumanLin/RimArcho/internal/netcfg"
	"github.com/ToumanLin/RimArcho/internal/source"
)

// The settings page (16 §2.14): every item is a value and the command that changes it, so the
// interfaces only show and run commands; nothing here has logic of its own.

// SettingItem is one row of the settings page.
type SettingItem struct {
	Key   string `json:"key,omitempty"` // stable identity for rows without a setting command
	Label string `json:"label"`
	Value string `json:"value"`
	// Path markers identify filesystem text independently of editing/status text.
	ValuePath bool     `json:"valuePath,omitempty"`
	NotePaths []string `json:"notePaths,omitempty"`
	// Edit: "directory", "path", "url", "text", "choice", "swatches", "segments" or "picks". The new
	// value replaces {} in Argv; "" has no editor, only Actions.
	Edit string `json:"edit,omitempty"`
	// EditValue separates an editable path from its displayed status/version.
	EditValue *string  `json:"editValue,omitempty"`
	File      bool     `json:"file,omitempty"` // choose a program file rather than a directory
	Choices   []string `json:"choices,omitempty"`
	// ChoiceLabels are the words shown for Choices (same order); empty shows the values.
	ChoiceLabels []string `json:"choiceLabels,omitempty"`
	Argv         []string `json:"argv,omitempty"`
	MoveArgv     []string `json:"moveArgv,omitempty"`
	Directory    string   `json:"directory,omitempty"`
	// Configs: a game folder's Game Configs when several share it; locating it moves them
	// all, and the confirmation names them (03 §6).
	Configs   []string `json:"configs,omitempty"`
	Note      string   `json:"note,omitempty"`
	Hover     string   `json:"hover,omitempty"`
	ValueNote string   `json:"valueNote,omitempty"`
	// Emph are words in Value the GUI sets apart (Settings › ignored warnings: the Mods'
	// names, so two rows of one kind differ at a glance).
	Emph []string `json:"emph,omitempty"`
	// Custom labels a last swatch that picks any #rrggbb colour, which Value may then be
	// (16 §2.14 accent colour); empty offers only Choices.
	Custom string `json:"custom,omitempty"`
	// URL: the value is a web page; the interfaces open it in the browser (Community, 16 §2.14).
	URL     string          `json:"url,omitempty"`
	Links   []CommunityLink `json:"links,omitempty"`
	Actions []SettingAction `json:"actions,omitempty"`
	// PickNotes: for Edit "picks" (an ordered choice of several, Value comma-separated), a
	// note per choice, "" for none (Archo's quick buttons: what writes game files).
	PickNotes []string `json:"pickNotes,omitempty"`
	// PickMax: how many a "picks" row may hold.
	PickMax int `json:"pickMax,omitempty"`
	// Disk: the folder's drive, free of total, for the GUI's meter (16 §7 principle 9)
	Disk *DiskMeter `json:"disk,omitempty"`
	// Rel: a Folders row's folder under its fold's root (FolderFold), shown in its place.
	Rel string `json:"rel,omitempty"`
	// Quiet draws the actions as text links (Settings › accounts and network › privacy's ID row, 16 §2.14).
	Quiet bool `json:"quiet,omitempty"`
	// Details fold under the row (16 §3.1 rule 7): RimArcho's release notes.
	Details *SettingDetails `json:"details,omitempty"`
}

// SettingDetails is text folded under a row: Summary opens it, Link is where it came from.
type SettingDetails struct {
	Summary string `json:"summary"`
	Text    string `json:"text"`
	Link    string `json:"link,omitempty"`
}

// SettingAction is a button: a command, confirmed first when Confirm is set.
type SettingAction struct {
	Input   *string  `json:"input,omitempty"`
	Label   string   `json:"label"`
	Argv    []string `json:"argv"`
	Confirm string   `json:"confirm,omitempty"`
	Task    string   `json:"task,omitempty"`
	Pending string   `json:"pending,omitempty"`
	// URL opens a web page instead of running Argv; Note sits beside the button and Copy is
	// what its copy icon copies (the manual RimArcho update's share and password, 17 §5.1).
	// Copy without URL makes the button copy it and run nothing; Argv is then only what the
	// TUI shows (the MCP client configuration, 14 §4).
	URL  string `json:"url,omitempty"`
	Note string `json:"note,omitempty"`
	Copy string `json:"copy,omitempty"`
	// Pick "zip": the player chooses a downloaded file, whose path replaces {} in Argv;
	// "folder": the folder RimArcho installs into (an update from a shell folder, 17 §5.1).
	Pick string `json:"pick,omitempty"`
}

// selfUpdateFlags: `--from <zip>` and `--to <folder>`, each at most once, with values.
func selfUpdateFlags(args []string) bool {
	seen := map[string]bool{}
	for i := 0; i < len(args); i += 2 {
		if i+1 >= len(args) || args[i+1] == "" || seen[args[i]] || args[i] != "--from" && args[i] != "--to" {
			return false
		}
		seen[args[i]] = true
	}
	return len(args) > 0
}

// SettingTask identifies commands that queue after confirmation (16 §2.14, 16 §2.16).
func SettingTask(argv []string) string {
	if len(argv) > 0 && argv[0] == "update" {
		if len(argv) == 1 || selfUpdateFlags(argv[1:]) {
			return TaskSelfUpdate
		}
		if len(argv) == 2 && argv[1] == "--check" {
			return TaskSelfCheck
		}
		return ""
	}
	if len(argv) == 3 && argv[0] == "deps" {
		if argv[1] == "remove" {
			return TaskDepRemove
		}
		if argv[1] == "install" {
			return map[string]string{deps.Todds: TaskTodds, deps.SteamCMD: TaskSteamCMD}[argv[2]]
		}
	}
	if len(argv) > 0 && argv[0] == "gc" {
		return TaskGC
	}
	if len(argv) == 2 && argv[0] == "agent" && argv[1] == "install" && buildinfo.AgentOn() {
		return TaskAgentInstall
	}
	if len(argv) < 2 {
		return ""
	}
	return map[string]string{
		"source decompile": TaskSourceDecompile, "source clean": TaskSourceClean,
		"data update": TaskData, "cache clear": TaskCache,
		"db backup": TaskBackup, "db vacuum": TaskVacuum,
		"folder move-to-game-drive": TaskDriveMove,
	}[strings.Join(argv[:2], " ")]
}

// TaskPending is the action's label while this kind runs or waits.
func TaskPending(kind string) string {
	switch kind {
	case TaskSourceDecompile:
		return T("Decompiling…")
	case TaskSubscribe:
		return T("Subscribe")
	case TaskSubscriptionFrom:
		return T("Updating…")
	case TaskSteamCMD, TaskTodds:
		return T("Downloading…")
	case TaskDepRemove:
		return T("Removing…")
	case TaskData:
		return T("Updating…")
	case TaskSelfUpdate, TaskAgentInstall:
		return T("Installing…")
	case TaskSelfCheck:
		return T("Checking…")
	case TaskBackup:
		return T("Backing up…")
	case TaskDriveMove:
		return T("Measuring…")
	case TaskVacuum:
		return T("Compacting…")
	default:
		return T("Clearing…")
	}
}

// SettingGroup is a heading and its rows.
type SettingGroup struct {
	// Key names the group whatever the language (GroupAbout…); Settings groups only.
	Key   string `json:"key,omitempty"`
	Title string `json:"title"`
	// Summary is the GUI list row's muted line (16 §2.14 "Layout"), its facts drawn 12 px
	// apart (§7.3 rule 5); Attention its dot (AttentionNone, AttentionAccent, AttentionAmber);
	// The row is one line: no meter under it (a drive under 10 GB free makes Folders' dot amber).
	Summary   []string `json:"summary,omitempty"`
	Attention string   `json:"attention,omitempty"`
	// Note is said once under the heading instead of on every row.
	Note  string        `json:"note,omitempty"`
	Items []SettingItem `json:"items"`
	// Folds group Folders' directory rows by root in the GUI (16 §2.14); rows in no fold
	// (adding a folder) follow them.
	Folds []FolderFold `json:"folds,omitempty"`
	// Sections: a Settings group made of several (Accounts and network…), each under its own
	// heading with its own key, note and rows; such a group has no Items of its own.
	Sections []SettingGroup `json:"sections,omitempty"`
	// Author and Changelog are About's own sections (16 §2.14), drawn instead of rows.
	Author    *AuthorCard `json:"author,omitempty"`
	Changelog *Changelog  `json:"changelog,omitempty"`
}

// SettingSections are the groups' sections in order: a merged group's sections, any other
// group itself. Rows, notes and keys of the former groups live there.
func SettingSections(groups []SettingGroup) []SettingGroup {
	var out []SettingGroup
	for _, g := range groups {
		if len(g.Sections) > 0 {
			out = append(out, g.Sections...)
		} else {
			out = append(out, g)
		}
	}
	return out
}

// mergeGroups is one Settings group of sections: its key is the first section's, its dot the
// strongest of theirs (amber over the accent).
func mergeGroups(title string, summary []string, sections ...SettingGroup) SettingGroup {
	g := SettingGroup{Key: sections[0].Key, Title: title, Summary: summary, Attention: AttentionNone, Sections: sections}
	for _, s := range sections {
		switch {
		case s.Attention == AttentionAmber:
			g.Attention = AttentionAmber
		case s.Attention == AttentionAccent && g.Attention == AttentionNone:
			g.Attention = AttentionAccent
		}
	}
	return g
}

// EnvRow is an environment on the environment page.
type EnvRow struct {
	List         string `json:"list,omitempty"`
	Installation string `json:"installation"`
	GameID       string `json:"gameID"`
	Name         string `json:"name"`
	Path         string `json:"path"`
	Game         string `json:"game"`            // "1.6.4633  D:\…\RimWorld"
	Build        string `json:"build,omitempty"` // "Proton" (ProtonBadge), also in Installation
	Current      bool   `json:"current"`
}

// GameRow is one game installation on the Game Config page (16 §2.8): the game version on
// this computer and the Game Configs that use it. A detected game no Game Config uses yet
// has Detected set and no Configs.
type GameRow struct {
	Version  string   `json:"version"`         // "1.6" (major.minor), or "" when unknown
	Full     string   `json:"full"`            // "1.6.4633 rev1261"
	Path     string   `json:"path"`            // the game folder
	Build    string   `json:"build,omitempty"` // "Proton" (ProtonBadge)
	Configs  []string `json:"configs,omitempty"`
	Current  bool     `json:"current"` // the Game Config in use plays this game
	Detected bool     `json:"detected,omitempty"`
}

// EnvPage is the environment page: the game installations on this computer, the
// environments, and the current one's game folder, version, launch and saves (what belongs
// to one game, 03 §2; the mod folders every game shares are on the settings page).
type EnvPage struct {
	Games   []GameRow      `json:"games"`
	Envs    []EnvRow       `json:"envs"`
	Groups  []SettingGroup `json:"groups"`
	Notices []string       `json:"notices,omitempty"`
}

// AliasNoticeText is the shared-game-folder notice while the player has not acknowledged it
// (app.AliasNotice), or "".
func AliasNoticeText(a *app.App) string {
	names := a.AliasNotice()
	if len(names) == 0 {
		return ""
	}
	return Tf("These two game configs use the same game folder: %s", strings.Join(names, ", "))
}

// BuildEnvPage builds the environment page.
func BuildEnvPage(a *app.App, st *app.LoadoutState) *EnvPage {
	p := &EnvPage{Groups: EnvGroups(a, st)}
	cur := ""
	if st != nil {
		cur = st.Ix.Env.ID
	}
	p.Envs = environmentRows(a, cur, true)
	p.Games = GameRows(a, cur)
	if text := AliasNoticeText(a); text != "" {
		p.Notices = []string{text}
	}

	return p
}

// EnvGroups are the current environment's game folder, version, launch and saves.
func EnvGroups(a *app.App, st *app.LoadoutState) []SettingGroup {
	if st == nil {
		return nil
	}
	e := st.Ix.Env
	version := e.GameVersion
	if version == "" {
		version = T("Unknown")
	}
	if b := ProtonBadge(e.GameRoot); b != "" {
		version += "  " + b
	}
	current := ""
	if p, _ := a.Store.CurrentPlan(e.ID); p != nil {
		current = p.Name
	}
	return []SettingGroup{{Title: T("This game config"), Items: []SettingItem{
		{Key: "environment.name", Label: T("Name"), Value: e.Name, Edit: "text", Argv: []string{"env", "set", e.Name, "--name", "{}"}},
		{Label: T("Game folder"), Value: e.GameRoot, ValuePath: true, Note: version, Edit: "path", Argv: []string{"env", "set", e.Name, "--game", "{}"}},
		// shared / own / a folder the player chooses (custom: the page asks for the folder,
		// then runs env set --user-data); the folder itself is the note
		{Key: "environment.saves", Label: T("Saves folder"), Value: a.Saves(e), Edit: "choice",
			Choices:      []string{app.SavesShared, app.SavesOwn, app.SavesCustom},
			ChoiceLabels: []string{T("Shared (the game's default folder)"), T("Own folder in RimArcho"), T("Custom folder")},
			Argv:         []string{"env", "set", e.Name, "--saves", "{}"}, Note: e.UserDataRoot, NotePaths: []string{e.UserDataRoot}},
		{Key: "environment.list", Label: T("Mod list"), Value: current},
		{Label: T("Start the game through"), Value: e.Launch, Edit: "choice", Choices: []string{"steam", "direct"}, ChoiceLabels: []string{"Steam", T("The game's own exe")}, Argv: []string{"env", "set", e.Name, "--launch", "{}"}},
		{Label: T("Extra arguments"), Value: app.DisplayLaunchArgs(a.LaunchArgs(e.ID)), Edit: "text", Argv: []string{"env", "set", e.Name, "--launch-args", "{}"}},
		{Key: "environment.remove", Label: T("Remove game config"), Actions: []SettingAction{{Label: T("Remove game config"), Argv: []string{"env", "remove", e.Name}}}},
	}}}
}

// FolderGroup is the settings page's "Mod folders" (03 §2): the folders every environment
// shares. The Workshop folder can be moved; SteamCMD and other folders added and removed;
// RimArcho's own folders (Archo Monitor, the lock library) are shown.
func FolderGroup(a *app.App) SettingGroup {
	g := SettingGroup{Title: T("mod folders")}
	fs, _ := a.Folders()
	counts, _ := a.Store.LiveCounts()
	note := func(s *source.Source) string {
		t := Tf("%d mods", counts[s.ID])
		switch s.Status {
		case source.StatusMissing:
			t += "  " + T("Not there now")
		case source.StatusRebindPending:
			t += "  " + Tf("Move to %s awaits confirmation", s.PendingRoot)
		}
		return t
	}
	var ws *source.Source
	var others []SettingItem
	for _, s := range fs {
		if s.Status == source.StatusRetired {
			continue
		}
		switch {
		case s.Kind == source.Workshop:
			ws = s
		case app.OwnFolder(s):
			continue // listed with relocation controls in DirectoryGroup
		default:
			label := T("Mod folder")
			if s.Kind == source.SteamCMD {
				label = T("SteamCMD folder")
			}
			others = append(others, SettingItem{Label: label, Value: s.Root, ValuePath: true, Note: note(s), NotePaths: []string{s.PendingRoot},
				Actions: []SettingAction{{Label: T("Remove"), Argv: []string{"folder", "remove", s.Ref()},
					Confirm: T("RimArcho forgets this folder. Its files stay where they are.")}}})
		}
	}
	w := SettingItem{Label: T("Workshop folder"), Edit: "path", Argv: []string{"folder", "add", "workshop", "{}"}}
	if ws != nil {
		w.Value, w.Note = ws.Root, note(ws)
		w.ValuePath, w.NotePaths = true, []string{ws.PendingRoot}
	} else if d := a.DetectWorkshop(); d != "" {
		w.Note = Tf("Steam has one at %s", d)
		w.NotePaths = []string{d}
		w.Actions = []SettingAction{{Label: T("Use it"), Argv: []string{"folder", "add", "workshop", d}}}
	} else {
		w.Note = T("None found in the Steam libraries")
	}
	g.Items = append(g.Items, w)
	g.Items = append(g.Items, others...)
	g.Items = append(g.Items,
		SettingItem{Label: T("Add a SteamCMD folder"), Edit: "path", Argv: []string{"folder", "add", "steamcmd", "{}"},
			Note: T("Mods here can be enabled. Saving links them into Mods/")},
		SettingItem{Label: T("Add another mod folder"), Edit: "path", Argv: []string{"folder", "add", "extra", "{}"}})
	return g
}

// SettingsPage is the settings page's groups (16 §2.14): About (RimArcho, its author and the
// changelog), Interface, Updates (with community data), Accounts and network, Folders and
// storage, Tools (external tools, game log, Archo Agent) and, last, Uninstall. The GUI and the
// TUI show them in this order. Game launch and save options are on the environment page.
func SettingsPage(a *app.App, st *app.LoadoutState) []SettingGroup {
	gpuNote := ""
	if cmds.Setting(a, "ui.gpu") == "off" {
		gpuNote = T("Applies next time RimArcho opens")
	}
	onOff := func(label, key string) SettingItem {
		return SettingItem{Label: label, Value: cmds.Setting(a, key), Edit: "choice", Choices: []string{"on", "off"}, ChoiceLabels: []string{T("On"), T("Off")}, Argv: []string{"config", "set", key, "{}"}}
	}
	// Archo at the bottom of the sidebar, her quick buttons on right click (16 §7.1 "Quick buttons")
	archoSide := onOff(T("Archo in the sidebar"), "ui.archo.side")
	archoSide.Hover = T("Archo stands at the bottom of the sidebar, or in the status bar when the sidebar has no room; right-click her, or press q, for her quick buttons")
	gpu := onOff(T("GPU acceleration"), "ui.gpu")
	gpu.Hover, gpu.ValueNote = T("Uses about 20–35 MB less memory and draws in software"), gpuNote
	// a Mod's cover on its row (GitHub #20): a picture is easier to recognise than a name
	thumbs := onOff(T("Row cover pictures"), "ui.thumbs")
	thumbs.Hover = T("Shows each mod's preview picture at the start of its row in lists and the mod library")
	// what a list row shows besides the name (16 §2.5): the load-order number is hidden by
	// default (screen readers say each row's position), the icons shown
	rowpos := onOff(T("Load order numbers"), "ui.rowpos")
	rowpos.Hover = T("Shows a number before each enabled mod. Row order is the load order either way.")
	rowicons := onOff(T("Source and type icons"), "ui.rowicons")
	rowicons.Hover = T("Shows small icons before a mod's name: its source and what kind of mod it is")
	// suggested names and summaries (07 §6.1): machine translated, off until the player
	// turns them on; shown only in the languages the file serves
	modtext := onOff(T("Suggested names and summaries"), app.ModTextSetting)
	modtext.Hover = T("Names and short summaries of Workshop mods in Chinese when that is the game's language: the name a Chinese translation pack uses, else a machine translation. A name becomes the alias only when you adopt it.")
	// Start page background closes this card in the GUI (it is not a setting command).
	about := AboutGroup(a)
	about.Title = "RimArcho"
	out := []SettingGroup{mergeGroups(T("about"), about.Summary, about, AuthorGroup(), ChangelogGroup()), {Key: GroupInterface, Title: T("Interface"), Items: []SettingItem{
		{Label: T("Language"), Value: cmds.Setting(a, "ui.lang"), Edit: "choice", Choices: languageChoices(), ChoiceLabels: languageLabels(), Argv: []string{"config", "set", "ui.lang", "{}"}},
		{Label: T("Day/night theme"), Value: cmds.Setting(a, "ui.theme"), Edit: "segments", Choices: cmds.SettingChoices("ui.theme"),
			ChoiceLabels: []string{T("Follow system"), T("Light"), T("Dark")}, Argv: []string{"config", "set", "ui.theme", "{}"}},
		{Label: T("Interface size"), Value: cmds.Setting(a, "ui.zoom"), Edit: "segments", Choices: cmds.SettingChoices("ui.zoom"),
			ChoiceLabels: []string{"100%", "110%", "125%", "150%"},
			Hover:        T("Makes text and controls larger together. For 2K and 4K screens at 100% Windows scaling."),
			Argv:         []string{"config", "set", "ui.zoom", "{}"}},
		{Label: T("Accent colour"), Value: cmds.Setting(a, "ui.accent"), Edit: "swatches", Choices: cmds.SettingChoices("ui.accent"),
			ChoiceLabels: []string{T("Default"), T("Indigo"), T("Blue"), T("Cyan"), T("Teal"), T("Green"), T("Grass"), T("Orange"), T("Amber"), T("Red"), T("Crimson"), T("Pink"), T("Plum"), T("Purple"), T("Violet"), T("Iris")},
			Custom:       T("Custom…"),
			Argv:         []string{"config", "set", "ui.accent", "{}"}},
		// a coloured tag marks its Mods with a band, and may tint their rows or names (issue #66)
		{Key: "ui.tagrows", Label: T("Tag colour"), Value: cmds.Setting(a, "ui.tagrows"), Edit: "segments", Choices: cmds.SettingChoices("ui.tagrows"),
			ChoiceLabels: []string{T("Band only"), T("Background"), T("Name")},
			Hover:        T("How a mod's first coloured tag shows in Enabled and Disabled: a band at the row's left, plus the row's background or the mod's name in its colour"),
			Argv:         []string{"config", "set", "ui.tagrows", "{}"}},
		thumbs, rowpos, rowicons,
		onOff(T("Workshop descriptions"), "workshop.fetch"),
		modtext,
		onOff(T("Images in descriptions"), "workshop.images"),
		gpu,
		// Archo (16 §7.1, §8.6): off, every figure leaves and the window's icon is the bow
		// without her; her other rows then do nothing and are left out
		{Label: T("Archo"), Value: cmds.Setting(a, "ui.archo.motion"), Edit: "segments",
			Choices: []string{"off", "still", "live"}, ChoiceLabels: []string{T("Off"), T("Still"), T("Animated")},
			Hover: T("Off: no Archo in the window, and the window's icon becomes the bow without her; still shows one picture per expression"),
			Argv:  []string{"config", "set", "ui.archo.motion", "{}"}},
		{Label: T("Motion"), Value: cmds.Setting(a, "ui.motion"), Edit: "segments", Choices: cmds.SettingChoices("ui.motion"),
			ChoiceLabels: []string{T("Follow system"), T("Reduced")},
			Hover:        T("Reduced keeps the window still: the sidebar, lists, pages and status line change without sliding or fading. Follow system uses the Windows animation setting."),
			Argv:         []string{"config", "set", "ui.motion", "{}"}},
		archoSide, archoQuick(a),
		// the first run, shown again without writing anything (16 §2.15)
		{Key: "guide.preview", Label: T("First-run guide"), Note: T("Choices are not saved"),
			Actions: []SettingAction{{Label: T("Preview…"), Argv: []string{"guide-preview"}}}},
	}}}
	if cmds.Setting(a, "ui.archo.motion") == "off" {
		out[1].Items = slices.DeleteFunc(out[1].Items, func(it SettingItem) bool {
			k := ""
			if len(it.Argv) > 2 {
				k = it.Argv[2]
			}
			return k == "ui.archo.side" || k == "ui.archo.quick"
		})
	}
	out[1].Summary, out[1].Attention = interfaceSummary(out[1]), AttentionNone

	// Each merged group's line leads with its most telling fact; a fact that does not fit the
	// list's width is left out whole (16 §2.14 "Layout").
	updates, data := AutomaticGroup(a), CommunityDataGroup(a)
	updates.Title = T("Update checks")
	out = append(out, mergeGroups(T("Updates"), slices.Concat(data.Summary, choicesSummary(updates, "updates.interval")), updates, data))

	accounts, network := AccountGroup(a), NetworkGroup(a)
	// with what RimArcho sends on its own, each a switch, and the install's ID (16 §2.14 "Privacy")
	privacy := PrivacyGroup(a)
	out = append(out, mergeGroups(T("Accounts and network"), slices.Concat(accounts.Summary, network.Summary[:1], privacy.Summary[:1]), accounts, network, privacy))

	// RimArcho's folders, each with relocation controls, then adding a mod folder.
	folders := DirectoryGroup(a)
	folders.Title = T("Folders")
	// where "backup" puts a copy, remembered from its dialog (07 §5.2): after RimArcho's
	// folders, before the rows that add one
	folders.Items = append(folders.Items, backupToItem(a))
	// whether the current list uses a new backup (GitHub #71), also asked in the dialog
	swap := onOff(T("After a backup, use the backup"), app.BackupSwapSetting)
	swap.Key = "folders.backup-swap"
	swap.Hover = T("On: the current list switches to the new backup. Off: it keeps the version it uses.")
	folders.Items = append(folders.Items, swap)
	for _, item := range FolderGroup(a).Items {
		if item.Value == "" {
			folders.Items = append(folders.Items, item)
		}
	}
	// A game outside Steam is added on the Game Config page, not here: players looked for it
	// among the folders (zohryu, 2026-12-04), so the row points there (16 §2.14 "Folders").
	folders.Items = append(folders.Items, SettingItem{Key: "folders.game", Label: T("Game installs"),
		Note:    T("Games outside Steam and other versions are added on the Game config page, with their Mods folder"),
		Actions: []SettingAction{{Label: T("Add a game"), Argv: []string{"game-page"}}}})
	storage := StorageGroup(a)
	out = append(out, mergeGroups(T("Folders and storage"), slices.Concat(folders.Summary, storage.Summary[:1]), folders, storage))

	tools, log := DependencyGroup(a), GameLogGroup(a, onOff)
	toolSections := []SettingGroup{tools, log}
	if g, ok := MCPGroup(a); ok {
		toolSections = append(toolSections, g)
	}
	if g, ok := AgentGroup(a); ok {
		toolSections = append(toolSections, g)
	}
	out = append(out, mergeGroups(T("Tools"), slices.Concat(log.Summary, tools.Summary), toolSections...))

	// what the player stopped on Can it run, to bring back (16 §2.14)
	out = append(out, IgnoredGroup(a, st))

	// Last: its own page with the plan (the interfaces open it; archo uninstall is not a
	// settings command).
	out = append(out, SettingGroup{Key: GroupUninstall, Title: T("Uninstall"), Summary: facts(T("Remove RimArcho from this computer")), Attention: AttentionNone, Items: []SettingItem{
		{Label: T("Uninstall RimArcho"), Note: T("Removes what RimArcho put on this machine and restores what it changed"),
			Actions: []SettingAction{{Label: T("Uninstall RimArcho…"), Argv: []string{"uninstall"}}}},
	}})
	for gi := range out {
		setTasks(&out[gi])
	}
	return out
}

// setTasks marks the group's actions that queue a task, its sections' too.
func setTasks(g *SettingGroup) {
	for si := range g.Sections {
		setTasks(&g.Sections[si])
	}
	for ii := range g.Items {
		for ai := range g.Items[ii].Actions {
			a := &g.Items[ii].Actions[ai]
			a.Task = SettingTask(a.Argv)
			if a.Task != "" {
				a.Pending = TaskPending(a.Task)
			}
		}
	}
}

// GameLogGroup is Settings › game log: Archo Monitor, the save copy at launch and when the
// window checks a list's files (16 §2.14).
func GameLogGroup(a *app.App, onOff func(label, key string) SettingItem) SettingGroup {
	// 16 §8.9: when the window checks a list's files by itself
	autoCheck := SettingItem{Label: T("Check files automatically"), Value: cmds.Setting(a, "analysis.auto"), Edit: "segments", Choices: cmds.SettingChoices("analysis.auto"),
		ChoiceLabels: []string{T("After edits"), T("When saved"), T("Off")},
		Hover:        T("Diagnostics checks the mods' files (patch simulation) on its own, at low priority. After edits: 2 seconds after editing stops. When saved: on saving the list or opening Diagnostics or Launch. Off: only on Check again."),
		Argv:         []string{"config", "set", "analysis.auto", "{}"}}
	mon := SettingItem{Label: T("Add Archo Monitor to lists"), Value: cmds.Setting(a, "monitor.default"), Edit: "choice", Choices: []string{"on", "off"},
		ChoiceLabels: []string{T("On"), T("Off")}, Argv: []string{"config", "set", "monitor.default", "{}"}, Hover: T("New lists and every sort")}
	// 12 §4.4: the newest save is copied before each launch
	saveCopy := onOff(T("Back up newest save at launch"), "saves.launch_copy")
	saveCopy.Hover = Tf("Keeps the last %d copies in the save backups folder. Manual backups stay.", app.LaunchCopyKeep)
	if s, err := a.MonitorState(); err == nil {
		v, path := T("Not installed"), s.Dir
		if s.Newest != nil {
			v, path = s.Newest.Version, s.Newest.Mod.RealPath
			if s.Newest.Mod.Kind == source.Workshop {
				// 19 §6: the subscribed copy is used and the bundled one is not copied
				v = Tf("%s (Workshop copy)", v)
			}
		} else if len(s.Installed) > 0 {
			v = s.Installed[0]
		}
		return SettingGroup{Attention: AttentionNone, Key: GroupLog, Title: T("Game log"), Summary: facts(Tf("Archo Monitor %s", v)),
			Items: []SettingItem{mon, {Key: "monitor.installed", Label: T("Archo Monitor installed"), Value: v, Note: path, NotePaths: []string{path}}, saveCopy, autoCheck}}
	}
	return SettingGroup{Attention: AttentionNone, Key: GroupLog, Title: T("Game log"), Summary: facts(Tf("Archo Monitor %s", T("Not installed"))), Items: []SettingItem{mon, saveCopy, autoCheck}}
}

// CommunityDataGroup is Settings › updates › community data: each dataset's source and date
// (one row per app.Datasets entry).
func CommunityDataGroup(a *app.App) SettingGroup {
	data := SettingGroup{Key: GroupData, Title: T("Community data"), Attention: AttentionNone}
	status := a.DataStatus()
	checked := a.AutomaticStatus("data").Checked
	for _, info := range status {
		if info != nil {
			if info.Checked.After(checked) {
				checked = info.Checked
			}
			if info.Fetched.After(checked) {
				checked = info.Fetched
			}
		}
	}
	data.Note = withInterrupted(a, "data", lastChecked(a, checked))
	// the list row: the oldest download's date, or "not downloaded" while one is missing
	var oldest time.Time
	missing := false
	for _, d := range app.Datasets {
		v := T("Not downloaded")
		if di := status[d.Key]; di != nil {
			v = Tf("%d entries  %s", di.Entries, ShortDate(di.Fetched))
			if oldest.IsZero() || di.Fetched.Before(oldest) {
				oldest = di.Fetched
			}
		} else {
			missing = true
		}
		data.Items = append(data.Items, SettingItem{Label: T(d.Desc), Value: a.DataSource(d), Edit: "url", Argv: []string{"config", "set", "data." + d.Key + ".url", "{}"},
			Note: v})
	}
	data.Items = append(data.Items, SettingItem{Label: T("Update the community data"), Actions: []SettingAction{{Label: T("Update now"), Argv: []string{"data", "update"},
		Confirm: T("RimArcho downloads the four files from their sources (about 50 MB)")}}})
	// Updates' list row: "community data 11-20", the oldest download
	data.Summary = facts(T("Community data not downloaded"))
	if !missing && !oldest.IsZero() {
		data.Summary = facts(Tf("Community data %s", ShortDate(oldest)))
	}
	return data

}

// StorageGroup is Settings › storage: the database and the caches, what takes room on the disk.
func StorageGroup(a *app.App) SettingGroup {
	db, _ := a.DBInfo()
	storage := SettingGroup{Key: GroupStorage, Title: T("Storage"), Attention: AttentionNone, Items: []SettingItem{
		{Label: T("Database"), Value: SizeText(db.Bytes), Note: db.Path, NotePaths: []string{db.Path}, Actions: []SettingAction{
			{Label: T("Back up"), Argv: []string{"db", "backup"}},
			{Label: T("Compact"), Argv: []string{"db", "vacuum"}},
			{Label: T("Remove old tombstones"), Argv: []string{"gc"}, Confirm: T("Mods gone longer than the tombstone time are forgotten")},
		}},
		{Key: "import.managers", Label: T("Import from RimSort, RimCrow, RimPy or RimStack"), Actions: []SettingAction{{Label: T("Import…"), Argv: []string{"import-managers"}}}},
	}}
	var caches int64
	for _, c := range a.Caches() {
		caches += c.Bytes
		storage.Items = append(storage.Items, SettingItem{Label: T(c.Desc), Value: Tf("%s  %d items", SizeText(c.Bytes), c.Files),
			Actions: []SettingAction{{Label: T("Clear"), Argv: []string{"cache", "clear", c.Kind}}}})
	}
	// "database 6.3 MB  caches 250 KB"
	storage.Summary = facts(Tf("Database %s", SizeText(db.Bytes)), Tf("Caches %s", SizeText(caches)))
	return storage

}

// NetworkGroup: the proxy and the GitHub mirror for RimArcho's own downloads (17 §2.2),
// each with the route its last request actually took. The window's Workshop pages follow
// the Windows system proxy on their own.
func NetworkGroup(a *app.App) SettingGroup {
	proxy := cmds.Setting(a, "network.proxy")
	var now string
	if u, ok := netcfg.LastUsed(false); ok {
		now = Tf("Last: %s", RouteText(u.Route))
	} else if via := netcfg.Describe("https://github.com/"); via == "direct" {
		now = Tf("Now: %s", T("direct"))
	} else {
		now = Tf("Now: %s", Tf("through %s", via))
	}
	mirror := cmds.Setting(a, "network.github_mirror")
	mv := mirror
	switch mirror {
	case "auto":
		mv = T("automatic")
	case "off":
		mv = T("off")
	}
	var mnow string
	if u, ok := netcfg.LastUsed(true); ok {
		mnow = Tf("Last GitHub request: %s", RouteText(u.Route))
	}
	var hosts []string
	for _, m := range netcfg.AutoMirrors {
		hosts = append(hosts, netcfg.MirrorHost(m))
	}
	group := SettingGroup{Key: GroupNetwork, Title: T("Network"), Attention: AttentionNone,
		Summary: facts(Tf("Proxy: %s", proxy), Tf("Mirror: %s", mv)), Items: []SettingItem{
			{Key: "network.proxy", Label: T("Proxy"), Value: proxy, Edit: "text", Argv: []string{"config", "set", "network.proxy", "{}"},
				ValueNote: now,
				Hover:     T("system follows the Windows proxy (Clash, v2rayN) and goes direct when it is not running. Steam goes direct first, so game accelerators keep working. off goes direct only. Or enter a proxy such as http://127.0.0.1:7890 or socks5://127.0.0.1:7891.")},
			{Label: T("GitHub mirror"), Value: mv, EditValue: &mirror, Edit: "text", Argv: []string{"config", "set", "network.github_mirror", "{}"},
				ValueNote: mnow,
				Hover:     Tf("Automatic tries GitHub first, then %s; off never uses a mirror; or one mirror tried first, such as https://gh-proxy.org/. RimArcho's own updates are checked against GitHub's checksum, never one from an automatic mirror", strings.Join(hosts, ", "))},
			networkFallbackItem(a),
		}}
	if runtime.GOOS == "windows" && runtime.GOARCH == "amd64" {
		status, _ := WorkshopEngineStatus(a)
		group.Items = append(group.Items, SettingItem{Note: status, Key: "workshop.engine", Label: T("Workshop download engine"), Value: cmds.Setting(a, "workshop.engine"), Edit: "choice", Choices: []string{"steamcmd", "connector"}, ChoiceLabels: []string{"SteamCMD", "RimArcho Steam Connector (RSC)"}, Argv: []string{"config", "set", "workshop.engine", "{}"}, Hover: T("RSC needs Improve network stability and System proxy. SteamCMD retries unfinished public downloads.")})
	}
	return group
}

// WorkshopEngineStatus keeps the selected preference separate from effective
// availability. Reading it must never start the helper or change consent.
func WorkshopEngineStatus(a *app.App) (string, string) {
	if runtime.GOOS != "windows" || runtime.GOARCH != "amd64" || !a.ConnectorPreferred() {
		return "", ""
	}
	issue := a.ConnectorIssue()
	switch {
	case issue == nil:
		return T("RSC first, then SteamCMD for unfinished downloads."), "workshop.engine"
	case errors.Is(issue, app.ErrConnectorResearch):
		return T("Enable Improve network stability to use RSC. Otherwise downloads use SteamCMD."), "network.research"
	case errors.Is(issue, app.ErrConnectorProxy):
		return T(issue.Error()), "network.proxy"
	default:
		return T(issue.Error()), "workshop.engine"
	}
}

// networkFallbackItem distinguishes an unmade choice from an explicit Off (16 §2.14).
func networkFallbackItem(a *app.App) SettingItem {
	item := SettingItem{
		Key: "network.fallback", Label: T("Fallback network"), Edit: "choice",
		Choices: []string{"on", "off"}, ChoiceLabels: []string{T("On"), T("Off")},
		Argv:    []string{"config", "set", "network.fallback", "{}"},
		Note:    T("Backup route for GitHub, with diagnostics only on fallback. Also sends a daily usage count."),
		Details: usagePingDetails(a),
	}
	switch value := cmds.Setting(a, item.Key); value {
	case "on", "off":
		item.Value = value
	default:
		item.ValueNote = T("Not chosen")
		if a.UsagePingChosen() {
			item.Note = T("GitHub fallback and the existing daily count stay on. No fallback diagnostics.")
		} else {
			item.Note = T("GitHub fallback stays available. No diagnostics or count until On is chosen.")
		}
	}
	return item
}

// RouteText is a route as netcfg names it (direct, proxy host:port, mirror host) in the
// display language.
func RouteText(route string) string {
	switch {
	case route == "direct":
		return T("direct")
	case strings.HasPrefix(route, "proxy "):
		return Tf("through proxy %s", strings.TrimPrefix(route, "proxy "))
	case strings.HasPrefix(route, "mirror "):
		return Tf("through mirror %s", strings.TrimPrefix(route, "mirror "))
	}
	return route
}

// SettingCommand checks that argv is one of the settings page's commands (the interfaces
// run nothing else from it).
func SettingCommand(argv []string) error {
	if len(argv) == 0 {
		return fmt.Errorf("no command")
	}
	two := argv[0]
	if len(argv) > 1 {
		two += " " + argv[1]
	}
	switch two {
	case "problems unignore", "env set", "env rebind", "folder add", "folder remove", "folder set", "folder move", "folder move-to-game-drive", "config set", "db backup", "db vacuum", "cache clear", "data update", "deps install", "deps remove", "source clean", "source decompile",
		// the privacy section's ID row (16 §2.14 "Usage count", UsageIDItem)
		"usage held", "usage forget", "usage reset-id":
		return nil
	}
	if argv[0] == "gc" {
		return nil
	}
	// Archo Agent (15 §7), in a build that offers it; the key has its own call (API.SetAgentKey),
	// never a command line
	if buildinfo.AgentOn() && (len(argv) == 2 && argv[0] == "agent" && (argv[1] == "install" || argv[1] == "remove") ||
		len(argv) == 3 && argv[0] == "agent" && argv[1] == "run" && argv[2] == "--window") {
		return nil
	}
	if argv[0] == "update" && (len(argv) == 1 || len(argv) == 2 && argv[1] == "--check" || len(argv) == 3 && argv[1] == "--from" && argv[2] != "") {
		return nil
	}
	return fmt.Errorf("not a settings command: %s", strings.Join(argv, " "))
}

// EnvironmentRows returns flat config metadata without loading any inventories.
func EnvironmentRows(a *app.App, current string) []EnvRow {
	return environmentRows(a, current, false)
}

func environmentRows(a *app.App, current string, overview bool) []EnvRow {
	es, err := a.Store.Envs()
	if err != nil {
		return nil
	}
	var out []EnvRow
	for _, e := range es {
		title := "RimWorld"
		if v := env.MajorMinor(e.GameVersion); v != "" {
			title += " " + v
		}
		build := ProtonBadge(e.GameRoot)
		if build != "" {
			title += "  " + build
		}
		// Inspecting another config must not select a fallback plan or change its history.
		var list string
		if overview {
			if id := a.Store.CurrentPlanID(e.ID); id != 0 {
				if plan, err := a.Store.PlanByID(id); err == nil && plan != nil {
					list = plan.Name
				}
			}
		}
		out = append(out, EnvRow{List: list, Name: e.Name, GameID: e.GameID, Installation: title, Path: e.GameRoot, Game: e.GameVersion + "  " + e.GameRoot, Build: build, Current: e.ID == current})
	}
	return out
}

// GameRows are the game versions on this computer (16 §2.8): each installation a Game
// Config uses, with those configs' names, then the games detection finds that no config
// uses (env.DetectAll: Steam's library list and a few fixed folders, no folder walk).
// Ordered by version, then folder.
func GameRows(a *app.App, current string) []GameRow {
	es, err := a.Store.Envs()
	if err != nil {
		return nil
	}
	var out []GameRow
	at := map[string]int{}
	for _, e := range es {
		k := env.PathKey(e.GameRoot)
		i, ok := at[k]
		if !ok {
			i = len(out)
			at[k] = i
			out = append(out, GameRow{Version: env.MajorMinor(e.GameVersion), Full: e.GameVersion, Path: e.GameRoot, Build: ProtonBadge(e.GameRoot)})
		}
		out[i].Configs = append(out[i].Configs, e.Name)
		out[i].Current = out[i].Current || e.ID == current
	}
	for _, d := range env.DetectAll(a.Detect) {
		k := env.PathKey(d.GameRoot)
		if _, ok := at[k]; ok || d.GameRoot == "" {
			continue
		}
		at[k] = len(out)
		out = append(out, GameRow{Version: env.MajorMinor(d.GameVersion), Full: d.GameVersion, Path: d.GameRoot, Build: ProtonBadge(d.GameRoot), Detected: true})
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Detected != out[j].Detected {
			return !out[i].Detected
		}
		vi, vj := env.ParseVersion(out[i].Full), env.ParseVersion(out[j].Full)
		for _, c := range [][2]int{{vi.Major, vj.Major}, {vi.Minor, vj.Minor}, {vi.Build, vj.Build}} {
			if c[0] != c[1] {
				return c[0] < c[1]
			}
		}
		return env.PathKey(out[i].Path) < env.PathKey(out[j].Path)
	})
	return out
}

// ProtonBadge is "Proton" for a Windows game that Steam runs through Proton (the layout
// of 03 §3.2), else "": the badge the guide, the Game Config page and the switchers show
// beside an install (16 §2.8, §2.15). Only a Linux Steam library has that layout.
func ProtonBadge(gameRoot string) string {
	if gameRoot != "" && env.IsProtonGame(gameRoot) {
		return "Proton"
	}
	return ""
}

// archoQuick is the row that picks Archo's quick buttons and their order (16 §2.14, §7.1
// "Quick buttons"); the TUI shows the names, the window a list to tick and order.
func archoQuick(a *app.App) SettingItem {
	labels := map[string]string{"sort": T("Sort"), "rescan": T("Rescan"), "analyze": T("Run Diagnostics again"), "undo": T("Undo"),
		"problems": T("Problems"), "export": T("Export"), "save": T("Save"), "launch": T("Launch")}
	notes := map[string]string{"save": T("Writes the game's Mod list"), "launch": T("Saves, then starts the game")}
	it := SettingItem{Key: "ui.archo.quick", Label: T("Archo's quick buttons"), Edit: "picks", PickMax: cmds.QuickMax,
		Note: T("Right-click Archo, or press q. Tick the ones to show and drag them, or J / K, into order: the number is the key in the menu"),
		Argv: []string{"config", "set", "ui.archo.quick", "{}"}}
	ids := cmds.QuickActionList(a)
	it.Value = strings.Join(ids, ",")
	names := make([]string, 0, len(ids))
	for _, id := range ids {
		names = append(names, labels[id])
	}
	if len(names) == 0 {
		it.ValueNote = T("None")
	} else {
		it.ValueNote = strings.Join(names, T(", "))
	}
	for _, id := range cmds.QuickActionIDs {
		it.Choices = append(it.Choices, id)
		it.ChoiceLabels = append(it.ChoiceLabels, labels[id])
		it.PickNotes = append(it.PickNotes, notes[id])
	}
	return it
}
