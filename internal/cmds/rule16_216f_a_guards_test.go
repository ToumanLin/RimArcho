package cmds_test

import (
	"strings"
	"testing"
	"time"

	"github.com/ToumanLin/RimArcho/internal/cmds"
	"github.com/ToumanLin/RimArcho/internal/testkit"
)

// TestRule162161FAAutomaticDefaults: the automatic checks share updates.auto (default on) and
// updates.interval (default normal), and the shown default is the one the checks run on (16 §2.16.1).
func TestRule162161FAAutomaticDefaults(t *testing.T) {
	t.Parallel()
	e := testkit.New(t)
	for key, want := range map[string]string{"updates.auto": "on", "updates.interval": "normal"} {
		if got := cmds.Setting(e.App, key); got != want {
			t.Fatalf("%s default %q, want %q", key, got, want)
		}
		if out := e.MustRun("config", "get", key); !strings.Contains(out, key+": "+want) {
			t.Fatal(out)
		}
	}
	if !e.App.AutomaticEnabled() || e.App.AutomaticInterval("mods") != 24*time.Hour {
		t.Fatal("unset settings do not run as on / normal", e.App.AutomaticEnabled(), e.App.AutomaticInterval("mods"))
	}
}
