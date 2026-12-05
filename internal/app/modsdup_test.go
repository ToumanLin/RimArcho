package app_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/testkit"
)

// No two copies of one packageId in Mods/ (09 §3, 10 §3): the game logs "Tried loading mod
// with the same packageId multiple times" and ignores one.

// dupEnv is the player's 2026-10-21 game: a RimCrow-style local copy Mods/_2888837973_
// (hair.Kawaii) and RimCrow's companion reached through Mods/_Link_RimCrowCompanion, both in
// the plan, which is compiled into the pack test.
func dupEnv(t *testing.T) *testkit.Env {
	t.Helper()
	e := setup(t, true)
	mods := filepath.Join(e.Game, "Mods")
	e.WriteMod(filepath.Join(mods, "_2888837973_"), testkit.Sample("hair.Kawaii", "Kawaii Hair"))
	companion := filepath.Join(e.Root, "RimCrow", "Companion")
	e.WriteMod(companion, testkit.Sample("rimcrow.companion", "RimCrow Companion"))
	e.Junction(filepath.Join(mods, "_Link_RimCrowCompanion"), companion)
	e.WriteModsConfig("1.6.4633 rev1261", "ludeon.rimworld", "hair.kawaii", "rimcrow.companion")
	scanNow(t, e)
	e.MustRun("env", "set", "main", "--launch", "direct")
	e.MustRun("pack", "build", "Test pack")
	return e
}

func packLinksIn(t *testing.T, e *testkit.Env) []string {
	t.Helper()
	ls, _ := filepath.Glob(filepath.Join(e.Game, "Mods", "!ArchoPack_*"))
	return ls
}

// The replay: launching the pack no longer links its copies next to the same mods in Mods/;
// the copies already there (the same content) stand in for the pack's.
func TestPackLaunchNoDuplicates(t *testing.T) {
	t.Parallel()
	e := dupEnv(t)
	out := e.MustRun("pack", "launch", "Test pack")
	if !strings.Contains(out, "from Mods/: 2 mods") {
		t.Fatalf("launch:\n%s", out)
	}
	if ls := packLinksIn(t, e); len(ls) != 0 {
		t.Fatalf("pack links next to the same mods: %v", ls)
	}
	if dups := app.ModsDuplicates(e.App.ModsCopies(mustIndex(t, e))); len(dups) != 0 {
		t.Fatalf("duplicates in Mods/: %+v", dups)
	}
	cfg, _ := os.ReadFile(filepath.Join(e.App.PacksDir(), "Test pack", "userdata", "Config", "ModsConfig.xml"))
	if !strings.Contains(strings.ToLower(string(cfg)), "<li>hair.kawaii</li>") || !strings.Contains(string(cfg), "<li>rimcrow.companion</li>") {
		t.Fatalf("the pack's list:\n%s", cfg)
	}

	// The local copy changed since the build: the pack's copy is not the same mod any more,
	// and linking it would put two in Mods/. The launch goes on with the local copy standing
	// in and says so, naming the fix (09 §2); the pack's ignore silences it.
	e.WriteFile(filepath.Join(e.Game, "Mods", "_2888837973_", "Defs", "New.xml"), "<Defs><ThingDef><defName>N</defName></ThingDef></Defs>")
	scanNow(t, e)
	out, code := e.Run("pack", "launch", "Test pack")
	if code != 0 || !strings.Contains(out, "warning: Mods/_2888837973_ holds another version of Kawaii Hair") || !strings.Contains(out, `fix: archo pack launch "Test pack" --move-duplicates`) || !strings.Contains(out, "copies the newest save as the game starts") {
		t.Fatalf("a changed local copy: exit %d\n%s", code, out)
	}
	if ls := packLinksIn(t, e); len(ls) != 0 {
		t.Fatalf("pack links next to the local copy: %v", ls)
	}
	if out := e.MustRun("pack", "ignore", "Test pack"); !strings.Contains(out, "1 warnings ignored") {
		t.Fatalf("pack ignore:\n%s", out)
	}
	if out := e.MustRun("pack", "launch", "Test pack", "--dry-run"); strings.Contains(out, "warning:") {
		t.Fatalf("an ignored pack warning came back:\n%s", out)
	}
	if out := e.MustRun("problems", "ignored"); !strings.Contains(out, "pack test pack: Mods/ holds another version of hair.kawaii") {
		t.Fatalf("problems ignored does not list it:\n%s", out)
	}
}

