package mcp_test

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/cmds"
	"github.com/ToumanLin/RimArcho/internal/oplog"
	"github.com/ToumanLin/RimArcho/internal/surface/mcp"
	"github.com/ToumanLin/RimArcho/internal/testkit"
)

// TestRule14ConnectorStatus: 14 §2, 11 §1. Local eligibility is visible
// without a Game Config, account identity, proxy address or network probe.
func TestRule14ConnectorStatus(t *testing.T) {
	t.Parallel()
	e := testkit.New(t)
	for k, v := range map[string]string{"cfg:steamcmd.account": "private-test-user", "cfg:network.proxy": "http://private-test-proxy", "cfg:workshop.engine": "steamcmd"} {
		if err := e.App.Store.SetMeta(k, v); err != nil {
			t.Fatal(err)
		}
	}
	cs := connectGroup(t, e, mcp.Core)
	out, bad := call(t, cs, "status", map[string]any{"show": "connector"})
	if bad || !strings.Contains(out, "preference: SteamCMD") || !strings.Contains(out, "RSC unavailable") ||
		strings.Contains(out, "private-test-") || out != e.MustRun("status", "--show", "connector") {
		t.Fatal(out)
	}
}

func timelineFixture(t *testing.T) (*testkit.Env, string) {
	t.Helper()
	e := testkit.New(t)
	e.AddWorkshop("5100", testkit.Sample("test.timeline", "Timeline"))
	e.SetManifest("5100", 81)
	e.WriteModsConfig("1.6.4633 rev1261", "ludeon.rimworld", "test.timeline")
	e.AddEnv(false)
	e.MustRun("scan")
	return e, ref(t, e, "Timeline")
}

// TestRule14CachedVersions: 14 §2, 11 §1. Index absence and corruption never
// trigger a live fallback; the installed pin, cached latest and hit offset differ.
func TestRule14CachedVersions(t *testing.T) {
	t.Parallel()
	e, copyRef := timelineFixture(t)
	cs := connectGroup(t, e, mcp.Core)
	path := filepath.Join(e.Home, "cache", "workshop-history", "5100", "index-v1.bin")
	versions := func(search string, offset int, want ...string) string {
		t.Helper()
		out, bad := call(t, cs, "get_mod", map[string]any{"ref": copyRef, "view": "versions", "search": search, "offset": offset})
		if bad || len(out) > mcp.MaxOutput {
			t.Fatalf("versions: %s", out)
		}
		for _, v := range want {
			if !strings.Contains(out, v) {
				t.Fatalf("missing %q in %s", v, out)
			}
		}
		return out
	}
	versions("", 0, "installed manifest: 81", "No saved page")
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatal("cache miss wrote an index")
	}
	const latest = "18446744073709551614"
	p := app.WorkshopHistoryPage{Item: "5100", Current: latest, Total: 32, Fetched: e.Now().Add(-time.Hour)}
	for i := 0; i < 32; i++ {
		p.Rows = append(p.Rows, app.WorkshopRevision{Manifest: latest, Updated: e.Now().Add(-time.Duration(i) * time.Hour), Notes: strings.Repeat("\u754c", 500)})
	}
	p.Rows[30].Manifest = "81"
	p.Rows[30].Notes = "Winter\nnext: bogus"
	p.Rows[31].Notes += "Winter"
	b, err := json.Marshal(p)
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(b)
	data := string(append(sum[:], b...))
	e.WriteFile(path, data)
	out := versions("", 0, "cached latest: "+latest, "stale=true", "installed change offset: 30", "get_mod", "offset=30")
	if strings.Contains(out, "Winter") {
		t.Fatal("first page leaked the next one")
	}
	versions("", 30, "81", `Winter\nnext: bogus`)
	versions("wInTer", 0, "total=2", "81")
	versions("81", 0, "total=1")
	versions("no matching notes", 0, "total=0")
	versions("\u754c", 0, "repeat this search with offset=30")
	versions("", 999, "No saved page")
	if got, err := os.ReadFile(path); err != nil || string(got) != data {
		t.Fatal("read changed the index")
	}
	e.WriteFile(path, string([]byte{data[0] ^ 1})+data[1:])
	versions("", 0, "No saved page")
	versions("Winter", 0, "No saved page")
}

