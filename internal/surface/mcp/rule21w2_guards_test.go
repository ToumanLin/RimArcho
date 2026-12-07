package mcp

import (
	"strings"
	"testing"
)

// 21 §6: manage_looks's description asks the agent for a dry run and the player's agreement
// before the first real call, and says it does not reorder the list.
func TestRule21ManageLooksAsksFirst(t *testing.T) {
	for _, want := range []string{"dry_run=true first", "and ask", "without reordering"} {
		if !strings.Contains(descManageLooks, want) {
			t.Errorf("manage_looks description lacks %q: %s", want, descManageLooks)
		}
	}
}
