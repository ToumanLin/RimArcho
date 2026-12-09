package app_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/scan"
	"github.com/ToumanLin/RimArcho/internal/source"
	"github.com/ToumanLin/RimArcho/internal/store"
	"github.com/ToumanLin/RimArcho/internal/view"
)

// 07 §5.2 (GitHub #54, #63): pin --into-mods copies a Mod into the game's Mods/ as a real
// folder named "<Mod name>-<Workshop ID>", not into the lock library and not as a link. It
// is a backup version like any other: origin marker naming the upstream, the same Lineage,
// the current list switches to it as one undoable edit, its note says where it was made,
// and the settings file saved under the Workshop folder is carried to the new folder name
// on save. The original is left as it was; a dry run writes nothing; a taken name and a
// second copy of the package in Mods/ are refused; pin --update does not move the copy out
// of Mods/.
func TestRule07PinIntoModsFolder(t *testing.T) {
	t.Parallel()
	e, ws := pinFixture(t)
	cfg := filepath.Join(e.UserData, "Config")
	e.WriteFile(filepath.Join(cfg, "Mod_5100_LockMod.xml"), "<SettingsBlock><ModSettings><on>True</on></ModSettings></SettingsBlock>")
	up := refID(t, e, "Lockable", source.Workshop)
	ref := refOf(t, e, "Lockable", source.Workshop)
	dst := filepath.Join(e.Game, "Mods", "Lockable-5100")
	wsBefore := treeText(t, ws)

	out := e.MustRun("pin", ref, "--into-mods", "--dry-run")
	if !strings.Contains(out, "dry run, nothing changed: would copy") || !strings.Contains(out, dst) || !strings.Contains(out, " --into-mods") {
		t.Fatalf("dry run:\n%s", out)
	}
	if _, err := os.Lstat(dst); err == nil {
		t.Fatal("the dry run made the folder")
	}

	out = e.MustRun("pin", ref, "--into-mods", "--reason", "my edits")
	if !strings.Contains(out, "copied into the game's Mods folder: "+dst) || !strings.Contains(out, "reads it from Mods/") {
		t.Fatalf("pin --into-mods:\n%s", out)
	}
	if fi, err := os.Lstat(dst); err != nil || !fi.IsDir() || source.IsLink(dst) {
		t.Fatalf("Mods/Lockable-5100 is not a real folder: %v %v", fi, err)
	}
	if _, err := os.Stat(library(e)); err == nil {
		t.Fatal("the lock library was made")
	}
	var og scan.Origin
	if b, err := os.ReadFile(filepath.Join(dst, filepath.FromSlash(scan.OriginFile))); err != nil || json.Unmarshal(b, &og) != nil || og.InstanceID != up || og.WorkshopID != "5100" {
		t.Fatalf("origin marker %+v %v", og, err)
	}
	ix, _ := e.App.Index()
	cp := ix.ModAt(dst)
	if cp == nil || cp.Kind != source.Local || cp.LineageID != ix.ByID[up].LineageID {
		t.Fatalf("the copy is not a Mods/ instance in the upstream's Lineage: %+v", cp)
	}
	if inPlan(t, e, up) || !inPlan(t, e, cp.ID) {
		t.Fatal("the current list must use the copy")
	}
	notes, _ := e.App.Store.CopyNotes(ix.Env.GameID, cp.ID)
	if n := notes[cp.ID]; n == nil || n.Made == nil || n.Made.Kind != app.MadeIntoMods || n.Made.Reason != "my edits" {
		t.Fatalf("the copy's note: %+v", n)
	}
	if treeText(t, ws) != wsBefore {
		t.Fatal("the Workshop copy changed")
	}

	e.MustRun("save")
	if links := archoLinks(t, e); len(links) != 0 {
		t.Fatalf("a copy in Mods/ needs no link: %v", links)
	}
	if b, err := os.ReadFile(filepath.Join(cfg, "Mod_Lockable-5100_LockMod.xml")); err != nil || !strings.Contains(string(b), "<on>True</on>") {
		t.Fatalf("settings not carried to the new folder name: %q %v", b, err)
	}
	if _, err := os.Stat(filepath.Join(cfg, "Mod_5100_LockMod.xml")); err != nil {
		t.Fatal("the Workshop folder's settings file went")
	}

	if out, code := e.Run("pin", ref, "--into-mods"); code == 0 || !strings.Contains(out, "Mods/Lockable-5100 already exists") {
		t.Fatalf("a taken name: %d\n%s", code, out)
	}
	if out, code := e.Run("pin", ref, "--into-mods", "--name", "Other"); code == 0 || !strings.Contains(out, "same package ID") {
		t.Fatalf("a second copy of the package in Mods/: %d\n%s", code, out)
	}
	if _, err := os.Lstat(filepath.Join(e.Game, "Mods", "Other")); err == nil {
		t.Fatal("a refused copy left a folder")
	}
	e.WriteFile(filepath.Join(ws, "Defs", "b.xml"), "<Defs/>") // the Workshop updates
	scanNow(t, e)
	if out, code := e.Run("pin", "--update", ix.Ref(cp.ID)); code == 0 || !strings.Contains(out, "to be kept there") {
		t.Fatalf("pin --update of a copy made into Mods/: %d\n%s", code, out)
	}
	if _, err := os.Stat(dst); err != nil {
		t.Fatal("pin --update moved the copy out of Mods/")
	}

	e.MustRun("undo")
	if !inPlan(t, e, up) {
		t.Fatal("undo must bring the original back")
	}
}

