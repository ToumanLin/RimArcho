package view

import (
	"encoding/json"
	"os/exec"
	"strings"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/testkit/hide"
)

// 16 §1: internal/view is interface-independent: nothing it builds on uses Bubble Tea, Lip
// Gloss or the Wails application framework (only Wails' Win32 bindings, pkg/w32, reach it,
// through internal/accounts), and its view models serialize to JSON as they are.
func TestRule161ViewHasNoSurfaceDependency(t *testing.T) {
	t.Parallel()
	goBin, err := exec.LookPath("go")
	if err != nil {
		t.Skip("go is needed to list the package's dependencies")
	}
	out, err := hide.Cmd(exec.Command(goBin, "list", "-deps", ".")).Output()
	if err != nil {
		t.Fatalf("go list -deps: %v", err)
	}
	for _, dep := range strings.Fields(string(out)) {
		if rule161SurfaceModule(dep) {
			t.Errorf("internal/view depends on %s", dep)
		}
	}
	for _, v := range []any{&Needs{}, &Board{}, &Home{}, &BuildPage{}, &RunSummary{}} {
		if _, err := json.Marshal(v); err != nil {
			t.Errorf("%T does not serialize: %v", v, err)
		}
	}
}

// rule161SurfaceModule: a package of the TUI or GUI frameworks.
func rule161SurfaceModule(dep string) bool {
	if strings.HasPrefix(dep, "github.com/charmbracelet/") {
		return true
	}
	rest, ok := strings.CutPrefix(dep, "github.com/wailsapp/wails/v3/")
	return ok && rest != "pkg/w32" && !strings.HasPrefix(rest, "internal/webview2/pkg/combridge")
}
