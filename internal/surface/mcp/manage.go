package mcp

import "fmt"

// The tools for player actions that already had a CLI command but no tool (13 §1.2):
// packs, ignoring problems, identity answers, scan, list exchange, user rules, hidden mods
// and maintenance. Each one still maps to exactly one CLI argv.

// openWorld names the tools that may reach the network: the Workshop page (describe), a
// Workshop collection (exchange_list), the community data download (maintenance) and the
// subscription sources (manage_subscriptions: Git hosts, download pages, Steam) and a
// save fix's Workshop subscriptions (manage_saves: the Steam Web API and Steam).
var openWorld = map[string]bool{"get_description": true, "exchange_list": true, "maintenance": true, "manage_subscriptions": true, "manage_saves": true, "publish_mod": true}

func manageTools() []tool {
	return []tool{
		reg("check_links", true, false, descCheckLinks, func(in LinksCheckIn) []string { return argv("links", "check").flag("all", in.All).flag("json", true).a }).section(secRimArcho).allOnly(),
		reg("repair_links", false, true, descRepairLinks, LinksRepairArgv).section(secRimArcho).allOnly(),
		reg("test_run", false, false, descTestRun, TestRunArgv).section(secGame),
		reg("test_session", false, false, descTestSession, TestSessionArgv).section(secGame).reads("action", "list", "state", "mods", "defs", "errors"),
		reg("job", true, false, descJob, JobArgv).section(secGame).reads("action", "", "status", "list"),
		reg("estimate_memory", true, false, descMemory, MemoryArgv).section(secGame).allOnly(),
		reg("manage_rules", false, false, descRules, func(in RuleIn) []string { return RulesArgv(in) }).section(secLists).reads("action", "list"),
		reg("ignore_problem", false, false, descIgnore, func(in IgnoreIn) []string { return IgnoreArgv(in) }).section(secDiagnostics).reads("list", "true"),
		reg("mute_version_warnings", false, false, descVersionMute, VersionMuteArgv).section(secDiagnostics).allOnly(),
		reg("scan", false, false, descScan, func(in ScanIn) []string { return argv("scan").flag("full", in.Full).a }).section(secLibrary),
		reg("exchange_list", false, false, descExchange, func(in ExchangeIn) []string { return ExchangeArgv(in) }).section(secLists).readsWithout("out", "action", "export").readsWithout("import", "action", "collection").allOnly(),
		reg("manage_packs", false, true, descPacks, func(in PackIn) []string { return PackArgv(in) }).section(secPacks).reads("action", "list", "check").allOnly(),
		reg("resolve_identity", false, true, descIdentity, func(in IdentityIn) []string { return IdentityArgv(in) }).section(secLibrary).reads("action", "list", "why").allOnly(),
		reg("manage_hidden", false, true, descHidden, func(in HiddenIn) []string { return HiddenArgv(in) }).section(secLibrary).allOnly(),
		reg("maintenance", false, true, descMaintenance, func(in MaintenanceIn) []string { return MaintenanceArgv(in) }).section(secRimArcho).allOnly(),
	}
}

type TestRunIn struct {
	Env            string `json:"env,omitempty" jsonschema:"Game Config (default: current)"`
	Plan           string `json:"plan,omitempty" jsonschema:"plan name (default current)"`
	Map            bool   `json:"map,omitempty" jsonschema:"a quick test map instead of the menu"`
	Save           string `json:"save,omitempty" jsonschema:"load this save (list_saves ref or .rws path)"`
	Ticks          int    `json:"ticks,omitempty" jsonschema:"map/save: ticks to play"`
	Probe          string `json:"probe,omitempty" jsonschema:"probe mod folder: test map until its [Probe] RESULT"`
	ProbeAfter     string `json:"probe_after,omitempty" jsonschema:"probe follows this packageId (default: last)"`
	ProbeBefore    string `json:"probe_before,omitempty" jsonschema:"probe precedes this packageId"`
	TimeoutSeconds int    `json:"timeout_seconds,omitempty" jsonschema:"default 600; map/save: 2x last"`
	Visible        bool   `json:"visible,omitempty" jsonschema:"show it"`
	Resident       bool   `json:"resident,omitempty" jsonschema:"1.7: on the resident session (test_session start)"`
}

