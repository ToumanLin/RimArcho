package cmds_test

import (
	"strings"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/cmds"
	"github.com/ToumanLin/RimArcho/internal/testkit"
)

// TestRule16TagGroupMove: 16 §2.5 "Disabled views": a tag group's header dragged (or moved
// with J K) puts the tag right before or right after another in the tags' order, the order
// the Tag manager shows (pinned first, then by use). That order holds only through
// tags.pinned, so every tag up to the moved one, or up to the last tag pinned before, ends up
// pinned in the new order; a move that changes nothing writes nothing.
func TestRule16TagGroupMove(t *testing.T) {
	t.Parallel()
	e := testkit.New(t)
	e.AddWorkshop("6100", testkit.Sample("tester.a", "Alpha"))
	e.AddWorkshop("6200", testkit.Sample("tester.b", "Beta"))
	e.AddWorkshop("6300", testkit.Sample("tester.c", "Gamma"))
	e.WriteModsConfig("1.6.4633 rev1261", "ludeon.rimworld")
	e.AddEnv(false)
	e.MustRun("scan")
	e.MustRun("config", "set", "tags.pinned", "Visuals")
	e.MustRun("tag", "add", "pkg:tester.a", "Visuals", "apparel", "combat", "ui")
	e.MustRun("tag", "add", "pkg:tester.b", "apparel", "combat")
	e.MustRun("tag", "add", "pkg:tester.c", "apparel", "ui")

	order := func() string {
		list, err := cmds.TagList(e.App)
		if err != nil {
			t.Fatal(err)
		}
		var out []string
		for _, x := range list {
			s := x.Tag
			if x.Pinned {
				s += "*"
			}
			out = append(out, s)
		}
		return strings.Join(out, " ")
	}
	pinned := func() string { return strings.Join(cmds.PinnedTagList(e.App), ",") }
	if got := order(); got != "Visuals* apparel combat ui RimWorld" {
		t.Fatalf("start: %s", got)
	}

	// an unpinned tag moved up among the pinned ones is pinned there
	if err := cmds.MoveTag(e.App, "ui", "Visuals", false); err != nil {
		t.Fatal(err)
	}
	if got, p := order(), pinned(); got != "ui* Visuals* apparel combat RimWorld" || p != "ui,Visuals" {
		t.Fatalf("ui before Visuals: %s (pinned %s)", got, p)
	}

	// moved down past unpinned tags: every tag before it is pinned too, or the order would
	// fall back to use
	if err := cmds.MoveTag(e.App, "UI", "combat", true); err != nil {
		t.Fatal(err)
	}
	if got, p := order(), pinned(); got != "Visuals* apparel* combat* ui* RimWorld" || p != "Visuals,apparel,combat,ui" {
		t.Fatalf("ui after combat: %s (pinned %s)", got, p)
	}

	// a move to where it already is writes nothing
	e.MustRun("config", "set", "tags.pinned", "Visuals")
	if err := cmds.MoveTag(e.App, "apparel", "combat", false); err != nil {
		t.Fatal(err)
	}
	if err := cmds.MoveTag(e.App, "combat", "combat", true); err != nil {
		t.Fatal(err)
	}
	if p := pinned(); p != "Visuals" {
		t.Fatalf("an unchanged order was written: %s", p)
	}

	// a pinned tag moved below an unpinned one: the tags above it are pinned in their order
	// (the official tag, by use, stays last)
	if err := cmds.MoveTag(e.App, "Visuals", "apparel", true); err != nil {
		t.Fatal(err)
	}
	if got := order(); got != "apparel* Visuals* combat ui RimWorld" {
		t.Fatalf("Visuals after apparel: %s", got)
	}

	if err := cmds.MoveTag(e.App, "nope", "ui", false); err == nil {
		t.Fatal("an unknown tag moved")
	}
}
