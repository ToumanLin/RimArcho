package view_test

import (
	"encoding/json"
	"fmt"
	"reflect"
	"strings"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/testkit"
	"github.com/ToumanLin/RimArcho/internal/view"
)

// harmonyNeeds is a list of n Mods that need Harmony, with Harmony installed but not
// enabled, and one more Mod named like a continuation of it (a stand-in candidate).
func harmonyNeeds(t *testing.T, n int) *view.Needs {
	t.Helper()
	view.SetLang("en")
	e := testkit.New(t)
	e.AddWorkshop("2009463077", testkit.Mod{PackageID: "brrainz.harmony", Name: "Harmony"})
	e.AddWorkshop("2009463078", testkit.Mod{PackageID: "fan.harmonycontinued", Name: "Harmony (Continued)"})
	active := []string{"ludeon.rimworld", "fan.harmonycontinued"}
	for i := range n {
		m := testkit.Sample(fmt.Sprintf("tester.m%03d", i), fmt.Sprintf("Needs Harmony %03d", i))
		m.Deps = []string{"brrainz.harmony"}
		e.AddWorkshop(fmt.Sprint(3000000000+i), m)
		active = append(active, m.PackageID)
	}
	e.WriteModsConfig("1.6.4633 rev1261", active...)
	e.AddEnv(false)
	e.MustRun("scan")
	b, err := view.BuildBoard(e.App)
	if err != nil {
		t.Fatal(err)
	}
	ps, err := e.App.Problems(false, nil)
	if err != nil {
		t.Fatal(err)
	}
	return view.BuildNeeds(e.App, b.St, ps)
}

// 18 §2 "Common operations": the row icons' reasons (16 §4.2) go to the window as each
// distinct reason once ("list") and each row's reasons as indexes into it ("at"). The rows
// of one item about many Mods share its reason: one Mod that 600 others need was 45 MB of a
// toggle's reply and 91 MB of the workspace read when each row carried its own copy. Read
// back, every row has the same reasons as the plain map.
func TestRule18ReasonsSentOnce(t *testing.T) {
	t.Parallel()
	n := harmonyNeeds(t, 40)
	var requirers []string
	for id, rs := range n.Reasons {
		for _, r := range rs {
			if r.Text == "missing dependency: Harmony" {
				requirers = append(requirers, id)
			}
		}
	}
	if len(requirers) != 40 {
		t.Fatalf("each Mod that needs Harmony has its reason: %d rows, %+v", len(requirers), n.Reasons)
	}
	b, err := json.Marshal(n.Reasons)
	if err != nil {
		t.Fatal(err)
	}
	if c := strings.Count(string(b), "missing dependency: Harmony"); c != 1 {
		t.Fatalf("the shared reason is sent %d times, want once", c)
	}
	var wire struct {
		List []json.RawMessage `json:"list"`
		Rows map[string][]int  `json:"at"`
	}
	if err := json.Unmarshal(b, &wire); err != nil {
		t.Fatal(err)
	}
	got := map[string][]json.RawMessage{}
	for k, is := range wire.Rows {
		for _, i := range is {
			got[k] = append(got[k], wire.List[i])
		}
	}
	plain := map[string][]view.Reason(n.Reasons)
	pb, _ := json.Marshal(plain)
	var want map[string][]json.RawMessage
	if err := json.Unmarshal(pb, &want); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(normal(got), normal(want)) {
		t.Fatalf("read back, the rows' reasons differ from the plain map")
	}
	// linear: twice the Mods that need Harmony is about twice the reasons, not four times
	b2, _ := json.Marshal(harmonyNeeds(t, 80).Reasons)
	if len(b2) > len(b)*5/2 {
		t.Fatalf("reasons of 40 rows %d bytes, of 80 rows %d bytes", len(b), len(b2))
	}
}

func normal(m map[string][]json.RawMessage) map[string][]string {
	out := map[string][]string{}
	for k, rs := range m {
		for _, r := range rs {
			var v any
			json.Unmarshal(r, &v)
			b, _ := json.Marshal(v)
			out[k] = append(out[k], string(b))
		}
	}
	return out
}

// 16 §5 (dep.missing R) with 18 §2 "Common operations": the stand-in action is worked out
// once per missing package in a build, and every item that needs the package offers the same
// candidates, each with options of its own.
func TestStandInOncePerPackage(t *testing.T) {
	t.Parallel()
	n := harmonyNeeds(t, 3)
	var acts []view.Action
	for _, it := range n.Items {
		if it.Target != "brrainz.harmony" {
			continue
		}
		for _, a := range it.Actions {
			if a.Kind == view.ActStandIn {
				acts = append(acts, a)
			}
		}
	}
	if len(acts) == 0 {
		t.Fatalf("no stand-in action: %+v", n.Items)
	}
	for _, a := range acts {
		if len(a.Options) != 1 || !strings.HasPrefix(a.Options[0].Label, "Harmony (Continued) replaces it") {
			t.Fatalf("stand-in options %+v", a.Options)
		}
	}
}
