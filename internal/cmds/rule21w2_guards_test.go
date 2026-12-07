package cmds_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/testkit"
)

// rule21w2Fixture: Core, then C, whose Defs draw Things/Item/Box with Graphic_Single and
// Things/Item/Glow with Graphic_Mote, and D, which ships Box only as a south texture, Glow,
// and a patch that points C_Box at Things/Item/Hat (a texture of D that no Def names).
func rule21w2Fixture(t *testing.T) *testkit.Env {
	t.Helper()
	e := testkit.New(t)
	e.AddEnv(false)
	e.AddWorkshop("2001", testkit.Mod{PackageID: "looks.c", Name: "C", Files: map[string]string{
		"Textures/Things/Item/Box.png":  lookTex(t, 20),
		"Textures/Things/Item/Glow.png": lookTex(t, 21),
		"Defs/Things.xml": `<Defs><ThingDef><defName>C_Box</defName><graphicData><texPath>Things/Item/Box</texPath><graphicClass>Graphic_Single</graphicClass></graphicData></ThingDef>` +
			`<ThingDef><defName>C_Glow</defName><graphicData><texPath>Things/Item/Glow</texPath><graphicClass>Graphic_Mote</graphicClass></graphicData></ThingDef></Defs>`,
	}})
	e.AddWorkshop("2002", testkit.Mod{PackageID: "looks.d", Name: "D", Files: map[string]string{
		"Textures/Things/Item/Box_south.png": lookTex(t, 30),
		"Textures/Things/Item/Glow.png":      lookTex(t, 31),
		"Textures/Things/Item/Hat.png":       lookTex(t, 32),
		"Patches/Hat.xml": `<Patch><Operation Class="PatchOperationReplace"><xpath>Defs/ThingDef[defName="C_Box"]/graphicData/texPath</xpath>` +
			`<value><texPath>Things/Item/Hat</texPath></value></Operation></Patch>`,
	}})
	e.WriteModsConfig("1.6.4633 rev1261", "ludeon.rimworld", "looks.c", "looks.d")
	e.MustRun("scan")
	return e
}

// 21 §5.1: a random variant is refused with its reason: the graphic class is neither
// Graphic_Single nor Graphic_Multi (class), the Mod lacks the single (or south) texture the
// target has (shape).
func TestRule21VariantRefusalReasons(t *testing.T) {
	e := rule21w2Fixture(t)
	wantAll(t, e.MustRun("looks", "style", "choices", "things/item/glow", "--from", "pkg:looks.c"),
		"random variant of the default look  no: the graphic class Graphic_Mote cannot be turned into a random set")
	wantAll(t, e.MustRun("looks", "style", "choices", "things/item/box", "--from", "pkg:looks.d"),
		"no: that Mod has no single texture of the look")
}

// 21 §2.3: patch operations are not applied: a texture only a patch points a Def at counts
// as a look with no Def.
func TestRule21PatchedTexPathIsNoDef(t *testing.T) {
	e := rule21w2Fixture(t)
	out := e.MustRun("looks", "--filter", "nodef")
	if !strings.Contains(out, "things/item/hat") || strings.Contains(out, "things/item/box ") {
		t.Fatalf("--filter nodef:\n%s", out)
	}
}

// 21 §3.4: a whole-look choice from a Mod that ships only part of the look is not broken;
// a choice is "not needed" only when the game already shows its texture with the same mask.
func TestRule21PartialModAndMaskStates(t *testing.T) {
	e := looksFixture(t)
	e.AddWorkshop("1003", testkit.Mod{PackageID: "looks.p", Name: "P", Files: map[string]string{
		"Textures/Things/Item/Gun_south.png": lookTex(t, 90),
	}})
	// X: the same south texture as B (B loads last and shows it), plus a mask of its own
	e.AddWorkshop("1004", testkit.Mod{PackageID: "looks.x", Name: "X", Files: map[string]string{
		"Textures/Things/Item/Gun_south.png":  lookTex(t, 60),
		"Textures/Things/Item/Gun_southm.png": lookTex(t, 95),
	}})
	// Z, loaded last, ships only a mask: the load order draws it with B's south
	e.AddWorkshop("1005", testkit.Mod{PackageID: "looks.z", Name: "Z", Files: map[string]string{
		"Textures/Things/Item/Gun_southm.png": lookTex(t, 97),
	}})
	e.MustRun("scan")
	e.MustRun("enable", "pkg:looks.z")
	e.MustRun("enable", "pkg:looks.p", "--at", "2")
	e.MustRun("enable", "pkg:looks.x", "--at", "2")
	e.MustRun("looks", "apply", "things/item/gun", "--from", "pkg:looks.p")
	show := e.MustRun("looks", "show", "things/item/gun")
	if strings.Contains(show, "broken") || !strings.Contains(show, "applied") {
		t.Fatalf("a whole-look choice from a partial Mod:\n%s", show)
	}
	e.MustRun("looks", "undo", "things/item/gun")
	// X's south is identical to the B south the game shows, but its mask is not Z's: needed.
	e.MustRun("looks", "apply", "things/item/gun", "--from", "pkg:looks.x", "--slot", "south")
	if show := e.MustRun("looks", "show", "things/item/gun"); strings.Contains(show, "not needed") || !strings.Contains(show, "applied") {
		t.Fatalf("a choice whose mask differs from the shown one is not needed:\n%s", show)
	}
}

// 21 §4: a plan with applied choices but without RimArcho Looks Preference says so in
// `archo looks`; rebuild adds the entry back.
func TestRule21LooksEntryMissing(t *testing.T) {
	e := looksFixture(t)
	e.MustRun("looks", "apply", "things/item/gun", "--from", "pkg:looks.a")
	e.MustRun("disable", "pkg:"+app.LooksPackage)
	wantAll(t, e.MustRun("looks"), "not in the plan: the applied choices do not reach the game (archo looks rebuild adds it)")
	e.MustRun("looks", "rebuild")
	wantAll(t, e.MustRun("looks"), "position 4, the plan's last entry")
}

// 21 §4: once src:looks is registered its folder is the looks folder whatever looks.dir
// says; the first apply writes its About.xml and registers it.
func TestRule21LooksFolderIsTheRegisteredSource(t *testing.T) {
	e := looksFixture(t)
	dir := filepath.Join(e.Root, "LocalAppData", "RimArcho", "looks")
	e.MustRun("looks", "apply", "things/item/gun", "--from", "pkg:looks.a")
	about, _ := filepath.Glob(filepath.Join(dir, "*", "About", "About.xml"))
	if _, err := os.Stat(filepath.Join(dir, "About", "About.xml")); err == nil {
		about = append(about, "")
	}
	if len(about) == 0 {
		t.Fatal("the first apply wrote no About.xml")
	}
	wantAll(t, e.MustRun("folder", "list"), app.LooksLabel)
	other := filepath.Join(e.Root, "elsewhere")
	e.MustRun("config", "set", "looks.dir", other)
	dry := e.MustRun("looks", "apply", "things/item/gun", "--from", "pkg:looks.b", "--dry-run")
	if !strings.Contains(dry, dir) || strings.Contains(dry, other) {
		t.Fatalf("after looks.dir changed, the folder is not src:looks':\n%s", dry)
	}
}
