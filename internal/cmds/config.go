package cmds

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"sort"
	"strings"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/buildinfo"
	"github.com/ToumanLin/RimArcho/internal/feedback"
	"github.com/ToumanLin/RimArcho/internal/l10ndata"
	"github.com/ToumanLin/RimArcho/internal/netcfg"
	"github.com/ToumanLin/RimArcho/internal/oplog"
	"github.com/ToumanLin/RimArcho/internal/render"
)

// configKeys are the user settings stored in the database (meta "cfg:<key>"), with their
// allowed values; the first is the default unless Setting supplies a read-only state.
var configKeys = map[string][]string{
	"updates.source":   {"auto", "github"},
	"agent.api":        app.AgentAPIs,
	"agent.thinking":   {"high", "medium", "low", "off"},
	"updates.auto":     {"on", "off"},
	"updates.interval": {"normal", "frequent", "relaxed"},
	"ui.accent":        {"default", "indigo", "blue", "cyan", "teal", "green", "grass", "orange", "amber", "red", "crimson", "pink", "plum", "purple", "violet", "iris"},
	"ui.lang":          l10ndata.LanguageCodes(),
	"ui.theme":         {"auto", "light", "dark"},
	"ui.icons":         {"compat", "nerd"}, // nerd: the player's terminal already uses a Nerd Font
	"ui.mouse":         {"on", "off"},
	// 16 §9.2: the TUI's palette; auto asks the terminal for its background
	"ui.tui.theme": {"auto", "dark", "light"},
	// 16 §4.3: whether descriptions and their images may be fetched from the Steam Workshop
	"workshop.fetch":  {"on", "off"},
	"workshop.images": {"on", "off"},
	// 07 §1.5: add Archo Monitor to new plans (and to each plan once on upgrade)
	"monitor.default": {"on", "off"},
	// 12 §4.4: copy the newest save of the game being launched into backups/saves/
	"saves.launch_copy": {"on", "off"},
	// 07 §5.2, GitHub #71: after a backup, the current plan uses the copy, or keeps the original
	"backup.swap": {"on", "off"},
	// 16 §2.14 Feedback: off stops asking the feedback relay for replies to sent reports
	"feedback.replies": {"on", "off"},
	// 16 §2.14 "Slow checks": after a can-it-run check over 30 s, ask to send its timings,
	// send them without asking, or never
	"feedback.timings": {"ask", "always", "off"},
	// 16 §2.14 "Usage count": the daily anonymous count; ask is not chosen yet (nothing sent)
	"usage.ping":       {"ask", "on", "off"},
	"facts.share":      {"ask", "on", "off"},
	"network.research": {"off", "on"},
	"network.beta":     {"off", "on"},
	// Unset keeps the GitHub routes but sends no diagnostics (17 §2.2).
	"network.fallback": {"off", "on"},
	"workshop.engine":  {"steamcmd", "connector"},
	// 16 §2.14: off starts the window's WebView2 without GPU acceleration (less memory,
	// software drawing); read when the window opens
	"ui.gpu": {"on", "off"},
	// 16 §7.1, §8.6: Archo animated, as stills, or off: no figure anywhere (the layout closes
	// up) and the window's icon is Pearl, the bow without her
	"ui.archo.motion": {"live", "still", "off"},
	// 16 §2.14, §7.1: reduced stills the window as Windows' animation setting does
	"ui.motion": {"auto", "reduced"},
	// 16 §8.9: when the window checks a list's files by itself: after edits settle, only
	// when the list is saved (or Can it run / Launch is opened), or never
	"analysis.auto": {"edit", "save", "off"},
	// 16 §2.14: the window's interface size in percent (WebView2's zoom), for high-resolution
	// screens at 100% Windows scaling
	"ui.zoom": {"100", "110", "125", "150"},
	// 16 §2.5: a tag's colour in the window's lists: only the band at the row's left, the band
	// and the row's background, or the band and the Mod's name (issue #66)
	"ui.tagrows": {"band", "background", "title"},
	// 16 §2.5: a small picture of each Mod's About/Preview.png on the window's list and
	// library rows (GitHub #20); only rows on screen ask for one
	"ui.thumbs": {"off", "on"},
	// 16 §2.5: the load-order number before each enabled Mod (screen readers get each row's
	// position either way), and the source and category icons before a Mod's name
	"ui.rowpos":   {"off", "on"},
	"ui.rowicons": {"on", "off"},
	// 16 §7.1 "Quick buttons": Archo at the bottom of the window's sidebar (the status bar's
	// head when the sidebar has no room), whose right click opens ui.archo.quick
	"ui.archo.side": {"on", "off"},
	// 07 §6.1: suggested names and summaries of Workshop Mods in the interface's language, read
	// from a local modtext.json (app.ModTextSetting); off until the player turns them on
	app.ModTextSetting: {"off", "on"},
}

