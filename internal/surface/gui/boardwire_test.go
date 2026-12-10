//go:build windows || cgo

package gui

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/ToumanLin/RimArcho/internal/testkit"
	"github.com/ToumanLin/RimArcho/internal/testkit/hide"
	"github.com/ToumanLin/RimArcho/internal/view"
)

// tableHome is a library whose Not enabled order has every rule at work (16 §2.5): two
// copies of one Mod with different names (the disabled one takes the enabled one's name as
// its heading), names that sort differently in UTF-8 and UTF-16 (an emoji, a full-width
// letter), equal names of two Mods, accents, Workshop times, an entry with no installed
// Mod and Core.
func tableHome(t *testing.T) (*testkit.Env, *API) {
	t.Helper()
	e := testkit.New(t)
	alpha := e.AddWorkshop("6100", testkit.Sample("tester.alpha", "Alpha"))
	e.AddWorkshop("6200", testkit.Sample("tester.beta", "Beta"))
	e.AddWorkshop("6300", testkit.Sample("tester.zeta", "zeta"))
	e.AddWorkshop("6400", testkit.Sample("tester.eclair", "Éclair"))
	e.AddWorkshop("6500", testkit.Sample("tester.smile", "🙂 Smile"))
	e.AddWorkshop("6600", testkit.Sample("tester.wide", "Ｚwide"))
	e.AddWorkshop("6700", testkit.Sample("tester.alpha2", "alpha"))
	e.AddWorkshop("6800", testkit.Sample("tester.gamma", "Gamma"))
	local := filepath.Join(e.Game, "Mods", "Alpha Local")
	e.CopyTree(alpha, local)
	e.WriteFile(filepath.Join(local, "About", "About.xml"), testkit.Sample("tester.alpha", "Alpha Local").AboutXML())
	e.SetTimeUpdated("6100", 1_700_000_000)
	e.SetTimeUpdated("6200", 1_800_000_000)
	e.SetTimeUpdated("6800", 1_800_000_000)
	e.WriteModsConfig("1.6.4633 rev1261", "ludeon.rimworld", "tester.alpha", "tester.missing", "tester.beta")
	e.AddEnv(false)
	e.MustRun("scan")
	at := time.Unix(1_900_000_000, 0)
	if err := os.Chtimes(local, at, at); err != nil {
		t.Fatal(err)
	}
	api := NewAPI(e.App, func(string, any) {})
	api.analyzeSettle = time.Hour
	t.Cleanup(api.Close)
	return e, api
}

// pageCase is one board as the page receives it, with the table replies it takes first.
type pageCase struct {
	Board  json.RawMessage  `json:"board"`
	Tables []*ModTableReply `json:"tables"`
	want   [3][]view.Item
	stamp  string
}

type pageRow struct {
	ID, Ref, Name  string
	Pos            int
	Unsaved        bool
	Missing, Under bool
	Tags           []string
}

type pageResult struct {
	Cols   [3][]pageRow
	HashOK bool
	Stamp  string
}

// pageColumns runs the page's modtable.js on the cases and returns the columns it builds.
func pageColumns(t *testing.T, cases []pageCase) []pageResult {
	t.Helper()
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node is needed for the page's Mod table")
	}
	f := filepath.Join(t.TempDir(), "cases.json")
	b, err := json.Marshal(cases)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(f, b, 0o644); err != nil {
		t.Fatal(err)
	}
	cmd := hide.Cmd(exec.Command(node, "--experimental-vm-modules", "--no-warnings", "testdata/modtable-board.mjs"))
	cmd.Env = append(os.Environ(), "MODTABLE_FIXTURE="+f)
	var stderr strings.Builder
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("node: %v %s", err, stderr.String())
	}
	var res []pageResult
	if err := json.Unmarshal(out, &res); err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	return res
}

// boardCase is the window's current board as a page case, with the table rows the page
// lacks since have.
func boardCase(t *testing.T, api *API, have string) pageCase {
	t.Helper()
	b := api.Board()
	if b.Error != "" {
		t.Fatal(b.Error)
	}
	js, err := ReplyJSON(b)
	if err != nil {
		t.Fatal(err)
	}
	c := pageCase{Board: js, want: b.Cols, stamp: b.Table}
	if b.Table != have {
		r := api.ModTable(have, b.Table)
		if r == nil {
			t.Fatal("the board's table is not kept")
		}
		c.Tables = append(c.Tables, r)
	}
	return c
}

