package cmds_test

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/ToumanLin/RimArcho/internal/testkit"
)

// 16 §2.9 "Added": a Mod a scan first finds after the first finished scan is new: a
// `library` list line says new, and `--lineage` prints added: <time> (new); a Mod found by
// the first scan is neither.
func TestRule162W2LibraryNewMarker(t *testing.T) {
	t.Parallel()
	e := testkit.New(t)
	mods := filepath.Join(e.Game, "Mods")
	e.WriteMod(filepath.Join(mods, "Old"), testkit.Mod{PackageID: "tester.old", Name: "Old Mod", Author: "Tester"})
	e.WriteModsConfig("1.6.4633", "ludeon.rimworld")
	e.AddEnv(false)
	e.MustRun("scan")
	e.Advance(time.Hour)
	e.WriteMod(filepath.Join(mods, "Fresh"), testkit.Mod{PackageID: "tester.fresh", Name: "Fresh Mod", Author: "Tester"})
	e.MustRun("scan")
	out := e.MustRun("library")
	ref := func(name string) string {
		for _, l := range strings.Split(out, "\n") {
			if strings.Contains(l, name) {
				return l
			}
		}
		t.Fatalf("no line for %s in\n%s", name, out)
		return ""
	}
	fresh, old := ref("Fresh Mod"), ref("Old Mod")
	isNew := regexp.MustCompile(`\bnew\b`)
	if !isNew.MatchString(fresh) || isNew.MatchString(old) {
		t.Errorf("list lines:\n%s\n%s", fresh, old)
	}
	lin := func(line string) string { return strings.Fields(line)[0] } // the line starts with the ref
	if l := e.MustRun("library", "--lineage", lin(fresh)); !regexp.MustCompile(`added: .*\(new\)`).MatchString(l) {
		t.Errorf("--lineage of a new Mod:\n%s", l)
	}
	if l := e.MustRun("library", "--lineage", lin(old)); !strings.Contains(l, "added: ") || strings.Contains(l, "(new)") {
		t.Errorf("--lineage of a Mod from the first scan:\n%s", l)
	}
}

// 16 §2.10 "Detail card": the cluster text (`archo log --cluster`) carries the whole first
// message up to 1200 bytes; a longer one is cut there with "...".
func TestRule162W2ClusterMessageUpTo1200Bytes(t *testing.T) {
	t.Parallel()
	e := testkit.New(t)
	e.HarmonyLogFixture()
	mods := filepath.Join(e.Game, "Mods")
	long := "Exception ticking Tester_Long: " + strings.Repeat("0123456789", 150) + "TAIL"
	log := testkit.FixtureLog(filepath.Join(mods, "Compat", "Patches", "Compat.xml")) + long + "\n"
	p := filepath.Join(e.UserData, "Player.log")
	e.WriteFile(p, log)
	os.Chtimes(p, e.Now(), e.Now())
	all := e.MustRun("log", "--all")
	id := regexp.MustCompile(`log:(E\d+) \S+ x\d+\s+Exception ticking Tester_Long`).FindStringSubmatch(all)
	if id == nil {
		t.Fatalf("no cluster for the long message:\n%s", all)
	}
	out := e.MustRun("log", "--cluster", id[1])
	var msg string
	for _, l := range strings.Split(out, "\n") {
		if t := strings.TrimSpace(l); strings.HasPrefix(t, "message: ") {
			msg = strings.TrimPrefix(t, "message: ")
		}
	}
	if len(msg) != 1200 || !strings.HasSuffix(msg, "...") || strings.Contains(msg, "TAIL") || !strings.HasPrefix(msg, "Exception ticking Tester_Long: 0123") {
		t.Errorf("message line (%d bytes): %q", len(msg), msg)
	}
}
