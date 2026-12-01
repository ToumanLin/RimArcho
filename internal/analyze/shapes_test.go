package analyze

import (
	"encoding/json"
	"fmt"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/scan"
)

// shapesList is a synthetic list with the patch shapes players' slow-check reports named
// (18 §2 "Patch simulation of large lists"): a union of two root paths continued by steps,
// `//li[@Class=…]`, predicates without a defName joined by `|`, a comparison against an
// absolute path inside a predicate, `*` with `self::` tests and a defName, a Conditional whose operations add Defs and then look
// Defs up by name (every such pair used to index the document again), the same file
// shipped twice, and positions after a defName.
func shapesList(t *testing.T, n int) []*Mod {
	root := t.TempDir()
	var b strings.Builder
	for i := 0; i < n; i++ {
		fmt.Fprintf(&b, `<ThingDef ParentName="Base%d"><defName>T%d</defName><label>thing %d</label><comps><li Class="CompA"/><li Class="CompProperties_AffectedByFacilities"><linkableFacilities><li>ToolCabinet</li>`, i%7, i, i)
		if i%5 == 0 {
			b.WriteString(`<li>MultiAnalyzer</li>`)
		}
		b.WriteString(`</linkableFacilities></li></comps>`)
		if i%3 == 0 {
			fmt.Fprintf(&b, `<recipeMaker><workSpeedStat>GeneralLaborSpeed</workSpeedStat><effectWorking>%s</effectWorking></recipeMaker>`, []string{"Smith", "Cook", "Tailor"}[i%9/3])
		}
		b.WriteString("</ThingDef>\n")
		if i%25 == 0 {
			fmt.Fprintf(&b, `<AlienRace.ThingDef_AlienRace><defName>A%d</defName><label>race %d</label></AlienRace.ThingDef_AlienRace>`+"\n", i, i)
		}
		if i%4 == 0 {
			fmt.Fprintf(&b, `<RecipeDef><defName>R%d</defName><workSpeedStat>GeneralLaborSpeed</workSpeedStat><effectWorking>Smelt</effectWorking><ingredients><li><count>1</count></li><li><count>2</count></li></ingredients></RecipeDef>`+"\n", i)
		}
		if i%10 == 0 {
			fmt.Fprintf(&b, `<ThinkTreeDef><defName>Tree%d</defName><thinkRoot Class="ThinkNode_Priority"><subNodes><li Class="JobGiver_Orders"/><li Class="ThinkNode_Tagger"><subNodes><li Class="JobGiver_Work"/></subNodes></li></subNodes></thinkRoot></ThinkTreeDef>`+"\n", i)
			fmt.Fprintf(&b, `<FactionDef><defName>F%d</defName><techLevel>%s</techLevel></FactionDef><TraderKindDef><defName>F%d</defName>%s</TraderKindDef>`+"\n",
				i, []string{"Industrial", "Medieval", "Spacer"}[i/10%3], i, []string{"", "<orbital>true</orbital>", "<tradeCurrency>Favor</tradeCurrency>"}[i/10%3])
		}
	}
	core := &Mod{Instance: "core", Lineage: "Lcore", Dir: filepath.Join(root, "core"), Pkg: "ludeon.rimworld", Name: "Core", Pos: 1, SnapHash: []byte("core")}
	write(t, filepath.Join(core.Dir, "Defs", "Things.xml"), defs(b.String()))

	var cond strings.Builder // one Conditional: new Defs and lookups by name in turn
	cond.WriteString(`<Operation Class="PatchOperationConditional"><xpath>Defs/ThingDef[defName="NotThere"]</xpath><nomatch Class="PatchOperationSequence"><operations>`)
	for i := 0; i < 200; i++ {
		fmt.Fprintf(&cond, `<li Class="PatchOperationAdd"><xpath>Defs</xpath><value><ThingDef><defName>New%d</defName></ThingDef></value></li>`, i)
		fmt.Fprintf(&cond, `<li Class="PatchOperationAdd"><xpath>Defs/ThingDef[defName="New%d"]</xpath><value><label>new</label></value></li>`, i)
		fmt.Fprintf(&cond, `<li Class="PatchOperationReplace"><xpath>Defs/ThingDef[defName="T%d"]/label</xpath><value><label>patched</label></value></li>`, i*3%n)
	}
	cond.WriteString(`</operations></nomatch></Operation>`)
	var self strings.Builder // one Sequence that looks each Def up by either type and its name
	self.WriteString(`<Operation Class="PatchOperationSequence"><operations>`)
	for i := 0; i < 100; i++ {
		x := fmt.Sprintf(`Defs/*[(self::ThingDef or self::AlienRace.ThingDef_AlienRace) and defName="%s%d"]`, []string{"T", "A"}[i%2], i/2*25%n)
		fmt.Fprintf(&self, `<li Class="PatchOperationConditional"><xpath>%s/raceTag</xpath><nomatch Class="PatchOperationAdd"><xpath>%s</xpath><value><raceTag>x</raceTag></value></nomatch></li>`, x, x)
	}
	self.WriteString(`</operations></Operation>`)
	ops := []string{
		`<Operation Class="PatchOperationAdd"><xpath>(/Defs/thingDef | /Defs/ThingDef)/comps/li[@Class="CompProperties_AffectedByFacilities"]/linkableFacilities[./li[text()="MultiAnalyzer"]]</xpath><value><li>X</li></value></Operation>`,
		`<Operation Class="PatchOperationReplace"><xpath>(/Defs/thingDef | /Defs/ThingDef)/comps/li[@Class="CompProperties_AffectedByFacilities"]/linkableFacilities/li[text()="ToolCabinet"]</xpath><value><li>ToolCabinet2</li></value></Operation>`,
		`<Operation Class="PatchOperationInsert"><xpath>.//li[@Class="JobGiver_Orders"]</xpath><value><li Class="JobGiver_Mine"/></value></Operation>`,
		`<Operation Class="PatchOperationAdd"><xpath>//li[@Class="ThinkNode_Tagger"]/subNodes</xpath><value><li Class="JobGiver_Extra"/></value></Operation>`,
		`<Operation Class="PatchOperationReplace"><xpath>Defs/ThingDef/recipeMaker[workSpeedStat="GeneralLaborSpeed" and (effectWorking="Smith" or effectWorking="Smelt" or effectWorking="Cook")]/workSpeedStat |Defs/RecipeDef [workSpeedStat="GeneralLaborSpeed" and (effectWorking="Smith" or effectWorking="Smelt" or effectWorking="Cook")]/workSpeedStat</xpath><value><workSpeedStat>SmithingSpeed</workSpeedStat></value></Operation>`,
		`<Operation Class="PatchOperationAdd"><xpath>/Defs/TraderKindDef[defName and not(tradeCurrency='Favor') and (orbital='true' or defName = /Defs/FactionDef[techLevel='Industrial' or techLevel='Spacer']/defName)]</xpath><value><stockGenerators/></value></Operation>`,
		`<Operation Class="PatchOperationAdd"><xpath>/Defs/ThingDef[starts-with(defName, "T1") and @ParentName="Base3"]/comps</xpath><value><li Class="CompB"/></value></Operation>`,
		`<Operation Class="PatchOperationRemove"><xpath>Defs/RecipeDef[defName="R8"]/ingredients/li[last()]</xpath></Operation>`,
		`<Operation Class="PatchOperationAdd"><xpath>Defs/RecipeDef[defName="R12"]/ingredients/li[1]</xpath><value><filter/></value></Operation>`,
		`<Operation Class="PatchOperationAdd"><xpath>Defs/ThingDef[defName="T4" or defName="T9" or @Name="None"]</xpath><value><tag/></value></Operation>`,
		`<Operation Class="PatchOperationAdd"><xpath>Defs/ThingDef[defName="Nowhere"]/comps</xpath><value><li/></value></Operation>`,
		self.String(),
		`<Operation Class="PatchOperationReplace"><xpath>Defs/ThingDef[defName="T30"]/*[self::label or self::costList]</xpath><value><label>by self</label></value></Operation>`,
		cond.String(),
	}
	m := &Mod{Instance: "shapes", Lineage: "Lshapes", Dir: filepath.Join(root, "shapes"), Pkg: "test.shapes", Name: "Shapes", Pos: 2, SnapHash: []byte("shapes"), Decl: scan.Decl{}}
	write(t, filepath.Join(m.Dir, "Patches", "P.xml"), patch(ops...))
	// the same file again in a subfolder, as one reported Mod ships it
	write(t, filepath.Join(m.Dir, "Patches", "Patches", "P.xml"), patch(ops...))
	return []*Mod{core, m}
}

