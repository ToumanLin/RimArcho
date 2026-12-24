package mcp_test

import (
	"database/sql"
	"encoding/json"
	"flag"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/ToumanLin/RimArcho/internal/cmds"
	"github.com/ToumanLin/RimArcho/internal/testkit"
)

var freeRe = regexp.MustCompile(`(space: )[0-9.]+ [KMGT]?B`)

// Database footprint changes with the schema. MCP and CLI still compare their
// actual byte counts above the golden check; only that check normalizes the size.
// mcpWindowsShape maps what this transcript says on other systems back to the Windows
// recording, after testkit.WindowsShaped: a path with no drive or backslash needs no
// quotes in a hint, and Linux's todds message names no archo command, so no "(CLI only)".
func mcpWindowsShape(out string) string {
	if runtime.GOOS == "windows" {
		return out
	}
	out = unquotedRootRe.ReplaceAllString(out, `from="$1"`)
	for _, line := range []string{" — the build is refused", ""} {
		win := "todds (the DDS encoder) is not installed; archo textures tool --install downloads it" + line
		out = strings.ReplaceAll(out, win+"\n", win+" (CLI only)\n")
	}
	return out
}

var unquotedRootRe = regexp.MustCompile(`from=(\$ROOT/[^\s"]+)`)

var compactedSizeRe = regexp.MustCompile(`(database compacted: freed [0-9.]+ [KMGT]?B \(now )[0-9.]+ [KMGT]?B(\))`)

var update = flag.Bool("update", false, "rewrite golden files")

