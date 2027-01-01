package mcp_test

import (
	"context"
	"fmt"
	"github.com/ToumanLin/RimArcho/internal/app"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/ToumanLin/RimArcho/internal/cmds"
	"github.com/ToumanLin/RimArcho/internal/surface/mcp"
	"github.com/ToumanLin/RimArcho/internal/testkit"
)

// connect serves e.App with every tool (--tools all) over in-memory transports and
// returns a client session.
func connect(t *testing.T, e *testkit.Env) *sdk.ClientSession {
	t.Helper()
	return connectGroup(t, e, mcp.All)
}

// connectGroup is connect for one tool group.
func connectGroup(t *testing.T, e *testkit.Env, g mcp.Group) *sdk.ClientSession {
	t.Helper()
	ctx := context.Background()
	ct, st := sdk.NewInMemoryTransports()
	srv := mcp.New(e.App, g)
	if _, err := srv.SDK().Connect(ctx, st, nil); err != nil {
		t.Fatal(err)
	}
	c := sdk.NewClient(&sdk.Implementation{Name: "test", Version: "0"}, nil)
	cs, err := c.Connect(ctx, ct, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { cs.Close() })
	return cs
}

func call(t *testing.T, cs *sdk.ClientSession, name string, args map[string]any) (string, bool) {
	t.Helper()
	res, err := cs.CallTool(context.Background(), &sdk.CallToolParams{Name: name, Arguments: args})
	if err != nil {
		t.Fatalf("%s: %v", name, err)
	}
	var sb strings.Builder
	for _, c := range res.Content {
		sb.WriteString(c.(*sdk.TextContent).Text)
	}
	return sb.String(), res.IsError
}