// TestReportedShapesMatchEngine: on the reported shapes the simulation gives the same patch
// facts and findings whether the document's own evaluator and the index answer or the
// XPath engine does (05 §5.2), for a small fraction of the work, with the Def index built
// once and no operation given up as too slow.
func TestReportedShapesMatchEngine(t *testing.T) {
	const n = 1500
	run := func(engine bool) (*Output, string) {
		testEngineOnly = engine
		defer func() { testEngineOnly = false }()
		out, err := Run(Input{MM: "1.6", Mods: shapesList(t, n)})
		if err != nil {
			t.Fatal(err)
		}
		b, _ := json.Marshal(struct {
			P []*PatchFact
			F []*Finding
		}{out.Patches, out.Findings})
		return out, string(b)
	}
	own, got := run(false)
	engine, want := run(true)
	if got != want {
		for i := range own.Patches {
			a, _ := json.Marshal(own.Patches[i])
			b, _ := json.Marshal(engine.Patches[i])
			if string(a) != string(b) {
				t.Errorf("operation %d:\n own    %s\n engine %s", i, a, b)
			}
		}
		t.Fatalf("results differ (findings: %d own, %d engine)", len(own.Findings), len(engine.Findings))
	}
	st := own.Stats
	if st.SlowOps != 0 || engine.Stats.SlowOps != 0 {
		t.Errorf("not simulated: %d own, %d engine", st.SlowOps, engine.Stats.SlowOps)
	}
	// two positions after a defName in each copy of the file: Defs from the index, the
	// position by the engine inside the one Def
	if st.EngineEvals != 0 || st.IndexRebuilds != 1 {
		t.Errorf("%d evaluations by the engine on the whole document, index built %d times; want 0 and 1", st.EngineEvals, st.IndexRebuilds)
	}
	// each copy's lookup of a Def that is not there, and what the second copy no longer
	// finds after the first changed it
	if st.Failed < 2 || st.Failed != engine.Stats.Failed {
		t.Errorf("%d failed operations, %d through the engine; want the same, two or more", st.Failed, engine.Stats.Failed)
	}
	if st.EvalSteps*20 > engine.Stats.EvalSteps {
		t.Errorf("own evaluator %d steps, engine %d: want under a twentieth", st.EvalSteps, engine.Stats.EvalSteps)
	}
	// the work grows with the document, not with its square: per node of the document,
	// the reported shapes cost a few visits each
	if perNode := float64(st.EvalSteps) / float64(st.Nodes); perNode > 40 {
		t.Errorf("%.1f steps per node of the document (%d steps, %d nodes)", perNode, st.EvalSteps, st.Nodes)
	}
	t.Logf("own evaluator %d steps (%d evaluations, %d reused), engine %d steps; %d nodes", st.EvalSteps, st.Evaluations, st.ReusedEvals, engine.Stats.EvalSteps, st.Nodes)
}

