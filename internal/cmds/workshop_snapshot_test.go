package cmds_test

import (
	"context"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/cmds"
	"github.com/ToumanLin/RimArcho/internal/oplog"
	"github.com/ToumanLin/RimArcho/internal/subscribe"
	"github.com/ToumanLin/RimArcho/internal/testkit"
)

// TestRule13SnapshotActions: only direct player CLI calls may replace a
// specific copy or resume its updates; neither implies a backup (13 §1.3, 11 §1).
func TestRule13SnapshotActions(t *testing.T) {
	e := testkit.New(t)
	e.AddEnv(true)
	dir := filepath.Join(e.SteamCMD, "5100")
	e.WriteMod(dir, testkit.Sample("tester.revision", "Revision"))
	if err := subscribe.Write(dir, &subscribe.Record{Kind: "steamcmd", WorkshopID: "5100", ConnectorManifest: "91", Installed: "original", InstalledAt: e.Now()}); err != nil {
		t.Fatal(err)
	}
	e.MustRun("scan")
	ix, err := e.App.Index()
	if err != nil {
		t.Fatal(err)
	}
	m, err := ix.ResolveOne("pkg:tester.revision")
	if err != nil {
		t.Fatal(err)
	}
	ref := ix.Ref(m.ID)
	key := "workshop:paused:" + m.ID
	if err = e.App.Store.SetMeta(key, "91"); err != nil {
		t.Fatal(err)
	}
	shell := cmds.FromShell(context.Background())
	run := func(ctx context.Context, args ...string) (string, int) {
		return cmds.ExecuteContext(ctx, e.App, append([]string{"workshop", "snapshot"}, args...))
	}
	for _, tc := range []struct {
		ctx    context.Context
		origin string
	}{
		{context.Background(), oplog.CLI}, {cmds.ForMCP(shell), oplog.CLI}, {shell, oplog.Agent}, {shell, oplog.MCP}, {shell, oplog.GUI}, {shell, oplog.Auto},
	} {
		t.Setenv(oplog.EnvVar, tc.origin)
		for _, args := range [][]string{{ref, "91", "--replace"}, {ref, "--resume"}} {
			if out, code := run(tc.ctx, args...); code != cmds.ExitError || !strings.Contains(out, "only the player") {
				t.Fatalf("%s %v: %d %s", tc.origin, args, code, out)
			}
		}
	}
	t.Setenv(oplog.EnvVar, oplog.CLI)
	help := e.MustRun("workshop", "snapshot", "--help")
	for _, phrase := range []string{"separate backup", "overwrite managed files", "without downloading"} {
		if !strings.Contains(help, phrase) {
			t.Fatalf("missing %q: %s", phrase, help)
		}
	}
	// A disabled copy cannot be switched. Check the legacy path without a download.
	for _, version := range []string{"91", "latest"} {
		if out, code := run(shell, ref, version, "--switch"); code != cmds.ExitError || !strings.Contains(out, "switch requires an enabled copy") {
			t.Fatalf("legacy switch: %d %s", code, out)
		}
	}
	for _, args := range [][]string{{ref}, {ref, "--switch"}, {ref, "--backup"}, {ref, "--replace"}, {"5100", "91", "--replace"}, {"ws:5100", "--resume"}, {ref, "latest", "--replace"}, {ref, "091", "--replace"}, {ref, "0", "--replace"}, {ref, "91", "--resume"}} {
		if out, code := run(shell, args...); code != cmds.ExitUsage {
			t.Fatalf("%v: %d %s", args, code, out)
		}
	}
	flags := []string{"--replace", "--resume", "--switch", "--backup"}
	for i, f := range flags {
		for _, other := range flags[i+1:] {
			if out, code := run(shell, ref, "91", f, other); code != cmds.ExitUsage || !strings.Contains(out, "choose only one") {
				t.Fatalf("%s %s: %d %s", f, other, code, out)
			}
		}
	}
	// Same-manifest rejection proves dispatch to ReplaceWorkshopVersion before any fetch.
	if out, code := run(shell, ref, "91", "--replace"); code != cmds.ExitError || !strings.Contains(out, "already has Workshop manifest 91") {
		t.Fatalf("%d %s", code, out)
	}
	if !e.App.WorkshopUpdatesPaused(m.ID) {
		t.Fatal("rejected action cleared pause")
	}
	if out, code := run(shell, ref, "--resume"); code != 0 || !strings.Contains(out, "no download") || e.App.WorkshopUpdatesPaused(m.ID) {
		t.Fatalf("%d %s", code, out)
	}
	// after --resume the installed version can be chosen again: it only pauses (11 §1)
	if out, code := run(shell, ref, "91", "--replace"); code != 0 || !strings.Contains(out, "no download") || !strings.Contains(out, "paused") || !e.App.WorkshopUpdatesPaused(m.ID) {
		t.Fatalf("%d %s", code, out)
	}
}