// What the old pack launch left (local _X_ and !ArchoPack____X_): one item in Will cause errors
// whose one action removes only the pack's links.
func TestPackLinksDuplicateReported(t *testing.T) {
	t.Parallel()
	e := dupEnv(t)
	mods := filepath.Join(e.Game, "Mods")
	copyDir := filepath.Join(e.App.PacksDir(), "Test pack", "mods")
	ents, _ := os.ReadDir(copyDir)
	if len(ents) == 0 {
		t.Fatal("the pack carries nothing")
	}
	for _, de := range ents {
		e.Junction(filepath.Join(mods, "!ArchoPack____"+de.Name()), filepath.Join(copyDir, de.Name()))
	}
	out := e.MustRun("problems", "--code", "pack")
	if !strings.Contains(out, "error pack.links-left") || !strings.Contains(out, "hair.kawaii") || !strings.Contains(out, ", Mods/_2888837973_") || !strings.Contains(out, "Mods/!ArchoPack____") {
		t.Fatalf("problems:\n%s", out)
	}
	if out := e.MustRun("problems", "--code", "pkg.duplicate-mods"); strings.Contains(out, "error pkg.duplicate-mods") {
		t.Fatalf("the pack's duplicates are reported twice:\n%s", out)
	}
	e.MustRun("pack", "unlink")
	if ls := packLinksIn(t, e); len(ls) != 0 {
		t.Fatalf("links left: %v", ls)
	}
	if _, err := os.Stat(filepath.Join(mods, "_2888837973_", "About", "About.xml")); err != nil {
		t.Fatal("unlink touched the player's folder")
	}
	if out := e.MustRun("problems", "--code", "pack"); strings.Contains(out, "pack.links-left") {
		t.Fatalf("still reported:\n%s", out)
	}
}

// _Archo_ links (09 §3): writing a plan never links a mod next to another copy of its
// packageId in Mods/; a pair that is already there is reported with a fix that does not move
// the player's folder; a pack drops a plan's link that would duplicate its own copy.
func TestDeployNoDuplicates(t *testing.T) {
	t.Parallel()
	e := setup(t, true)
	cmdDir := filepath.Join(e.SteamCMD, "8888")
	e.WriteMod(cmdDir, testkit.Sample("tester.cmd", "CmdOnly"))
	e.WriteModsConfig("1.6.4633 rev1261", "ludeon.rimworld")
	scanNow(t, e)
	e.MustRun("enable", refOf(t, e, "CmdOnly", ""))
	e.MustRun("save")
	mods := filepath.Join(e.Game, "Mods")

	// Another copy of the same package appears in Mods/ (copied by hand, say).
	e.WriteMod(filepath.Join(mods, "CmdCopy"), testkit.Sample("tester.cmd", "CmdOnly"))
	scanNow(t, e)
	// The copy stands in for the list's Mod, and the next start removes the link beside it:
	// one item, the folder standing in, not "Mods/ holds it twice" (1.1.9 VM round).
	out := e.MustRun("problems")
	if strings.Contains(out, "pkg.duplicate-mods") || !strings.Contains(out, app.CodeCopyInTheWay) || !strings.Contains(out, "Mods/CmdCopy holds another copy of CmdOnly") {
		t.Fatalf("problems:\n%s", out)
	}
	// Without the link, a write goes on and links nothing next to the copy: the copy stands
	// in, and the save says so (09 §2 "Warnings, not refusals").
	os.Remove(filepath.Join(mods, "_Archo_steamcmd_8888"))
	scanNow(t, e)
	if out, code := e.Run("save"); code != 0 || !strings.Contains(out, "warning: Mods/CmdCopy holds another copy of CmdOnly") || !strings.Contains(out, "fix: archo save --move-duplicates") {
		t.Fatalf("save next to a copy: exit %d\n%s", code, out)
	}
	if _, err := os.Lstat(filepath.Join(mods, "_Archo_steamcmd_8888")); err == nil {
		t.Fatal("the save made the link next to the copy")
	}
	if dups := app.ModsDuplicates(e.App.ModsCopies(mustIndex(t, e))); len(dups) != 0 {
		t.Fatalf("duplicates: %+v", dups)
	}
}