// customValues are settings that take a free form besides their named choices, normalized
// before storing: "" means the value is not of that form.
var customValues = map[string]func(string) string{
	// 16 §2.14, §7.4: a custom accent, one #rrggbb colour the GUI derives its scales from
	"ui.accent": HexColour,
}

// HexColour returns v as a lower-case #rrggbb colour, or "" when v is not one.
func HexColour(v string) string {
	if len(v) != 7 || v[0] != '#' {
		return ""
	}
	for _, c := range v[1:] {
		if !('0' <= c && c <= '9' || 'a' <= c && c <= 'f' || 'A' <= c && c <= 'F') {
			return ""
		}
	}
	return strings.ToLower(v)
}

// freeKeys are settings with free values: their default and a check (16 §3.8, §2.14).
var freeKeys = map[string]struct {
	def   string
	check func(string) error
}{
	// Empty uses anonymous; passwords and Steam Guard codes stay in SteamCMD.
	"steamcmd.account": {"", app.ValidSteamCMDAccount},
	// 16 §7.1 "Quick buttons", §2.14: the buttons on the arc over Archo's head, in order
	"ui.archo.quick": {DefaultQuickActions, func(v string) error { _, err := QuickActions(v); return err }},
	"local.dir": {"", func(v string) error {
		if !filepath.IsAbs(v) {
			return fmt.Errorf("local.dir must be an absolute folder path")
		}
		return nil
	}},
	// a steamcmd the player already has; "" finds RimArcho's own copy, then PATH
	"steamcmd.path": {"", func(v string) error {
		if v != "" && !filepath.IsAbs(v) {
			return fmt.Errorf("steamcmd.path must be an absolute program path")
		}
		return nil
	}},
	// the tags offered first by the tag bar, comma separated; the default is the preset of
	// the display language (DefaultPinnedTags)
	"tags.pinned": {"", func(string) error { return nil }},
	// 05 §5.8: the language folder translation packs are recognised for; "" follows the
	// game's own language
	app.LangSetting: {"", func(string) error { return nil }},
	// 07 §6.1: a local data file of suggested names read instead of the downloaded one
	app.ModTextFileSetting: {"", func(v string) error {
		if v != "" && !filepath.IsAbs(v) {
			return fmt.Errorf("modtext.file must be an absolute file path")
		}
		return nil
	}},
	// where the window's and the terminal's "backup" puts a copy (07 §5.2, 16 §2.9): ask
	// each time, the backup library, or "mods:<Game Config ID>", the Mods folder of that
	// Game Config's game; one that no longer exists asks again
	"backup.to": {"ask", func(v string) error {
		if v == "ask" || v == "library" || strings.HasPrefix(v, "mods:") && len(v) > len("mods:") {
			return nil
		}
		return fmt.Errorf("backup.to is ask, library or mods:<Game Config ID>")
	}},
	// the lock library (07 §5): "" is %LOCALAPPDATA%\RimArcho\locked
	"lock.dir": {"", func(v string) error {
		if !filepath.IsAbs(v) {
			return fmt.Errorf("lock.dir must be an absolute folder path")
		}
		return nil
	}},
	// the Archo Monitor folder (19 §6): "" is %LOCALAPPDATA%\RimArcho\monitor
	"monitor.dir": {"", func(v string) error {
		if !filepath.IsAbs(v) {
			return fmt.Errorf("monitor.dir must be an absolute folder path")
		}
		return nil
	}},
	// the looks directory (21 §4): "" until the first apply chooses it
	"looks.dir": {"", func(v string) error {
		if !filepath.IsAbs(v) {
			return fmt.Errorf("looks.dir must be an absolute folder path")
		}
		return nil
	}},
	"subscribed.dir": {"", func(v string) error {
		if !filepath.IsAbs(v) {
			return fmt.Errorf("subscribed.dir must be an absolute folder path")
		}
		return nil
	}},
	// 17 §2.2: RimArcho's own requests. system: HTTPS_PROXY / HTTP_PROXY, then the Windows
	// system proxy, falling back to direct and to a local proxy; off; or a proxy URL.
	"network.proxy": {"system", netcfg.CheckProxy},
	// auto: GitHub, then the built-in mirrors; off: never a mirror; or one mirror tried
	// first. "" (never set, or cleared) is auto.
	"network.github_mirror": {"auto", netcfg.CheckMirror},
	// Archo Agent's model (15 §7.2); the API key is not a setting (archo agent key)
	"agent.base_url": {"", app.CheckAgentBaseURL},
	"agent.model": {"", func(v string) error {
		if len(v) > 200 || strings.ContainsAny(v, "\r\n\"") {
			return fmt.Errorf("agent.model must be a model ID on one line")
		}
		return nil
	}},
	// the save backups (12 §4.4): "" is <data>/backups/saves; folder move save-backups also
	// carries the backups there
	"saves.backup_dir": {"", func(v string) error {
		if !filepath.IsAbs(v) {
			return fmt.Errorf("saves.backup_dir must be an absolute folder path")
		}
		return nil
	}},
	"steamcmd-mods.dir": {"", func(v string) error {
		if !filepath.IsAbs(v) {
			return fmt.Errorf("steamcmd-mods.dir must be an absolute folder path")
		}
		return nil
	}},
}

