package store_test

import (
	"fmt"
	"testing"
	"time"

	"github.com/ToumanLin/RimArcho/internal/analyze"
	"github.com/ToumanLin/RimArcho/internal/harmony"
)

// A save stages only the Instances whose version view changes (05 §3 "Publication", #34):
// the next check of the same library publishes nothing for the others, and their views,
// DLL views included, stay as they were.
func TestUnchangedViewsNotStaged(t *testing.T) {
	s, reader, game := analysisWriteFixture(t)
	for _, id := range []string{"on", "off", "flip"} {
		if _, err := s.DB.Exec(`INSERT INTO instance(id,game_id,lineage_id,source_id,rel_path,status,first_seen,last_seen)
			VALUES(?,'','l','synthetic',?,'live',1,1)`, id, id); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := s.DB.Exec(`CREATE TABLE staged(instance_id TEXT);
		CREATE TRIGGER count_staged AFTER INSERT ON analysis_stage_content BEGIN INSERT INTO staged VALUES(new.instance_id); END;`); err != nil {
		t.Fatal(err)
	}
	run := 0
	save := func(flipKey string, offDLL bool, onErrors []string) []string {
		t.Helper()
		if _, err := s.DB.Exec(`DELETE FROM staged`); err != nil {
			t.Fatal(err)
		}
		asm := &analyze.AssemblyFacts{Instance: "on", File: "Assemblies/On.dll", Assembly: &harmony.Assembly{Types: []string{"On.T"}}}
		out := &analyze.Output{
			Content: map[string]*analyze.ContentState{
				"on":   {Key: "0on|f1|a1|c1", AssemblyKey: "0on|dll1", Folders: []string{"", "1.6"}, DefFiles: 1, ParseErrors: onErrors},
				"off":  {Key: "0off|f1|a1|c1"},
				"flip": {Key: flipKey},
			},
			NewDefs: map[string][]analyze.DefFact{
				"on":   {{Type: "ThingDef", DefName: "On", File: "Defs/On.xml"}},
				"off":  {{Type: "ThingDef", DefName: "Off", File: "Defs/Off.xml"}},
				"flip": {{Type: "ThingDef", DefName: "Flip" + flipKey, File: "Defs/Flip.xml"}},
			},
			Assemblies: []*analyze.AssemblyFacts{asm},
		}
		if offDLL {
			// "off" enabled once: its DLL view stays while its content does not change
			out.Content["off"].AssemblyKey = "0off|dll1"
			out.Assemblies = append(out.Assemblies, &analyze.AssemblyFacts{Instance: "off", File: "Assemblies/Off.dll", Assembly: &harmony.Assembly{Types: []string{"Off.T"}}})
		}
		run++
		now := time.Now()
		if _, err := s.SaveAnalysis(game, "plan", fmt.Sprint(run), "1.6", []string{"plan"}, out, now, now); err != nil {
			t.Fatal(err)
		}
		rows, err := s.DB.Query(`SELECT instance_id FROM staged ORDER BY instance_id`)
		if err != nil {
			t.Fatal(err)
		}
		defer rows.Close()
		var got []string
		for rows.Next() {
			var id string
			rows.Scan(&id)
			got = append(got, id)
		}
		return got
	}
	views := func() string {
		t.Helper()
		rows, err := reader.DB.Query(`SELECT c.instance_id,c.content_key,c.folders,c.parse_errors,d.content_key,coalesce(l.content_key,'')
			FROM content_state c JOIN fact_set d ON d.id=c.def_set_id LEFT JOIN fact_set l ON l.id=c.dll_set_id WHERE c.game_mm='1.6' ORDER BY 1`)
		if err != nil {
			t.Fatal(err)
		}
		defer rows.Close()
		var out string
		for rows.Next() {
			var a, b, c, d, e, f string
			rows.Scan(&a, &b, &c, &d, &e, &f)
			out += fmt.Sprintf("%s %s %q %q %s %s\n", a, b, c, d, e, f)
		}
		return out
	}
	const a, b = "0flip|f01|a1|c1", "0flip|f02|a1|c1"
	if got := save(a, true, nil); fmt.Sprint(got) != "[flip off on]" {
		t.Fatalf("first save staged %v", got)
	}
	first := views()
	if got := save(a, false, nil); len(got) != 0 {
		t.Fatalf("the same content again staged %v, want nothing", got)
	}
	if v := views(); v != first {
		t.Fatalf("views changed by a save that staged nothing:\n%s\nwant\n%s", v, first)
	}
	if got := save(b, false, nil); fmt.Sprint(got) != "[flip]" {
		t.Fatalf("a flipped condition staged %v, want [flip]", got)
	}
	if got := save(b, false, []string{"Defs/On.xml: bad"}); fmt.Sprint(got) != "[on]" {
		t.Fatalf("a new parse error staged %v, want [on]", got)
	}
	want := "flip " + b + ` "" "" ` + b + " \n" +
		"off 0off|f1|a1|c1 \"\" \"\" 0off|f1|a1|c1 0off|dll1\n" +
		"on 0on|f1|a1|c1 \"\\n1.6\" \"Defs/On.xml: bad\" 0on|f1|a1|c1 0on|dll1\n"
	if v := views(); v != want {
		t.Fatalf("views:\n%s\nwant\n%s", v, want)
	}
}