// manageEnv is the fixture for the tools of 13 §1.2: a lineage with two copies, a mod that
// comes back under a new package id (an identity question), a hidden subscribed mod, a
// hidden unsubscribed one, a Workshop collection server and a RimCrow database.
func manageEnv(t *testing.T) *testkit.Env {
	t.Helper()
	e := testkit.New(t)
	e.AddWorkshop("2009463077", testkit.Mod{PackageID: "brrainz.harmony", Name: "Harmony", Files: map[string]string{"Assemblies/0Harmony.dll": "MZ"}})
	a := testkit.Sample("tester.a", "A")
	a.Deps = []string{"brrainz.harmony"}
	ws := e.AddWorkshop("1001", a)
	e.CopyTree(ws, filepath.Join(e.Game, "Mods", "A Local"))
	e.WriteMod(filepath.Join(e.Game, "Mods", "B"), testkit.Sample("tester.b", "B"))
	e.WriteMod(filepath.Join(e.Game, "Mods", "Leftover"), testkit.Sample("tester.leftover", "Leftover"))
	hidden := e.AddWorkshop("4300", testkit.Sample("tester.alone", "Alone"))
	e.Move(filepath.Join(hidden, "About", "About.xml"), filepath.Join(hidden, "About", "About.xml.disabled"))
	gone := e.AddWorkshop("4200", testkit.Sample("tester.gone", "Gone"))
	e.Move(filepath.Join(gone, "About", "About.xml"), filepath.Join(gone, "About", "About.xml.disabled"))
	e.Unsubscribe("4200")
	e.WriteModsConfig("1.6.4633 rev1261", "ludeon.rimworld", "brrainz.harmony", "tester.a")
	e.AddEnv(false)
	e.MustRun("env", "set", "main", "--launch", "direct")
	e.MustRun("scan")
	// Leftover goes away and comes back in another folder under another package id.
	e.Advance(time.Hour)
	e.Remove(filepath.Join(e.Game, "Mods", "Leftover"))
	e.MustRun("scan")
	e.Advance(time.Hour)
	e.WriteMod(filepath.Join(e.Game, "Mods", "Leftover Again"), testkit.Sample("tester.leftover2", "Leftover"))

	e.App.TrashFunc = os.RemoveAll
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		r.ParseForm()
		switch r.URL.Path {
		case "/collection":
			w.Write([]byte(`{"response":{"result":1,"resultcount":1,"collectiondetails":[{"publishedfileid":"3000000001","result":1,"children":[
{"publishedfileid":"1001","sortorder":2,"filetype":0},{"publishedfileid":"2009463077","sortorder":1,"filetype":0},{"publishedfileid":"5550001","sortorder":3,"filetype":0}]}]}}`))
		case "/api":
			var b []string
			for i := 0; ; i++ {
				id := r.Form.Get(fmt.Sprintf("publishedfileids[%d]", i))
				if id == "" {
					break
				}
				b = append(b, `{"publishedfileid":"`+id+`","result":1,"title":"Title `+id+`"}`)
			}
			w.Write([]byte(`{"response":{"publishedfiledetails":[` + strings.Join(b, ",") + `]}}`))
		}
	}))
	t.Cleanup(srv.Close)
	e.App.SteamAPI, e.App.SteamCollectionAPI = srv.URL+"/api", srv.URL+"/collection"

	testkit.RimStackData(t, filepath.Join(e.Root, "RimStack"), map[string]testkit.RimStackNote{"tester.b": {Tags: []string{"stacked"}, Note: "from RimStack"}}, [][2]string{{"tester.a", "tester.b"}}, nil, nil)
	crow := filepath.Join(e.Root, "RimCrow", "data")
	os.MkdirAll(crow, 0o755)
	db, err := sql.Open("sqlite", filepath.Join(crow, "mod_manager.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	for _, s := range []string{
		`CREATE TABLE modasset (path_hash VARCHAR(255) PRIMARY KEY, package_id VARCHAR(255) NOT NULL, path VARCHAR(255) NOT NULL, source VARCHAR(255) NOT NULL, disabled INTEGER NOT NULL)`,
		`CREATE TABLE modinterlock (id VARCHAR(255) PRIMARY KEY, chain TEXT NOT NULL)`,
		`CREATE TABLE usermoddata (mod_id VARCHAR(255) NOT NULL PRIMARY KEY COLLATE NOCASE, alias_name VARCHAR(255), notes TEXT, tags TEXT NOT NULL, sign_color VARCHAR(255), user_mod_type VARCHAR(255), interlock_id VARCHAR(255), ignored_issues TEXT NOT NULL)`,
		`CREATE TABLE groupdata (group_id TEXT PRIMARY KEY, name VARCHAR(255) NOT NULL, color VARCHAR(255) NOT NULL, sort_index INTEGER NOT NULL, is_expanded INTEGER NOT NULL)`,
		`CREATE TABLE groupmod (group_id VARCHAR(255) NOT NULL, mod_id VARCHAR(255) NOT NULL, sort_index INTEGER NOT NULL, PRIMARY KEY (group_id, mod_id))`,
		`INSERT INTO usermoddata VALUES ('tester.b','Bee','a note','[]',NULL,NULL,NULL,'[]')`,
	} {
		if _, err := db.Exec(s); err != nil {
			t.Fatalf("%s: %v", s, err)
		}
	}
	return e
}

type manageStep struct {
	tool string
	args map[string]any
	cli  []string
}