// 07 §5.2: the folder name of a copy into Mods/ is "<Mod name>-<Workshop ID>" made a valid
// Windows folder name: refused characters become "_", spaces collapse, trailing dots and
// spaces go, long names are cut; without a Workshop ID a device name or RimArcho's link
// prefix gets "Mod " in front.
func TestRule07ModsCopyName(t *testing.T) {
	t.Parallel()
	long := strings.Repeat("가", 100)
	for _, c := range []struct {
		m    store.Mod
		want string
	}{
		{store.Mod{Name: "RimHUD", Kind: source.Workshop, Rel: "1508850027"}, "RimHUD-1508850027"},
		{store.Mod{Name: `Medical IVs: "fork"?  <x>/y.. `, Kind: source.Workshop, Rel: "3480177412"}, "Medical IVs_ _fork__ _x__y-3480177412"},
		{store.Mod{Name: "", Kind: source.Workshop, Rel: "42"}, "42-42"},
		{store.Mod{Name: long, Kind: source.Workshop, Rel: "7"}, strings.Repeat("가", 80) + "-7"},
		{store.Mod{Name: "con", Kind: source.Extra, Rel: "con"}, "Mod con"},
		{store.Mod{Name: "_Archo_x", Kind: source.Extra, Rel: "a"}, "Mod _Archo_x"},
		{store.Mod{Name: "Own Mod", Kind: source.Extra, Rel: "own"}, "Own Mod"},
		{store.Mod{Name: "Has ID-9", Kind: source.Workshop, Rel: "9"}, "Has ID-9"},
	} {
		if got := app.ModsCopyName(&c.m); got != c.want {
			t.Errorf("%q: %q, want %q", c.m.Name, got, c.want)
		}
	}
}

// 16 §2.9, 07 §5.2: the Mod library offers "copy into the game's Mods folder" beside
// "backup this version" for a Workshop copy, and no longer once its Mod has a copy in Mods/
// (on neither copy); its preview is pin --into-mods's dry run and says the list will use the
// copy in the Mods folder.
func TestRule07PinIntoModsOffered(t *testing.T) {
	t.Parallel()
	e, _ := pinFixture(t)
	ref := refOf(t, e, "Lockable", source.Workshop)
	offered := func(r string) bool {
		t.Helper()
		lib, err := e.App.Library()
		if err != nil {
			t.Fatal(err)
		}
		ops := view.LibOpsOf(lib, r, view.LibraryPage)
		if !slices.Contains(ops, view.OpPin) {
			t.Fatalf("%s: ops %v", r, ops)
		}
		return slices.Contains(ops, view.OpPinMods)
	}
	if !offered(ref) {
		t.Fatal("not offered on the Workshop copy")
	}
	p, err := view.LibPreview(e.App, view.OpPinMods, []string{ref})
	if err != nil || !p.Apply {
		t.Fatalf("preview %+v %v", p, err)
	}
	text := strings.Join(p.Lines, "\n")
	if !strings.Contains(text, "Lockable-5100") || !strings.Contains(text, "copy in the game's Mods folder") {
		t.Fatalf("preview:\n%s", text)
	}
	if _, err := view.LibDo(e.App, view.OpPinMods, []string{ref}); err != nil {
		t.Fatal(err)
	}
	ix, _ := e.App.Index()
	copyRef := ix.Ref(ix.ModAt(filepath.Join(e.Game, "Mods", "Lockable-5100")).ID)
	if offered(ref) || offered(copyRef) {
		t.Fatal("offered again with a copy in Mods/")
	}
}

// treeText is every file under dir with its content, for an unchanged check.
func treeText(t *testing.T, dir string) string {
	t.Helper()
	var b strings.Builder
	filepath.WalkDir(dir, func(p string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		c, _ := os.ReadFile(p)
		b.WriteString(p + "\x00" + string(c) + "\x00")
		return nil
	})
	return b.String()
}