func TestRunArgv(in TestRunIn) []string {
	b := argv("test", "run").pos(in.Plan).flag("map", in.Map).str("save", in.Save).
		str("probe", in.Probe).str("probe-after", in.ProbeAfter).str("probe-before", in.ProbeBefore).
		flag("visible", in.Visible).flag("resident", in.Resident) // no online: an agent's 1.7 run stays off Steam (20 §2)
	if in.Ticks != 0 {
		b.str("ticks", fmt.Sprint(in.Ticks))
	}
	if in.TimeoutSeconds != 0 {
		b.str("timeout", fmt.Sprintf("%ds", in.TimeoutSeconds))
	}
	// A job: the call returns its id at once (20 §2).
	return append([]string{jobMarker}, b.flag("json", true).a...)
}

func unknown(tool, action string) []string {
	return []string{tool + ": unknown action " + fmt.Sprintf("%q", action)}
}

// StatusArgv maps status: the overview, or one read-only page of RimArcho's own setup
// (environments, shared mod folders, settings, community data, database, caches). Changing them is left to the
// player (13 §1.2).
func StatusArgv(in StatusIn) []string {
	switch in.Show {
	case "", "overview":
		return []string{"status"}
	case "envs":
		return []string{"env", "list"}
	case "folders":
		return []string{"folder", "list"}
	case "settings":
		return []string{"config", "get"}
	case "data":
		return []string{"data", "status"}
	case "db":
		return []string{"db", "status"}
	case "cache":
		return []string{"cache", "status"}
	case "connector":
		return []string{"status", "--show", "connector"}
	}
	return []string{"status: unknown show " + fmt.Sprintf("%q", in.Show)}
}

// RulesArgv maps manage_rules: add by default.
func RulesArgv(in RuleIn) []string {
	switch in.Action {
	case "", "add":
		b := argv("rule", "add", in.Kind)
		if in.Kind == "ignore" {
			b.pos(in.Target)
		} else {
			b.pos(in.A).pos(in.B)
		}
		return b.str("note", in.Note).a
	case "list":
		return []string{"rule", "list"}
	case "remove":
		return argv("rule", "remove").pos(in.Rule).a
	}
	return unknown("manage_rules", in.Action)
}

// IgnoreArgv maps ignore_problem to problems ignore / unignore.
func IgnoreArgv(in IgnoreIn) []string {
	if in.List {
		return []string{"problems", "ignored"}
	}
	if in.Undo && in.Ref == "all" {
		return []string{"problems", "unignore", "--all"}
	}
	if in.Undo {
		return argv("problems", "unignore").pos(in.Ref).a
	}
	return argv("problems", "ignore").pos(in.Ref).a
}

// ExchangeArgv maps exchange_list to loadout export / import and collection.
func ExchangeArgv(in ExchangeIn) []string {
	switch in.Action {
	case "export":
		return argv("loadout", "export").str("format", in.Format).str("out", in.Out).flag("settings", in.Settings).a
	case "import":
		return argv("loadout", "import").pos(in.From).a
	case "collection":
		return argv("collection").pos(in.From).flag("import", in.Import).a
	}
	return unknown("exchange_list", in.Action)
}

// PackArgv maps manage_packs to one pack command.
func PackArgv(in PackIn) []string {
	switch in.Action {
	case "list":
		return []string{"pack", "list"}
	case "check":
		ref := in.Name
		if in.File != "" {
			ref = in.File
		}
		return argv("pack", "check").pos(ref).a
	case "build":
		b := argv("pack", "build").pos(in.Name).flag("textures", in.Textures && in.TextureScale == 0)
		if in.TextureScale > 0 && in.TextureScale < 100 {
			b.flag("textures", true).str("texture-scale", fmt.Sprint(in.TextureScale))
		}
		return b.flag("no-settings", in.NoSettings).flag("keep-versions", in.KeepVersions).flag("update", in.Update).flag("dry-run", in.DryRun).a
	case "launch":
		return argv("pack", "launch").pos(in.Name).flag("dry-run", in.DryRun).flag("move-duplicates", in.MoveDuplicates).a
	case "export":
		return argv("pack", "export").pos(in.Name).pos(in.File).flag("list", in.List).a
	case "import":
		return argv("pack", "import").pos(in.File).flag("as-plan", in.AsPlan).flag("update", in.Update).a
	case "remove":
		return argv("pack", "remove").pos(in.Name).flag("dry-run", in.DryRun).flag("unfinished", in.Unfinished).a
	case "stop":
		return argv("pack", "stop").pos(in.Name).a
	case "unlink":
		return argv("pack", "unlink").flag("dry-run", in.DryRun).a
	case "ignore":
		return argv("pack", "ignore").pos(in.Name).a
	}
	return unknown("manage_packs", in.Action)
}

