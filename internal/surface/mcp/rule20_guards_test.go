package mcp_test

import (
	"testing"
	"time"

	"github.com/ToumanLin/RimArcho/internal/surface/mcp"
)

// 20 §2 "Logs" (14 §1): a running tool call such as test_run sends progress every 10 seconds,
// so clients with a request timeout keep waiting.
func TestRule20ProgressEveryTenSeconds(t *testing.T) {
	if mcp.ProgressEvery != 10*time.Second {
		t.Fatalf("progress every %s", mcp.ProgressEvery)
	}
}
