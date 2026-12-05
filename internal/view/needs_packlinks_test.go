package view_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/testkit"
	"github.com/ToumanLin/RimArcho/internal/view"
)

// K12 (10 §3): a pack's links left in Mods/ are one item in for you to confirm, counted, with one
// action that removes the links; the home page's launch tab says it.
func TestPackLinksNeed(t *testing.T) {
	t.Parallel()
	e := testkit.New(t)
	e.AddWorkshop("2009463077", testkit.Mod{PackageID: "brrainz.harmony", Name: "Harmony"})
	e.WriteModsConfig("1.6.4633 rev1261", "ludeon.rimworld", "brrainz.harmony")
	e.AddEnv(false)
	e.MustRun("scan")
	e.MustRun("env", "set", "main", "--launch", "direct")
	e.MustRun("pack", "build", "first")
	e.MustRun("pack", "launch", "first")

	build := func() *view.Needs {
		b, err := view.BuildBoard(e.App)
		if err != nil {
			t.Fatal(err)
		}
		ps, err := e.App.Problems(false, nil)
		if err != nil {
			t.Fatal(err)
		}
		return checkedNeeds(t, e.App, b.St, ps)
	}
	n := build()
	var it *view.Need
	for i := range n.Items {
		if strings.Contains(n.Items[i].Text, "left its links") {
			it = &n.Items[i]
		}
	}
	if it == nil || it.Section != view.SectionOf(view.GroupConfirm) || !it.Counted || len(it.Actions) != 2 || it.Actions[0].Kind != view.ActUnlinkPacks || it.Actions[0].Confirm != "" || it.Actions[1].Kind != view.ActIgnore {
		t.Fatalf("item: %+v", it)
	}
	if view.PackLinksText(n) == "" || view.BreakCount(n) != 0 {
		t.Fatalf("home: %q, breaks %d", view.PackLinksText(n), view.BreakCount(n))
	}
	// Its ignore holds (16 §2.4); restored, it is back.
	e.MustRun("problems", "ignore", it.Actions[1].Problem)
	for _, x := range build().Items {
		if strings.Contains(x.Text, "left its links") && !x.Dim {
			t.Fatalf("still there after ignore: %+v", x)
		}
	}
	e.MustRun("problems", "unignore", "--all")
	if _, err := view.Do(e.App, it.Actions[0], 0); err != nil {
		t.Fatal(err)
	}
	ents, _ := os.ReadDir(filepath.Join(e.Game, "Mods"))
	for _, de := range ents {
		if strings.HasPrefix(de.Name(), "!ArchoPack_") {
			t.Fatalf("%s is still there", de.Name())
		}
	}
	if view.PackLinksText(build()) != "" {
		t.Fatal("the item is still there after removing the links")
	}
}

// Two folders of one packageId in Mods/ (09 §3): a warning handled before launch; with RimArcho's link
// among them the action changes the plan, with only the player's folders it lists them.
func TestModsDuplicateNeed(t *testing.T) {
	t.Parallel()
	e := testkit.New(t)
	e.AddEnv(true)
	cmdDir := filepath.Join(e.SteamCMD, "8888")
	e.WriteMod(cmdDir, testkit.Sample("tester.cmd", "CmdOnly"))
	mods := filepath.Join(e.Game, "Mods")
	e.WriteMod(filepath.Join(mods, "P1"), testkit.Sample("tester.same", "Same"))
	e.WriteMod(filepath.Join(mods, "P2"), testkit.Sample("tester.same", "Same"))
	e.WriteModsConfig("1.6.4633 rev1261", "ludeon.rimworld")
	e.MustRun("scan")
	e.MustRun("enable", "pkg:tester.cmd")
	e.MustRun("save")
	e.WriteMod(filepath.Join(mods, "CmdCopy"), testkit.Sample("tester.cmd", "CmdOnly"))
	e.MustRun("scan")
	b, err := view.BuildBoard(e.App)
	if err != nil {
		t.Fatal(err)
	}
	ps, err := e.App.Problems(false, nil)
	if err != nil {
		t.Fatal(err)
	}
	n := checkedNeeds(t, e.App, b.St, ps)
	kinds := map[string]string{}
	for _, it := range n.Items {
		// CmdCopy beside RimArcho's link for CmdOnly stands in for it: one item, the folder the
		// game uses, whose first action is the same move (the next start removes the link)
		if it.Title == "the game uses Mods/CmdCopy for CmdOnly" && len(it.Actions) > 0 {
			kinds[it.Title] = it.Actions[0].Kind
		}
		if strings.HasPrefix(it.Title, "Mods/ holds") {
			// GitHub #50: the game starts and uses the first copy, so a duplicate is a
			// warning handled before launch, never "cannot start", and one press ignores it.
			if it.Section != view.SectionBefore || it.Status != view.StatusWarn || !it.Counted || len(it.Actions) != 3 || it.Actions[2].Kind != view.ActIgnore || it.Actions[2].Confirm != "" {
				t.Fatalf("item: %+v", it)
			}
			kinds[it.Title] = it.Actions[0].Kind
		}
	}
	// move into the lock library first, for the player's folders and beside RimArcho's link alike (09 §3)
	if kinds["Mods/ holds Same twice"] != view.ActMoveLocked || kinds["the game uses Mods/CmdCopy for CmdOnly"] != view.ActMoveLocked || kinds["Mods/ holds CmdOnly twice"] != "" {
		t.Fatalf("first actions: %v", kinds)
	}
	// One ignore, no question: the item leaves Can it run (16 §2.4 "Ignore and dismiss").
	for _, it := range n.Items {
		if it.Title == "Mods/ holds Same twice" {
			e.MustRun("problems", "ignore", it.Actions[2].Problem)
		}
	}
	ps, err = e.App.Problems(false, nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, it := range checkedNeeds(t, e.App, b.St, ps).Items {
		if it.Title == "Mods/ holds Same twice" && !it.Dim {
			t.Fatalf("still there after ignore: %+v", it)
		}
	}
}