func TestToolsAndAnnotations(t *testing.T) {
	t.Parallel()
	e := testkit.New(t)
	cs := connect(t, e)
	res, err := cs.ListTools(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]string{ // name → expected annotation: ro, write, destructive
		"guide":  "ro", // 14 §3: the detail behind the short descriptions
		"status": "ro", "find_mods": "ro", "get_mod": "ro", "get_mod_settings": "ro", "get_def": "ro", "get_patches": "ro", "get_harmony": "ro",
		"explain_relation": "ro", "list_problems": "ro", "list_changes": "ro", "list_operations": "ro", "analyze_log": "ro", "search_files": "ro",
		"read_source": "ro", "edit_loadout": "write", "save_loadout": "destructive",
		"get_description": "ro", "set_player_data": "write", "set_mod_settings": "write",
		"test_run":        "write",
		"estimate_memory": "ro",
		"check_links":     "ro", "repair_links": "destructive",
		// 13 §1.2: the player actions that only had CLI commands.
		"manage_rules": "write", "ignore_problem": "write", "scan": "write", "exchange_list": "write",
		"mute_version_warnings": "write",
		"manage_packs":          "destructive", "resolve_identity": "destructive", "manage_hidden": "destructive", "maintenance": "destructive",
		"pin_mod": "write", "unpin_mod": "write",
		// 0.9: launching, plans and their history.
		"launch_game": "destructive", "manage_plans": "destructive", "plan_history": "ro",
		// 16 §2.9: Mod library.
		"list_library": "ro", "manage_library": "destructive", "list_translations": "ro",
		// 11 §1: subscriptions RimArcho installs and updates (Git, download pages, SteamCMD).
		"manage_subscriptions": "destructive",
		// Uninstall: only its dry run (14 §2).
		"preview_uninstall": "ro", "draft_feedback": "ro",
		// Texture optimisation (10 §2).
		"manage_textures": "destructive",
		// Saves (12 §1.6, §4.4): a fix subscribes through Steam, so it is open-world.
		"list_saves": "ro", "get_save": "ro", "manage_saves": "destructive",
		// Looks (21): the writes go into RimArcho's generated Mods, each with its undo.
		"list_looks": "ro", "manage_looks": "write",
		// 13 §4.4: an upload through Steam, so open-world.
		"publish_mod": "destructive",
		// 19 §10: the lag analysis starts the game in isolated data, like test_run.
		"analyze_lag": "write",
		// 19 §10.1: its runs start the game in isolated data; a deleted report can be restored.
		"performance": "write",
		// 20 §2: resident sessions (a game in isolated data, like test_run) and the jobs of long calls.
		"test_session": "write", "job": "ro",
	}
	openWorld := map[string]bool{"get_description": true, "exchange_list": true, "maintenance": true, "manage_subscriptions": true, "manage_saves": true, "publish_mod": true}
	seen := map[string]bool{}
	for _, tl := range res.Tools {
		seen[tl.Name] = true
		kind, ok := want[tl.Name]
		if !ok {
			t.Errorf("unexpected tool %s", tl.Name)
			continue
		}
		a := tl.Annotations
		switch {
		case a == nil:
			t.Errorf("%s: no annotations", tl.Name)
		case kind == "ro" && !a.ReadOnlyHint:
			t.Errorf("%s: want readOnlyHint", tl.Name)
		case kind != "ro" && (a.ReadOnlyHint || a.DestructiveHint == nil || *a.DestructiveHint != (kind == "destructive")):
			t.Errorf("%s: annotations %+v, want %s", tl.Name, a, kind)
		case a.OpenWorldHint == nil || *a.OpenWorldHint != openWorld[tl.Name]:
			t.Errorf("%s: openWorldHint %v, want %v", tl.Name, a.OpenWorldHint, openWorld[tl.Name])
		}
		// 14 §3: every tool's guide topic gives an example call with output.
		if text, ok := cmds.Guide(tl.Name); tl.Name != "guide" && (!ok || !strings.Contains(text, "Example: "+tl.Name+" {")) {
			t.Errorf("%s: no guide topic with an example call", tl.Name)
		}
	}
	for n := range want {
		if !seen[n] {
			t.Errorf("tool %s missing", n)
		}
	}
	r := cs.InitializeResult()
	if r == nil || !strings.Contains(r.Instructions, "analyze_log") || !strings.Contains(r.Instructions, "guide topic=diagnose") {
		t.Fatal("server instructions do not lead to the diagnosis workflow")
	}
	if text, _ := cmds.Guide("diagnose"); !strings.Contains(text, "Classify the failure") || !strings.Contains(text, "guide topic=errors") {
		t.Error("guide topic diagnose is not the diagnosis workflow")
	}
	if text, _ := cmds.Guide("errors"); !strings.Contains(text, "Save loading") || !strings.Contains(text, "pattern=<id>") {
		t.Error("guide topic errors is not the pattern checklist")
	}
	// Every destructive tool is named in the instructions' list; "unsaved" is gone (07 §3).
	for n, kind := range want {
		if kind == "destructive" && !strings.Contains(r.Instructions, n+",") && !strings.Contains(r.Instructions, n+")") {
			t.Errorf("instructions do not list destructive tool %s", n)
		}
	}
	for _, tl := range res.Tools {
		if strings.Contains(tl.Description, "unsaved") || strings.Contains(r.Instructions, "unsaved") {
			t.Errorf("%s: description or instructions still say unsaved", tl.Name)
		}
	}
}