// DefaultPinnedTags is the preset of common tags in the display language (ui.lang, as the
// window and the TUI resolve it), so every surface offers the same tags (16 §3.8).
func DefaultPinnedTags(a *app.App) string {
	return l10ndata.DefaultPinnedTags(l10ndata.ResolveLang(Setting(a, "ui.lang")))
}

// consents are the values that agree to something whose terms can grow: each is stored with
// the version it agreed to, as one value ("always:1"), so no part of it can be missing or
// left from another answer. Alone, or with any other version, it counts as the default. A
// version without this mechanism reads the stored form as unknown, so as its default too.
var consents = map[string]struct{ value, stored string }{
	"feedback.timings": {"always", fmt.Sprintf("always:%d", feedback.TimingsSet)},
	"usage.ping":       {"on", app.UsagePingOn},
	"facts.share":      {"on", app.FactsOn},
	"network.fallback": {"on", netcfg.FallbackOn},
	"network.research": {"on", app.ResearchOn},
	"network.beta":     {"on", app.NetworkBetaOn},
}

// SetSetting stores an allowed value of a setting, with its version when it is one of
// consents.
func SetSetting(a *app.App, key, value string) error {
	if key == "usage.ping" && (Setting(a, "network.fallback") != "legacy" || a.Store.Meta("cfg:network.fallback") == "on:2") {
		return fmt.Errorf("daily usage count is part of network.fallback; set that switch instead")
	}
	if key == "network.beta" || key == "network.research" {
		return a.Store.SetNetworkChoice(key, storedSetting(key, value), app.ResearchOn, app.NetworkBetaOn)
	}
	if err := a.Store.SetMeta("cfg:"+key, storedSetting(key, value)); err != nil {
		return err
	}
	if strings.HasPrefix(key, "network.") && key != "network.research" {
		a.ApplyNetwork()
	}
	return nil
}

func storedSetting(key, value string) string {
	if c, ok := consents[key]; ok && value == c.value {
		return c.stored
	}
	return value
}

// SetGuideNetworkChoices commits all draft choices together (16 §2.15).
func SetGuideNetworkChoices(a *app.App, fallback, modFacts, research, beta string) error {
	if (beta != "off" && beta != "on") || (beta == "on" && research != "on") {
		return fmt.Errorf("Turn on Improve network stability first.")
	}
	if (fallback != "on" && fallback != "off") || (modFacts != "on" && modFacts != "off") || (research != "on" && research != "off") {
		return fmt.Errorf("guide choices must each be on or off")
	}
	keys := []string{"network.fallback", "facts.share", "network.research"}
	var on []string
	for i, v := range []string{fallback, modFacts, research} {
		if v == "on" {
			on = append(on, keys[i])
		}
	}
	return saveOptIns(a, keys, on, beta)
}

