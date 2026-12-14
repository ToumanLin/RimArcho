package app

import (
	"encoding/hex"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/loadout"
	"github.com/ToumanLin/RimArcho/internal/source"
	"github.com/ToumanLin/RimArcho/internal/store"
)

// 10 §2 step 6: the looks step writes only inside the build folder: a target is refused
// unless its path is local (no ..), lies below a Textures folder and passes through no link.
func TestRule10LooksTargetsStayInCopy(t *testing.T) {
	t.Parallel()
	dir := filepath.Join(t.TempDir(), "copy")
	if err := os.MkdirAll(filepath.Join(dir, "Textures", "Things"), 0o755); err != nil {
		t.Fatal(err)
	}
	outside := t.TempDir()
	if err := source.CreateLink(filepath.Join(dir, "Textures", "Linked"), outside); err != nil {
		t.Fatal(err)
	}
	if p, ok := packCopyFile(dir, "Textures/Things/A.png"); !ok || p != filepath.Join(dir, "Textures", "Things", "A.png") {
		t.Fatalf("a texture of the copy: %q %v", p, ok)
	}
	if _, ok := packCopyFile(dir, "1.6/Textures/Absent/B.png"); !ok {
		t.Fatal("a file the copy step left out is not an error")
	}
	for _, rel := range []string{
		"../Textures/A.png",     // leaves the copy
		"Textures/../../A.png",  // not clean
		"Defs/Things.xml",       // not below Textures
		"Textures.png",          // the Textures name is no folder
		"Textures/Linked/A.png", // through a link
		"",                      // nothing
	} {
		if p, ok := packCopyFile(dir, rel); ok {
			t.Errorf("%q resolved to %q", rel, p)
		}
	}
}

// 10 §3 step 2: a player's Mods/ copy with the pack copy's content stands in for it only
// when the looks step removed nothing from the pack copy; a copy the looks step changed is
// never swapped for the installed folder.
func TestRule10LooksChangedCopyNotSwapped(t *testing.T) {
	t.Parallel()
	hash := []byte{1, 2, 3, 4}
	m := &store.Mod{SnapHash: hash}
	pe := PackEntry{Hash: hex.EncodeToString(hash)}
	if !packSameContent(pe, m) {
		t.Fatal("the same content does not stand in")
	}
	pe.LooksRemoved = 1
	if packSameContent(pe, m) {
		t.Fatal("a copy the looks step changed was swapped for the installed folder")
	}
}

// 10 §3 step 2: a pack copy the game would not load is left out of the pack's list with a
// warning naming it; the rest of the pack still plays and gets its link.
func TestRule10UnloadableCopyLeftOut(t *testing.T) {
	t.Parallel()
	p := &Pack{Name: "P", Entries: []PackEntry{
		{PackageID: "ludeon.rimworld", Official: true},
		{PackageID: "tester.same", Name: "First", Folder: "First"},
		{PackageID: "tester.same", Name: "Second", Folder: "Second"},
	}}
	pp := &packLaunchPlan{want: map[string]string{}, useLocal: map[string]*store.Mod{}, standIn: map[string]string{}, skip: map[string]bool{}, dropDeploy: map[string]string{}, name: "P", key: "k"}
	dir := filepath.Join(t.TempDir(), "P")
	for _, pe := range p.Entries[1:] {
		pp.linkPackCopy("P", dir, pe)
	}
	reg := loadout.NewRegistry(pp.cands) // two copies of one package: the game registers one
	r := &PackLaunch{}
	if err := pp.tokens(p, reg, r); err != nil {
		t.Fatal(err)
	}
	if strings.Join(r.Tokens, ",") != "ludeon.rimworld,tester.same" {
		t.Fatalf("tokens: %v", r.Tokens)
	}
	if len(r.Warnings) != 1 || r.Warnings[0].Kind != WarnPackUnloadable || !strings.Contains(r.Warnings[0].Text, "Second") || !strings.Contains(r.Warnings[0].Text, "plays without it") {
		t.Fatalf("warnings: %+v", r.Warnings)
	}
	mods := t.TempDir()
	if err := pp.linkChanges(p, "P", dir, mods, r); err != nil {
		t.Fatal(err)
	}
	if len(r.Links) != 1 || r.Links[0].Op != "add" || r.Links[0].Name != packLinkName("P", "First") {
		t.Fatalf("links: %+v", r.Links)
	}
}
