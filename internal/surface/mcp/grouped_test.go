package mcp_test

import (
	"context"
	"encoding/json"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/cmds"
	"github.com/ToumanLin/RimArcho/internal/surface/mcp"
	"github.com/ToumanLin/RimArcho/internal/testkit"
)

// maxGroupedStart is what a client of the grouped set reads when it connects: Instructions
// and tools/list, in bytes. Raise it only on purpose; every byte is there on every turn.
const maxGroupedStart = 3600

// 14 §3: the grouped set lists three tools and stays small: catalog and run_read are
// read-only, run_change is destructive, so a client that always allows reading still asks
// before a change. It is served beside core and all, which keep their tools.
func TestRule14GroupedServesThreeTools(t *testing.T) {
	t.Parallel()
	e := testkit.New(t)
	cs := connectGroup(t, e, mcp.Grouped)
	res, err := cs.ListTools(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	readOnly := map[string]bool{"catalog": true, "run_read": true, "run_change": false}
	for _, tl := range res.Tools {
		ro, ok := readOnly[tl.Name]
		if !ok || tl.Annotations == nil || tl.Annotations.ReadOnlyHint != ro {
			t.Errorf("%s: annotations %+v", tl.Name, tl.Annotations)
			continue
		}
		if !ro && (tl.Annotations.DestructiveHint == nil || !*tl.Annotations.DestructiveHint) {
			t.Errorf("%s is not marked destructive", tl.Name)
		}
	}
	if len(res.Tools) != 3 {
		t.Errorf("%d tools, want 3", len(res.Tools))
	}
	list, _ := json.Marshal(res)
	instr := cs.InitializeResult().Instructions
	if instr != mcp.GroupedInstructions {
		t.Error("the server does not send GroupedInstructions")
	}
	if n := len(instr) + len(list); n > maxGroupedStart {
		t.Errorf("Instructions %d + tools/list %d = %d bytes, limit %d", len(instr), len(list), n, maxGroupedStart)
	} else {
		t.Logf("grouped: instructions %d + tools/list %d bytes", len(instr), len(list))
	}
}

// 14 §3: every tool of --tools all is reachable from the catalog, which gives its input
// schema as --tools all serves it.
func TestRule14CatalogReachesEveryTool(t *testing.T) {
	t.Parallel()
	e := testkit.New(t)
	cs := connectGroup(t, e, mcp.Grouped)
	all, err := connect(t, e).ListTools(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	index, _ := call(t, cs, "catalog", nil)
	for _, tl := range all.Tools {
		if !strings.Contains(index, " "+tl.Name) {
			t.Errorf("the index misses %s", tl.Name)
		}
		page, isErr := call(t, cs, "catalog", map[string]any{"tool": tl.Name})
		_, rest, ok := strings.Cut(page, "args schema: ")
		if isErr || !ok {
			t.Errorf("catalog tool=%s:\n%s", tl.Name, page)
			continue
		}
		line, _, _ := strings.Cut(rest, "\n")
		var got, want any
		b, _ := json.Marshal(tl.InputSchema)
		if json.Unmarshal([]byte(line), &got) != nil || json.Unmarshal(b, &want) != nil {
			t.Errorf("%s: schema does not parse: %s", tl.Name, line)
			continue
		}
		g, _ := json.Marshal(got)
		w, _ := json.Marshal(want)
		if string(g) != string(w) {
			t.Errorf("%s: schema\n got %s\nwant %s", tl.Name, g, w)
		}
	}
	for _, group := range regexp.MustCompile(`(?m)^  (\w+): `).FindAllStringSubmatch(index, -1) {
		if out, isErr := call(t, cs, "catalog", map[string]any{"group": group[1]}); isErr || !strings.Contains(out, "[") {
			t.Errorf("catalog group=%s:\n%s", group[1], out)
		}
	}
	if out, isErr := call(t, cs, "catalog", map[string]any{"group": "nope"}); !isErr || !strings.Contains(out, "library:") {
		t.Errorf("an unknown group does not list the groups:\n%s", out)
	}
}

// named is a call of run_read or run_change.
func named(tool string, args any) map[string]any { return map[string]any{"tool": tool, "args": args} }

// 14 §3: run_read refuses a change and names run_change, and nothing changes; run_change
// takes it, with the tool's own confirmations. The same call gives the text of --tools all.
func TestRule14GroupedReadAndChange(t *testing.T) {
	t.Parallel()
	e := testkit.New(t)
	e.HarmonyLogFixture()
	e.MustRun("scan")
	cs, all := connectGroup(t, e, mcp.Grouped), connect(t, e)
	tag := map[string]any{"action": "tag_add", "refs": []string{"pkg:tester.moda"}, "tags": []string{"weapons"}}
	if out, isErr := call(t, cs, "run_read", named("set_player_data", tag)); !isErr || !strings.Contains(out, "run_change") {
		t.Errorf("run_read tagged a Mod:\n%s", out)
	}
	if out := e.MustRun("mod", "pkg:tester.moda"); strings.Contains(out, "tags: weapons") {
		t.Fatalf("a refused call changed the tags:\n%s", out)
	}
	if out, isErr := call(t, cs, "run_change", named("set_player_data", tag)); isErr {
		t.Errorf("run_change:\n%s", out)
	}
	if out := e.MustRun("mod", "pkg:tester.moda"); !strings.Contains(out, "tags: weapons") {
		t.Errorf("run_change did not tag the Mod:\n%s", out)
	}
	// the arguments as a string of JSON, and a read through run_change
	if out, isErr := call(t, cs, "run_read", named("find_mods", `{"query":"Mod A"}`)); isErr || !strings.Contains(out, "Mod A") {
		t.Errorf("args as text:\n%s", out)
	}
	if out, isErr := call(t, cs, "run_change", named("find_mods", map[string]any{"query": "Mod A"})); isErr || !strings.Contains(out, "Mod A") {
		t.Errorf("a read through run_change:\n%s", out)
	}
	// a change that needs a confirmation still refuses without one, in the same words
	for _, c := range []struct {
		tool string
		args map[string]any
	}{
		{"maintenance", map[string]any{"action": "delete_log"}},
		{"repair_links", map[string]any{"confirm": false}},
	} {
		want, wantErr := call(t, all, c.tool, c.args)
		got, gotErr := call(t, cs, "run_change", named(c.tool, c.args))
		if got != want || gotErr != wantErr {
			t.Errorf("%s: isError=%v\n%s\n--tools all: isError=%v\n%s", c.tool, gotErr, got, wantErr, want)
		}
	}
}

// 14 §3: a wrong call says which part is wrong and shows the arguments the tool takes.
func TestRule14GroupedErrors(t *testing.T) {
	t.Parallel()
	e := testkit.New(t)
	cs := connectGroup(t, e, mcp.Grouped)
	for _, c := range []struct {
		tool string
		args map[string]any
		want []string
	}{
		{"run_read", nil, []string{"tool is missing", `{"tool":"<name>","args":{…}}`}},
		{"run_read", named("catalog", map[string]any{}), []string{"catalog is a tool of its own"}},
		{"run_read", named("find_mod", map[string]any{}), []string{`no tool "find_mod"`, "catalog"}},
		{"run_change", named("tag_mods", map[string]any{}), []string{`no tool "tag_mods"`, "set_player_data"}},
		{"run_read", named("find_mods", map[string]any{"text": "x"}), []string{`no argument "text"`, "find_mods takes:", "query (a string)"}},
		{"run_read", named("get_mod", map[string]any{}), []string{`argument "ref" is missing`, "ref (a string, required)"}},
		{"run_read", named("list_changes", map[string]any{"all": "yes"}), []string{`argument "all" must be true or false`}},
		{"run_read", map[string]any{"tool": "find_mods", "query": "x"}, []string{`"query" belongs inside args`, `{"tool":"find_mods","args":{"query":…}}`}},
		{"run_read", named("find_mods", "x"), []string{"args must be a JSON object"}},
	} {
		out, isErr := call(t, cs, c.tool, c.args)
		for _, w := range c.want {
			if !isErr || !strings.Contains(out, w) {
				t.Errorf("%s %v: isError=%v, want %q in\n%s", c.tool, c.args, isErr, w, out)
			}
		}
	}
}

var runCallRe = regexp.MustCompile(`run_(read|change) \{`)

// 14 §3: what the grouped set prints names only calls its client can make: guide topics and
// suggestions are run_read or run_change calls, each through the one that takes it, and no
// text sends the client to another set.
func TestRule14GroupedTextsNameItsOwnCalls(t *testing.T) {
	t.Parallel()
	e := testkit.New(t)
	e.HarmonyLogFixture()
	e.MustRun("scan")
	cs := connectGroup(t, e, mcp.Grouped)
	texts := map[string]string{}
	add := func(where, tool string, args map[string]any) {
		out, isErr := call(t, cs, "run_read", named(tool, args))
		if isErr {
			t.Errorf("%s:\n%s", where, out)
		}
		texts[where] = out
	}
	add("the topic list", "guide", map[string]any{})
	for _, topic := range cmds.GuideTopics() {
		add("guide "+topic, "guide", map[string]any{"topic": topic})
	}
	add("status", "status", map[string]any{})
	add("analyze_log", "analyze_log", map[string]any{})
	if !runCallRe.MatchString(texts["analyze_log"]) {
		t.Errorf("analyze_log suggests no call:\n%s", texts["analyze_log"])
	}
	for _, d := range mcp.Catalog() {
		page, _ := call(t, cs, "catalog", map[string]any{"tool": d.Name})
		texts["page "+d.Name] = page
		if !strings.Contains(page, "\nexample: run_") && d.Name != "guide" {
			t.Errorf("%s: its page has no example", d.Name)
		}
	}
	for where, text := range texts {
		if strings.Contains(text, "--tools all") {
			t.Errorf("%s sends the client to --tools all", where)
		}
		for _, at := range runCallRe.FindAllStringIndex(text, -1) {
			var c struct {
				Tool string
				Args json.RawMessage
			}
			if err := json.NewDecoder(strings.NewReader(text[at[1]-1:])).Decode(&c); err != nil {
				continue // a pattern such as {"tool":"<name>",…}
			}
			if strings.HasPrefix(c.Tool, "<") {
				continue
			}
			if len(c.Args) == 0 {
				c.Args = []byte("{}")
			}
			if _, err := mcp.ArgvFor(c.Tool, c.Args); err != nil {
				t.Errorf("%s: %s: %v", where, c.Tool, err)
			}
		}
	}
}

// 14 §3: a suggestion for a command that only a terminal could run in the other sets is a
// call in the grouped set, whose client reaches every tool.
func TestRule14GroupedHints(t *testing.T) {
	t.Parallel()
	for _, c := range []struct{ cli, tool string }{
		{"archo saves fix sv:1 --launch", "manage_saves"},
		{"archo problems unignore p:1", "ignore_problem"},
		{"archo problems unignore --all", "ignore_problem"},
		{"archo tag merge a b --into c", "set_player_data"},
		{"archo save --move-duplicates", "save_loadout"},
		{"archo library --facets", "list_library"},
		{"archo mod-settings recycle --orphans", "set_mod_settings"},
	} {
		if before := cmds.MCPHints("next: " + c.cli); !strings.Contains(before, c.cli) {
			t.Errorf("%s: the core set's text changed: %s", c.cli, before)
		}
		got := mcp.GroupedHints("next: " + c.cli)
		_, call, ok := strings.Cut(got, "next: run_change ")
		var v struct {
			Tool string
			Args json.RawMessage
		}
		if c.tool == "list_library" {
			_, call, ok = strings.Cut(got, "next: run_read ")
		}
		if !ok || json.Unmarshal([]byte(call), &v) != nil || v.Tool != c.tool {
			t.Errorf("%s → %s", c.cli, got)
			continue
		}
		argv, err := mcp.ArgvFor(v.Tool, v.Args)
		want := words(c.cli)[1:]
		slices.Sort(want)
		sorted := slices.Clone(argv)
		slices.Sort(sorted)
		if err != nil || !slices.Equal(sorted, want) {
			t.Errorf("%s → %s runs %v (%v)", c.cli, got, argv, err)
		}
	}
}
