package cmds_test

import (
	"context"
	"crypto/sha256"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"regexp"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/cmds"
	"github.com/ToumanLin/RimArcho/internal/oplog"
	"github.com/ToumanLin/RimArcho/internal/render"
	"github.com/ToumanLin/RimArcho/internal/store"
	"github.com/ToumanLin/RimArcho/internal/testkit"
)

// rule164W3BStoreState is every table's row count and the whole meta table: a record of a
// report would change it.
func rule164W3BStoreState(t *testing.T, e *testkit.Env) string {
	t.Helper()
	db := e.App.Store.DB
	rows, err := db.Query(`SELECT name FROM sqlite_master WHERE type='table' ORDER BY name`)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for rows.Next() {
		var n string
		rows.Scan(&n)
		names = append(names, n)
	}
	rows.Close()
	var b strings.Builder
	for _, n := range names {
		var c int
		db.QueryRow(`SELECT COUNT(*) FROM "` + n + `"`).Scan(&c)
		fmt.Fprintf(&b, "%s %d\n", n, c)
	}
	meta, err := db.Query(`SELECT key, value FROM meta ORDER BY key`)
	if err != nil {
		t.Fatal(err)
	}
	defer meta.Close()
	for meta.Next() {
		var k, v string
		meta.Scan(&k, &v)
		fmt.Fprintf(&b, "meta %s=%s\n", k, v)
	}
	return b.String()
}

// 16 §4.5: `archo security report <ref> [--note] [--send] [--upload]` exists; without --send it shows
// the whole report and sends nothing; the note is one line of at most 500 characters; after
// a report nothing changes locally (Can it run, the Mod's security answer and the database
// are the same).
// 16 §4.2: the Harmony section's manual: line gives the resolved and unresolved counts of
// Harmony.Patch calls, then each unresolved method and why.
func TestRule164W3BSecurityReportAndManualHarmony(t *testing.T) {
	e := testkit.New(t)
	e.AddWorkshop("4101", testkit.Sample("tester.w4101", "Mod 4101"))
	e.WriteModsConfig("1.6.4633 rev1261", "ludeon.rimworld", "tester.w4101")
	e.AddEnv(false)
	e.MustRun("scan")
	var posts atomic.Int32
	relay := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		posts.Add(1)
		w.Write([]byte(`{"ok":true}`))
	}))
	defer relay.Close()
	t.Setenv("RIMARCHO_SUSPECT_URL", relay.URL+"/suspect")

	c, _ := cmds.Find([]string{"security", "report", "ws:4101"})
	if c == nil || c.Name != "security report" {
		t.Fatalf("no `archo security report` command: %+v", c)
	}
	flags := map[string]bool{}
	for _, f := range c.Flags {
		flags[f.Name] = true
	}
	if !flags["note"] || !flags["send"] || !flags["upload"] || !flags["preview"] {
		t.Fatalf("security report flags %v, want note, send and upload", flags)
	}

	// Upload never implies send. A refused attachment must not silently post a report.
	args := []string{"security", "report", "ws:4101", "--upload"}
	if out, code := e.Run(args...); code != 0 || !strings.Contains(out, "nothing was sent") {
		t.Fatalf("upload preview: %d %s", code, out)
	}
	args = append(args, "--send")
	if out, code := e.Run(args...); code == 0 || !strings.Contains(out, "nothing sent") {
		t.Fatalf("unavailable: %d %s", code, out)
	}
	t.Setenv(oplog.EnvVar, "")
	for i, ctx := range []context.Context{cmds.ForMCP(context.Background()), cmds.FromShell(context.Background()), context.Background()} {
		if i > 0 {
			t.Setenv(oplog.EnvVar, oplog.Agent)
		}
		if out, code := cmds.ExecuteContext(ctx, e.App, args); code == 0 || !strings.Contains(out, "MCP and marked agent") {
			t.Fatalf("agent: %d %s", code, out)
		}
	}
	t.Setenv(oplog.EnvVar, "")

	long := strings.Repeat("a", 600)
	out, code := e.Run("security", "report", "ws:4101", "--note", "line one\n"+long)
	if code != 0 || !strings.Contains(out, "nothing was sent") || !strings.Contains(out, `"workshop": "4101"`) || !strings.Contains(out, `"dlls": []`) {
		t.Fatalf("the report shown whole first (%d):\n%s", code, out)
	}
	if posts.Load() != 0 {
		t.Fatal("the preview sent the report")
	}
	if !strings.Contains(out, `"note": "line one `+strings.Repeat("a", 500-len("line one "))+`"`) {
		t.Errorf("the note must be one line of at most 500 characters:\n%s", out)
	}

	before := []string{e.MustRun("problems", "--all"), e.MustRun("security", "ws:4101"), rule164W3BStoreState(t, e)}
	if out, code := e.Run("security", "report", "ws:4101", "--send"); code != 0 || posts.Load() != 1 || !strings.Contains(out, "sent for review") {
		t.Fatalf("send (%d, %d posts):\n%s", code, posts.Load(), out)
	}
	after := []string{e.MustRun("problems", "--all"), e.MustRun("security", "ws:4101"), rule164W3BStoreState(t, e)}
	for i := range before {
		if before[i] != after[i] {
			t.Errorf("a report changed what RimArcho says:\nbefore:\n%s\nafter:\n%s", before[i], after[i])
		}
	}

	ix, err := e.App.Index()
	if err != nil {
		t.Fatal(err)
	}
	m, err := ix.ResolveOne("ws:4101")
	if err != nil {
		t.Fatal(err)
	}
	rows := []*store.HarmonyRow{
		{PatchType: "M.A", PatchMethod: "Prefix", Kind: "prefix", Target: "Verse.Pawn.Tick"},
		{PatchType: "M.B", PatchMethod: "After", Kind: "postfix", Target: "Verse.Thing.SpawnSetup", Manual: true},
		{PatchType: "M.C", PatchMethod: "Fix", Kind: "transpiler", Target: "<manual: parameter>", Manual: true, Dynamic: true},
	}
	d, root := render.New("harmony")
	cmds.Rule164W3BHarmonyManual(ix, root, m.ID, rows, 20)
	text := d.String()
	if !strings.Contains(text, "manual: 1 patch targets found in Harmony.Patch calls, 1 not resolved") || !strings.Contains(text, "M.C.Fix  not resolved: parameter") {
		t.Errorf("the manual: line:\n%s", text)
	}
}