// I1: the same command through the CLI and through MCP gives identical text. I5: default
// output is at most 40 lines.
func TestCLIParity(t *testing.T) {
	t.Parallel()
	e := testkit.New(t)
	e.HarmonyLogFixture()
	e.MustRun("analyze")
	cs := connect(t, e)
	modA := ref(t, e, "Mod A")
	cases := []struct {
		tool string
		args map[string]any
		cli  []string
	}{
		{"status", nil, []string{"status"}},
		{"guide", nil, []string{"guide"}},
		{"guide", map[string]any{"topic": "diagnose"}, []string{"guide", "diagnose"}},
		{"guide", map[string]any{"topic": "search_files"}, []string{"guide", "search_files"}},
		{"guide", map[string]any{"topic": "nope"}, []string{"guide", "nope"}},
		{"find_mods", map[string]any{"query": "mod"}, []string{"find", "mod"}},
		{"find_mods", map[string]any{"active": true}, []string{"list", "--active"}},
		{"get_mod", map[string]any{"ref": modA}, []string{"mod", modA}},
		{"get_mod_settings", map[string]any{}, []string{"mod-settings"}},
		{"get_mod_settings", map[string]any{"ref": modA, "all": true}, []string{"mod-settings", modA, "--all"}},
		{"get_mod_settings", map[string]any{"files": "orphans"}, []string{"mod-settings", "files", "--filter", "orphans"}},
		{"get_mod_settings", map[string]any{"files": "all"}, []string{"mod-settings", "files"}},
		{"set_mod_settings", map[string]any{"action": "recycle", "files": []string{"orphans"}, "dry_run": true}, []string{"mod-settings", "recycle", "--orphans", "--dry-run"}},
		{"set_mod_settings", map[string]any{"action": "recycle", "files": []string{"Mod_a_B.xml", "Mod_c_D.xml"}}, []string{"mod-settings", "recycle", "Mod_a_B.xml", "Mod_c_D.xml"}},
		{"set_mod_settings", map[string]any{"action": "reset", "ref": modA, "dry_run": true}, []string{"mod-settings", "reset", modA, "--dry-run"}},
		{"set_mod_settings", map[string]any{"action": "record", "all": true}, []string{"mod-settings", "record", "--all", "--json"}},
		{"set_mod_settings", map[string]any{"action": "copy_from", "from": "other", "refs": []string{modA}}, []string{"mod-settings", "copy-from", "other", modA}},
		{"get_def", map[string]any{"def": "ThingDef/Lib_Gun"}, []string{"def", "ThingDef/Lib_Gun"}},
		{"get_patches", map[string]any{"failed": true}, []string{"patches", "--failed"}},
		{"get_harmony", map[string]any{"target": "Verse.Pawn.Tick"}, []string{"harmony", "--target", "Verse.Pawn.Tick"}},
		{"get_harmony", map[string]any{"mod": modA}, []string{"harmony", "--mod", modA}},
		{"explain_relation", map[string]any{"a": modA, "b": "pkg:tester.modb"}, []string{"why", modA, "pkg:tester.modb"}},
		{"list_problems", nil, []string{"problems", "--min-severity", "warning"}},
		{"list_problems", map[string]any{"code": "harmony", "min_severity": "info"}, []string{"problems", "--code", "harmony", "--min-severity", "info"}},
		{"list_changes", nil, []string{"changes"}},
		{"list_operations", nil, []string{"ops"}},
		{"list_operations", map[string]any{"failed": true, "op": "save", "since": "2d", "all": true}, []string{"ops", "--since", "2d", "--op", "save", "--failed", "--all"}},
		{"analyze_log", nil, []string{"log"}},
		{"analyze_log", map[string]any{"cluster": "E3"}, []string{"log", "--cluster", "E3"}},
		{"analyze_log", map[string]any{"text": testkit.FixtureLog(`C:\x\Compat.xml`)}, []string{"log", "--text", testkit.FixtureLog(`C:\x\Compat.xml`)}},
		{"analyze_log", map[string]any{"cluster": "E1", "game_version": "1.6"}, []string{"log", "--cluster", "E1", "--game-version", "1.6"}},
		{"analyze_log", map[string]any{"pattern": "pattern:g:xref.def"}, []string{"pattern", "pattern:g:xref.def"}},
		{"analyze_log", map[string]any{"pattern": "list"}, []string{"pattern", "list"}},
		{"search_files", map[string]any{"pattern": "Lib_Gun"}, []string{"files", "search", "Lib_Gun"}},
		{"search_files", map[string]any{"pattern": "Lib_Gun", "def": true, "word": true, "case_sensitive": true, "mods": []string{modA, "pkg:tester.modb"}, "mode": "count", "page": 1, "limit": 2, "per_file": 1, "game_version": "1.6"}, []string{"files", "search", "Lib_Gun", "--def", "--word", "--case", "--mod", modA, "--mod", "pkg:tester.modb", "--mode", "count", "--page", "1", "--limit", "2", "--per-file", "1", "--game-version", "1.6"}},
		{"search_files", map[string]any{"pattern": "Lib.Gun", "regex": true, "mod": modA, "kind": "defs,patches", "languages": true, "lang": []string{"English", "French"}, "all_versions": true, "game": "without", "all": true}, []string{"files", "search", "Lib.Gun", "--regex", "--mod", modA, "--kind", "defs,patches", "--languages", "--lang", "English", "--lang", "French", "--all-versions", "--game", "without", "--all"}},
		{"search_files", map[string]any{"pattern": "Lib_Gun", "page": -1}, []string{"files", "search", "Lib_Gun", "--page", "-1"}},
		{"save_loadout", map[string]any{"dry_run": true}, []string{"save", "--dry-run"}},
		{"preview_uninstall", map[string]any{"keep_locked": true}, []string{"uninstall", "--dry-run", "--keep-locked"}},
		{"draft_feedback", nil, []string{"feedback"}},
		{"draft_feedback", map[string]any{"kind": "bug", "title": "T", "answers": map[string]any{"did": "x", "files": "yes"}, "attach": []any{"mods", "ops"}}, []string{"feedback", "bug", "--title", "T", "--did", "x", "--files", "--attach", "mods,ops"}},
		{"manage_textures", map[string]any{"action": "optimize", "plan": true, "scale": 50, "dry_run": true}, []string{"textures", "optimize", "--plan", "--scale", "50", "--dry-run"}},
		{"manage_textures", map[string]any{"action": "status", "refs": []string{modA}}, []string{"textures", "status", modA}},
		{"manage_textures", map[string]any{"action": "cache"}, []string{"textures", "cache"}},
		{"manage_textures", map[string]any{"action": "cache_clean", "dry_run": true}, []string{"textures", "cache", "clean", "--dry-run"}},
		{"manage_textures", map[string]any{"action": "cache_clean", "tests": true, "dry_run": true}, []string{"textures", "cache", "clean", "--tests", "--dry-run"}},
		{"list_looks", map[string]any{"filter": "overridden", "mod": modA, "all": true}, []string{"looks", "--mod", modA, "--filter", "overridden", "--all"}},
		{"list_looks", map[string]any{"action": "style_choices", "look": "a/b", "from": modA}, []string{"looks", "style", "choices", "a/b", "--from", modA}},
		{"manage_looks", map[string]any{"action": "apply", "look": "a/b", "from": modA, "slots": []string{"south", "north"}, "scope": "all", "dry_run": true},
			[]string{"looks", "apply", "a/b", "--from", modA, "--slot", "south", "--slot", "north", "--scope", "all", "--dry-run"}},
		{"manage_looks", map[string]any{"action": "style_add", "look": "a/b", "from": modA, "category": "Rustic", "random": true}, []string{"looks", "style", "add", "a/b", "--from", modA, "--category", "Rustic", "--random"}},
		{"manage_looks", map[string]any{"action": "style_remove", "entry": "3"}, []string{"looks", "style", "remove", "3"}},
		{"edit_loadout", map[string]any{"action": "sort", "dry_run": true}, []string{"sort", "--dry-run"}},
		{"edit_loadout", map[string]any{"action": "ignore_external"}, []string{"loadout", "ignore-external"}},
		{"get_description", map[string]any{"ref": modA, "offline": true}, []string{"describe", modA, "--offline"}},
		// The read-only pages folded into status, and the read-only actions of the 13 §1.2
		// tools (their write actions: TestGoldenManageTools).
		{"status", map[string]any{"show": "envs"}, []string{"env", "list"}},
		{"status", map[string]any{"show": "folders"}, []string{"folder", "list"}},
		{"status", map[string]any{"show": "settings"}, []string{"config", "get"}},
		{"status", map[string]any{"show": "data"}, []string{"data", "status"}},
		{"status", map[string]any{"show": "db"}, []string{"db", "status"}},
		{"status", map[string]any{"show": "cache"}, []string{"cache", "status"}},
		{"manage_rules", map[string]any{"action": "list"}, []string{"rule", "list"}},
		{"resolve_identity", map[string]any{"action": "list", "all": true}, []string{"identity", "list", "--all"}},
		{"manage_packs", map[string]any{"action": "list"}, []string{"pack", "list"}},
		{"exchange_list", map[string]any{"action": "export", "format": "rimsort"}, []string{"loadout", "export", "--format", "rimsort"}},
		{"manage_hidden", map[string]any{"action": "trash", "ref": modA, "dry_run": true}, []string{"trash", modA, "--dry-run"}},
		{"maintenance", map[string]any{"action": "gc", "dry_run": true}, []string{"gc", "--dry-run"}},
		{"ignore_problem", map[string]any{"ref": "p:000000"}, []string{"problems", "ignore", "p:000000"}},
		{"pin_mod", map[string]any{"ref": modA, "dry_run": true}, []string{"pin", modA, "--dry-run"}},
		{"pin_mod", map[string]any{"ref": modA, "update": true}, []string{"pin", modA, "--update"}},
		{"unpin_mod", map[string]any{"ref": modA, "dry_run": true}, []string{"unpin", modA, "--dry-run"}},
		// 0.9: the read-only side of plans and history (write actions: TestGoldenManageTools).
		{"plan_history", nil, []string{"loadout", "log"}},
		{"plan_history", map[string]any{"action": "log", "all": true}, []string{"loadout", "log", "--all"}},
		{"plan_history", map[string]any{"action": "diff", "from": "v1", "to": "workspace"}, []string{"loadout", "diff", "v1", "workspace"}},
		{"plan_history", map[string]any{"action": "steps", "all": true}, []string{"history", "--all"}},
		{"manage_plans", nil, []string{"plan", "list"}},
		{"launch_game", map[string]any{"dry_run": true}, []string{"launch", "--dry-run"}},
		// 16 §2.9: the library (its write actions: TestGoldenManageTools).
		{"list_library", nil, []string{"library"}},
		{"list_library", map[string]any{"search": "mod", "include": []string{"source:local", "used:none"}, "exclude": []string{"tag:x"}, "sort": "size"},
			[]string{"library", "--search", "mod", "--include", "source:local", "--include", "used:none", "--exclude", "tag:x", "--sort", "size"}},
		{"list_library", map[string]any{"facets": true}, []string{"library", "--facets"}},
		{"list_translations", map[string]any{"missing": true}, []string{"translations", "--missing"}},
		{"list_library", map[string]any{"lineage": modA}, []string{"library", "--lineage", modA}},
		{"manage_library", map[string]any{"action": "move_to_locked", "refs": []string{modA}, "dry_run": true}, []string{"library", "move-to-locked", modA, "--dry-run"}},
	}
	searchMS := regexp.MustCompile(`(files search [^\n]*, )[0-9]+ ms\)`)
	for _, c := range cases {
		got, isErr := call(t, cs, c.tool, c.args)
		want, code := e.Run(c.cli...)
		if c.tool != "guide" || code != cmds.ExitOK {
			want = cmds.MCPHints(want) // 13 §1.1: the same text, its suggested commands as tool calls
		}
		if searchMS.ReplaceAllString(got, "${1}<ms> ms)") != searchMS.ReplaceAllString(want, "${1}<ms> ms)") {
			t.Errorf("%s %v: MCP text differs from `archo %s`:\n--- mcp\n%s\n--- cli\n%s", c.tool, c.args, strings.Join(c.cli[:1], " "), got, want)
		}
		if isErr != (code == cmds.ExitError || code == cmds.ExitUsage) {
			t.Errorf("%s: isError=%v, exit %d", c.tool, isErr, code)
		}
		if n := strings.Count(strings.TrimRight(got, "\n"), "\n") + 1; n > 40 {
			t.Errorf("%s %v: %d lines (I5: at most 40)", c.tool, c.args, n)
		}
	}
	// L7: the cursor analyze_log returned, given back as since.
	m := regexp.MustCompile(`cursor: (\S+)`).FindStringSubmatch(e.MustRun("log"))
	if m == nil {
		t.Fatal("archo log printed no cursor")
	}
	got, _ := call(t, cs, "analyze_log", map[string]any{"since": m[1]})
	if want, _ := e.Run("log", "--since", m[1]); got != cmds.MCPHints(want) || !strings.Contains(got, "(nothing new)") {
		t.Errorf("analyze_log since: MCP text differs from `archo log --since`:\n--- mcp\n%s\n--- cli\n%s", got, want)
	}
}

