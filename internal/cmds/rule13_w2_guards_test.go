package cmds_test

import (
	"context"
	"crypto/sha1"
	"encoding/hex"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/cmds"
	"github.com/ToumanLin/RimArcho/internal/env"
	"github.com/ToumanLin/RimArcho/internal/finding"
	"github.com/ToumanLin/RimArcho/internal/ids"
	"github.com/ToumanLin/RimArcho/internal/oplog"
	"github.com/ToumanLin/RimArcho/internal/steamworks"
	"github.com/ToumanLin/RimArcho/internal/testkit"
)

// rule13Rows counts the row head lines (#<id> …) of archo ops output.
func rule13Rows(out string) int {
	n := 0
	for _, l := range strings.Split(out, "\n") {
		if f := strings.Fields(l); len(f) > 1 && strings.HasPrefix(f[0], "#") && len(f[0]) > 1 && f[0][1] >= '0' && f[0][1] <= '9' {
			n++
		}
	}
	return n
}

// 13 §2: `L#<id>` is the shortest prefix unique among Lineage IDs (computed apart from
// Instance prefixes); a command that needs one Instance, given an L# with two live copies,
// lists the candidates (exit 3).
func TestRule13LineageReferences(t *testing.T) {
	t.Parallel()
	e := testkit.New(t)
	src := e.AddWorkshop("3001", testkit.Sample("tester.fam", "Family"))
	e.CopyTree(src, filepath.Join(e.Game, "Mods", "Family Copy"))
	for _, n := range []string{"Alpha", "Beta", "Gamma"} {
		e.WriteMod(filepath.Join(e.Game, "Mods", n), testkit.Sample("tester."+strings.ToLower(n), n))
	}
	e.WriteModsConfig("1.6.4633", "ludeon.rimworld")
	e.AddEnv(false)
	e.MustRun("scan")
	ix, err := e.App.Index()
	if err != nil {
		t.Fatal(err)
	}
	var lids []string
	for id := range ix.Lineages {
		lids = append(lids, id)
	}
	short := ids.NewShortener(lids)
	var fam string
	for _, m := range ix.Mods {
		if got, want := ix.LRef(m.LineageID), "L#"+short.Short(m.LineageID); got != want {
			t.Errorf("%s: %s, want %s (the prefix among Lineages only)", m.DisplayName(), got, want)
		}
		if m.PackageID == "tester.fam" {
			fam = m.LineageID
		}
	}
	if fam == "" || len(ix.ByLineage[fam]) != 2 {
		t.Fatalf("the two Family copies are not one Lineage: %v", ix.ByLineage[fam])
	}
	out, code := e.Run("mod", ix.LRef(fam))
	if code != cmds.ExitAmbiguous || !strings.Contains(out, "matches 2 instances") {
		t.Errorf("archo mod %s: exit %d\n%s", ix.LRef(fam), code, out)
	}
	for _, m := range ix.ByLineage[fam] {
		if !strings.Contains(out, ix.Ref(m.ID)) {
			t.Errorf("candidate %s missing:\n%s", ix.Ref(m.ID), out)
		}
	}
}