// IdentityArgv maps resolve_identity to identity list / resolve and lineage split / merge.
func IdentityArgv(in IdentityIn) []string {
	switch in.Action {
	case "list":
		return argv("identity", "list").flag("all", in.All).a
	case "why":
		return argv("identity", "why").pos(in.Question).a
	case "resolve":
		return argv("identity", "resolve").pos(in.Question).pos(in.Answer).a
	case "split":
		return argv("lineage", "split").pos(first(in.Refs)).a
	case "merge":
		return argv(append([]string{"lineage", "merge"}, in.Refs...)...).a
	}
	return unknown("resolve_identity", in.Action)
}

// HiddenArgv maps manage_hidden to unhide / trash.
func HiddenArgv(in HiddenIn) []string {
	switch in.Action {
	case "unhide", "trash":
		return argv(in.Action).pos(in.Ref).flag("dry-run", in.DryRun).a
	}
	return unknown("manage_hidden", in.Action)
}

// MaintenanceArgv maps maintenance to the data and log management commands.
func MaintenanceArgv(in MaintenanceIn) []string {
	switch in.Action {
	case "data_update":
		return argv(append([]string{"data", "update"}, in.Datasets...)...).flag("dry-run", in.DryRun).a
	case "import_rimcrow":
		return argv("import", "rimcrow").str("db", in.DB).str("rules", in.Rules).flag("dry-run", in.DryRun).
			flag("include-disabled-rules", in.IncludeDisabledRules).flag("all", in.All).a
	case "import_rimstack":
		return argv("import", "rimstack").str("dir", in.Dir).flag("dry-run", in.DryRun).flag("all", in.All).a
	case "trim_log", "delete_log":
		return argv("log").flag("trim", in.Action == "trim_log").flag("delete", in.Action == "delete_log").
			flag("prev", in.Prev).flag("dry-run", in.DryRun).flag("yes", in.Confirm && !in.DryRun).str("token", in.Token).a
	case "gc":
		return argv("gc").flag("dry-run", in.DryRun).a
	case "vacuum":
		return argv("db", "vacuum").flag("dry-run", in.DryRun).a
	}
	return unknown("maintenance", in.Action)
}

func first(refs []string) string {
	if len(refs) > 0 {
		return refs[0]
	}
	return ""
}

// ---- tool arguments ----

type IgnoreIn struct {
	Env  string `json:"env,omitempty" jsonschema:"Game Config (default: current)"`
	Ref  string `json:"ref,omitempty" jsonschema:"the problem: p:<hex> as printed by list_problems; with undo, also an id from list=true (i:, d:, v:, r:), or all"`
	Undo bool   `json:"undo,omitempty" jsonschema:"stop ignoring it (problems unignore)"`
	List bool   `json:"list,omitempty" jsonschema:"list everything ignored, hidden or muted, with the ids undo takes (problems ignored)"`
}

type ScanIn struct {
	Env  string `json:"env,omitempty" jsonschema:"Game Config (default: current)"`
	Full bool   `json:"full,omitempty" jsonschema:"re-hash every semantic file instead of trusting unchanged sizes and times"`
}

type ExchangeIn struct {
	Env    string `json:"env,omitempty" jsonschema:"Game Config (default: current)"`
	Action string `json:"action" jsonschema:"export, import or collection"`
	Format string `json:"format,omitempty" jsonschema:"export: text (default), archo (RimArcho list: each mod with its version), modsconfig, rimsort, rml, rimcrow, rimcrow-xml, rimstack (RimStack saved list), rimstack-text (RimStack's copied text) or workshop (Workshop links)"`
	Out    string `json:"out,omitempty" jsonschema:"export: write to this new file (never overwrites); default: return the text"`
	From   string `json:"from,omitempty" jsonschema:"import: a list file path or a RimCrow share code; collection: a Workshop collection link or ID"`
	Import bool   `json:"import,omitempty" jsonschema:"collection: also replace the Loadout with its installed mods in order (undoable)"`
	// Settings: a RimArcho list carries the list's Mod settings (07 §7.3).
	Settings bool `json:"settings,omitempty" jsonschema:"export archo: with Mod options"`
}

