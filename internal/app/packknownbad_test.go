package app_test

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/testkit"
)

// 10 §2, 05 §4.2: a Mod on the known-bad list blocks a pack build until the player ignores
// it; then it no longer does, as keeping the Mod is the player's choice (the maintainer,
// 2026-12-05), and restoring the warning blocks the build again.
func TestIgnoredKnownBadDoesNotBlockPack(t *testing.T) {
	t.Parallel()
	e := testkit.New(t)
	e.AddWorkshop("3000000501", testkit.Mod{PackageID: "tester.bad", Name: "Bad"})
	e.WriteModsConfig("1.6.4633 rev1261", "ludeon.rimworld", "tester.bad")
	e.AddEnv(false)
	e.WriteFile(filepath.Join(e.Home, app.KnownBadFile), `{"entries":[{"workshop":"3000000501","reason":"steals saves","source":"manual"}]}`)
	e.MustRun("scan")
	e.MustRun("analyze")
	ref := ""
	ps, err := e.App.Problems(false, nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range ps.List {
		if p.Code == app.CodeSecurityKnownBad {
			ref = p.Ref
		}
	}
	if ref == "" {
		t.Fatal("no security.known-bad problem")
	}
	blocked := func() bool {
		t.Helper()
		out, code := e.Run("pack", "build", "mine", "--dry-run")
		if code != 0 && !strings.Contains(out, "things to fix first") {
			t.Fatalf("pack build failed otherwise: exit %d\n%s", code, out)
		}
		return code != 0 && strings.Contains(out, "known-bad")
	}
	if !blocked() {
		t.Fatal("a known-bad Mod does not block the build")
	}
	e.MustRun("problems", "ignore", ref)
	if blocked() {
		t.Fatal("an ignored known-bad Mod still blocks the build")
	}
	e.MustRun("problems", "unignore", ref)
	if !blocked() {
		t.Fatal("a restored known-bad warning does not block the build again")
	}
}
