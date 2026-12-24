package app_test

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/ToumanLin/RimArcho/internal/store"
	"github.com/ToumanLin/RimArcho/internal/testkit"
)

// 05 §3, 12 §4.3, §4.6, §4.7: what a save says does not depend on which list was checked
// last. A Mod whose load folders follow the list (IfModActive) gets other facts when another
// list is checked, and a disabled one lost its types with them: its classes in the save
// then belonged to no installed Mod, and "loads, but content will be lost" became "Won't
// load cleanly" (VM round 13, V1). Frame is disabled in the other lists; Both is enabled in
// each; Quiet is enabled in none that is checked. The class is Frame's, or that of a folder
// Both loads only with the save's list.
func TestRule05SaveVerdictSameAfterAnotherListChecked(t *testing.T) {
	for _, c := range []struct{ name, frame, both string }{
		{"disabled", "Assemblies/ModA.dll", ""},
		{"other folders", "", "Alpha/Assemblies/ModA.dll"},
	} {
		t.Run(c.name, func(t *testing.T) { t.Parallel(); saveAcrossLists(t, c.frame, c.both) })
	}
}

// saveAcrossLists checks one save while other lists are checked; frameDLL and bothDLL are
// where the two Mods have the save's class ("": nowhere).
func saveAcrossLists(t *testing.T, frameDLL, bothDLL string) {
	e := testkit.New(t)
	e.WriteFile(filepath.Join(e.Game, "Data", "Core", "Defs", "Races.xml"),
		"<Defs><ThingDef><defName>Human</defName></ThingDef><FactionDef><defName>PlayerColony</defName></FactionDef></Defs>\n")
	copyFixtureDLL(t, e, "Assembly-CSharp.dll", filepath.Join(e.Game, "RimWorldWin64_Data", "Managed", store.GameMainAssembly))
	dll, err := os.ReadFile(filepath.Join(testkit.DotnetBin(), "ModA.dll"))
	if err != nil {
		t.Fatal(err)
	}
	thing := func(name string) string {
		return "<Defs><ThingDef><defName>" + name + "</defName><category>Building</category></ThingDef></Defs>\n"
	}
	const folders = `<loadFolders><v1.6><li>/</li><li IfModActive="tester.alpha">Alpha</li><li IfModActive="tester.beta">Beta</li><li IfModActive="tester.gamma">Gamma</li></v1.6></loadFolders>`
	mod := func(name, dllAt string) testkit.Mod {
		files := map[string]string{"LoadFolders.xml": folders, "Defs/Own.xml": thing(name + "Own"),
			"Alpha/Defs/More.xml": thing(name + "Alpha1"), "Alpha/Defs/Last.xml": thing(name + "Alpha2"),
			"Beta/Defs/B.xml": thing(name + "Beta"), "Gamma/Defs/C.xml": thing(name + "Gamma")}
		if dllAt != "" {
			files[dllAt] = string(dll)
		}
		return testkit.Mod{PackageID: "tester." + strings.ToLower(name), Name: name, Files: files}
	}
	e.AddWorkshop("3000000001", testkit.Sample("tester.alpha", "Alpha"))
	e.AddWorkshop("3000000002", testkit.Sample("tester.beta", "Beta"))
	e.AddWorkshop("3000000003", testkit.Sample("tester.gamma", "Gamma"))
	e.AddWorkshop("3000000004", mod("Frame", frameDLL))
	e.AddWorkshop("3000000005", mod("Both", bothDLL))
	e.AddWorkshop("3000000006", mod("Quiet", ""))
	list := func(pkgs ...string) {
		e.WriteModsConfig("1.6.4633 rev1261", append([]string{"ludeon.rimworld"}, pkgs...)...)
		e.MustRun("scan")
	}
	e.WriteModsConfig("1.6.4633 rev1261", "ludeon.rimworld", "tester.alpha", "tester.frame", "tester.both")
	e.AddEnv(false)
	e.MustRun("scan")
	e.MustRun("analyze")
	e.RecordLaunch(e.Now().Add(-time.Hour))
	body := `<maps><li><uniqueID>0</uniqueID><things>`
	for i, d := range []string{"FrameOwn", "FrameAlpha1", "BothOwn", "BothAlpha1", "QuietOwn", "QuietAlpha1"} {
		body += fmt.Sprintf(`<thing Class="ThingWithComps"><def>%s</def><id>%s%d</id></thing>`, d, d, i)
	}
	body += `</things></li></maps><components><li Class="ModA.CompBroken" /></components>`
	e.WriteSave("Lists.rws", testkit.SaveSpec{Faction: "Colony", Body: body,
		Mods:  []string{"ludeon.rimworld", "tester.alpha", "tester.frame", "tester.both", "tester.quiet"},
		Names: []string{"Core", "Alpha", "Frame", "Both", "Quiet"}})
	if err := e.App.RunSavesIndex("", nil, nil); err != nil {
		t.Fatal(err)
	}
	// says is everything the save's page says: the verdict, the rows with what each Mod owns,
	// and the group of each Mod with what it has in the save.
	says := func() string {
		t.Helper()
		c := checkNamed(t, e, "Lists")
		out := []string{c.Verdict()}
		for _, is := range c.Issues {
			l := is.Level + " " + is.Kind + " " + is.Text
			for _, m := range is.Mods {
				l += " " + m.PackageID
			}
			if o := is.Owns; o != nil {
				l += fmt.Sprintf(" %v %v inferred=%v unchecked=%v,%v", o.Classes, o.Defs, o.Inferred, o.DefsUnchecked, o.ClassesUnchecked)
			}
			out = append(out, l)
		}
		s, _, err := e.App.FindSave("Lists")
		if err != nil {
			t.Fatal(err)
		}
		sc, err := e.App.SaveContent(s)
		if err != nil {
			t.Fatal(err)
		}
		var needs []string
		for _, n := range sc.Needs {
			needs = append(needs, fmt.Sprintf("need %s %s %s %v", n.PackageID, n.Verdict, n.Why, n.Classes))
		}
		sort.Strings(needs)
		out = append(out, needs...)
		if sc.Unknown != nil {
			out = append(out, fmt.Sprintf("unknown %v", sc.Unknown.Names))
		}
		return strings.Join(out, "\n")
	}
	own := says()
	if !strings.Contains(own, "ModA.CompBroken") || strings.Contains(own, "unknown") {
		t.Fatalf("the save under its own list:\n%s", own)
	}
	// another list, first with the facts of the save's list, then with its own, then with
	// a third list's
	list("tester.beta", "tester.both")
	want := says()
	if strings.Contains(want, "class-missing") {
		t.Fatalf("a class of an installed Mod is called missing:\n%s", want)
	}
	e.MustRun("analyze")
	if got := says(); got != want {
		t.Errorf("after another list was checked:\n%s\nwant\n%s", got, want)
	}
	list("tester.gamma", "tester.both")
	e.MustRun("analyze")
	list("tester.beta", "tester.both")
	if got := says(); got != want {
		t.Errorf("after a third list was checked:\n%s\nwant\n%s", got, want)
	}
	// back in the save's list, before it is checked again
	list("tester.alpha", "tester.frame", "tester.both")
	if got := says(); got != own {
		t.Errorf("back in the save's list:\n%s\nwant\n%s", got, own)
	}
}