// Two folders of the player's with one packageId: reported, and the fix says what to do.
func TestPlayerDuplicatesReported(t *testing.T) {
	t.Parallel()
	e := setup(t, false)
	mods := filepath.Join(e.Game, "Mods")
	e.WriteMod(filepath.Join(mods, "A1"), testkit.Sample("tester.same", "Same"))
	e.WriteMod(filepath.Join(mods, "A2"), testkit.Sample("tester.same", "Same"))
	scanNow(t, e)
	out := e.MustRun("problems", "--code", "pkg.duplicate-mods")
	if !strings.Contains(out, "Mods/A1, Mods/A2") || !strings.Contains(out, "move all but one") {
		t.Fatalf("problems:\n%s", out)
	}
}

// GitHub #50: RimArcho's local folder was the game's Mods/, so Mods/ held its monitor,
// steamcmd and todds folders, none with an About.xml. The game lists each as an empty
// anonymousnone.<folder>; RimArcho derived anonymousnone. for all three and reported
// "won't start". They are no Mods: no copy, no duplicate, no library entry. Two old Mods
// with an author but no name or packageId are named by their folders, as the game does.
func TestNoAboutFoldersAreNotDuplicates(t *testing.T) {
	t.Parallel()
	e := setup(t, false)
	mods := filepath.Join(e.Game, "Mods")
	e.WriteMod(filepath.Join(mods, "monitor", "ArchoMonitor_1.2.0"), testkit.Sample("rimarcho.archomonitor", "Archo Monitor"))
	e.WriteFile(filepath.Join(mods, "steamcmd", "steamcmd.exe"), "x")
	e.WriteFile(filepath.Join(mods, "todds", "todds.exe"), "x")
	e.WriteFile(filepath.Join(mods, "locked", "readme.txt"), "x")
	for _, n := range []string{"Old A", "Old B"} {
		e.WriteFile(filepath.Join(mods, n, "About", "About.xml"), "<ModMetaData><author>Someone</author></ModMetaData>")
	}
	scanNow(t, e)
	if out := e.MustRun("problems", "--code", "pkg.duplicate-mods"); strings.Contains(out, "pkg.duplicate-mods") {
		t.Fatalf("problems:\n%s", out)
	}
	pkgs := map[string]string{}
	for _, c := range e.App.ModsCopies(mustIndex(t, e)) {
		pkgs[c.Name] = c.PackageID
	}
	if len(pkgs) != 2 || pkgs["Old A"] != "someonenone.oldha" || pkgs["Old B"] != "someonenone.oldhb" {
		t.Fatalf("Mods/ copies: %v", pkgs)
	}
	for _, m := range mustIndex(t, e).Mods {
		if r := strings.ToLower(m.Rel); r == "monitor" || r == "steamcmd" || r == "todds" || r == "locked" {
			t.Fatalf("a non-Mod folder became an instance: %+v", m)
		}
	}
}

// A pack whose copy shares a packageId with a plan's _Archo_ link: the link goes for the run.
func TestPackDropsDuplicateDeploy(t *testing.T) {
	t.Parallel()
	e := setup(t, true)
	cmdDir := filepath.Join(e.SteamCMD, "8888")
	e.WriteMod(cmdDir, testkit.Sample("tester.cmd", "CmdOnly"))
	e.WriteModsConfig("1.6.4633 rev1261", "ludeon.rimworld")
	scanNow(t, e)
	e.MustRun("enable", refOf(t, e, "CmdOnly", ""))
	e.MustRun("save")
	e.MustRun("env", "set", "main", "--launch", "direct")
	e.MustRun("pack", "build", "p")
	e.MustRun("pack", "launch", "p")
	if _, err := os.Lstat(filepath.Join(e.Game, "Mods", "_Archo_steamcmd_8888")); err == nil {
		t.Fatal("the plan's link stayed next to the pack's copy")
	}
	if dups := app.ModsDuplicates(e.App.ModsCopies(mustIndex(t, e))); len(dups) != 0 {
		t.Fatalf("duplicates: %+v", dups)
	}
	if ls := packLinksIn(t, e); len(ls) != 1 {
		t.Fatalf("pack links: %v", ls)
	}
}