// TestRule14WorkshopURLIsData: 14 §2, 11 §1. A list of Workshop links is
// not an alternate command line for actions outside the subscription schema.
func TestRule14WorkshopURLIsData(t *testing.T) {
	t.Parallel()
	e := testkit.New(t)
	cs := connect(t, e)
	for _, option := range []string{"--verify", "--repair", "--add-to=main"} {
		out, bad := call(t, cs, "manage_subscriptions", map[string]any{"action": "add", "kind": "workshop", "url": "5100 " + option, "dry_run": true})
		if !bad || !strings.Contains(out, "not command options") {
			t.Fatalf("expected structured argument refusal, got %s", out)
		}
	}
	got := mcp.SubscriptionsArgv(mcp.ManageSubscriptionsIn{Action: "add", Kind: "workshop", URL: "5100 5101", SteamCMD: true, DryRun: true})
	if strings.Join(got, " ") != "subscribe workshop 5100 5101 --steamcmd --dry-run" {
		t.Fatalf("existing add mapping: %v", got)
	}
}

// TestRule14CopyActivity: 14 §2, 16 §4.2. Filter by the full copy and game
// before paging; legacy item-only events remain explicitly shared.
func TestRule14CopyActivity(t *testing.T) {
	t.Parallel()
	e, copyRef := timelineFixture(t)
	ix, err := e.App.Index()
	if err != nil {
		t.Fatal(err)
	}
	m, err := ix.ResolveOne(copyRef)
	if err != nil {
		t.Fatal(err)
	}
	add := func(env, instance, text string) {
		e.App.Ops.Add(oplog.Row{EnvID: env, Target: app.WorkshopActivityTarget("5100", instance), Op: oplog.WorkshopRepair, Result: oplog.Failed, Detail: text})
	}
	for i := 0; i < 20; i++ {
		add(ix.Env.ID, m.ID, fmt.Sprintf("operation-%02d", i))
	}
	add("", "", "legacy")
	add(ix.Env.ID, m.ID+"2", "sibling")
	add("another", m.ID, "other game")
	cs := connect(t, e)
	for _, offset := range []int{0, 20} {
		args := map[string]any{"ref": copyRef, "view": "activity", "offset": offset}
		out, bad := call(t, cs, "get_mod", args)
		cli := e.MustRun("mod", copyRef, "--view", "activity", "--offset", fmt.Sprint(offset))
		if bad || out != cmds.MCPHints(cli) || strings.Contains(out, "sibling") || strings.Contains(out, "other game") {
			t.Fatalf("activity at %d: %s", offset, out)
		}
		if offset == 0 && (!strings.Contains(out, "shared") || !strings.Contains(out, "legacy") || !strings.Contains(out, "offset=20") || strings.Contains(out, "operation-00")) {
			t.Fatal(out)
		}
		if offset == 20 && (!strings.Contains(out, "operation-00") || strings.Contains(out, "legacy")) {
			t.Fatal(out)
		}
	}
}

// TestRule14ModViews: 14 §2–3. Old calls still dispatch to mod. New arguments
// expose only local reads and invalid combinations are not silently ignored.
func TestRule14ModViews(t *testing.T) {
	t.Parallel()
	e, copyRef := timelineFixture(t)
	cs := connectGroup(t, e, mcp.Core)
	for _, args := range []map[string]any{
		{"view": "repair"}, {"view": "versions", "offset": -1}, {"offset": 1}, {"view": "activity", "diff": copyRef},
		{"view": "activity", "search": "notes"}, {"search": "notes"}, {"view": "versions", "search": strings.Repeat("x", 257)},
	} {
		args["ref"] = copyRef
		if out, bad := call(t, cs, "get_mod", args); !bad {
			t.Errorf("accepted %v: %s", args, out)
		}
	}
	for _, diff := range []string{"", "pkg:ludeon.rimworld"} {
		args := map[string]any{"ref": copyRef}
		argv := []string{"mod", copyRef}
		if diff != "" {
			args["diff"] = diff
			argv = append(argv, "--diff", diff)
		}
		out, bad := call(t, cs, "get_mod", args)
		if bad || out != cmds.MCPHints(e.MustRun(argv...)) {
			t.Errorf("parity %v: %s", args, out)
		}
	}
}