type PackIn struct {
	Env            string `json:"env,omitempty" jsonschema:"Game Config (default: current)"`
	Action         string `json:"action" jsonschema:"list, check, build, launch, export, import, remove, stop, unlink or ignore (stop the pack's warnings; a launch goes past them anyway)"`
	Name           string `json:"name,omitempty" jsonschema:"the pack (check, build, launch, export, remove, stop)"`
	File           string `json:"file,omitempty" jsonschema:"check: an archive; export: the new file; import: the file"`
	List           bool   `json:"list,omitempty" jsonschema:"export: only the pack's list (RimArcho list, no files)"`
	Textures       bool   `json:"textures,omitempty" jsonschema:"build: PNG textures to DDS, PNGs deleted (pre-convert)"`
	TextureScale   int    `json:"texture_scale,omitempty" jsonschema:"build: also scale textures to this percent (20 25 40 50 60 75 80): slim"`
	AsPlan         bool   `json:"as_plan,omitempty" jsonschema:"import of a list: also load it into the Loadout (undoable)"`
	NoSettings     bool   `json:"no_settings,omitempty" jsonschema:"build: without Mod options"`
	KeepVersions   bool   `json:"keep_versions,omitempty" jsonschema:"build: copy every mod whole, other game versions' folders too"`
	Update         bool   `json:"update,omitempty" jsonschema:"build/import: a new revision; keeps saves"`
	Unfinished     bool   `json:"unfinished,omitempty" jsonschema:"remove: what an interrupted build copied"`
	DryRun         bool   `json:"dry_run,omitempty" jsonschema:"build / launch / remove / unlink: show, change nothing"`
	MoveDuplicates bool   `json:"move_duplicates,omitempty" jsonschema:"launch: first move Mods/ folders holding another version of a pack's mod into the lock library (the refusal names them)"`
}

type IdentityIn struct {
	Env      string  `json:"env,omitempty" jsonschema:"Game Config (default: current)"`
	Action   string  `json:"action" jsonschema:"list, why, resolve, split or merge"`
	Question string  `json:"question,omitempty" jsonschema:"why / resolve: the question ref q:<n> from action=list"`
	Answer   string  `json:"answer,omitempty" jsonschema:"resolve: same (the same mod came back), copy (a copy of it) or unrelated"`
	Refs     StrList `json:"refs,omitempty" jsonschema:"split: the instance to move into a lineage of its own; merge: two refs, the second lineage joins the first"`
	All      bool    `json:"all,omitempty" jsonschema:"list: include answered questions"`
}

type HiddenIn struct {
	Env    string `json:"env,omitempty" jsonschema:"Game Config (default: current)"`
	Action string `json:"action" jsonschema:"unhide or trash"`
	Ref    string `json:"ref" jsonschema:"the hidden or unsubscribed mod (#id, ws:…)"`
	DryRun bool   `json:"dry_run,omitempty" jsonschema:"show what would change, change nothing"`
}

type MaintenanceIn struct {
	Env                  string  `json:"env,omitempty" jsonschema:"Game Config (default: current)"`
	Action               string  `json:"action" jsonschema:"data_update, import_rimcrow, import_rimstack, vacuum, gc, trim_log or delete_log"`
	Datasets             StrList `json:"datasets,omitempty" jsonschema:"data_update: rules, steamdb, replacements, noversionwarning (default: all)"`
	DB                   string  `json:"db,omitempty" jsonschema:"import_rimcrow: RimCrow's data\\mod_manager.db"`
	Rules                string  `json:"rules,omitempty" jsonschema:"import_rimcrow: RimCrow's user_rules.json (default: next to the database)"`
	IncludeDisabledRules bool    `json:"include_disabled_rules,omitempty" jsonschema:"import_rimcrow: also import rules switched off in RimCrow"`
	Dir                  string  `json:"dir,omitempty" jsonschema:"import_rimstack: RimStack's data folder (default: where RimStack keeps it)"`
	All                  bool    `json:"all,omitempty" jsonschema:"import_rimcrow, import_rimstack: no truncation"`
	DryRun               bool    `json:"dry_run,omitempty" jsonschema:"report what would happen, change nothing"`
	Prev                 bool    `json:"prev,omitempty"`
	Confirm              bool    `json:"confirm,omitempty"`
	Token                string  `json:"token,omitempty"`
}