// manageSteps exercises every new tool and every action. Refs are looked up in e, so the
// MCP fixture and the CLI fixture each get their own (identical) refs.
func manageSteps(e *testkit.Env) []func() manageStep {
	r := func(name string) string { return ref(e.T.(*testing.T), e, name) }
	pick := func(name, label string) string {
		ix, _ := e.App.Index()
		for _, m := range ix.Mods {
			if m.Name == name && m.SourceLabel == label {
				return ix.Ref(m.ID)
			}
		}
		e.T.Fatalf("no %s copy of %s", label, name)
		return ""
	}
	lineage := func(name, label string) string {
		ix, _ := e.App.Index()
		for _, m := range ix.Mods {
			if m.Name == name && m.SourceLabel == label {
				return ix.LRef(m.LineageID)
			}
		}
		e.T.Fatalf("no %s copy of %s", label, name)
		return ""
	}
	problem := func(code string) string {
		ps, err := e.App.Problems(false, nil)
		if err != nil {
			e.T.Fatal(err)
		}
		for _, p := range ps.List {
			if p.Code == code {
				return p.Ref
			}
		}
		e.T.Fatalf("no %s problem", code)
		return ""
	}
	var ignored string
	list := filepath.Join(e.Root, "list.txt")
	packList := filepath.Join(e.Root, "first.archolist.json")
	crowDB := filepath.Join(e.Root, "RimCrow", "data", "mod_manager.db")
	stackDir := filepath.Join(e.Root, "RimStack")
	s := func(tool string, args map[string]any, cli ...string) func() manageStep {
		return func() manageStep { return manageStep{tool, args, cli} }
	}
	return []func() manageStep{
		s("status", map[string]any{"show": "envs"}, "env", "list"),
		s("status", map[string]any{"show": "settings"}, "config", "get"),
		s("status", map[string]any{"show": "data"}, "data", "status"),
		s("scan", nil, "scan"),
		s("resolve_identity", map[string]any{"action": "list"}, "identity", "list"),
		s("resolve_identity", map[string]any{"action": "why", "question": "q:1"}, "identity", "why", "q:1"),
		s("resolve_identity", map[string]any{"action": "resolve", "question": "q:1", "answer": "same"}, "identity", "resolve", "q:1", "same"),
		func() manageStep {
			a := pick("A", "local")
			return manageStep{"resolve_identity", map[string]any{"action": "split", "refs": []string{a}}, []string{"lineage", "split", a}}
		},
		func() manageStep {
			l, a := lineage("A", "workshop"), pick("A", "local")
			return manageStep{"resolve_identity", map[string]any{"action": "merge", "refs": []string{l, a}}, []string{"lineage", "merge", l, a}}
		},
		func() manageStep {
			a, b := r("B"), r("Harmony")
			return manageStep{"manage_rules", map[string]any{"action": "add", "kind": "after", "a": a, "b": b, "note": "test"}, []string{"rule", "add", "after", a, b, "--note", "test"}}
		},
		s("manage_rules", map[string]any{"action": "list"}, "rule", "list"),
		s("manage_rules", map[string]any{"action": "remove", "rule": "r:1"}, "rule", "remove", "r:1"),
		func() manageStep {
			ignored = problem("mod.hidden")
			return manageStep{"ignore_problem", map[string]any{"ref": ignored}, []string{"problems", "ignore", ignored}}
		},
		func() manageStep {
			p := ignored
			return manageStep{"ignore_problem", map[string]any{"ref": p, "undo": true}, []string{"problems", "unignore", p}}
		},
		s("exchange_list", map[string]any{"action": "export"}, "loadout", "export"),
		s("exchange_list", map[string]any{"action": "export", "format": "rml", "out": list}, "loadout", "export", "--format", "rml", "--out", list),
		s("exchange_list", map[string]any{"action": "collection", "from": "3000000001"}, "collection", "3000000001"),
		s("exchange_list", map[string]any{"action": "collection", "from": "3000000001", "import": true}, "collection", "3000000001", "--import"),
		s("exchange_list", map[string]any{"action": "import", "from": list}, "loadout", "import", list),
		s("manage_hidden", map[string]any{"action": "unhide", "ref": "ws:4300", "dry_run": true}, "unhide", "ws:4300", "--dry-run"),
		s("manage_hidden", map[string]any{"action": "unhide", "ref": "ws:4300"}, "unhide", "ws:4300"),
		s("manage_hidden", map[string]any{"action": "trash", "ref": "ws:4200", "dry_run": true}, "trash", "ws:4200", "--dry-run"),
		s("manage_hidden", map[string]any{"action": "trash", "ref": "ws:4200"}, "trash", "ws:4200"),
		s("manage_packs", map[string]any{"action": "list"}, "pack", "list"),
		s("manage_packs", map[string]any{"action": "build", "name": "first", "dry_run": true}, "pack", "build", "first", "--dry-run"),
		s("manage_packs", map[string]any{"action": "build", "name": "first", "texture_scale": 50, "dry_run": true}, "pack", "build", "first", "--textures", "--texture-scale", "50", "--dry-run"),
		s("manage_packs", map[string]any{"action": "build", "name": "first", "textures": true}, "pack", "build", "first", "--textures"),
		s("manage_packs", map[string]any{"action": "build", "name": "first"}, "pack", "build", "first"),
		s("manage_packs", map[string]any{"action": "check", "name": "first"}, "pack", "check", "first"),
		s("manage_packs", map[string]any{"action": "launch", "name": "first", "dry_run": true}, "pack", "launch", "first", "--dry-run"),
		s("manage_packs", map[string]any{"action": "launch", "name": "first"}, "pack", "launch", "first"),
		// 10 §3: the pack's links stay in Mods/ after the game; a launch from Steam would load them.
		s("list_problems", map[string]any{"code": "pack"}, "problems", "--code", "pack", "--min-severity", "warning"),
		s("manage_packs", map[string]any{"action": "unlink", "dry_run": true}, "pack", "unlink", "--dry-run"),
		s("manage_packs", map[string]any{"action": "unlink"}, "pack", "unlink"),
		s("list_problems", map[string]any{"code": "pack"}, "problems", "--code", "pack", "--min-severity", "warning"),
		s("manage_packs", map[string]any{"action": "export", "name": "first", "file": packList, "list": true}, "pack", "export", "first", packList, "--list"),
		s("manage_packs", map[string]any{"action": "import", "file": packList}, "pack", "import", packList),
		s("manage_packs", map[string]any{"action": "stop", "name": "first"}, "pack", "stop", "first"),
		s("manage_packs", map[string]any{"action": "remove", "name": "first", "dry_run": true}, "pack", "remove", "first", "--dry-run"),
		s("manage_packs", map[string]any{"action": "remove", "name": "first"}, "pack", "remove", "first"),
		s("manage_packs", map[string]any{"action": "list"}, "pack", "list"),
		s("maintenance", map[string]any{"action": "data_update", "datasets": []string{"rules"}, "dry_run": true}, "data", "update", "rules", "--dry-run"),
		s("maintenance", map[string]any{"action": "import_rimcrow", "db": crowDB, "dry_run": true}, "import", "rimcrow", "--db", crowDB, "--dry-run"),
		s("maintenance", map[string]any{"action": "import_rimcrow", "db": crowDB}, "import", "rimcrow", "--db", crowDB),
		s("maintenance", map[string]any{"action": "import_rimstack", "dir": stackDir, "dry_run": true}, "import", "rimstack", "--dir", stackDir, "--dry-run"),
		s("maintenance", map[string]any{"action": "import_rimstack", "dir": stackDir}, "import", "rimstack", "--dir", stackDir),
		s("maintenance", map[string]any{"action": "gc", "dry_run": true}, "gc", "--dry-run"),
		s("maintenance", map[string]any{"action": "gc"}, "gc"),
		s("maintenance", map[string]any{"action": "vacuum", "dry_run": true}, "db", "vacuum", "--dry-run"),
		s("maintenance", map[string]any{"action": "vacuum"}, "db", "vacuum"),
		// 0.9: history, going back to a version, plans (I10) and launching.
		func() manageStep {
			h := r("Harmony")
			return manageStep{"edit_loadout", map[string]any{"action": "disable", "refs": []string{h}}, []string{"disable", h}}
		},
		s("plan_history", nil, "loadout", "log"),
		s("plan_history", map[string]any{"action": "steps"}, "history"),
		s("plan_history", map[string]any{"action": "diff"}, "loadout", "diff"),
		s("plan_history", map[string]any{"action": "diff", "from": "v1", "to": "workspace"}, "loadout", "diff", "v1", "workspace"),
		s("edit_loadout", map[string]any{"action": "checkout", "version": "v1"}, "loadout", "checkout", "v1"),
		s("plan_history", map[string]any{"action": "steps"}, "history"),
		s("manage_plans", nil, "plan", "list"),
		s("manage_plans", map[string]any{"action": "new", "name": "copy", "from": "current"}, "plan", "new", "copy", "--from", "current"),
		s("manage_plans", map[string]any{"action": "new", "name": "first", "from": "v1"}, "plan", "new", "first", "--from", "v1"),
		s("manage_plans", map[string]any{"action": "new", "name": "empty"}, "plan", "new", "empty"),
		s("manage_plans", map[string]any{"action": "use", "name": "copy"}, "plan", "use", "copy"),
		s("manage_plans", map[string]any{"action": "rename", "name": "copy", "new_name": "raid night"}, "plan", "rename", "copy", "raid night"),
		s("manage_plans", map[string]any{"action": "remove", "name": "empty"}, "plan", "remove", "empty", "--yes"),
		s("manage_plans", map[string]any{"action": "import", "from": list, "name": "from file"}, "loadout", "import", list, "from file", "--new"),
		s("manage_plans", map[string]any{"action": "list"}, "plan", "list"),
		s("manage_plans", map[string]any{"action": "use", "name": "raid night"}, "plan", "use", "raid night"),
		s("launch_game", map[string]any{"dry_run": true}, "launch", "--dry-run"),
		s("launch_game", nil, "launch"),
		s("plan_history", nil, "loadout", "log"),
		// 16 §2.9: the library, moving a spare copy into the lock library, removing from plans.
		s("list_library", map[string]any{"include": []string{"used:none"}}, "library", "--include", "used:none"),
		func() manageStep {
			a := pick("A", "local")
			return manageStep{"manage_library", map[string]any{"action": "move_to_locked", "refs": []string{a}, "dry_run": true}, []string{"library", "move-to-locked", a, "--dry-run"}}
		},
		func() manageStep {
			a := pick("A", "local")
			return manageStep{"manage_library", map[string]any{"action": "move_to_locked", "refs": []string{a}}, []string{"library", "move-to-locked", a}}
		},
		func() manageStep {
			l := lineage("A", "workshop")
			return manageStep{"list_library", map[string]any{"lineage": l}, []string{"library", "--lineage", l}}
		},
		func() manageStep {
			h := r("Harmony")
			return manageStep{"manage_library", map[string]any{"action": "remove_from_plans", "refs": []string{h}}, []string{"library", "remove-from-plans", h}}
		},
		func() manageStep {
			g := r("Gone")
			return manageStep{"manage_library", map[string]any{"action": "subscribe", "refs": []string{g}, "dry_run": true}, []string{"workshop", "subscribe", g, "--dry-run"}}
		},
		func() manageStep {
			a := pick("A", "locked")
			return manageStep{"set_player_data", map[string]any{"action": "copy_note", "refs": []string{a}, "text": "kept for the 1.5 save"}, []string{"note", a, "kept for the 1.5 save", "--copy"}}
		},
		func() manageStep {
			a := pick("A", "locked")
			return manageStep{"set_player_data", map[string]any{"action": "tag_add", "refs": []string{a}, "tags": []string{"visual", "looks"}}, []string{"tag", "add", a, "visual", "looks"}}
		},
		func() manageStep {
			return manageStep{"set_player_data", map[string]any{"action": "tag_merge", "tags": []string{"visual"}, "text": "looks", "dry_run": true}, []string{"tag", "merge", "visual", "--into", "looks", "--dry-run"}}
		},
		func() manageStep {
			return manageStep{"set_player_data", map[string]any{"action": "tag_rename", "tags": []string{"looks"}, "text": "visuals"}, []string{"tag", "rename", "looks", "visuals"}}
		},
		func() manageStep {
			return manageStep{"set_player_data", map[string]any{"action": "tag_note", "tags": []string{"visuals"}, "text": "textures"}, []string{"tag", "note", "visuals", "textures"}}
		},
		func() manageStep {
			return manageStep{"set_player_data", map[string]any{"action": "tag_delete", "tags": []string{"visual", "visuals"}}, []string{"tag", "delete", "visual", "visuals"}}
		},
		func() manageStep {
			l := lineage("A", "workshop")
			return manageStep{"list_library", map[string]any{"lineage": l, "sort": "-size"}, []string{"library", "--lineage", l, "--sort", "-size"}}
		},
	}
}

