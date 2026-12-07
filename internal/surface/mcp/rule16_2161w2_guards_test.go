package mcp_test

import (
	"testing"
	"time"

	"github.com/ToumanLin/RimArcho/internal/surface/mcp"
	"github.com/ToumanLin/RimArcho/internal/testkit"
)

// 16 §2.16.1 W01: an MCP call waits 10 s for a running analysis; a command line App (CLI, TUI)
// has no limit (AnalyzeWait 0 runs the analysis in the foreground).
func TestRule162161MCPAnalysisWait(t *testing.T) {
	t.Parallel()
	e := testkit.New(t)
	if e.App.AnalyzeWait != 0 {
		t.Fatalf("a command line App waits %v for the analysis, want no limit", e.App.AnalyzeWait)
	}
	mcp.New(e.App, mcp.Core)
	if e.App.AnalyzeWait != 10*time.Second {
		t.Fatalf("MCP waits %v for the analysis, want 10 s", e.App.AnalyzeWait)
	}
}
