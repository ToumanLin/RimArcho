package app_test

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/finding"
	"github.com/ToumanLin/RimArcho/internal/source"
	"github.com/ToumanLin/RimArcho/internal/testkit"
)

// TestRule09PHiddenActions: 09 §5: each hidden category offers its actions: unsubscribed
// residue moves to the recycle bin (or is resubscribed), an individually hidden Mod is
// restored (unhide) or moved to the recycle bin.
func TestRule09PHiddenActions(t *testing.T) {
	t.Parallel()
	e := setup(t, false)
	gone := e.AddWorkshop("4200", testkit.Sample("tester.gone", "Gone"))
	hide(e, gone)
	e.Unsubscribe("4200")
	alone := e.AddWorkshop("4300", testkit.Sample("tester.alone", "Alone"))
	hide(e, alone)
	scanNow(t, e)
	ps, err := e.App.Problems(false, nil)
	if err != nil {
		t.Fatal(err)
	}
	sugg := map[string]string{}
	for _, p := range ps.List {
		sugg[p.Code] = strings.Join(p.Suggestions, " | ")
	}
	goneRef := refOf(t, e, "Gone", "")
	goneTok, aloneTok := finding.Inst(refID(t, e, "Gone", "")), finding.Inst(refID(t, e, "Alone", ""))
	if s := sugg["mod.hidden-residue"]; !strings.Contains(s, "archo trash "+goneTok) {
		t.Errorf("residue offers %q, want trash", s)
	}
	if s := sugg["mod.hidden"]; !strings.Contains(s, "archo unhide "+aloneTok) || !strings.Contains(s, "archo trash "+aloneTok) {
		t.Errorf("hidden offers %q, want unhide and trash", s)
	}
	// Resubscribe: the residue's subscribe is a dry run that writes nothing.
	if out, code := e.Run("workshop", "subscribe", goneRef, "--dry-run"); code != 0 {
		t.Errorf("resubscribe a residue: exit %d\n%s", code, out)
	}
}

// TestRule09PMoveDuplicatesNeverMovesLinkedFolders: 09 §3: with --move-duplicates another
// version in the way moves into the lock library, but never a folder another tool's link
// points at (moving it would break that link): it stays, and the output says why.
func TestRule09PMoveDuplicatesNeverMovesLinkedFolders(t *testing.T) {
	t.Parallel()
	e := setup(t, true)
	e.WriteMod(filepath.Join(e.SteamCMD, "8888"), testkit.Sample("tester.cmd", "CmdOnly"))
	e.WriteModsConfig("1.6.4633 rev1261", "ludeon.rimworld")
	scanNow(t, e)
	e.MustRun("enable", refOf(t, e, "CmdOnly", ""))
	old := testkit.Sample("tester.cmd", "CmdOnly")
	old.Files = map[string]string{"Defs/Old.xml": "<Defs><ThingDef><defName>O</defName></ThingDef></Defs>"}
	mods := filepath.Join(e.Game, "Mods")
	plain := filepath.Join(mods, "CmdOld")
	e.WriteMod(plain, old)
	e.Junction(filepath.Join(mods, "_Link_CmdOld"), plain)
	scanNow(t, e)
	out, _ := e.Run("save", "--move-duplicates")
	if !source.HasAbout(plain) || source.IsLink(plain) {
		t.Fatalf("--move-duplicates moved a folder another tool's link points at:\n%s", out)
	}
	if !strings.Contains(out, "points at it") {
		t.Fatalf("no reason the linked folder stays:\n%s", out)
	}
}
