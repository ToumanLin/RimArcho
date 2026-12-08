package mcp_test

import (
	"reflect"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/surface/mcp"
)

// TestRule162W2CopyNoteArgv: MCP writes a copy note with `copy_note` in `set_player_data`
// (empty text clears it) and `reason` in `pin_mod` and `manage_library`, the CLI's
// `note --copy`, `pin --reason` and `library move-to-locked --reason` (16 §2.9 copy notes).
func TestRule162W2CopyNoteArgv(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		tool, args string
		want       []string
	}{
		{"set_player_data", `{"action":"copy_note","refs":["#a"],"text":"kept"}`, []string{"note", "#a", "kept", "--copy"}},
		{"set_player_data", `{"action":"copy_note","refs":["#a"],"text":""}`, []string{"note", "#a", "--copy", "--clear"}},
		{"pin_mod", `{"ref":"#a","reason":"breaks later"}`, []string{"pin", "#a", "--reason", "breaks later"}},
		{"manage_library", `{"action":"move_to_locked","refs":["#a"],"reason":"old save"}`, []string{"library", "move-to-locked", "#a", "--reason", "old save"}},
	} {
		got, err := mcp.ArgvFor(c.tool, []byte(c.args))
		if err != nil || !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s %s = %q, %v; want %q", c.tool, c.args, got, err, c.want)
		}
	}
}
