package store_test

import (
	"fmt"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/testkit"
)

// 05 §4.4: the batch lookup of patch targets names the same instances, in the same order,
// as DefsNamed asked once per target, across query chunks and for abstract defs.
func TestTargetDefinersMatchDefsNamed(t *testing.T) {
	e := testkit.New(t)
	var many strings.Builder
	var targets []string
	for i := range 1100 { // more than two chunks
		fmt.Fprintf(&many, "<ThingDef><defName>Gun%d</defName></ThingDef>", i)
		targets = append(targets, fmt.Sprintf("ThingDef/Gun%d", i))
	}
	e.AddWorkshop("9001", testkit.Mod{PackageID: "test.a", Name: "A", Files: map[string]string{"Defs/A.xml": "<Defs>" + many.String() +
		`<ThingDef Name="Base" Abstract="True"/><RecipeDef Name="Base" Abstract="True"/><RecipeDef><defName>Gun1</defName></RecipeDef><ThingDef Abstract="True"><defName>Ghost</defName></ThingDef></Defs>`}})
	e.AddWorkshop("9002", testkit.Mod{PackageID: "test.b", Name: "B", Files: map[string]string{
		"Defs/A.xml": `<Defs><ThingDef Name="Base"><defName>Gun7</defName></ThingDef><ThingDef><defName>gun8</defName></ThingDef></Defs>`,
		"Defs/B.xml": `<Defs><ThingDef><defName>Gun7</defName></ThingDef></Defs>`}})
	e.AddEnv(false)
	e.MustRun("scan")
	e.MustRun("analyze", "--game-version", "1.6")
	s := e.App.Store
	s.MM = "1.6"
	targets = append(targets, "ThingDef@Base", "RecipeDef@Base", "RecipeDef/Gun1", "RecipeDef/Gun2", "ThingDef/Ghost", "ThingDef/gun8",
		"ThingDef/Nobody", "ThingDef@", "ThingDef/", "Defs", "ThingDef/Gun7") // twice
	got, err := s.TargetDefiners(targets)
	if err != nil {
		t.Fatal(err)
	}
	want := map[string][]string{}
	for _, x := range targets {
		i := strings.IndexAny(x, "/@")
		if i < 0 {
			continue
		}
		defs, err := s.DefsNamed(x[i+1:], x[i] == '@')
		if err != nil {
			t.Fatal(err)
		}
		for _, d := range defs {
			if d.Type == x[:i] && !slices.Contains(want[x], d.Instance) {
				want[x] = append(want[x], d.Instance)
			}
		}
	}
	if len(want["ThingDef/Gun7"]) != 2 || len(want["ThingDef@Base"]) != 2 || len(want["ThingDef/Ghost"]) != 1 {
		t.Fatalf("the fixture lost its cases: %v %v %v", want["ThingDef/Gun7"], want["ThingDef@Base"], want["ThingDef/Ghost"])
	}
	if !reflect.DeepEqual(got, want) {
		for k := range want {
			if !reflect.DeepEqual(got[k], want[k]) {
				t.Errorf("%s: %v, want %v", k, got[k], want[k])
			}
		}
		t.Fatalf("%d targets defined, want %d", len(got), len(want))
	}
}
