package cmds_test

import (
	"context"
	"github.com/ToumanLin/RimArcho/internal/scan"
	"github.com/ToumanLin/RimArcho/internal/source"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/cmds"
	"github.com/ToumanLin/RimArcho/internal/oplog"
	"github.com/ToumanLin/RimArcho/internal/testkit"
)

// TestRule13WorkshopRecover: only a direct player CLI may preview or apply
// Workshop recovery, whether from backup or by rebuilding (13 §1.3, 11 §1).
func TestRule13WorkshopRecover(t *testing.T) {
	e := testkit.New(t)
	shell := cmds.FromShell(context.Background())
	for _, tc := range []struct {
		ctx    context.Context
		origin string
	}{
		{context.Background(), oplog.CLI}, {cmds.ForMCP(shell), oplog.CLI}, {shell, oplog.Agent}, {shell, oplog.MCP}, {shell, oplog.GUI}, {shell, oplog.Auto},
	} {
		t.Setenv(oplog.EnvVar, tc.origin)
		for _, flags := range [][]string{nil, {"--apply"}, {"--rebuild"}, {"--apply", "--rebuild"}} {
			argv := append([]string{"workshop", "recover", "source-1"}, flags...)
			if out, code := cmds.ExecuteContext(tc.ctx, e.App, argv); code != cmds.ExitError || !strings.Contains(out, "only the player") {
				t.Fatalf("%s %v: %d %s", tc.origin, argv, code, out)
			}
		}
	}
	t.Setenv(oplog.EnvVar, oplog.CLI)
	help := e.MustRun("workshop", "recover", "--help")
	for _, s := range []string{"<source-id>", "--apply", "--rebuild", "preview", "from backup", "verify the subscribed manifest via RSC without a backup"} {
		if !strings.Contains(help, s) {
			t.Fatalf("missing %q: %s", s, help)
		}
	}
	for _, args := range [][]string{nil, {"one", "two"}, {"one", "--force"}} {
		if err := cmds.Check(append([]string{"workshop", "recover"}, args...)); err == nil {
			t.Fatalf("accepted %v", args)
		}
	}
}

func TestWorkshopRecoveryScanArchive(t *testing.T) {
	e := testkit.New(t)
	e.AddWorkshop("1001", testkit.Sample("tester.one", "One"))
	e.WriteModsConfig("1.6.4633 rev1261", "ludeon.rimworld")
	e.AddEnv(false)
	path := scan.ACFPathFor(e.Workshop)
	e.WriteFile(path, `"AppWorkshop" {"appid" "294100" "WorkshopItemsInstalled" {"1001" {"manifest" "42" "size" "10" "timeupdated" "88"}} "WorkshopItemDetails" {"1001" {"manifest" "42" "timeupdated" "88"}}}`)
	e.MustRun("scan")
	paths, err := filepath.Glob(filepath.Join(e.App.Home, "workshop-recovery", "*", "installed.json"))
	if err != nil || len(paths) != 1 {
		t.Fatal(paths, err)
	}
	orig, err := os.ReadFile(paths[0])
	if err != nil {
		t.Fatal(err)
	}
	folders, err := e.App.Folders()
	if err != nil {
		t.Fatal(err)
	}
	var ref string
	for _, s := range folders {
		if s.Kind == source.Workshop {
			ref = s.Ref()
		}
	}
	if ref == "" {
		t.Fatal("missing Workshop folder")
	}
	t.Setenv(oplog.EnvVar, oplog.CLI)
	out, code := cmds.ExecuteContext(cmds.FromShell(context.Background()), e.App, []string{"workshop", "recover", ref, "--apply"})
	if code != cmds.ExitError || !strings.Contains(out, "empty Steam installation list") {
		t.Fatal(code, out)
	}
	e.WriteFile(path, `"AppWorkshop" {"appid" "294100" "WorkshopItemsInstalled" {} "WorkshopItemDetails" {"1001" {"manifest" "42" "timeupdated" "88"}}}`)
	e.MustRun("scan")
	if now, err := os.ReadFile(paths[0]); err != nil || string(now) != string(orig) {
		t.Fatal("lost healthy archive", err)
	}
}
