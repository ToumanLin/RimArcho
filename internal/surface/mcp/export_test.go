package mcp

import (
	"context"

	"github.com/ToumanLin/RimArcho/internal/cmds"
)

// GroupedHints is a result's text as the grouped set prints it.
func GroupedHints(text string) string {
	return cmds.MCPHintsIn(cmds.WithCallForm(context.Background(), callForm), text)
}
