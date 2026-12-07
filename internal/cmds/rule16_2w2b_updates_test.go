package cmds_test

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/ToumanLin/RimArcho/internal/source"
	"github.com/ToumanLin/RimArcho/internal/store"
	"github.com/ToumanLin/RimArcho/internal/testkit"
)

// rule162W2Lineage is `archo library --lineage <ref>`'s text.
func rule162W2Lineage(t *testing.T, e *testkit.Env, name string) string {
	t.Helper()
	return e.MustRun("library", "--lineage", ref(e, name))
}

// TestRule162W2CopyNotes: the CLI writes a copy note with `archo note <ref> <text> --copy`
// (`--clear` clears it), `pin … --reason` and `library move-to-locked … --reason`, and
// `archo library --lineage` lists `note:` beneath each copy (16 §2.9 copy notes).
func TestRule162W2CopyNotes(t *testing.T) {
	t.Parallel()
	e := testkit.New(t)
	ws := e.AddWorkshop("5100", testkit.Sample("tester.lock", "Lockable"))
	e.AddWorkshop("5200", testkit.Sample("tester.pin", "Pinnable"))
	e.CopyTree(ws, filepath.Join(e.Game, "Mods", "Lockable Copy"))
	e.WriteModsConfig("1.6.4633 rev1261", "ludeon.rimworld", "tester.lock", "tester.pin")
	e.AddEnv(false)
	e.MustRun("scan")
	ix, _ := e.App.Index()
	local := ix.Ref(byName(e, "Lockable", func(m *store.Mod) bool { return m.Kind == source.Local }).ID)

	e.MustRun("library", "move-to-locked", local, "--reason", "the old save needs it")
	if out := rule162W2Lineage(t, e, "Lockable"); !rule162W2NoteHas(out, "the old save needs it") {
		t.Fatalf("move-to-locked --reason: no note under the copy:\n%s", out)
	}
	e.MustRun("note", local, "kept for 1.5", "--copy")
	if out := rule162W2Lineage(t, e, "Lockable"); !rule162W2NoteHas(out, "kept for 1.5") || strings.Contains(out, "the old save needs it") {
		t.Fatalf("note --copy:\n%s", out)
	}
	e.MustRun("note", local, "--copy", "--clear")
	if out := rule162W2Lineage(t, e, "Lockable"); strings.Contains(out, "kept for 1.5") {
		t.Fatalf("note --copy --clear left the note:\n%s", out)
	}
	if out := e.MustRun("pin", ref(e, "Pinnable"), "--reason", "the patch breaks later"); out == "" {
		t.Fatal("pin printed nothing")
	}
	if out := rule162W2Lineage(t, e, "Pinnable"); !rule162W2NoteHas(out, "the patch breaks later") {
		t.Fatalf("pin --reason: no note under the locked copy:\n%s", out)
	}
}

// TestRule162W2ChangesNotes: `archo changes` adds the change notes under an updated row:
// `notes (<source>)` and the newest entry when cached, nothing when not; `archo changes <ref>`
// reads the source when not cached and shows up to 3 entries (16 §2.9 Changes, 13 §3).
func TestRule162W2ChangesNotes(t *testing.T) {
	t.Parallel()
	b, err := os.ReadFile(filepath.Join("..", "app", "testdata", "changenotes", "notes.changelog.html"))
	if err != nil {
		t.Fatal(err)
	}
	page := []byte(strings.ReplaceAll(string(b), "ITEMID", "3000000101"))
	asked := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/sharedfiles/filedetails/changelog/3000000101" {
			http.NotFound(w, r)
			return
		}
		asked++
		w.Write(page)
	}))
	t.Cleanup(srv.Close)
	e := testkit.New(t)
	e.App.SteamAPI = srv.URL + "/api"
	e.App.HTTP = &http.Client{Timeout: 5 * time.Second, Transport: &http.Transport{}}
	dir := e.AddWorkshop("3000000101", testkit.Sample("synthetic.framework", "Synthetic Framework"))
	e.WriteModsConfig("1.6.4633 rev1261", "ludeon.rimworld", "synthetic.framework")
	e.AddEnv(false)
	e.SetTimeUpdated("3000000101", 1755966347)
	e.MustRun("scan")
	e.Advance(time.Hour)
	e.WriteFile(filepath.Join(dir, "Defs", "New.xml"), "<Defs/>")
	e.SetTimeUpdated("3000000101", 1794987065)
	e.MustRun("scan")

	// a list reads no notes: not cached, so no notes line
	if out := e.MustRun("changes"); strings.Contains(out, "notes (") || asked != 0 {
		t.Fatalf("a list read or showed notes (asked %d):\n%s", asked, out)
	}
	// one Mod reads the source and shows 3 entries; 5 came, so 2 more
	one := e.MustRun("changes", ref(e, "Synthetic Framework"))
	if asked == 0 || !strings.Contains(one, "notes (workshop)") || !strings.Contains(one, ", 2 more") {
		t.Fatalf("changes <ref> (asked %d):\n%s", asked, one)
	}
	if n := rule162W2EntryLines(one); n != 3 {
		t.Fatalf("changes <ref>: %d entries, want 3:\n%s", n, one)
	}
	// now cached: the list shows the newest entry only
	before := asked
	list := e.MustRun("changes")
	if asked != before || !strings.Contains(list, "notes (workshop)") || !strings.Contains(list, ", 4 more") {
		t.Fatalf("changes from the cache (asked %d→%d):\n%s", before, asked, list)
	}
	if n := rule162W2EntryLines(list); n != 1 {
		t.Fatalf("changes: %d entries, want 1:\n%s", n, list)
	}
}

// rule162W2NoteHas: a `note:` line of the lineage text holds text.
func rule162W2NoteHas(out, text string) bool {
	for _, l := range strings.Split(out, "\n") {
		if s := strings.TrimSpace(l); strings.HasPrefix(s, "note:") && strings.Contains(s, text) {
			return true
		}
	}
	return false
}

// rule162W2EntryLines counts the notes' entry lines: the lines indented under the notes head.
func rule162W2EntryLines(out string) int {
	n, head := 0, -1
	for _, l := range strings.Split(out, "\n") {
		s := strings.TrimLeft(l, " ")
		ind := len(l) - len(s)
		if strings.HasPrefix(s, "notes (") {
			head = ind
			continue
		}
		if head >= 0 && ind > head && s != "" {
			n++
		} else {
			head = -1
		}
	}
	return n
}
