package mcp_test

import (
	"context"
	"encoding/json"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/buildinfo"
	"github.com/ToumanLin/RimArcho/internal/cmds"
	"github.com/ToumanLin/RimArcho/internal/surface/mcp"
	"github.com/ToumanLin/RimArcho/internal/testkit"
)

// 14 §1: the server is named rimarcho, reports the release version and sends Instructions on
// initialization; 14 §3: Instructions say where to start, that references pass between tools,
// the 24 KB result cap, to rebuild only with dotnet build (never csc), which tools only
// `--tools all` serves, and how to use guide.
func TestRule14ServerAndInstructions(t *testing.T) {
	t.Parallel()
	e := testkit.New(t)
	r := connectGroup(t, e, mcp.Core).InitializeResult()
	if r == nil || r.ServerInfo == nil {
		t.Fatal("no initialize result")
	}
	if r.ServerInfo.Name != "rimarcho" || r.ServerInfo.Version != buildinfo.Version {
		t.Errorf("server %q %q, want rimarcho %q", r.ServerInfo.Name, r.ServerInfo.Version, buildinfo.Version)
	}
	if r.Instructions != mcp.Instructions {
		t.Error("the server does not send Instructions")
	}
	for _, want := range []string{"Start with status", "pass straight to other tools", "24 KB", "dotnet build", "never csc",
		"pin_mod first", "test_run", "archo mcp --tools all", "guide topic=<tool name>"} {
		if !strings.Contains(mcp.Instructions, want) {
			t.Errorf("Instructions do not say %q", want)
		}
	}
	if mcp.MaxOutput != 24<<10 {
		t.Errorf("MaxOutput %d; Instructions promise 24 KB", mcp.MaxOutput)
	}
}

// 14 §1: exit code 3 (an ambiguous reference) is a normal result, because the text lists the
// candidates; exit codes 1 and 2 set isError.
func TestRule14AmbiguousIsNotAnError(t *testing.T) {
	t.Parallel()
	e := testkit.New(t)
	e.HarmonyLogFixture()
	e.WriteMod(filepath.Join(e.Game, "Mods", "ModA_copy"), testkit.Mod{PackageID: "tester.moda", Name: "Mod A (local copy)", Author: "Tester"})
	e.MustRun("scan")
	if _, code := e.Run("mod", "pkg:tester.moda"); code != cmds.ExitAmbiguous {
		t.Fatalf("archo mod: exit %d, want %d", code, cmds.ExitAmbiguous)
	}
	cs := connect(t, e)
	if out, isErr := call(t, cs, "get_mod", map[string]any{"ref": "pkg:tester.moda"}); isErr {
		t.Errorf("an ambiguous reference set isError:\n%s", out)
	}
	if out, isErr := call(t, cs, "get_mod", map[string]any{"ref": "pkg:no.such.mod"}); !isErr {
		t.Errorf("a reference matching nothing is not an error:\n%s", out)
	}
}