// 16 §4.5: an upload send is bound to the preview from the first CLI
// invocation, including the note and the hashes of all listed files.
func TestSuspectCLICommitment(t *testing.T) {
	e := testkit.New(t)
	const path = "Profiles/Example/check.cmd"
	dir := e.AddWorkshop("4101", testkit.Mod{PackageID: "tester.preview", Name: "Preview", Files: map[string]string{path: "rem curl start example"}})
	e.WriteModsConfig("1.6.4633 rev1261", "ludeon.rimworld", "tester.preview")
	e.AddEnv(false)
	e.MustRun("scan")
	if _, _, err := e.App.SecurityScanLibrary(0); err != nil {
		t.Fatal(err)
	}
	t.Setenv(oplog.EnvVar, "")
	// Only render a preview. All send attempts below target the loopback fixture.
	t.Setenv("RIMARCHO_SUSPECT_URL", "https://feedback.zixianz.com/suspect")
	args := []string{"security", "report", "ws:4101", "--upload"}
	out := e.MustRun(args...)
	match := regexp.MustCompile(`--preview ([a-f0-9]{64})`).FindStringSubmatch(out)
	if len(match) != 2 || !strings.Contains(out, path) {
		t.Fatal(out)
	}
	st, err := e.App.Loadout()
	if err != nil {
		t.Fatal(err)
	}
	m, err := st.Ix.ResolveOne("ws:4101")
	if err != nil {
		t.Fatal(err)
	}
	s, err := e.App.SuspectFor(m, "")
	if err != nil || match[1] != fmt.Sprintf("%x", sha256.Sum256([]byte(s.Body()))) {
		t.Fatal(err, out)
	}
	srv := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { t.Error("unexpected POST") }))
	defer srv.Close()
	t.Setenv("RIMARCHO_SUSPECT_URL", srv.URL)
	args = append(args, "--send")
	reject := func(args ...string) {
		t.Helper()
		if out, code := e.Run(args...); code == 0 || !strings.Contains(out, "missing or changed preview") {
			t.Fatal(out)
		}
	}
	reject(args...)
	args = append(args, "--preview", match[1])
	reject(append(args, "--note", "changed")...)
	e.WriteFile(filepath.Join(dir, path), "rem curl start example modified")
	reject(args...)
}
