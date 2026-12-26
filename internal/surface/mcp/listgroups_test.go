package mcp_test

import (
	"strings"
	"testing"
)

// 07 §2.6: an agent makes, edits and removes a list's groups with edit_loadout and sees them
// in find_mods active=true.
func TestRule07GroupsMCP(t *testing.T) {
	t.Parallel()
	e := manageEnv(t)
	cs := connect(t, e)
	edit := func(want string, args map[string]any) {
		t.Helper()
		if out, isErr := call(t, cs, "edit_loadout", args); isErr || !strings.Contains(out, want) {
			t.Fatalf("%v: isError=%v, want %q\n%s", args, isErr, want, out)
		}
	}
	edit("active", map[string]any{"action": "enable", "refs": []string{"pkg:tester.b"}})
	edit("new group 1: Base, 1 mod", map[string]any{"action": "group_new", "name": "Base", "refs": []string{ref(t, e, "Harmony")}})
	edit("new group 2: Inner, 0 mods", map[string]any{"action": "group_new", "name": "Inner", "group": "Base"})
	edit("put 1 mod in Base/Inner", map[string]any{"action": "group_put", "group": "Base/Inner", "refs": []string{"pkg:tester.b"}})
	if out, isErr := call(t, cs, "find_mods", map[string]any{"active": true}); isErr || !strings.Contains(out, "(group Base/Inner)") {
		t.Fatalf("find_mods does not show the group:\n%s", out)
	}
	edit("order locked", map[string]any{"action": "group_lock", "group": "Base"})
	edit("order unlocked", map[string]any{"action": "group_unlock", "group": "Base"})
	edit("sorted Base", map[string]any{"action": "group_sort", "group": "Base"})
	edit("renamed Base to Core Mods", map[string]any{"action": "group_rename", "group": "Base", "name": "Core Mods"})
	edit("took 1 mod out", map[string]any{"action": "group_out", "refs": []string{"pkg:tester.b"}})
	edit("dry run", map[string]any{"action": "group_topics", "dry_run": true})
	edit("removed the group Core Mods", map[string]any{"action": "group_remove", "group": "Core Mods"})
	edit("undid", map[string]any{"action": "undo"})
	if out, _ := call(t, cs, "find_mods", map[string]any{"active": true}); !strings.Contains(out, "(group Core Mods)") {
		t.Fatalf("undo did not bring the group back:\n%s", out)
	}
}
