package app_test

import (
	"bytes"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/looks"
	"github.com/ToumanLin/RimArcho/internal/testkit"
)

// rule164w3fAWorkshopMod is a scanned Workshop Mod (ws:id) whose About.xml has the given
// extra elements inside ModMetaData.
func rule164w3fAWorkshopMod(t *testing.T, id, pkg, extra string) *testkit.Env {
	t.Helper()
	e := testkit.New(t)
	m := testkit.Sample(pkg, "Described")
	e.AddWorkshop(id, m)
	e.WriteFile(filepath.Join(e.Workshop, id, "About", "About.xml"), strings.Replace(m.AboutXML(), "</ModMetaData>", extra+"</ModMetaData>", 1))
	e.AddEnv(false)
	e.MustRun("scan")
	return e
}

// 16 §4.3 item 1: the About.xml description is read from disk for the current game: its
// descriptionsByVersion entry for the game's version wins over <description>.
func TestRule164W3FAboutDescriptionFollowsTheGameVersion(t *testing.T) {
	t.Parallel()
	e := rule164w3fAWorkshopMod(t, "2101", "tester.byversion",
		"<description>The plain text.</description><descriptionsByVersion><v1.5>Old game text.</v1.5><v1.6>This game's text.</v1.6></descriptionsByVersion>")
	ix, err := e.App.Index()
	if err != nil {
		t.Fatal(err)
	}
	mod, err := ix.ResolveOne("ws:2101")
	if err != nil {
		t.Fatal(err)
	}
	if got := e.App.AboutDescription(ix, mod); got != "This game's text." {
		t.Fatalf("About.xml description for 1.6: %q", got)
	}
}

// 16 §4.4: workshop.images off disables description-image downloads: an image not yet in
// the cache is refused without asking the server.
func TestRule164W3FImagesOffDownloadsNothing(t *testing.T) {
	t.Parallel()
	e := testkit.New(t)
	srv, _, imgs := fakeSteam(t, "text", 1790000000)
	e.MustRun("config", "set", "workshop.images", "off")
	if !e.App.WorkshopFetch() || e.App.WorkshopImages() {
		t.Fatalf("workshop.images off: fetch %v, images %v", e.App.WorkshopFetch(), e.App.WorkshopImages())
	}
	if _, _, _, err := e.App.DescImage(srv.URL + "/img.png"); err == nil || *imgs != 0 {
		t.Fatalf("an uncached image with downloads off: %v, downloads %d", err, *imgs)
	}
}