// TestGoldenManageTools runs every new tool of 13 §1.2 through MCP on one fixture and the
// matching CLI command on an identical one: the texts must be the same (I1), and the MCP
// transcript is compared with testdata/golden/mcp_manage.txt.
func TestGoldenManageTools(t *testing.T) {
	t.Parallel()
	em, ec := manageEnv(t), manageEnv(t)
	cs := connect(t, em)
	// the texts are compared, not the 10 s wait (TestRule162161MCPAnalysisWait): a slow
	// runner under -race needed longer and got "still computing" (CI, 2026-12-24)
	em.App.AnalyzeWait = 2 * time.Minute
	sm, sc := manageSteps(em), manageSteps(ec)
	var sb strings.Builder
	for i := range sm {
		m, c := sm[i](), sc[i]()
		got, isErr := call(t, cs, m.tool, m.args)
		want, code := ec.Run(c.cli...)
		// The free space on the packs drive is the test machine's.
		// A raw document (an exported list is file content) keeps its commands (registry.go).
		if !(len(c.cli) == 2 && c.cli[0] == "loadout" && c.cli[1] == "export") {
			want = cmds.MCPHints(want)
		}
		got, want = freeRe.ReplaceAllString(em.Scrub(got), "$1<free>"), freeRe.ReplaceAllString(ec.Scrub(want), "$1<free>")
		if got != want {
			t.Errorf("%s %v: MCP text differs from `archo %s`:\n--- mcp\n%s\n--- cli\n%s", m.tool, m.args, strings.Join(c.cli, " "), got, want)
		}
		if isErr != (code == cmds.ExitError || code == cmds.ExitUsage) {
			t.Errorf("%s %v: isError=%v, exit %d", m.tool, m.args, isErr, code)
		}
		args, _ := json.Marshal(m.args)
		if m.args == nil {
			args = []byte("{}")
		}
		var unq map[string]any
		json.Unmarshal(args, &unq)
		for k, v := range unq {
			if s, ok := v.(string); ok {
				unq[k] = em.Scrub(s)
			}
		}
		args, _ = json.Marshal(unq)
		fmt.Fprintf(&sb, "> %s %s\n", m.tool, args)
		sb.WriteString(mcpWindowsShape(testkit.WindowsShaped(got)))
		if isErr {
			sb.WriteString("[isError]\n")
		}
		sb.WriteString("\n")
	}
	path := filepath.Join(pkgDir, "..", "..", "..", "testdata", "golden", "mcp_manage.txt")
	if *update {
		if err := os.WriteFile(path, []byte(sb.String()), 0o644); err != nil {
			t.Fatal(err)
		}
		return
	}
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("%v (run go test ./internal/surface/mcp -update)", err)
	}
	actual := compactedSizeRe.ReplaceAllString(sb.String(), "${1}<size>${2}")
	if want := compactedSizeRe.ReplaceAllString(strings.ReplaceAll(string(b), "\r\n", "\n"), "${1}<size>${2}"); actual != want {
		t.Errorf("mcp_manage.txt differs from golden (go test ./internal/surface/mcp -update):\n%s", sb.String())
	}
}
