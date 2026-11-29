package cmds_test

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/testkit"
)

// A known-bad.json that cannot be parsed protects nobody: archo security says so (05 §5.7).
func TestSecurityReportsAnUnreadableKnownBadList(t *testing.T) {
	t.Parallel()
	e := testkit.New(t)
	e.WriteModsConfig("1.6.4633 rev1261", "ludeon.rimworld")
	e.AddEnv(false)
	e.MustRun("scan")
	if out := e.MustRun("security"); strings.Contains(out, "known-bad list") {
		t.Fatalf("no list, yet:\n%s", out)
	}
	e.WriteFile(filepath.Join(e.Home, app.KnownBadFile), `{"entries":[`)
	out := e.MustRun("security")
	if !strings.Contains(out, "known-bad list: not read, nothing is matched against it: known-bad.json: unexpected end of JSON input") {
		t.Fatalf("a broken list is not reported:\n%s", out)
	}
}