// I2: references printed by one tool are accepted by the others.
func TestRefsRoundTrip(t *testing.T) {
	t.Parallel()
	e := testkit.New(t)
	e.HarmonyLogFixture()
	cs := connect(t, e)
	refRe := regexp.MustCompile(`(?:^|[\s\[])(#[0-9a-z]{4}|p:[0-9a-f]{6}|log:E\d+|def:\w+/\w+|pkg:[\w.]+|pattern:g:[\w.-]*\w)\b`)
	seen := map[string]bool{}
	for _, c := range []struct {
		tool string
		args map[string]any
	}{
		{"get_harmony", map[string]any{"target": "Verse.Pawn.Tick"}},
		{"analyze_log", nil},
		{"list_problems", map[string]any{"min_severity": "info"}},
		{"get_patches", map[string]any{"failed": true}},
		{"analyze_log", map[string]any{"cluster": "E2"}},
	} {
		out, _ := call(t, cs, c.tool, c.args)
		for _, m := range refRe.FindAllStringSubmatch(out, -1) {
			seen[m[1]] = true
		}
	}
	if len(seen) < 8 {
		t.Fatalf("only %d refs found: %v", len(seen), seen)
	}
	for r := range seen {
		var tool string
		var args map[string]any
		switch {
		case strings.HasPrefix(r, "#"), strings.HasPrefix(r, "pkg:"):
			tool, args = "get_mod", map[string]any{"ref": r}
		case strings.HasPrefix(r, "p:"):
			tool, args = "list_problems", map[string]any{"ref": r}
		case strings.HasPrefix(r, "log:"):
			tool, args = "analyze_log", map[string]any{"cluster": r}
		case strings.HasPrefix(r, "def:"):
			tool, args = "get_def", map[string]any{"def": r}
		case strings.HasPrefix(r, "pattern:"):
			tool, args = "analyze_log", map[string]any{"pattern": r}
		}
		if out, isErr := call(t, cs, tool, args); isErr {
			t.Errorf("%s %s: %s", tool, r, out)
		}
	}
}