// Another version in the way of a pack copy: --move-duplicates moves the plain Mods/ folder
// into the lock library (its instance unchanged) and links the pack's copy; the plan that
// used the folder still launches with exactly that version, now through a link.
func TestPackLaunchMovesOtherVersion(t *testing.T) {
	t.Parallel()
	e := dupEnv(t)
	mods := filepath.Join(e.Game, "Mods")
	e.WriteFile(filepath.Join(mods, "_2888837973_", "Defs", "New.xml"), "<Defs><ThingDef><defName>N</defName></ThingDef></Defs>")
	scanNow(t, e)
	before := one(t, e, "Kawaii Hair")

	out := e.MustRun("pack", "launch", "Test pack", "--dry-run", "--move-duplicates")
	if !strings.Contains(out, "would move into the lock library") || !strings.Contains(out, "Mods/_2888837973_ →") || !strings.Contains(out, "+ !ArchoPack_") {
		t.Fatalf("dry run:\n%s", out)
	}
	if _, err := os.Stat(filepath.Join(mods, "_2888837973_")); err != nil {
		t.Fatal("the dry run moved the folder")
	}
	out = e.MustRun("pack", "launch", "Test pack", "--move-duplicates")
	if !strings.Contains(out, "moved into the lock library first") {
		t.Fatalf("launch:\n%s", out)
	}
	if _, err := os.Stat(filepath.Join(mods, "_2888837973_")); err == nil {
		t.Fatal("the other version is still in Mods/")
	}
	if dups := app.ModsDuplicates(e.App.ModsCopies(mustIndex(t, e))); len(dups) != 0 {
		t.Fatalf("duplicates: %+v", dups)
	}
	after := one(t, e, "Kawaii Hair")
	if after.ID != before.ID || !strings.HasPrefix(strings.ToLower(after.RealPath), strings.ToLower(mustReal(t, e.App.LockDir()))) {
		t.Fatalf("the moved copy: %s at %s (was %s)", after.ID, after.RealPath, before.ID)
	}

	// The plan still has it and launches with it: a link to the lock library copy, the
	// pack's links gone, nothing twice.
	if st, _ := e.App.Loadout(); st.List.Index(before.ID) < 0 {
		t.Fatal("the plan lost the moved copy")
	}
	e.MustRun("launch")
	var linked string
	for _, c := range e.App.ModsCopies(mustIndex(t, e)) {
		if c.PackageID == "hair.kawaii" {
			linked = c.Target
		}
	}
	if !strings.EqualFold(linked, mustReal(t, after.RealPath)) {
		t.Fatalf("hair.kawaii is linked to %q, want the moved copy %s", linked, after.RealPath)
	}
	if _, err := os.Stat(filepath.Join(linked, "Defs", "New.xml")); err != nil {
		t.Fatal("the plan does not get the version it used")
	}
	if ls := packLinksIn(t, e); len(ls) != 0 {
		t.Fatalf("pack links after launching the plan: %v", ls)
	}
	if dups := app.ModsDuplicates(e.App.ModsCopies(mustIndex(t, e))); len(dups) != 0 {
		t.Fatalf("duplicates after launching the plan: %+v", dups)
	}
}

// What never moves: another tool's link (RimCrow's _Link_), and a folder such a link points
// at. The launch goes on with the link standing in for the pack's copy, says so, and offers
// no --move-duplicates (09 §2).
func TestPackLaunchNeverMovesLinks(t *testing.T) {
	t.Parallel()
	e := dupEnv(t)
	e.WriteFile(filepath.Join(e.Root, "RimCrow", "Companion", "Defs", "New.xml"), "<Defs><ThingDef><defName>N</defName></ThingDef></Defs>")
	scanNow(t, e)
	out, code := e.Run("pack", "launch", "Test pack", "--move-duplicates")
	if code != 0 || !strings.Contains(out, "warning: Mods/_Link_RimCrowCompanion holds another version of RimCrow Companion") || strings.Contains(out, "fix: archo pack launch") {
		t.Fatalf("a link in the way: exit %d\n%s", code, out)
	}
	if ls := packLinksIn(t, e); len(ls) != 0 {
		t.Fatalf("pack links next to the link: %v", ls)
	}
	if _, err := os.Lstat(filepath.Join(e.Game, "Mods", "_Link_RimCrowCompanion")); err != nil {
		t.Fatal("the link was touched")
	}

	// A plain folder another tool's link points at stays too.
	mods := filepath.Join(e.Game, "Mods")
	e.WriteMod(filepath.Join(mods, "Plain"), testkit.Sample("tester.plain", "Plain"))
	e.Junction(filepath.Join(mods, "_Link_Plain"), filepath.Join(mods, "Plain"))
	scanNow(t, e)
	if out, code := e.Run("library", "move-to-locked", refOf(t, e, "Plain", "")); code == 0 || !strings.Contains(out, "points at it") {
		t.Fatalf("a linked folder: exit %d\n%s", code, out)
	}
}