// Setting returns a setting of the app as it applies, or its default.
func Setting(a *app.App, key string) string {
	if key == "network.beta" && !a.NetworkBetaChosen() {
		return "off"
	}
	if key == "usage.ping" && Setting(a, "network.fallback") != "legacy" {
		if a.UsagePingChosen() {
			return "on"
		}
		return "off"
	}
	v := a.Store.Meta("cfg:" + key)
	if key == "workshop.engine" && v == "" && runtime.GOOS == "windows" && runtime.GOARCH == "amd64" {
		return "connector"
	}
	if c, ok := consents[key]; ok {
		switch v {
		case c.stored:
			return c.value
		case c.value: // without its version
			v = ""
		}
	}
	if key == "network.fallback" && v != "off" {
		return "legacy"
	}
	if vs := configKeys[key]; len(vs) > 0 {
		if slices.Contains(vs, v) {
			return v
		}
		if custom := customValues[key]; custom != nil && custom(v) != "" {
			return custom(v)
		}
		return vs[0]
	}
	if v != "" {
		return v
	}
	if key == "tags.pinned" {
		return DefaultPinnedTags(a)
	}
	if f, ok := freeKeys[key]; ok {
		return f.def
	}
	return ""
}

// SettingChoices returns the named values in display order, with the default first; a
// setting in customValues also takes its free form.
func SettingChoices(key string) []string { return slices.Clone(configKeys[key]) }

// SettingKeys are every setting `config get` lists, sorted.
func SettingKeys() []string {
	keys := make([]string, 0, len(configKeys)+len(freeKeys))
	for k := range configKeys {
		if !featureOff(k) {
			keys = append(keys, k)
		}
	}
	for k := range freeKeys {
		if !featureOff(k) {
			keys = append(keys, k)
		}
	}
	sort.Strings(keys)
	return keys
}

// agentSettingsUsage is config set's usage of the Archo Agent keys, in a build that offers it.
var agentSettingsUsage = map[bool]string{true: "agent.api: openai-completions|anthropic-messages|openai-responses|google-generative-ai; agent.base_url: the model API's base URL; agent.model: a model ID; agent.thinking: high|medium|low|off; "}[buildinfo.AgentOn()]

func init() {
	register(&Command{Name: "config get", Args: "[<key>]", Summary: "show settings", MaxArgs: 1, Run: configGetCmd})
	register(&Command{Name: "config set", Args: "<key> <value>", Summary: "change a setting (" + agentSettingsUsage + "local.dir: unused managed-folder root; updates.source: auto|github; updates.auto: on|off; updates.interval: normal|frequent|relaxed; ui.lang: auto or a bundled locale; ui.theme: auto|light|dark; ui.accent: default|indigo|blue|cyan|teal|green|grass|orange|amber|red|crimson|pink|plum|purple|violet|iris or a #rrggbb colour; ui.icons: compat|nerd; ui.mouse: on|off; ui.tui.theme: auto|dark|light; workshop.fetch, workshop.images: on|off; workshop.engine: steamcmd|connector; ui.gpu: on|off; ui.archo.motion: off|still|live (Archo in the window; off also gives it the icon without her); ui.archo.side: on|off (Archo at the bottom of the window's sidebar, with quick buttons on right click); ui.archo.quick: none or comma-separated sort,rescan,analyze,undo,problems,export,save,launch (her quick buttons, in order, at most 6); ui.motion: auto|reduced; ui.zoom: 100|110|125|150 (the window's interface size in percent); ui.tagrows: band|background|title (a tag's colour on the window's list rows: only the band, or the row's background or the Mod's name too); ui.thumbs: off|on (a Mod's cover picture on the window's list and library rows); ui.rowpos: off|on (the load-order number on the window's Enabled rows); ui.rowicons: on|off (the source and category icons on the window's list rows); analysis.auto: edit|save|off (when the window checks a list's files by itself); feedback.replies: on|off; feedback.timings: ask|always|off (the timings of a check over 30 s); usage.ping: on|off (legacy daily usage count; read-only after choosing network.fallback; only the player turns it on); facts.share: on|off (send public facts of Workshop items with the same ID; only the player turns it on); tags.pinned: comma-separated tags; backup.to: ask|library|mods:<Game Config ID> (where the window's backup puts a copy); backup.swap: on|off (after a backup, the current list uses the copy); monitor.default: on|off; saves.launch_copy: on|off (copy the newest save before each launch); monitor.dir: a folder; looks.dir: the folder of the generated Mod RimArcho Looks Preference, before the first look is applied; steamcmd.account: optional account name, empty or anonymous for anonymous login; steamcmd.path: a steamcmd program; textures.todds: a todds program; lock.dir, subscribed.dir, steamcmd-mods.dir, pack.dir, saves.backup_dir: an absolute folder, empty for the default (the lock library, subscriptions, SteamCMD downloads, packs, save backups; to carry the files there too, use folder move); lang.target: the language folder of translation packs, empty follows the game's; modtext.show: off|on (suggested names and summaries of Workshop Mods when the interface (ui.lang) is in Chinese, Japanese, Korean or Russian: a Chinese translation pack's name, else a machine translation; on downloads the language's file); modtext.file: a local data file read instead of the downloaded one; data.rules.url, data.steamdb.url, data.replacements.url, data.noversionwarning.url: where community data is downloaded from; network.proxy: system|off|a proxy URL; network.github_mirror: auto|off or a mirror prefix such as https://gh-proxy.org/; network.beta: off|on (player only, requires network.research; with automatic checks on, the GUI installs updates on exit and returns to stable after opting out); network.research: off|on (occasional connection tests with region, network and, when daily counts are on, install ID); network.fallback: on|off (alternate GitHub routes with fallback-only diagnostics, plus the daily usage count; only the player turns it on)", MinArgs: 2, MaxArgs: 2, Run: configSetCmd})
}