// I3: a packageId with several instances lists the candidates instead of picking one.
func TestAmbiguousPackage(t *testing.T) {
	t.Parallel()
	e := testkit.New(t)
	e.HarmonyLogFixture()
	e.WriteMod(filepath.Join(e.Game, "Mods", "ModA_copy"), testkit.Mod{PackageID: "tester.moda", Name: "Mod A (local copy)", Author: "Tester"})
	e.MustRun("scan")
	cs := connect(t, e)
	out, _ := call(t, cs, "get_mod", map[string]any{"ref": "pkg:tester.moda"})
	for _, name := range []string{"Mod A", "Mod A (local copy)"} {
		if r := ref(t, e, name); !strings.Contains(out, r) {
			t.Errorf("candidate %s (%s) not listed:\n%s", name, r, out)
		}
	}
	if strings.Contains(out, "status:") {
		t.Errorf("picked one instance instead of listing candidates:\n%s", out)
	}
}

// I5: a long list is cut at 40 lines with the command that shows everything.
func TestTruncation(t *testing.T) {
	t.Parallel()
	e := testkit.New(t)
	var active []string
	for i := 0; i < 60; i++ {
		pkg := fmt.Sprintf("tester.m%02d", i)
		e.WriteMod(filepath.Join(e.Game, "Mods", fmt.Sprintf("M%02d", i)), testkit.Mod{PackageID: pkg, Name: fmt.Sprintf("Many %02d", i)})
		active = append(active, pkg)
	}
	e.WriteModsConfig("1.6.4633 rev1261", append([]string{"ludeon.rimworld"}, active...)...)
	e.AddEnv(false)
	e.MustRun("scan")
	cs := connect(t, e)
	for _, c := range []struct {
		tool string
		args map[string]any
	}{{"find_mods", map[string]any{"active": true}}, {"find_mods", map[string]any{"query": "many"}}, {"find_mods", nil}} {
		out, _ := call(t, cs, c.tool, c.args)
		n := strings.Count(strings.TrimRight(out, "\n"), "\n") + 1
		if n > 40 || !strings.Contains(out, "all=true)") {
			t.Errorf("%s %v: %d lines, expansion hint present=%v\n%s", c.tool, c.args, n, strings.Contains(out, "all=true)"), out)
		}
		all := map[string]any{"all": true}
		for k, v := range c.args {
			all[k] = v
		}
		full, _ := call(t, cs, c.tool, all)
		if !strings.Contains(full, "Many 59") {
			t.Errorf("%s all=true does not list everything", c.tool)
		}
	}
}

