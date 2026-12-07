package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/cmds"
)

// 13 §4.1: `archo mcp config` prints the client configuration without opening (or
// creating) the data folder, and writes no file.
func TestRule13MCPConfigOpensNoDataFolder(t *testing.T) {
	home := filepath.Join(t.TempDir(), "never")
	t.Setenv("RIMARCHO_HOME", home)
	var out, errOut strings.Builder
	if code := Run([]string{"mcp", "config"}, &out, &errOut); code != cmds.ExitOK || out.Len() == 0 {
		t.Fatalf("exit %d\n%s\n%s", code, out.String(), errOut.String())
	}
	if _, err := os.Stat(home); !os.IsNotExist(err) {
		t.Errorf("archo mcp config created the data folder (%v)", err)
	}
}