// TestFastEvaluationOverBudget: an expression of the subset that visits more nodes than the
// budget is not simulated, like one the engine gives up (patch.too-slow, 05 §5.2).
func TestFastEvaluationOverBudget(t *testing.T) {
	mods := shapesList(t, 200)
	write(t, filepath.Join(mods[1].Dir, "Patches", "P.xml"), patch(
		`<Operation Class="PatchOperationAdd"><xpath>//li[@Class="JobGiver_Orders"]</xpath><value><li/></value></Operation>`,
		`<Operation Class="PatchOperationAdd"><xpath>Defs/ThingDef[defName="T5"]</xpath><value><b/></value></Operation>`))
	write(t, filepath.Join(mods[1].Dir, "Patches", "Patches", "P.xml"), patch())
	testMaxSteps = 500
	defer func() { testMaxSteps = 0 }()
	out, err := Run(Input{MM: "1.6", Mods: mods})
	if err != nil {
		t.Fatal(err)
	}
	if p := patchBySeq(out, "shapes", 1); p == nil || p.Result != ResultUnknown || !strings.Contains(p.Detail, "step budget") {
		t.Errorf("the walk of the whole document: %+v", p)
	}
	if p := patchBySeq(out, "shapes", 2); p == nil || p.Result != ResultOK {
		t.Errorf("the lookup by name: %+v", p)
	}
	if out.Stats.SlowOps != 1 || len(findingsOf(out, "patch.too-slow")) != 1 {
		t.Errorf("%d slow operations, %d findings", out.Stats.SlowOps, len(findingsOf(out, "patch.too-slow")))
	}
}