func ref(t *testing.T, e *testkit.Env, name string) string {
	t.Helper()
	ix, err := e.App.Index()
	if err != nil {
		t.Fatal(err)
	}
	for _, m := range ix.Mods {
		if m.Name == name {
			return ix.Ref(m.ID)
		}
	}
	t.Fatalf("no mod %q", name)
	return ""
}

// Write tools only ever run against synthetic environments: enable, save, rule, undo.
func TestWriteTools(t *testing.T) {
	t.Parallel()
	e := testkit.New(t)
	e.HarmonyLogFixture()
	cs := connect(t, e)
	lib := ref(t, e, "Lib")
	if out, isErr := call(t, cs, "edit_loadout", map[string]any{"action": "enable", "refs": []string{lib}, "before": "pkg:tester.compat"}); isErr || !strings.Contains(out, "1 change unsaved") {
		t.Fatalf("enable:\n%s", out)
	}
	if strings.Contains(e.ReadModsConfig(), "tester.lib") {
		t.Fatal("edit_loadout wrote ModsConfig.xml")
	}
	if out, _ := call(t, cs, "save_loadout", map[string]any{"dry_run": true}); strings.Contains(e.ReadModsConfig(), "tester.lib") {
		t.Fatalf("dry run wrote:\n%s", out)
	}
	if out, isErr := call(t, cs, "save_loadout", nil); isErr || !strings.Contains(e.ReadModsConfig(), "tester.lib") {
		t.Fatalf("save:\n%s", out)
	}
	if out, isErr := call(t, cs, "manage_rules", map[string]any{"kind": "after", "a": "pkg:tester.modc", "b": "pkg:tester.modb"}); isErr || !strings.Contains(out, "r:1") {
		t.Fatalf("manage_rules:\n%s", out)
	}
	for _, tool := range []string{"edit_loadout", "manage_rules", "exchange_list", "manage_packs", "resolve_identity", "manage_hidden", "maintenance", "manage_plans", "plan_history"} {
		args := map[string]any{"action": "bogus"}
		if tool == "manage_hidden" {
			args["ref"] = "#x"
		}
		if out, isErr := call(t, cs, tool, args); !isErr || !strings.Contains(out, "unknown action") {
			t.Errorf("%s: unknown action is an error:\n%s", tool, out)
		}
	}
	if out, isErr := call(t, cs, "status", map[string]any{"show": "bogus"}); !isErr {
		t.Errorf("status: unknown show is an error:\n%s", out)
	}
}