// agentOrigin says whether the command comes from an agent: an MCP call, or typed to archo in a
// process whose inherited origin is mcp or agent (as workshop vote, 13 §1.2).
// QuickActionIDs are the actions Archo's quick buttons may hold (16 §7.1 "Quick buttons"),
// in the order settings offers them. Each has an icon the window already draws, or, for save,
// its key cap; the window maps each to its existing command.
var QuickActionIDs = []string{"sort", "rescan", "analyze", "undo", "problems", "export", "save", "launch"}

// QuickWriteActions write game files (the Mod list; launch saves first): only the player
// adds them to the quick buttons.
var QuickWriteActions = []string{"save", "launch"}

// DefaultQuickActions are the quick buttons until the player picks: none writes a game file.
const DefaultQuickActions = "sort,rescan,analyze,undo,problems"

// QuickMax is how many quick buttons fit on the arc.
const QuickMax = 6

// QuickActions reads ui.archo.quick: comma-separated QuickActionIDs, each once, at most
// QuickMax; "none" is no buttons.
func QuickActions(v string) ([]string, error) {
	if v == "none" {
		return []string{}, nil
	}
	var out []string
	for _, id := range strings.Split(v, ",") {
		id = strings.TrimSpace(id)
		if !slices.Contains(QuickActionIDs, id) {
			return nil, fmt.Errorf("ui.archo.quick is none or comma-separated actions from %s", strings.Join(QuickActionIDs, ","))
		}
		if slices.Contains(out, id) {
			return nil, fmt.Errorf("ui.archo.quick names %s twice", id)
		}
		out = append(out, id)
	}
	if len(out) > QuickMax {
		return nil, fmt.Errorf("ui.archo.quick holds at most %d actions", QuickMax)
	}
	return out, nil
}

// QuickActionList is the quick buttons as they apply: the setting, or the default when
// the stored value is no longer valid.
func QuickActionList(a *app.App) []string {
	if ids, err := QuickActions(Setting(a, "ui.archo.quick")); err == nil {
		return ids
	}
	ids, _ := QuickActions(DefaultQuickActions)
	return ids
}

func agentOrigin(c *Ctx) bool {
	origin := os.Getenv(oplog.EnvVar)
	return IsMCP(c.Context) || IsShell(c.Context) && (origin == oplog.Agent || origin == oplog.MCP)
}

// ConfigValue returns a setting, or its default.
func ConfigValue(c *Ctx, key string) string { return Setting(c.App, key) }