// 16 §4.4: a look texture asked for at a width is a PNG that fits the w×w box and is never
// enlarged: a picture smaller than the box keeps its size.
func TestRule164W3FLookTextureNeverEnlarged(t *testing.T) {
	t.Parallel()
	e := testkit.New(t)
	src := filepath.Join(t.TempDir(), "small.png")
	img := image.NewRGBA(image.Rect(0, 0, 40, 20))
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(src, buf.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
	// size unknown to the index: the picture is decoded to fit the box
	path, mime, err := e.App.LookTexture(&looks.File{Path: src, Format: "png"}, 96)
	if err != nil || mime != "image/png" {
		t.Fatalf("look texture: %s %s %v", path, mime, err)
	}
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	c, err := png.DecodeConfig(f)
	if err != nil || c.Width != 40 || c.Height != 20 {
		t.Fatalf("a 40x20 picture in a 96 box: %dx%d %v", c.Width, c.Height, err)
	}
}

// 16 §4.3 item 2: an About.xml description under 300 characters shows the Workshop text
// alone, even when the two begin differently.
func TestRule164W3FShortAboutShowsWorkshopOnly(t *testing.T) {
	t.Parallel()
	about := strings.Repeat("Short but not tiny about text. ", 5) // about 155 characters
	e := rule164w3fAWorkshopMod(t, "2102", "tester.shortabout", "<description>"+about+"</description>")
	srv, _, _ := fakeSteam(t, "Something else entirely. "+strings.Repeat("Workshop words. ", 30), 1790000000)
	e.App.SteamAPI = srv.URL + "/api"
	ix, err := e.App.Index()
	if err != nil {
		t.Fatal(err)
	}
	mod, err := ix.ResolveOne("ws:2102")
	if err != nil {
		t.Fatal(err)
	}
	if d := e.App.Describe(ix, mod, true, false); d.Show != "workshop" || d.Workshop == "" {
		t.Fatalf("short About.xml, different Workshop text: show %s (workshop %q)", d.Show, d.Workshop)
	}
}

// 16 §6.1 (5): sorting's missingMods has one entry per packageId, however many list entries
// name it (case and the _steam suffix aside).
func TestRule164W3FMissingModsDedupByPackage(t *testing.T) {
	t.Parallel()
	e := setup(t, false)
	il := &app.ImportedList{Tokens: []string{"tester.dup", "TESTER.DUP_STEAM", "tester.other"}}
	if _, err := e.App.ApplyImport(il, "rule164w3fBdup", false); err != nil {
		t.Fatal(err)
	}
	r, err := e.App.Sort(false)
	if err != nil {
		t.Fatal(err)
	}
	n := 0
	for _, m := range r.MissingMods {
		if m.PackageID == "tester.dup" {
			n++
		}
	}
	if n != 1 || len(r.MissingMods) != 2 {
		t.Fatalf("missing mods %+v", r.MissingMods)
	}
}

// 16 §6.1 (16): the replace step rejects a chain (A's replacement is itself replaced in the
// same step) and leaves the list unchanged.
func TestRule164W3FReplaceRejectsChains(t *testing.T) {
	t.Parallel()
	e := setup(t, false)
	for _, m := range []testkit.Mod{{PackageID: "tester.a", Name: "A"}, {PackageID: "tester.b", Name: "B"}, {PackageID: "tester.c", Name: "C"}} {
		e.WriteMod(filepath.Join(e.Game, "Mods", m.Name), m)
	}
	e.WriteModsConfig("1.6.4633 rev1261", "ludeon.rimworld", "tester.a", "tester.b")
	e.WriteFile(filepath.Join(e.Home, "cache", "replacements.json.gz"), `{"rules":[
 {"oldPackageId":"tester.a","newPackageId":"tester.b","newName":"B"},
 {"oldPackageId":"tester.b","newPackageId":"tester.c","newName":"C"}]}`)
	scanNow(t, e)
	before, err := e.App.Loadout()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := e.App.ReplaceRecommended([]string{"pkg:tester.a", "pkg:tester.b"}); err == nil {
		t.Fatal("a replacement chain was accepted")
	}
	after, _ := e.App.Loadout()
	if !after.List.Equal(before.List) {
		t.Fatalf("the refused step changed the list: %v", after.List)
	}
}

// 16 §6.1 (6): a recommended replacement the game cannot load is offered with
// canReplace=false and a blockedReason, never as a working swap.
func TestRule164W3FUnloadableReplacementIsBlocked(t *testing.T) {
	t.Parallel()
	e := setup(t, false)
	e.WriteMod(filepath.Join(e.Game, "Mods", "Old"), testkit.Mod{PackageID: "tester.old", Name: "Old"})
	ws := e.AddWorkshop("8001", testkit.Mod{PackageID: "tester.new", Name: "New"})
	e.Move(filepath.Join(ws, "About", "About.xml"), filepath.Join(ws, "About", "About.xml.disabled"))
	e.WriteModsConfig("1.6.4633 rev1261", "ludeon.rimworld", "tester.old")
	e.WriteFile(filepath.Join(e.Home, "cache", "replacements.json.gz"),
		`{"rules":[{"oldPackageId":"tester.old","newPackageId":"tester.new","newName":"New","newWorkshopId":"8001"}]}`)
	scanNow(t, e)
	r, err := e.App.Sort(false)
	if err != nil || len(r.Replacements) != 1 {
		t.Fatalf("sort: %+v %v", r, err)
	}
	if s := r.Replacements[0]; s.CanReplace || s.BlockedReason == "" {
		t.Fatalf("unloadable replacement offered as a swap: %+v", s)
	}
}
