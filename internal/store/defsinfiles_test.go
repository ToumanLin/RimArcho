package store_test

import (
	"fmt"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/testkit"
)

// DefsInFiles answers many file names in one pass as DefsInFile answers each alone: every
// enabled copy of a file, in any folder and letter case, abstract defs left out, each def once
// (06 §3, 18 §1).
func TestDefsInFiles(t *testing.T) {
	t.Parallel()
	e := testkit.New(t)
	def := func(names ...string) string {
		s := "<Defs>\n  <ThingDef Name=\"Base\" Abstract=\"True\"/>\n"
		for _, n := range names {
			s += "  <ThingDef><defName>" + n + "</defName></ThingDef>\n"
		}
		return s + "</Defs>\n"
	}
	mods := filepath.Join(e.Game, "Mods")
	for name, files := range map[string]map[string]string{
		"One": {"Defs/A.xml": def("One_A"), "Defs/Sub/B&C.xml": def("One_B", "One_B2"), "Defs/Other.xml": def("One_Other")},
		"Two": {"Defs/Deep/a.xml": def("Two_A"), "Defs/A.xml": def("Two_A2"), "Defs/NotA.xml": def("Two_NotA")},
		"Off": {"Defs/A.xml": def("Off_A")},
	} {
		e.WriteMod(filepath.Join(mods, name), testkit.Mod{PackageID: "tester." + name, Name: name, Author: "Tester", Files: files})
	}
	e.WriteModsConfig("1.6.4633 rev1261", "ludeon.rimworld", "tester.one", "tester.two", "tester.off")
	e.AddEnv(false)
	e.MustRun("scan")
	if _, err := e.App.EnsureAnalysis(nil); err != nil {
		t.Fatal(err)
	}
	st, err := e.App.Loadout()
	if err != nil {
		t.Fatal(err)
	}
	only := map[string]bool{}
	for _, x := range st.List {
		if m := st.Ix.ByID[x.Instance]; m != nil && !strings.EqualFold(m.PackageID, "tester.off") {
			only[x.Instance] = true
		}
	}
	s := e.App.Store
	asked := []string{"A.xml", "B&C.xml", "a.XML", "A.xml", "Missing.xml"}
	got, err := s.DefsInFiles(asked, only)
	if err != nil {
		t.Fatal(err)
	}
	count := func(name string) map[string]int {
		n := map[string]int{}
		for _, d := range got[name] {
			n[d.DefName]++
		}
		return n
	}
	for name, want := range map[string]map[string]int{
		"A.xml":       {"One_A": 1, "Two_A": 1, "Two_A2": 1},
		"a.XML":       {"One_A": 1, "Two_A": 1, "Two_A2": 1},
		"B&C.xml":     {"One_B": 1, "One_B2": 1},
		"Missing.xml": {},
	} {
		if c := count(name); fmt.Sprint(c) != fmt.Sprint(want) {
			t.Errorf("%s: %v, want %v", name, c, want)
		}
		one, err := s.DefsInFile(name, only)
		if err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(one, got[name]) {
			t.Errorf("%s: alone %v, together %v", name, one, got[name])
		}
	}
}
