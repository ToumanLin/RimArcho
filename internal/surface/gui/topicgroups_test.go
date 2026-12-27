package gui

import (
	"fmt"
	"strings"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/testkit"
)

// 07 §2.7: agreeing to Group by topic carries out the preview shown, also when the window
// holds older suggested tags than the preview's session (a check wrote new Def facts since):
// it was refused as "The list changed since the preview" until RimArcho was restarted. A list
// that did change, or a preview that is not the one shown, is still refused.
func TestRule07TopicGroupsAppliesTheShownPreview(t *testing.T) {
	e := testkit.New(t)
	ids := []string{"ludeon.rimworld"}
	for i := range 4 {
		id := fmt.Sprintf("tester.hair%d", i)
		e.AddWorkshop(fmt.Sprint(4001+i), testkit.Mod{PackageID: id, Name: id, Files: map[string]string{
			"Defs/Hair.xml": fmt.Sprintf(`<Defs><HairDef><defName>A%d</defName></HairDef><HairDef><defName>B%d</defName></HairDef><HairDef><defName>C%d</defName></HairDef></Defs>`, i, i, i)}})
		ids = append(ids, id)
	}
	e.WriteModsConfig("1.6.4633 rev1261", ids...)
	e.AddEnv(false)
	e.MustRun("scan")
	api := newAPI(e.App)
	st, err := e.App.Loadout()
	if err != nil {
		t.Fatal(err)
	}
	if n := len(st.Ix.AutoTagsAll()); n != 0 { // the window works its tags out before any check
		t.Fatalf("%d Mods with tags before a check", n)
	}
	r, err := e.App.ReadSession()
	if err != nil {
		t.Fatal(err)
	}
	_, err = r.Analyze(nil) // in a session of its own, as the window's checks are
	r.Close()
	if err != nil {
		t.Fatal(err)
	}
	if p, err := e.App.TopicGroups(strings.ToLower); err != nil || p.Adds() != 0 {
		t.Fatalf("the window's own tags are not the older ones: %v", err)
	}

	v, err := api.TopicGroups()
	if err != nil || v.Adds != 4 {
		t.Fatalf("%+v %v", v, err)
	}
	if _, err := api.ApplyTopicGroups("another"); err == nil {
		t.Fatal("applied a preview that was not shown")
	}
	if _, err := api.ApplyTopicGroups(v.Key); err != nil {
		t.Fatal(err)
	}
	if st, err = e.App.Loadout(); err != nil || len(st.Groups) != 1 || len(st.Groups[0].Mods) != 4 {
		t.Fatalf("%+v %v", st.Groups, err)
	}

	e.MustRun("undo")
	if v, err = api.TopicGroups(); err != nil {
		t.Fatal(err)
	}
	e.MustRun("disable", "tester.hair0")
	if _, err := api.ApplyTopicGroups(v.Key); err == nil || !strings.Contains(err.Error(), "changed since the preview") {
		t.Fatalf("applied to another list: %v", err)
	}
}