func configGetCmd(c *Ctx, a *Args) (*render.Doc, error) {
	keys := SettingKeys()
	if len(a.Pos) == 1 {
		if !slices.Contains(keys, a.Pos[0]) {
			return nil, &UsageError{Msg: fmt.Sprintf("unknown setting %q (known: %v)", a.Pos[0], keys)}
		}
		keys = a.Pos
	}
	d, root := render.New("settings")
	for _, k := range keys {
		v := ConfigValue(c, k)
		// suggested names (07 §6.1) serve only some interface languages: the full list shows their two
		// settings when they differ from the default, so it stays within 40 lines (13 I5);
		// `config get modtext.show` shows them either way, `config set` lists them
		// Omit the inactive preview channel and implicit provider in the compact overview (13 I5).
		if len(a.Pos) == 0 && k == "network.beta" && v == "off" {
			continue
		}
		if len(a.Pos) == 0 && k == "workshop.engine" && c.App.Store.Meta("cfg:workshop.engine") == "" {
			continue
		}
		if len(a.Pos) == 0 && (k == app.ModTextFileSetting && v == "" || k == app.ModTextSetting && v == "off") {
			continue
		}
		root.KV(k, v)
	}
	return d, nil
}

func configSetCmd(c *Ctx, a *Args) (*render.Doc, error) {
	k, v := a.Pos[0], a.Pos[1]
	if featureOff(k) {
		return nil, &UsageError{Msg: fmt.Sprintf("unknown setting %q", k)}
	}
	if f, ok := freeKeys[k]; ok {
		if err := f.check(v); err != nil {
			return nil, &UsageError{Msg: err.Error()}
		}
	} else {
		allowed, ok := configKeys[k]
		if !ok {
			return nil, &UsageError{Msg: fmt.Sprintf("unknown setting %q", k)}
		}
		if custom := customValues[k]; !slices.Contains(allowed, v) && custom != nil && custom(v) != "" {
			v = custom(v)
		} else if !slices.Contains(allowed, v) {
			if custom != nil {
				return nil, &UsageError{Msg: fmt.Sprintf("%s must be one of %v, or a colour such as #3a7bd5", k, allowed)}
			}
			return nil, &UsageError{Msg: fmt.Sprintf("%s must be one of %v", k, allowed)}
		}
	}
	if k == "usage.ping" && v == "on" && agentOrigin(c) {
		return nil, fmt.Errorf("only the player turns on the usage count: it is part of network.fallback, which the player turns on in RimArcho's Settings or with archo config set network.fallback on")
	}
	if k == "network.beta" && v == "on" && agentOrigin(c) {
		return nil, fmt.Errorf("only the player joins Network Beta")
	}
	if k == "network.research" && v == "on" && agentOrigin(c) {
		return nil, fmt.Errorf("only the player turns on network research")
	}
	if k == "facts.share" && v == "on" && agentOrigin(c) {
		return nil, fmt.Errorf("only the player turns on sharing Mod facts: in RimArcho's Settings or archo config set facts.share on")
	}
	if k == "ui.archo.quick" {
		ids, _ := QuickActions(v)
		old := QuickActionList(c.App)
		for _, id := range ids {
			if slices.Contains(QuickWriteActions, id) && !slices.Contains(old, id) && agentOrigin(c) {
				return nil, fmt.Errorf("only the player adds %s to Archo's quick buttons: it writes game files", id)
			}
		}
		if v = strings.Join(ids, ","); v == "" {
			v = "none"
		}
	}
	if k == "network.fallback" && v == "on" && agentOrigin(c) {
		return nil, fmt.Errorf("only the player turns on fallback network diagnostics: in RimArcho's Settings or archo config set network.fallback on")
	}
	if k == "local.dir" {
		if err := c.App.SetManagedRoot(v); err != nil {
			return nil, err
		}
	} else if err := SetSetting(c.App, k, v); err != nil {
		return nil, err
	}
	d, top := render.New(fmt.Sprintf("set %s = %s", k, v))
	// suggested names on, or another interface language with them on: the language's data
	// file now, as the window fetches it (07 §6.1; VM 2026-12-15 Windows bug D: a terminal's
	// `config set` never downloaded it). Only from a terminal: the window fetches it itself,
	// in the background, after this command.
	if IsShell(c.Context) && (k == app.ModTextSetting && v == "on" || k == "ui.lang") {
		if err := c.App.RefreshModText(false); err != nil {
			top.Add("warning: suggested names not downloaded: " + err.Error() + " (the next weekly update tries again)")
		}
	}
	return d, nil
}
