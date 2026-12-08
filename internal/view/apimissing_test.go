package view_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/ToumanLin/RimArcho/internal/testkit"
	"github.com/ToumanLin/RimArcho/internal/view"
)

// A Mod built against an older game (testdata/dotnet/build-api.ps1) is a Can it run warning
// naming what it uses that the game no longer has; the problem list and its details say the
// same. One press ignores it until the Mod's DLL changes (05 §5.3 "Missing game API", 16 §2.4).
func TestAPIMissingItem(t *testing.T) {
	t.Parallel()
	view.SetLang("en")
	e := testkit.New(t)
	bin := filepath.Join(testkit.DotnetBin(), "api")
	read := func(p ...string) string {
		b, err := os.ReadFile(filepath.Join(append([]string{bin}, p...)...))
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	managed := filepath.Join(e.Game, "RimWorldWin64_Data", "Managed")
	e.WriteFile(filepath.Join(managed, "Assembly-CSharp.dll"), read("new", "Assembly-CSharp.dll"))
	e.WriteFile(filepath.Join(managed, "Facade.dll"), read("new", "Facade.dll"))
	mods := filepath.Join(e.Game, "Mods")
	e.WriteMod(filepath.Join(mods, "Lib"), testkit.Mod{PackageID: "tester.lib", Name: "Lib", Author: "Tester",
		Files: map[string]string{"Assemblies/LibMod.dll": read("new", "LibMod.dll")}})
	api := filepath.Join(mods, "Old")
	e.WriteMod(api, testkit.Mod{PackageID: "tester.old", Name: "Old Mod", Author: "Tester",
		Files: map[string]string{"Assemblies/ApiMod.dll": read("mod", "ApiMod.dll")}})
	e.WriteModsConfig("1.6.4633 rev1261", "ludeon.rimworld", "tester.lib", "tester.old")
	e.AddEnv(false)
	e.MustRun("scan")
	if _, err := e.App.EnsureAnalysis(nil); err != nil {
		t.Fatal(err)
	}
	needs := func() []view.Need {
		t.Helper()
		ps, err := e.App.Problems(false, nil)
		if err != nil {
			t.Fatal(err)
		}
		var out []view.Need
		for _, it := range checkedNeeds(t, e.App, ps.State, ps).Items {
			if it.Kind == "dll.api-missing" {
				out = append(out, it)
			}
		}
		return out
	}
	items := needs()
	if len(items) != 1 || !items[0].Counted || items[0].Status != view.StatusWarn || items[0].Title != "Old Mod uses code that the game and Lib do not have" {
		t.Fatalf("items %+v", items)
	}
	out := e.MustRun("problems")
	for _, want := range []string{"dll.api-missing", "Verse.Thing::OldMethod()", "Verse.OldType"} {
		if !strings.Contains(out, want) {
			t.Fatalf("problems lacks %q:\n%s", want, out)
		}
	}
	var ignore *view.Action
	for i := range items[0].Actions {
		if items[0].Actions[i].Kind == view.ActIgnore {
			ignore = &items[0].Actions[i]
		}
	}
	if ignore == nil || ignore.Confirm != "" || len(ignore.Refs) != 1 {
		t.Fatalf("no one-press ignore: %+v", items[0].Actions)
	}
	show := e.MustRun("problems", "show", ignore.Refs[0])
	for _, want := range []string{"Verse.Thing::Changed(System.Int32) is not in Assembly-CSharp (the game)", "Lib.Api::Call() is not in LibMod of", "used by ApiMod.Patches.Use"} {
		if !strings.Contains(show, want) {
			t.Fatalf("details lack %q:\n%s", want, show)
		}
	}
	if _, err := view.Do(e.App, *ignore, 0); err != nil {
		t.Fatal(err)
	}
	if got := needs(); len(got) != 0 {
		t.Fatalf("ignored item still shown: %+v", got)
	}
	if _, err := e.App.Analyze(nil); err != nil {
		t.Fatal(err)
	}
	if got := needs(); len(got) != 0 {
		t.Fatalf("ignore lost after the next check: %+v", got)
	}
	// a new build of the DLL ends the ignore
	e.WriteFile(filepath.Join(api, "Assemblies", "ApiMod.dll"), read("mod", "ApiMod.dll")+"v2")
	e.Advance(time.Hour)
	e.MustRun("scan")
	if _, err := e.App.EnsureAnalysis(nil); err != nil {
		t.Fatal(err)
	}
	if got := needs(); len(got) != 1 {
		t.Fatalf("after the DLL changed: %+v", got)
	}
}

// An older copy of a library another Mod loads first (here under another file name) hides
// the newer copy a Mod needs: the item names the Mod whose copy wins and offers to load it
// after the Mod with the newer copy, not to disable the Mod that needs it; after the move
// it is gone (05 §4.3 dll.api-order).
func TestAPIOrderItem(t *testing.T) {
	t.Parallel()
	apiOrderCase(t, false, "Old Mod needs a newer library than the one Early loads first", "move Early after Lib")
}

// The Mod that needs the library ships the old copy itself, ahead of its own DLL: the finding
// has two subjects (the Mod, the Mod with the newer copy), and the item moves the Mod itself
// after that one.
func TestAPIOrderItemOwnCopy(t *testing.T) {
	t.Parallel()
	apiOrderCase(t, true, "Old Mod needs a newer library than the one Old Mod loads first", "move Old Mod after Lib")
}

func apiOrderCase(t *testing.T, own bool, title, moveLabel string) {
	view.SetLang("en")
	e := testkit.New(t)
	bin := filepath.Join(testkit.DotnetBin(), "api")
	read := func(p ...string) string {
		b, err := os.ReadFile(filepath.Join(append([]string{bin}, p...)...))
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	managed := filepath.Join(e.Game, "RimWorldWin64_Data", "Managed")
	e.WriteFile(filepath.Join(managed, "Assembly-CSharp.dll"), read("old", "Assembly-CSharp.dll"))
	e.WriteFile(filepath.Join(managed, "Facade.dll"), read("old", "Facade.dll"))
	mods := filepath.Join(e.Game, "Mods")
	order := []string{"ludeon.rimworld"}
	oldFiles := map[string]string{"Assemblies/ApiMod.dll": read("mod", "ApiMod.dll")}
	if own {
		// "Assemblies/0Bundled.dll" sorts before ApiMod.dll: the Mod's own old copy loads first
		oldFiles["Assemblies/0Bundled.dll"] = read("new", "LibMod.dll")
	} else {
		e.WriteMod(filepath.Join(mods, "Early"), testkit.Mod{PackageID: "tester.early", Name: "Early", Author: "Tester",
			Files: map[string]string{"Assemblies/Renamed.dll": read("new", "LibMod.dll")}})
		order = append(order, "tester.early")
	}
	e.WriteMod(filepath.Join(mods, "Lib"), testkit.Mod{PackageID: "tester.lib", Name: "Lib", Author: "Tester",
		Files: map[string]string{"Assemblies/LibMod.dll": read("old", "LibMod.dll")}})
	e.WriteMod(filepath.Join(mods, "Old"), testkit.Mod{PackageID: "tester.old", Name: "Old Mod", Author: "Tester", Files: oldFiles})
	if own {
		order = append(order, "tester.old", "tester.lib")
	} else {
		order = append(order, "tester.lib", "tester.old")
	}
	e.WriteModsConfig("1.6.4633 rev1261", order...)
	e.AddEnv(false)
	e.MustRun("scan")
	if _, err := e.App.EnsureAnalysis(nil); err != nil {
		t.Fatal(err)
	}
	needs := func(code string) []view.Need {
		t.Helper()
		ps, err := e.App.Problems(false, nil)
		if err != nil {
			t.Fatal(err)
		}
		var out []view.Need
		for _, it := range checkedNeeds(t, e.App, ps.State, ps).Items {
			if it.Kind == code {
				out = append(out, it)
			}
		}
		return out
	}
	if got := needs("dll.api-missing"); len(got) != 0 {
		t.Fatalf("blamed as missing game code: %+v", got)
	}
	items := needs("dll.api-order")
	if len(items) != 1 || !items[0].Counted || items[0].Title != title {
		t.Fatalf("items %+v", items)
	}
	if n := len(items[0].Mods); own && n != 2 || !own && n != 3 {
		t.Fatalf("subjects %v", items[0].Mods)
	}
	var move, ignore *view.Action
	for i, a := range items[0].Actions {
		switch a.Kind {
		case view.ActMove:
			move = &items[0].Actions[i]
		case view.ActIgnore:
			ignore = &items[0].Actions[i]
		case view.ActDisable:
			t.Fatalf("offers to disable: %+v", a)
		}
	}
	if move == nil || move.Label != moveLabel || ignore == nil || ignore.Confirm != "" {
		t.Fatalf("actions %+v", items[0].Actions)
	}
	show := e.MustRun("problems", "show", ignore.Refs[0])
	if !strings.Contains(show, "Lib.Api::Call() is not in the LibMod of") {
		t.Fatalf("details:\n%s", show)
	}
	if _, err := view.Do(e.App, *move, 0); err != nil {
		t.Fatal(err)
	}
	if _, err := e.App.EnsureAnalysis(nil); err != nil {
		t.Fatal(err)
	}
	if got := needs("dll.api-order"); len(got) != 0 {
		t.Fatalf("after the move: %+v", got)
	}
}

// TestRule05BuiltInModItem (05 §4.3 dll.built-in-mod): the Mod whose older library loads first
// is one the game has built in (its runtime redirects the Mod's own assembly, as 1.7 does with
// Prepatcher): the item says so and offers to disable that Mod, not a move its loadBefore undoes.
func TestRule05BuiltInModItem(t *testing.T) {
	t.Parallel()
	view.SetLang("en")
	e := testkit.New(t)
	bin := filepath.Join(testkit.DotnetBin(), "api")
	read := func(p ...string) string {
		b, err := os.ReadFile(filepath.Join(append([]string{bin}, p...)...))
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	managed := filepath.Join(e.Game, "RimWorldWin64_Data", "Managed")
	e.WriteFile(filepath.Join(managed, "Assembly-CSharp.dll"), read("old", "Assembly-CSharp.dll"))
	e.WriteFile(filepath.Join(managed, "Facade.dll"), read("old", "Facade.dll"))
	e.WriteFile(filepath.Join(managed, "Game.runtimeconfig.json"), `{"runtimeOptions":{"configProperties":{"WaylithClr.AssemblyNameRedirects":"SoftDep=Facade"}}}`)
	mods := filepath.Join(e.Game, "Mods")
	// Early: its own code (SoftDep) is redirected to the game's; what is left is a bundled
	// library under a known library's file name
	e.WriteMod(filepath.Join(mods, "Early"), testkit.Mod{PackageID: "tester.early", Name: "Early", Author: "Tester",
		Files: map[string]string{"Assemblies/0Harmony.dll": read("new", "LibMod.dll"), "Assemblies/SoftDep.dll": read("soft", "SoftDep.dll")}})
	e.WriteMod(filepath.Join(mods, "Lib"), testkit.Mod{PackageID: "tester.lib", Name: "Lib", Author: "Tester",
		Files: map[string]string{"Assemblies/LibMod.dll": read("old", "LibMod.dll")}})
	e.WriteMod(filepath.Join(mods, "Old"), testkit.Mod{PackageID: "tester.old", Name: "Old Mod", Author: "Tester",
		Files: map[string]string{"Assemblies/ApiMod.dll": read("mod", "ApiMod.dll")}})
	e.WriteModsConfig("1.6.4633 rev1261", "ludeon.rimworld", "tester.early", "tester.lib", "tester.old")
	e.AddEnv(false)
	e.MustRun("scan")
	if _, err := e.App.EnsureAnalysis(nil); err != nil {
		t.Fatal(err)
	}
	ps, err := e.App.Problems(false, nil)
	if err != nil {
		t.Fatal(err)
	}
	var items []view.Need
	for _, it := range checkedNeeds(t, e.App, ps.State, ps).Items {
		if it.Kind == "dll.api-order" || it.Kind == "dll.built-in-mod" {
			items = append(items, it)
		}
	}
	if len(items) != 1 || items[0].Kind != "dll.built-in-mod" || items[0].Title != "Early is built into the game: disable it" {
		t.Fatalf("items %+v", items)
	}
	var disable, ignore bool
	for _, a := range items[0].Actions {
		switch a.Kind {
		case view.ActDisable:
			disable = true
		case view.ActIgnore:
			ignore = true
		case view.ActMove:
			t.Fatalf("offers a move: %+v", a)
		}
	}
	if !disable || !ignore {
		t.Fatalf("actions %+v", items[0].Actions)
	}
}