// 14 §3: env and game_version are direct fields, so the schema clients see has them; guide,
// list_operations, preview_uninstall, draft_feedback and job have no env parameter (the same
// content in every environment, or they run in the current one).
func TestRule14EnvAndGameVersionInSchemas(t *testing.T) {
	t.Parallel()
	e := testkit.New(t)
	res, err := connect(t, e).ListTools(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	noEnv := []string{"guide", "list_operations", "preview_uninstall", "draft_feedback", "job"}
	gameVersion := []string{"get_def", "get_patches", "get_harmony", "explain_relation", "list_problems", "analyze_log", "search_files", "mute_version_warnings"}
	for _, tl := range res.Tools {
		b, _ := json.Marshal(tl.InputSchema)
		var s struct{ Properties map[string]json.RawMessage }
		if err := json.Unmarshal(b, &s); err != nil {
			t.Fatal(tl.Name, err)
		}
		if _, has := s.Properties["env"]; has == slices.Contains(noEnv, tl.Name) {
			t.Errorf("%s: env in the schema is %v", tl.Name, has)
		}
		if _, has := s.Properties["game_version"]; slices.Contains(gameVersion, tl.Name) && !has {
			t.Errorf("%s: no game_version in the schema", tl.Name)
		}
	}
}

// 14 §3: with no topic, guide lists the tools only `--tools all` serves on their own line,
// the same in either group; an unknown topic is a usage error listing the workflow topics.
func TestRule14GuideTopicList(t *testing.T) {
	t.Parallel()
	e := testkit.New(t)
	core, _ := call(t, connectGroup(t, e, mcp.Core), "guide", nil)
	all, _ := call(t, connect(t, e), "guide", nil)
	if core != all {
		t.Errorf("guide differs between the groups:\n%s\n---\n%s", core, all)
	}
	var line string
	for _, l := range strings.Split(core, "\n") {
		if strings.Contains(l, "only with archo mcp --tools all") {
			line = l
		}
	}
	if line == "" {
		t.Fatalf("no line for the --tools all tools:\n%s", core)
	}
	for _, d := range mcp.Catalog() {
		if d.Name == "guide" {
			continue
		}
		if strings.Contains(line, " "+d.Name) != (d.Group == mcp.All) {
			t.Errorf("%s (group %s): on the --tools all line = %v", d.Name, d.Group, !(d.Group == mcp.All))
		}
	}
	out, isErr := call(t, connect(t, e), "guide", map[string]any{"topic": "nope"})
	if _, code := e.Run("guide", "nope"); code != cmds.ExitUsage || !isErr {
		t.Errorf("unknown topic: exit %d, isError %v", code, isErr)
	}
	for _, topic := range []string{"diagnose", "errors", "plans", "rebuild", "words"} {
		if !strings.Contains(out, topic) {
			t.Errorf("unknown topic text does not list %s:\n%s", topic, out)
		}
	}
}

// 14 §4: `archo mcp config` names the program with its path as it is (non-ASCII kept, for
// reading in the console), warns when that path will move, and ends by saying that the
// arguments `mcp --tools all` serve every tool.
func TestRule14MCPConfigText(t *testing.T) {
	t.Parallel()
	exe := filepath.Join(string(filepath.Separator)+"Users", string([]rune{0x5f20, 0x4e09}), "archo.exe")
	dev := app.MCPConfigFor(exe, true)
	text := cmds.MCPConfigText(dev, dev.Clients)
	if !strings.Contains(text, "program: "+exe+"\n") || !strings.Contains(text, "warning: ") || !strings.Contains(text, "mcp --tools all") {
		t.Errorf("dev build:\n%s", text)
	}
	if rel := app.MCPConfigFor(exe, false); strings.Contains(cmds.MCPConfigText(rel, rel.Clients), "warning: ") {
		t.Error("a path that stays has a warning")
	}
}

// 14 §2: argument mappings the other tests do not pin: list_problems adds
// `--min-severity warning` only without severity, min_severity, all, include_muted or ref;
// check_links and repair_links always ask for JSON, repair only previews with dry_run and
// needs confirm (`--yes`) plus each include; ignore_problem `all` is `--all` and list is
// `problems ignored`; read_source scope=active is `--active --yes` under the 10 s budget.
// Reporting a suspicious Mod has no tool.
func TestRule14ToolArgv(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		tool, args string
		want       []string
	}{
		{"list_problems", `{}`, []string{"problems", "--min-severity", "warning"}},
		{"list_problems", `{"all":true}`, []string{"problems", "--all"}},
		{"list_problems", `{"include_muted":true}`, []string{"problems", "--include-muted"}},
		{"list_problems", `{"severity":"error"}`, []string{"problems", "--severity", "error"}},
		{"scan", `{"full":true}`, []string{"scan", "--full"}},
		{"check_links", `{}`, []string{"links", "check", "--json"}},
		{"check_links", `{"all":true}`, []string{"links", "check", "--all", "--json"}},
		{"repair_links", `{"dry_run":true}`, []string{"links", "repair", "--json", "--dry-run"}},
		{"repair_links", `{"confirm":true,"include":["C:\\x"]}`, []string{"links", "repair", "--json", "--yes", "--include", `C:\x`}},
		{"get_description", `{"ref":"#a","refresh":true}`, []string{"describe", "#a", "--refresh"}},
		{"list_changes", `{"ref":"#a","since":"2d","all":true}`, []string{"changes", "#a", "--since", "2d", "--all"}},
		{"read_source", `{"ref":"#a","type":"X","member":"Y"}`, []string{"source", "#a", "--type", "X", "--member", "Y"}},
		{"read_source", `{"search":"x","scope":"active"}`, []string{"source", "search", "x", "--active", "--yes", "--budget", "10"}},
		{"ignore_problem", `{"ref":"all","undo":true}`, []string{"problems", "unignore", "--all"}},
		{"ignore_problem", `{"list":true}`, []string{"problems", "ignored"}},
		{"get_def", `{"def":"ThingDef/X","mod":"#a","all":true,"game_version":"1.5"}`, []string{"def", "ThingDef/X", "--mod", "#a", "--all", "--game-version", "1.5"}},
		{"explain_relation", `{"a":"#a","b":"#b","game_version":"1.5"}`, []string{"why", "#a", "#b", "--game-version", "1.5"}},
		{"estimate_memory", `{"plan":"x"}`, []string{"plan", "cost", "x"}},
		{"list_saves", `{"review":true}`, []string{"saves", "review", "--read"}},
		{"maintenance", `{"action":"trim_log","prev":true}`, []string{"log", "--trim", "--prev"}},
		{"edit_loadout", `{"action":"stage","refs":["#a"]}`, []string{"stage", "add", "#a"}},
		{"edit_loadout", `{"action":"unstage","refs":["#a"]}`, []string{"stage", "drop", "#a"}},
		{"preview_uninstall", `{"all":true}`, []string{"uninstall", "--dry-run", "--all"}},
		{"performance", `{}`, []string{"perf", "list"}},
		{"performance", `{"action":"compare","report":"x","with":"last"}`, []string{"perf", "compare", "x", "last"}},
		{"performance", `{"action":"export","report":"x:b","format":"data","file":"r"}`, []string{"perf", "export", "x:b", "--format", "data", "--out", "r"}},
		{"performance", `{"action":"unpin","report":"x"}`, []string{"perf", "pin", "x", "--off"}},
		{"performance", `{"action":"run","saves":["A"],"plan_b":"Light","times":3,"deep":true,"estimate":true}`, []string{"perf", "run", "A", "--plan-b", "Light", "--deep", "--times", "3", "--estimate"}},
		{"mute_version_warnings", `{"refs":["#a"],"undo":true}`, []string{"problems", "unmute-version", "#a"}},
		{"manage_library", `{"action":"steam_state","refs":["#a"]}`, []string{"workshop", "state", "#a"}},
	} {
		got, err := mcp.ArgvFor(c.tool, []byte(c.args))
		if err != nil || !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s %s = %q, %v; want %q", c.tool, c.args, got, err, c.want)
		}
	}
	for _, d := range mcp.Catalog() {
		if strings.Contains(d.Name, "security") || strings.Contains(d.Name, "report") {
			t.Errorf("%s: reporting a suspicious Mod has no tool", d.Name)
		}
	}
}
