package mcp_test

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/surface/mcp"
	"github.com/ToumanLin/RimArcho/internal/testkit"
)

// TestRule14Disclosure: 14 §3. Optional update help must be discoverable in
// both groups without copying the workflow into the connection instructions.
func TestRule14Disclosure(t *testing.T) {
	t.Parallel()
	e := testkit.New(t)
	for _, group := range []mcp.Group{mcp.Core, mcp.All} {
		cs := connectGroup(t, e, group)
		res, err := cs.ListTools(t.Context(), nil)
		if err != nil {
			t.Fatal(err)
		}
		size := func(v any) int {
			b, err := json.Marshal(v)
			if err != nil {
				t.Fatal(err)
			}
			return len(b)
		}
		// Project a small, read-only discovery profile without changing the
		// actual SDK catalog. Keep the JSON wrapper and the real schemas.
		discovery := []string{"guide", "status", "find_mods", "get_mod", "list_library", "list_operations", "list_changes"}
		projected := *res
		projected.Tools = nil
		schemas := 0
		for _, tool := range res.Tools {
			schemas += size(tool.InputSchema)
			if tool.Name == "get_mod" {
				var input struct {
					Properties map[string]json.RawMessage
					Required   []string
				}
				raw, err := json.Marshal(tool.InputSchema)
				if err != nil || json.Unmarshal(raw, &input) != nil || !slices.Equal(input.Required, []string{"ref"}) {
					t.Fatalf("get_mod must require only ref: %s", raw)
				}
				for _, name := range []string{"env", "ref", "view", "search", "offset", "diff"} {
					if input.Properties[name] == nil {
						t.Errorf("missing get_mod field %s", name)
					}
				}
			}
			if slices.Contains(discovery, tool.Name) {
				if !tool.Annotations.ReadOnlyHint {
					t.Fatalf("write tool in discovery: %s", tool.Name)
				}
				projected.Tools = append(projected.Tools, tool)
			}
		}
		if len(projected.Tools) != len(discovery) {
			t.Fatal("missing discovery tool")
		}
		index, bad := call(t, cs, "guide", nil)
		if bad || !strings.Contains(index, "updates") {
			t.Fatal(index)
		}
		help, bad := call(t, cs, "guide", map[string]any{"topic": "updates"})
		if bad || len(help) > 3072 || strings.Contains(cs.InitializeResult().Instructions, "view=versions") {
			t.Fatal(help)
		}
		for _, word := range []string{"view=versions", "view=activity", "diff=", "--tools all", "untrusted"} {
			if !strings.Contains(help, word) {
				t.Errorf("updates guide omits %q", word)
			}
		}
		t.Logf("disclosure %s: instructions=%dB catalog=%dB schemas=%dB projection=%dB guide_index=%dB updates=%dB", group, len(cs.InitializeResult().Instructions), size(res), schemas, size(projected), len(index), len(help))
	}
}