// 13 §2: `q:<n>` accepts a bare number; `p:<6 hex>` is the first 3 bytes of
// sha1(code|key|subject Lineage), so it does not change between analyses; `sv:<hex>` is the
// first 3 bytes of sha1 of the save's real path.
func TestRule13QuestionFindingAndSaveRefs(t *testing.T) {
	t.Parallel()
	for _, ref := range []string{"q:12", "Q:12", "12"} {
		if n, err := app.ParseQuestionRef(ref); err != nil || n != 12 {
			t.Errorf("ParseQuestionRef(%q) = %d, %v", ref, n, err)
		}
	}
	f := &finding.Finding{Code: "missing-dependency", Key: "tester.lib"}
	sum := sha1.Sum([]byte("missing-dependency|tester.lib|lin1"))
	if got, want := app.ProblemRef(f, "lin1"), "p:"+hex.EncodeToString(sum[:3]); got != want {
		t.Errorf("ProblemRef = %s, want %s", got, want)
	}
	save := filepath.Join(t.TempDir(), "Colony.rws")
	if err := os.WriteFile(save, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	real, err := filepath.EvalSymlinks(save)
	if err != nil {
		t.Fatal(err)
	}
	sum = sha1.Sum([]byte(env.PathKey(real)))
	if got, want := app.SaveRef(save), "sv:"+hex.EncodeToString(sum[:3]); got != want {
		t.Errorf("SaveRef = %s, want %s", got, want)
	}
}

// 13 §4.2 `ops`: the newest 20 rows (--all: every row), --since <n>h|<n>d|YYYY-MM-DD,
// --op a code or a family, --failed only failed, refused and partial rows; it is a read
// and writes no row.
func TestRule13OpsCommand(t *testing.T) {
	t.Parallel()
	e := testkit.New(t)
	ops := e.App.Ops
	for i := 0; i < 22; i++ {
		ops.Add(oplog.Row{Op: oplog.Trash, Subject: "old"})
	}
	e.Advance(3 * time.Hour)
	ops.Add(oplog.Row{Op: oplog.SaveRename, Subject: "Colony"})
	ops.Add(oplog.Row{Op: oplog.SaveCopy, Subject: "Colony", Result: oplog.Failed})
	ops.Add(oplog.Row{Op: oplog.Trash, Subject: "B", Result: oplog.Refused})
	ops.Add(oplog.Row{Op: oplog.Trash, Subject: "C", Result: oplog.Partial})
	before := ops.Count()
	for _, c := range []struct {
		argv []string
		rows int
		more bool
	}{
		{[]string{"ops"}, 20, true},
		{[]string{"ops", "--all"}, 26, false},
		{[]string{"ops", "--failed"}, 3, false},
		{[]string{"ops", "--op", "save"}, 2, false},
		{[]string{"ops", "--op", "save.copy"}, 1, false},
		{[]string{"ops", "--since", "1h"}, 4, false},
	} {
		out, code := e.Run(c.argv...)
		if code != cmds.ExitOK || rule13Rows(out) != c.rows || strings.Contains(out, "archo ops --all") != c.more {
			t.Errorf("archo %s: exit %d, %d rows, want %d\n%s", strings.Join(c.argv, " "), code, rule13Rows(out), c.rows, out)
		}
	}
	if ops.Count() != before {
		t.Errorf("archo ops wrote %d rows", ops.Count()-before)
	}
}

// 13 §2: plan names are unique within an environment, ignoring case.
func TestRule13PlanNamesUniqueIgnoringCase(t *testing.T) {
	t.Parallel()
	e := rule13Env(t)
	e.MustRun("plan", "new", "Raid")
	if out, code := e.Run("plan", "new", "rAID"); code == cmds.ExitOK || !strings.Contains(out, "already exists") {
		t.Errorf("a second plan named rAID: exit %d\n%s", code, out)
	}
}

// 13 §1.1: on MCP, `guide` text and raw documents (an exported list) are not rewritten into
// tool calls: they are the CLI's text word for word.
func TestRule13GuideAndRawNotRewrittenOnMCP(t *testing.T) {
	t.Parallel()
	e := rule13Env(t)
	for _, argv := range [][]string{{"guide"}, {"guide", "rebuild"}, {"loadout", "export"}} {
		cli, code := e.Run(argv...)
		if code != cmds.ExitOK || !strings.Contains(cli, "archo ") && argv[0] == "guide" {
			t.Fatalf("archo %s: exit %d\n%s", strings.Join(argv, " "), code, cli)
		}
		mcp, _ := cmds.ExecuteContext(cmds.ForMCP(context.Background()), e.App, argv)
		if mcp != cli {
			t.Errorf("archo %s differs on MCP:\n%s\n---\n%s", strings.Join(argv, " "), cli, mcp)
		}
	}
}

// 13 §1.3: reads, previews and dry runs write no operation-log row; a scan writes one.
func TestRule13ReadsWriteNoRows(t *testing.T) {
	t.Parallel()
	e := testkit.New(t)
	e.WriteMod(filepath.Join(e.Game, "Mods", "Lamp"), testkit.Sample("test.lamp", "Lamp"))
	e.WriteModsConfig("1.6.4633", "ludeon.rimworld", "test.lamp")
	e.AddEnv(false)
	e.MustRun("scan")
	before, _ := e.App.Operations(oplog.Query{})
	for _, argv := range [][]string{
		{"list"}, {"status"}, {"mod", "pkg:test.lamp"}, {"find", "Lamp"}, {"changes"}, {"plan", "list"},
		{"env", "list"}, {"config", "get"}, {"ops"}, {"help"}, {"disable", "pkg:test.lamp", "--dry-run"},
	} {
		e.Run(argv...)
	}
	after, _ := e.App.Operations(oplog.Query{})
	if len(after) != len(before) {
		t.Errorf("reads and dry runs wrote %d rows: %+v", len(after)-len(before), after[:len(after)-len(before)])
	}
	e.MustRun("scan")
	if rows, _ := e.App.Operations(oplog.Query{}); len(rows) != len(before)+1 || rows[0].Op != oplog.Scan {
		t.Errorf("a scan wrote no scan row: %+v", rows)
	}
}

// 13 §3.3: `changes` without a reference reads the current plan, not the whole library.
func TestRule13ChangesDefaultsToCurrentPlan(t *testing.T) {
	t.Parallel()
	e := testkit.New(t)
	e.WriteModsConfig("1.6.4633", "ludeon.rimworld")
	e.AddEnv(false)
	e.MustRun("scan")
	for _, n := range []string{"Inside", "Outside"} {
		e.WriteMod(filepath.Join(e.Game, "Mods", n), testkit.Sample("tester."+strings.ToLower(n), n))
	}
	e.WriteModsConfig("1.6.4633", "ludeon.rimworld", "tester.inside")
	e.Advance(time.Minute)
	e.MustRun("scan")
	out := e.MustRun("changes", "--all")
	lib := e.MustRun("changes", "--library", "--all")
	if !strings.Contains(out, "plan:") || !strings.Contains(out, "Inside") || strings.Contains(out, "Outside") || !strings.Contains(lib, "Outside") {
		t.Errorf("changes:\n%s\nchanges --library:\n%s", out, lib)
	}
}

// 13 §2: the def command takes def:Type/defName, Type/defName, Type@Name (an abstract
// parent) and a bare defName.
func TestRule13DefReferenceForms(t *testing.T) {
	t.Parallel()
	e := testkit.New(t)
	m := testkit.Sample("tester.lamp", "Lamp")
	m.Files["Defs/Base.xml"] = `<Defs><ThingDef Name="LampBase" Abstract="True"><description>x</description></ThingDef></Defs>` + "\n"
	e.WriteMod(filepath.Join(e.Game, "Mods", "Lamp"), m)
	e.WriteModsConfig("1.6.4633", "ludeon.rimworld", "tester.lamp")
	e.AddEnv(false)
	e.MustRun("scan")
	for arg, head := range map[string]string{
		"def:ThingDef/lamp_Thing": "def:ThingDef/lamp_Thing",
		"ThingDef/lamp_Thing":     "def:ThingDef/lamp_Thing",
		"lamp_Thing":              "def:ThingDef/lamp_Thing",
		"ThingDef@LampBase":       "def:ThingDef@LampBase",
	} {
		out, code := e.Run("def", arg)
		if code != cmds.ExitOK || !strings.HasPrefix(out, head) || strings.Contains(out, "not defined") {
			t.Errorf("archo def %s: exit %d\n%s", arg, code, out)
		}
	}
}

// 13 §4.2 "Settings": only the player turns network research on: an MCP call (an agent)
// is refused and nothing is stored.
func TestRule13NetworkResearchOnlyByThePlayer(t *testing.T) {
	t.Parallel()
	e := testkit.New(t)
	out, code := cmds.ExecuteContext(cmds.ForMCP(context.Background()), e.App, []string{"config", "set", "network.research", "on"})
	if code != cmds.ExitError || !strings.Contains(out, "only the player") || e.App.ResearchChosen() {
		t.Errorf("MCP network.research on: exit %d\n%s", code, out)
	}
	e.MustRun("config", "set", "network.research", "on")
	if !e.App.ResearchChosen() {
		t.Error("the player's own choice was not stored")
	}
}

// 13 §4.4: an unreadable record of earlier publishes stops publishing (forgetting an
// unfinished item could create it twice): the Steam worker is never started.
func TestRule13PublishStopsOnUnreadableRecord(t *testing.T) {
	t.Parallel()
	k := newPublishKit(t)
	token := k.token("--new-item")
	k.WriteFile(filepath.Join(k.App.Home, "workshop-publish.json"), "{not json")
	out, code := k.run("--new-item", "--yes", "--token", token)
	if code != cmds.ExitError || len(k.calls) != 0 || !strings.Contains(out, "workshop-publish.json") {
		t.Errorf("publish with an unreadable record: exit %d, %d worker calls\n%s", code, len(k.calls), out)
	}
}

// 13 §4.4: off 64-bit Windows, Linux and macOS, `workshop publish --yes` is refused before anything is
// copied (a preview still works).
func TestRule13PublishRefusedWithoutSteamWorker(t *testing.T) {
	if steamworks.Supported {
		t.Skip("publishing works here; the refusal is for other systems")
	}
	k := newPublishKit(t)
	token := k.token("--new-item")
	k.App.SteamWorkerStream = nil
	out, code := k.run("--new-item", "--yes", "--token", token)
	if code != cmds.ExitError || !strings.Contains(out, "only on 64-bit Windows, Linux or macOS") {
		t.Errorf("publish off Windows: exit %d\n%s", code, out)
	}
}

// 13 §1.3 `link.create`, `link.remove`: links are logged as counts, one row each per call
// ("2 links"), not a row per link.
func TestRule13LinkRowsAreCounts(t *testing.T) {
	t.Parallel()
	e := testkit.New(t)
	e.AddWorkshop("1001", testkit.Sample("tester.a", "A"))
	e.AddWorkshop("1002", testkit.Sample("tester.b", "B"))
	e.WriteModsConfig("1.6.4633", "ludeon.rimworld", "tester.a", "tester.b")
	e.AddEnv(false)
	e.MustRun("scan")
	e.MustRun("pin", "pkg:tester.a")
	e.MustRun("pin", "pkg:tester.b")
	e.MustRun("save") // links both locked copies into Mods/
	st, err := e.App.Loadout()
	if err != nil {
		t.Fatal(err)
	}
	for _, it := range st.List {
		if m := st.Ix.ByID[it.Instance]; m != nil && m.PackageID == "tester.b" {
			e.MustRun("disable", st.Ix.Ref(m.ID))
		}
	}
	e.MustRun("save") // removes one link
	rows, _ := e.App.Operations(oplog.Query{Op: "link"})
	if len(rows) != 2 || rows[0].Op != oplog.LinkRemove || rows[0].Detail != "1 links" || rows[1].Op != oplog.LinkCreate || rows[1].Detail != "2 links" {
		t.Errorf("link rows %+v", rows)
	}
}

// 13 §1.3 `subscription.update`: a Workshop item the Steam client updated writes no row;
// the scan that sees it writes only its scan row.
func TestRule13SteamClientUpdateWritesNoRow(t *testing.T) {
	t.Parallel()
	e := testkit.New(t)
	dir := e.AddWorkshop("1001", testkit.Sample("tester.a", "A"))
	e.WriteModsConfig("1.6.4633", "ludeon.rimworld", "tester.a")
	e.AddEnv(false)
	e.MustRun("scan")
	e.Advance(time.Hour)
	e.WriteFile(filepath.Join(dir, "Defs", "New.xml"), "<Defs/>\n")
	e.SetTimeUpdated("1001", e.Now().Unix())
	e.MustRun("scan")
	rows, _ := e.App.Operations(oplog.Query{})
	for _, r := range rows {
		if r.Op != oplog.Scan {
			t.Errorf("a Steam client update wrote a %s row: %+v", r.Op, r)
		}
	}
	if len(rows) != 2 {
		t.Errorf("%d rows, want the two scans", len(rows))
	}
}