// TestRule16ModTablePageColumnsMatchGo: the page builds the editor's three columns from the
// Mod table and a board of places (16 §2.5, 18 §2 "List switch"); they are Go's columns,
// row for row, in every Disabled order, and after a tag, an alias, a Mod added and one
// removed reach the page as the table's changed rows only.
func TestRule16ModTablePageColumnsMatchGo(t *testing.T) {
	// Not parallel: the kept tables are the package's (at most 4*keptBoards across all
	// homes), so parallel tests' boards could push out the base this test diffs against;
	// the app has one home per process.
	e, api := tableHome(t)
	var cases []pageCase
	have := ""
	add := func() pageCase {
		c := boardCase(t, api, have)
		have = c.stamp
		cases = append(cases, c)
		return c
	}
	for _, by := range []string{"", "updated", "modified", "added", "name"} {
		if err := e.App.Store.SetMeta(view.DisabledSortKey, by); err != nil {
			t.Fatal(err)
		}
		api.mu.Lock()
		api.board = nil
		api.mu.Unlock()
		add()
	}
	first := cases[0]
	if len(first.want[view.Active]) < 3 || len(first.want[view.Inactive]) < 6 {
		t.Fatalf("home: %d enabled, %d disabled", len(first.want[view.Active]), len(first.want[view.Inactive]))
	}
	// the cases the page must get right: a disabled copy headed by its enabled copy's
	// name, and an emoji after a full-width letter (UTF-8 order, not UTF-16)
	if got := names(first.want[view.Inactive]); !strings.Contains(got, "alpha,Alpha Local,") || !strings.Contains(got, "Ｚwide,🙂 Smile") {
		t.Fatalf("Not enabled: %s", got)
	}
	// a tag and an alias: the table changes by those rows only
	if _, err := e.App.SetTags([]string{"tester.zeta"}, []string{"later"}, false); err != nil {
		t.Fatal(err)
	}
	before := have
	tagged := add()
	// a change: the edited Mod's row and not the whole table (a copy label that says how
	// long ago may change between two boards too)
	small := func(c pageCase, name string) bool {
		r := c.Tables
		return len(r) == 1 && r[0].Rows[findID(t, c.want, name)] != nil && len(r[0].Rows) < len(first.want[view.Inactive])
	}
	if tagged.stamp == before || tagged.Tables[0].Base != before || tagged.Tables[0].Order != nil || !small(tagged, "zeta") {
		t.Fatalf("tag edit: stamp %s→%s, rows %s", before, tagged.stamp, rowsOf(tagged.Tables))
	}
	if err := e.App.SetAlias("tester.gamma", "Aardvark"); err != nil {
		t.Fatal(err)
	}
	aliased := add()
	if !small(aliased, "Aardvark") {
		t.Fatalf("alias: rows %s", rowsOf(aliased.Tables))
	}
	// a Mod added by a scan, then one removed: the order comes again, the rows only for it
	e.AddWorkshop("6900", testkit.Sample("tester.delta", "Delta"))
	e.MustRun("scan")
	added := add()
	if r := added.Tables; len(r) != 1 || r[0].Order == nil || r[0].Rows[findID(t, added.want, "Delta")] == nil {
		t.Fatalf("scan adding a Mod: %+v", r)
	}
	e.Unsubscribe("6300")
	e.Remove(filepath.Join(e.Workshop, "6300"))
	e.MustRun("scan")
	removed := add()
	if r := removed.Tables; len(r) != 1 || r[0].Order == nil || len(r[0].Order) != len(added.Tables[0].Order)-1 {
		t.Fatalf("scan removing a Mod: %+v", r)
	}
	got := pageColumns(t, cases)
	for i, c := range cases {
		if got[i].Stamp != c.stamp {
			t.Errorf("case %d: the page's table is %s, the board's %s", i, got[i].Stamp, c.stamp)
		}
		if !got[i].HashOK {
			t.Errorf("case %d: the page's Not enabled order does not hash to the board's", i)
		}
		for k := range c.want {
			var want []pageRow
			for _, it := range c.want[k] {
				want = append(want, pageRow{ID: it.ID, Ref: it.Ref, Name: it.Name, Pos: it.Pos, Unsaved: it.Unsaved, Missing: it.Missing, Under: it.Pack != nil && it.Pack.Under, Tags: orEmpty(it.Tags)})
			}
			if !slices.EqualFunc(want, got[i].Cols[k], samePageRow) {
				t.Errorf("case %d column %d:\n page %+v\n   Go %+v", i, k, got[i].Cols[k], want)
			}
		}
	}
}

func samePageRow(a, b pageRow) bool {
	return a.ID == b.ID && a.Ref == b.Ref && a.Name == b.Name && a.Pos == b.Pos && a.Unsaved == b.Unsaved && a.Missing == b.Missing && a.Under == b.Under && slices.Equal(a.Tags, b.Tags)
}

func orEmpty(s []string) []string {
	if s == nil {
		return []string{}
	}
	return s
}

func findID(t *testing.T, cols [3][]view.Item, name string) string {
	t.Helper()
	for _, col := range cols {
		for _, it := range col {
			if it.Name == name {
				return it.ID
			}
		}
	}
	t.Fatalf("no row %s", name)
	return ""
}

// TestModTableStampFollowsModData: the table's stamp is its content's: a list edit or a
// list switch keeps it (the page reads nothing again), a tag changes it.
func TestModTableStampFollowsModData(t *testing.T) {
	t.Parallel()
	e, api := tableHome(t)
	b := api.Board()
	stamp := b.Table
	id := b.Cols[view.Inactive][0].ID
	if _, err := api.Toggle(int(view.Inactive), []string{id}, nil); err != nil {
		t.Fatal(err)
	}
	after := api.Board()
	if after.Table != stamp {
		t.Fatalf("enabling a Mod changed the table: %s → %s", stamp, after.Table)
	}
	if !slices.ContainsFunc(after.On, func(x any) bool { i, ok := x.(int); return ok && i == tablePlace(t, stamp, id) }) {
		t.Fatal("the enabled Mod is not among the board's places")
	}
	if _, err := e.App.SetTags([]string{"tester.beta"}, []string{"x"}, false); err != nil {
		t.Fatal(err)
	}
	if api.Board().Table == stamp {
		t.Fatal("a tag left the table's stamp")
	}
}

func tablePlace(t *testing.T, stamp, id string) int {
	t.Helper()
	r := tableReply("", stamp)
	if r == nil {
		t.Fatal("table not kept")
	}
	return slices.Index(r.Order, id)
}

func rowsOf(rs []*ModTableReply) string {
	var out []string
	for _, r := range rs {
		for id, row := range r.Rows {
			out = append(out, id+"="+string(row))
		}
	}
	return strings.Join(out, "\n")
}