// 14 §1: a tool can name another environment.
func TestEnvParameter(t *testing.T) {
	t.Parallel()
	e := testkit.New(t)
	e.HarmonyLogFixture()
	e.MustRun("env", "add", "other", "--game", e.Game, "--saves", "own")
	e.MustRun("env", "use", "main")
	cs := connect(t, e)
	if out, _ := call(t, cs, "status", nil); !strings.HasPrefix(out, "env:main") {
		t.Fatalf("default env:\n%s", out)
	}
	if out, _ := call(t, cs, "status", map[string]any{"env": "other"}); !strings.HasPrefix(out, "env:other") {
		t.Fatalf("env=other:\n%s", out)
	}
	if out, _ := call(t, cs, "status", nil); !strings.HasPrefix(out, "env:main") {
		t.Fatalf("env is per call:\n%s", out)
	}
	if out, isErr := call(t, cs, "status", map[string]any{"env": "nope"}); !isErr || !strings.Contains(out, `no Game Config named "nope"`) {
		t.Fatalf("unknown env:\n%s", out)
	}
}

// 14 §1: when the analysis takes longer than the wait, the call returns the declaration
// problems with a note, and a later call gets the finished analysis.
func TestStillComputing(t *testing.T) {
	t.Parallel()
	e := testkit.New(t)
	e.HarmonyLogFixture()
	inner := e.App.AnalyzeRunner
	release := make(chan bool)
	e.App.AnalyzeRunner = func(env *app.App, p func(string)) error { <-release; return inner(env, p) }
	e.App.AnalyzeWait = 50 * time.Millisecond
	cs := connect(t, e)
	out, isErr := call(t, cs, "list_problems", nil)
	if isErr || !strings.Contains(out, "analysis: still computing in the background") {
		t.Fatalf("first call:\n%s", out)
	}
	close(release)
	// A later call gets the finished analysis once the background run is done.
	for deadline := time.Now().Add(20 * time.Second); ; time.Sleep(20 * time.Millisecond) {
		out, _ := call(t, cs, "list_problems", map[string]any{"code": "harmony"})
		if strings.Contains(out, "analysis: a:1") && strings.Contains(out, "harmony.multi-transpiler") {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("second call:\n%s", out)
		}
	}
}