// A plan's _Archo_ deploy next to another version: save names --move-duplicates; with it the
// folder moves into the lock library and the link is made.
func TestSaveMovesOtherVersion(t *testing.T) {
	t.Parallel()
	e := setup(t, true)
	cmdDir := filepath.Join(e.SteamCMD, "8888")
	e.WriteMod(cmdDir, testkit.Sample("tester.cmd", "CmdOnly"))
	e.WriteModsConfig("1.6.4633 rev1261", "ludeon.rimworld")
	scanNow(t, e)
	e.MustRun("enable", refOf(t, e, "CmdOnly", ""))
	mods := filepath.Join(e.Game, "Mods")
	old := testkit.Sample("tester.cmd", "CmdOnly")
	old.Files = map[string]string{"Defs/Old.xml": "<Defs><ThingDef><defName>O</defName></ThingDef></Defs>"}
	e.WriteMod(filepath.Join(mods, "CmdOld"), old)
	scanNow(t, e)
	// Without --move-duplicates the save goes on, the folder stands in, and the warning
	// names the fix; an ignore of Can it run's item silences it at save and launch (05 §4.2).
	if out, code := e.Run("save"); code != 0 || !strings.Contains(out, "warning: Mods/CmdOld") || !strings.Contains(out, "fix: archo save --move-duplicates") {
		t.Fatalf("save: exit %d\n%s", code, out)
	}
	if _, err := os.Lstat(filepath.Join(mods, "_Archo_steamcmd_8888")); err == nil {
		t.Fatal("the save linked the list's copy next to the folder")
	}
	pr := e.MustRun("problems", "--code", app.CodeCopyInTheWay)
	if !strings.Contains(pr, "warning "+app.CodeCopyInTheWay) || !strings.Contains(pr, "fix: archo library move-to-locked") {
		t.Fatalf("problems:\n%s", pr)
	}
	ref := pr[strings.Index(pr, "(p:")+1:]
	ref = ref[:strings.Index(ref, ")")]
	e.MustRun("problems", "ignore", ref)
	if out := e.MustRun("problems", "ignored"); strings.Contains(out, "was: "+app.CodeCopyInTheWay) || !strings.Contains(out, "holds another copy of CmdOnly") {
		t.Fatalf("Settings › ignored warnings:\n%s", out)
	}
	if out := e.MustRun("save"); strings.Contains(out, "warning:") {
		t.Fatalf("an ignored warning came back:\n%s", out)
	}
	e.MustRun("env", "set", "main", "--launch", "direct")
	if out := e.MustRun("launch", "--dry-run"); strings.Contains(out, "warning:") {
		t.Fatalf("an ignored warning came back at launch:\n%s", out)
	}
	e.MustRun("problems", "unignore", "--all")
	out := e.MustRun("save", "--move-duplicates")
	if !strings.Contains(out, "moved into the lock library first") || !strings.Contains(out, "+ _Archo_steamcmd_8888") {
		t.Fatalf("save --move-duplicates:\n%s", out)
	}
	if _, err := os.Stat(filepath.Join(mods, "CmdOld")); err == nil {
		t.Fatal("the other version is still in Mods/")
	}
	if dups := app.ModsDuplicates(e.App.ModsCopies(mustIndex(t, e))); len(dups) != 0 {
		t.Fatalf("duplicates: %+v", dups)
	}
}

// Can it run's pair of plain folders: the first fix is move into the lock library for one of them.
func TestDuplicateFixMovesToLocked(t *testing.T) {
	t.Parallel()
	e := setup(t, false)
	mods := filepath.Join(e.Game, "Mods")
	e.WriteMod(filepath.Join(mods, "A1"), testkit.Sample("tester.same", "Same"))
	b := testkit.Sample("tester.same", "Same")
	b.Files = map[string]string{"Defs/B.xml": "<Defs/>"}
	e.WriteMod(filepath.Join(mods, "A2"), b)
	scanNow(t, e)
	out := e.MustRun("problems", "--code", "pkg.duplicate-mods")
	i := strings.Index(out, "fix: archo library move-to-locked ")
	if i < 0 {
		t.Fatalf("problems:\n%s", out)
	}
	ref := strings.Fields(out[i+len("fix: archo library move-to-locked "):])[0]
	e.MustRun("library", "move-to-locked", ref)
	if out := e.MustRun("problems", "--code", "pkg.duplicate-mods"); strings.Contains(out, "error pkg.duplicate-mods") {
		t.Fatalf("still a pair:\n%s", out)
	}
	if _, err := os.Stat(filepath.Join(mods, "A2")); err == nil {
		t.Fatal("the folder the game ignored (A2) was not the one moved")
	}
}
