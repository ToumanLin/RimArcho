package xdoc

import (
	"fmt"
	"math/rand"
	"os"
	"strconv"
	"strings"
	"testing"

	"github.com/antchfx/xpath"
)

const fastDefs = `<Defs>
<ThingDef Name="BaseA" Abstract="True"><statBases><Mass>1</Mass><MarketValue>10</MarketValue></statBases><comps><li Class="CompA"><x>1</x></li></comps></ThingDef>
<ThingDef ParentName="BaseA"><defName>A</defName><label>a</label><comps><li Class="C1"/><li Class="C2"><linkableFacilities><li>ToolCabinet</li><li>MultiAnalyzer</li></linkableFacilities></li></comps><recipeMaker><workSpeedStat>GeneralLaborSpeed</workSpeedStat><effectWorking>Smith</effectWorking></recipeMaker></ThingDef>
<RecipeDef><defName>A</defName><label>recipe a</label><workSpeedStat>GeneralLaborSpeed</workSpeedStat><effectWorking>Cook</effectWorking><ingredients><li><filter><thingDefs><li>Steel</li></thingDefs></filter><count>3</count></li></ingredients></RecipeDef>
<ThingDef><defName>B</defName><label>b</label><comps><li Class="C2"><linkableFacilities><li>VitalsMonitor</li></linkableFacilities></li></comps><statBases><Mass>2.5</Mass></statBases><costList><Steel>40</Steel></costList></ThingDef>
<thingDef><defName>lower</defName><comps><li Class="C2"><linkableFacilities><li>ToolCabinet</li></linkableFacilities></li></comps></thingDef>
<ThingDef Name="Named"><defName>C</defName><label>c</label><thingClass>Building</thingClass><statBases/></ThingDef>
<ThingDef><defName>D</defName><defName>B</defName><label>two names</label></ThingDef>
<ThingDef><defName>O r</defName><label>or in a name</label><tradeTags><li>HY_x</li></tradeTags></ThingDef>
<AlienRace.ThingDef_AlienRace><defName>Race</defName><label>race</label></AlienRace.ThingDef_AlienRace>
<AlienRace.ThingDef_AlienRace><defName>B</defName><label>race b</label></AlienRace.ThingDef_AlienRace>
<ThinkTreeDef><defName>T</defName><thinkRoot Class="ThinkNode_Priority"><subNodes><li Class="JobGiver_Orders"/><li Class="ThinkNode_Tagger"><subNodes><li Class="JobGiver_Orders"><x/></li><li Class="Other"/></subNodes></li></subNodes></thinkRoot></ThinkTreeDef>
<TerrainDef><defName>Floor</defName><costList><Steel>5</Steel></costList><statBases><WorkToBuild>100</WorkToBuild></statBases></TerrainDef>
<TerrainDef><defName>HYFloor</defName><costList><Steel>7</Steel></costList></TerrainDef>
<FactionDef><defName>Ind</defName><techLevel>Industrial</techLevel></FactionDef>
<FactionDef Name="FBase"><techLevel>Spacer</techLevel></FactionDef>
<FactionDef ParentName="FBase"><defName>Sp</defName></FactionDef>
<TraderKindDef><defName>Ind</defName><orbital>true</orbital></TraderKindDef>
<TraderKindDef><defName>Other</defName><tradeCurrency>Favor</tradeCurrency></TraderKindDef>
<TraderKindDef><defName>Sp</defName></TraderKindDef>
<ResearchProjectDef><defName>R</defName><tab>Main</tab><researchViewX>1.50</researchViewX><baseCost> 300 </baseCost></ResearchProjectDef>
</Defs>`

// fastExprs are in the subset: shapes patches write, among them the ones slow-check
// reports named (05 §5.2, 18 §2).
var fastExprs = []string{
	`Defs`, `/Defs`, `*`, `Defs/ThingDef`, `/Defs/ThingDef/defName`, `Defs/*/defName`, `*/ThingDef[defName="B"]`,
	`Defs/ThingDef[defName="B"]`, `Defs/ThingDef[defName="C" or defName="A"]`, `/Defs/ThingDef[defName="B" or defName="D"]/label`,
	`Defs/*[defName="A" or defName='B']/label`, `Defs/ThingDef[@Name="Named" or defName="A"]`,
	`Defs/ThingDef[@Name="BaseA" or @Name="Named"]/statBases`,
	`Defs/ThingDef[defName="A" or defName="A" or defName="Missing"]/comps/li[@Class="C2"]`,
	`Defs/ThingDef[ defName = "B"  or  defName = "C" ]`, `Defs/ThingDef[defName="O r" or defName="B"]`,
	`Defs/ThingDef[defName="Missing" or defName="Gone"]`, `Defs/ThingDef[defName="A" or defName="B"][label="b"]`,
	`/*/ThingDef[defName="A" or defName="C"]/label`, `*/*[@Name="Named"]`, `Defs/ThingDef [defName="B"]/label`,
	"/Defs/ThingDef[\n  defName=\"A\"\n  ]/comps/li[\n    @Class=\"C2\"\n  ]", "Defs/ThingDef[defName=\"A\"\n or defName=\"B\"]",
	`Defs/ThingDef[defName="A" and defName="B"]`, `Defs/ThingDef[defName="A" or label="b"]`, `Defs/ThingDef[(defName="A" or defName="B")]`,
	`Defs/ThingDef[defName="A" or defName="B"]/../RecipeDef`, `Defs/ThingDef[defName="A" or defName="B"] | Defs/RecipeDef`,
	`Defs/ThingDef[defName="B"] | Defs/ThingDef[defName="A"]`, `Defs/ThingDef[defName="A"]/label | Defs/ThingDef[defName="A"]/label | Defs/RecipeDef/label`,
	`(/Defs/thingDef | /Defs/ThingDef)/comps/li[@Class="C2"]/linkableFacilities[./li[text()="ToolCabinet"]]`,
	`(/Defs/thingDef | /Defs/ThingDef)/comps/li[@Class="C2"]/linkableFacilities/li[text()="ToolCabinet"]`,
	`.//li[@Class="JobGiver_Orders"]`, `//li[@Class="JobGiver_Orders"]`, `//li[@Class="ThinkNode_Tagger"]/subNodes`, `Defs//li[@Class]`,
	`//li[@Class="JobGiver_Orders"][not(x)]`, `//subNodes//li`, `//li//li`, `//*[@Class]/..`, `//x/../..`,
	`Defs/ThingDef/recipeMaker[workSpeedStat="GeneralLaborSpeed" and (effectWorking="Smith" or effectWorking="Smelt" or effectWorking="Cook")]/workSpeedStat |Defs/RecipeDef [workSpeedStat="GeneralLaborSpeed" and (effectWorking="Smith" or effectWorking="Smelt" or effectWorking="Cook")]/workSpeedStat`,
	`/Defs/TraderKindDef[defName and not(tradeCurrency='Favor') and (orbital='true' or orbital='True' or defName = /Defs/FactionDef[techLevel='Industrial' or techLevel='Spacer' or (not(techLevel) and @ParentName = /Defs/FactionDef[techLevel='Spacer']/@Name)]/defName)]`,
	`/Defs/TerrainDef[boolean(costList) or boolean(statBases/WorkToBuild)]/statBases[count(MarketValue) = 0] | /Defs/ThingDef[boolean(costList)]/statBases[count(MarketValue) = 0]`,
	`/Defs/TerrainDef[boolean(costList) and not(boolean(statBases))]`,
	`*/*[ translate(name(),'ABCDEFGHIJKLMNOPQRSTUVWXYZ','abcdefghijklmnopqrstuvwxyz') = 'thingdef' and (defName != "A" or not(defName)) ]/comps[ li[ @Class = "C2" ] ]`,
	`/Defs/*[starts-with(defName,"HY") or starts-with(@Name,"F") or @Name="BaseA"]//Steel`,
	`/Defs/ThingDef[starts-with(defName, "A") and starts-with(label, "a")]/comps`, `Defs/ThingDef[contains(label, "name")]`,
	`/Defs/ResearchProjectDef[defName='R' and tab='Main']/researchViewX`, `Defs/ResearchProjectDef[researchViewX=1.5]`,
	`Defs/ResearchProjectDef[baseCost > 200]`, `Defs/ResearchProjectDef[baseCost < 200]`, `Defs/ResearchProjectDef[baseCost = 300]`,
	`Defs/ThingDef[statBases/Mass >= 2]/defName`, `Defs/ThingDef[statBases/Mass != 1]`, `Defs/*[costList/Steel > 6]`,
	`Defs/ThingDef[not(defName)]`, `Defs/ThingDef[not(@Abstract)]`, `Defs/ThingDef[@Abstract="True"]/@Name`, `Defs/ThingDef/@*`,
	`Defs/ThingDef[comps/li/@Class="C2"]/defName/text()`, `Defs/ThingDef[label]/label/text()`, `Defs/ThingDef/node()`,
	`Defs/ThingDef[defName="A"]/comps/li[@Class="C2"]/linkableFacilities/li[.="MultiAnalyzer"]`,
	`Defs/ThingDef[defName="A"]/comps/li[linkableFacilities/li="MultiAnalyzer"]`, `Defs/ThingDef[comps/li[@Class="C1"] and comps/li[@Class="C2"]]`,
	`Defs/ThingDef[name()="ThingDef"]`, `Defs/*[local-name()="thingDef"]`, `Defs/*[name(comps)="comps"]`, `Defs/ThingDef[string(label)="a"]`,
	`Defs/ThingDef[normalize-space(label)="two names"]`, `Defs/ThingDef[concat(defName, "-", label)="A-a"]`, `Defs/ThingDef[string-length(defName)=1]`,
	`Defs/ThingDef[string-length(label) > 5]`, `Defs/ThingDef[count(comps/li) = 2]`, `Defs/ThingDef[count(defName) > 1]`, `Defs/ThingDef[number(statBases/Mass) = 2.5]`,
	`Defs/ThingDef[defName = /Defs/RecipeDef/defName]`, `Defs/ThingDef[defName != /Defs/RecipeDef/defName]`, `Defs/ThingDef[label = defName]`,
	`Defs/ThingDef["A" = defName]`, `Defs/ThingDef[true()]`, `Defs/ThingDef[false()]`, `Defs/ThingDef[not(false())]`, `Defs/ThingDef["x"]`, `Defs/ThingDef[""]`,
	`Defs/ThingDef[defName][label]`, `Defs/ThingDef[./defName="B"]`, `Defs/ThingDef[../RecipeDef]`, `Defs/ThingDef/comps/li/../../defName`,
	`Defs/ThingDef[defName="NotThere"]/comps`, `Defs/NoSuchDef[defName="A"]`, `Defs/ThingDef[noSuchChild]`, `NoRoot/ThingDef`,
	`Defs/ThingDef[statBases/Mass = "1"]`, `Defs/ThingDef[boolean(defName) = true()]`, `Defs/ThingDef[(defName="A") = (label="a")]`,
	`Defs/ThingDef[not(defName="A" or defName="B")]`, `Defs/ThingDef[not(not(defName))]`, `Defs/ThingDef[defName="A"]/comps/li[not(@Class="C1")]`,
	`Defs/ThingDef[text()]`, `Defs/ThingDef/defName[text()="A"]`, `Defs/ThingDef[defName/text()="A"]/label`, `Defs/ThingDef[.//li="Steel"]`, `Defs/RecipeDef[.//li="Steel"]`,
	`Defs/RecipeDef[ingredients/li/count = 3]//thingDefs/li`, `Defs/ThingDef[defName="A"]//li`, `Defs/ThingDef[defName="A"]/comps//li[.="ToolCabinet"]`,
	`Defs/ThingDef[@Name="BaseA"][@Abstract="True"]/comps/li[x=1]`, `Defs/ThingDef[@Name]`, `Defs/ThingDef[@ParentName="BaseA" and not(defName="Z")]/label`,
	`.`, `./Defs`, `Defs/.`, `Defs/ThingDef/..`, `..`, `/Defs/..`, `//defName`, `//text()`, `//*`, `//node()`, `Defs/ThingDef[count(label | defName) = 2]`,
	`Defs/ThingDef[(label | defName) = "A"]`, `Defs/ThingDef[(comps/li | statBases)/@Class = "C2"]`, `Defs/ThingDef[comps/li/@Class = comps/li/@Class]`,
	`Defs/ThingDef[@Name = @Name]`, `Defs/ThingDef[@Name != defName]`, `Defs/ThingDef[statBases/Mass < costList/Steel]`, `Defs/ThingDef[defName="A"or defName="B"]`,
	`Defs/ThingDef[or]`, `Defs/ThingDef[div or mod or and]`, `Defs/ThingDef[label="a"and defName]`, `Defs/ResearchProjectDef[researchViewX=1.]`, `Defs/ResearchProjectDef[researchViewX>.5]`,
	`Defs/ThingDef[contains(defName, "")]`, `Defs/ThingDef[starts-with("Abc", "A")]`, `Defs/ThingDef[translate(defName, "AB", "b") = "b"]`, `Defs/ThingDef[translate(defName, "AAB", "xyz") = "x"]`, `Defs/ThingDef[translate(defName, defName, "z") = ""]`, `Defs/ThingDef[normalize-space(" a  b ") = "a b"]`,
	`Defs/ThingDef[string() = "Aa"]`, `Defs/ThingDef[string(statBases/Mass) = "2.5"]`, `Defs/ThingDef[string(1 = 1) = "true"]`, `Defs/ThingDef[concat(count(defName), "") = "2"]`,
	`Defs/ThingDef[number("x") != number("x")]`, `Defs/ThingDef[statBases/Mass = true()]`, `Defs/ThingDef[true() = statBases/Mass]`, `Defs/ThingDef[1 = statBases/Mass]`,
	`Defs/ThingDef[not("")]`, `Defs/ThingDef[not(1)]`, `Defs/ThingDef[boolean("") or boolean(0)]`, `Defs/ThingDef[boolean("x") and boolean(2)]`, `Defs/ThingDef[1 = 1 and "a" = "a"]`,
	`Defs/ThingDef[defName = "A" = true()]`, `Defs/ThingDef[1 < 2 < 3]`,
	`Defs/*[(self::ThingDef or self::AlienRace.ThingDef_AlienRace) and defName="A"]`, `Defs/*[(self::ThingDef or self::AlienRace.ThingDef_AlienRace) and defName="B"]/label`,
	`Defs/*[defName="Race" and (self::ThingDef or self::AlienRace.ThingDef_AlienRace)]`, `Defs/*[self::AlienRace.ThingDef_AlienRace]`,
	`Defs/*[self::ThingDef or self::thingDef][defName]`, `Defs/*[self::ThingDef or defName="A"]`, `Defs/*[self::ThingDef][@Name="Named"]/label`,
	`Defs/*[not(self::ThingDef)]/defName`, `Defs/*[not(self::ThingDef or self::RecipeDef) and defName="A"]`, `Defs/*[self :: ThingDef]/defName`,
	`Defs/*[self::*]`, `Defs/node()[self::*]`, `Defs/node()[self::text()]`, `Defs/node()[self::node()]`, `Defs/*[self::text()]`, `Defs/*[self::NoSuchDef]`,
	`Defs/self::Defs/ThingDef`, `Defs/ThingDef/self::ThingDef[defName="B"]`, `Defs/ThingDef/self::RecipeDef`, `self::*`, `self::node()/Defs`, `/self::node()`,
	`Defs/ThingDef[defName="A"]/*[self::label or self::comps or self::costList]`, `Defs/ThingDef/*[not(self::defName)]`, `Defs//*[self::li or self::x][not(@Class)]`,
	`Defs/*[self::ThingDef/defName="A"]`, `Defs/*[self::ThingDef = "Aa"]`, `Defs/*[count(self::ThingDef) = 1]`, `Defs/*[name(self::ThingDef) = "ThingDef"]`,
	`Defs/*[boolean(self::ThingDef) = true()]`, `Defs/*[self::ThingDef[defName="A"] or self::RecipeDef]`, `Defs/*[self::ThingDef | self::RecipeDef]`,
	`(Defs/ThingDef | Defs/RecipeDef)/self::RecipeDef`, `Defs/self`, `Defs/*[self or self::ThingDef]`,
	`//li[not(ancestor::li)]`, `//li[ancestor::li[@Class="ThinkNode_Tagger"]]`, `Defs//li[ancestor::ThingDef[defName="A"] and not(@Class)]`,
	`//li[(contains(@Class, 'Job') or (ancestor::li[contains(@Class, 'Tagger')] and x))]/@Class`, `Defs//li[ancestor::*/@Class = "C2"]`,
	`Defs//li[ancestor::comps/../defName = "A"]`, `Defs//li[ancestor::li = /Defs/ThingDef/comps/li]`, `//x[boolean(ancestor::subNodes)]`,
	`Defs//*[ancestor::ThinkTreeDef or ancestor::RecipeDef]/@Class`, `Defs//li[not(ancestor::li[contains(@Class, 'C') or ancestor::ThinkTreeDef])]`,
	`/Defs/ThingDef[defName != 'B']/comps//li[. and (contains(@Class, 'C') or ancestor::li[contains(@Class, 'C')])]`, `Defs//li[ancestor::li/@Class != "C2"]`,
	`Defs/ThingDef[. = "Aa"]`, `Defs/ThingDef[. != "Aa"]/defName`, `//li[. = "ToolCabinetMultiAnalyzer"]`, `//comps[. = ""]`, `//li[. != "Steel"]`, `Defs/*[statBases = "110"]`, `Defs/*[. = ""]`,
	`(Defs/ThingDef | Defs/RecipeDef)[label]`, `(Defs/RecipeDef | Defs/ThingDef)[label]/defName`, `(Defs/ThingDef)[defName="B" or @Name="Named"]`,
	`(/Defs/ThingDef[defName="A"]/comps/li | /Defs/ThingDef[@Name="BaseA"]/comps/li | /Defs/ThingDef[@Name="Named"]/comps/li)[@Class="C2" or @Class="CompA"]`,
	`(/Defs/ThingDef[defName="B"]/comps/li | /Defs/ThingDef[defName="A"]/comps/li)[@Class="C2"]/linkableFacilities/li`, `(Defs//li)[ancestor::comps][not(@Class)]`,
	`(Defs/*[defName="B"] | Defs/*[defName="A"])[label]//li`, `(Defs/ThingDef | Defs/ThingDef/comps/li)[@Class]`, `(//li | //defName)[. = "B"]`,
	`//li[.="ToolCabinet"]`, `//li[. = "Steel" or . = "Nothing"]`, `Defs//li["VitalsMonitor" = .]`, `//comps[.="ToolCabinetMultiAnalyzer"]`, `//defName[.="B"]/..`,
	`//thingDefs[. = "Steel" and ../count = 3]`, `//li[.=""]`, `//ThingDef[. = "Aa"]`, `//li[. = "ToolCabinet"][not(@Class)]`, `Defs//costList[. = "40"]/Steel`,
	`Defs//li[ancestor :: li]`, `Defs//li[ancestor::li | ancestor::ThingDef]`, `Defs//li[ancestor::li][ancestor::ThingDef]`, `Defs//li[ancestor::Defs/ThingDef[defName="B"]]`,
}

// notFastExprs are outside the subset: the engine evaluates them.
var notFastExprs = []string{
	`Defs/ThingDef[1]`, `Defs/ThingDef[last()]`, `Defs/ThingDef[position()=2]`, `Defs/ThingDef/comps/li[2]`, `Defs/ThingDef[defName="A"]/comps/li[last()-1]`,
	`Defs/ThingDef/label/following-sibling::*[1]`, `Defs/ThingDef/comps/li/parent::comps`, `Defs/ThingDef[count(comps/li) + 1 = 3]`,
	`Defs/ThingDef[statBases/Mass * 2 = 5]`, `Defs/ThingDef[-1 < 0]`, `(Defs/ThingDef)[1]`, `(Defs/ThingDef | Defs/RecipeDef)[last()]`, `(Defs/ThingDef)[position() = 1]`, `(Defs/ThingDef)[count(comps/li)]`,
	`(Defs/ThingDef)[label][2]`, `(Defs/ThingDef/@Name)[. = "Named"]`, `(Defs/ThingDef)[string-length(label) = 1]`, `("x")[1]`, `Defs/ThingDef[count(defName)]`,
	`Defs/ThingDef[ends-with(defName, "A")]`, `Defs/ThingDef[lower-case(defName)="a"]`, `Defs/ThingDef[substring(defName,1,1)="A"]`, `Defs/ThingDef[contains(label, defName)]`,
	`Defs/ThingDef/@Name/..`, `Defs/ThingDef/@Name[.="BaseA"]`, `Defs/ThingDef[defName="A"`, `Defs/ThingDef[defName=$x]`, `Defs/ns:ThingDef`, `Defs/ThingDef[sum(statBases/Mass) > 1]`,
	`Defs//self::ThingDef`, `//self::*`, `Defs/*[self::@Name]`, `Defs/*[self::.]`, `Defs/*[self::..]`, `Defs/*[self::]`, `Defs/*[self::self::ThingDef]`, `Defs/*[self::child::label]`,
	`Defs/*[self::a:ThingDef]`, `Defs/*[self::comment()]`, `Defs/*[child::label]`, `Defs/*[attribute::Name]`, `Defs/*[descendant-or-self::li]`, `Defs/@Name/self::node()`,
	`Defs//li/ancestor::*`, `Defs//li/ancestor::li`, `Defs//li[count(ancestor::*) = 3]`, `Defs//li[string(ancestor::li/@Class) = "C2"]`, `Defs//li[ancestor::li[1]]`,
	`Defs//li[ancestor::node()]`, `Defs//li[ancestor::text()]`, `//ancestor::li`, `Defs//li[contains(ancestor::li/@Class, "C")]`, `Defs//li[true() = ancestor::li]`,
	`Defs//li["C2" = ancestor::li/@Class]`, `Defs//li[ancestor::li = true()]`, `Defs//li[name(ancestor::*) = "comps"]`, `(Defs//li/ancestor::li)/x`, `Defs//li[ancestor::li[last()]]`,
	`Defs//li[ancestor::@Class]`, `Defs//li[ancestor-or-self::li]`, `Defs//li[ancestor::li[count(x) = 1]]`,
	`"text"`, `count(Defs/ThingDef)`, `Defs/ThingDef[string-length() > 0]`, `Defs/ThingDef = "x"`, `/`, "Defs/\u7269\u54c1[defName=\"A\"]", `Defs/ThingDef[defName="A"] | 3`,
}

func fastDoc(t testing.TB, index bool) *Doc {
	evs, err := Parse([]byte(fastDefs))
	if err != nil {
		t.Fatal(err)
	}
	d := New(nil)
	d.Build(0, evs, false, false)
	if index {
		d.EnableIndex(d.DocElement())
	}
	return d
}

// engineSelect is the reference: the XPath engine on the whole document.
func engineSelect(d *Doc, x string, one bool) ([]Ref, error) {
	e, err := xpath.Compile(x)
	if err != nil {
		return nil, err
	}
	return d.SelectLimit(e, d.Root(), one, 0)
}

func sameAsEngine(t *testing.T, d *Doc, x, when string) {
	t.Helper()
	f, ok := CompileFast(x)
	if !ok {
		t.Errorf("%s: outside the subset", x)
		return
	}
	for _, one := range []bool{false, true} {
		want, werr := engineSelect(d, x, one)
		got, err := d.SelectFast(f, one, 0)
		if (err != nil) != (werr != nil) || fmt.Sprint(got) != fmt.Sprint(want) {
			t.Errorf("%s%s (one=%v): own %v (%v), engine %v (%v)", when, x, one, got, err, want, werr)
		}
	}
}

// TestFastMatchesEngine: every expression of the subset selects the same nodes, in the same
// order, as the XPath engine, with and without the index and after the document changed
// in every way the simulation changes it (05 §5.2).
func TestFastMatchesEngine(t *testing.T) {
	for _, index := range []bool{false, true} {
		d := fastDoc(t, index)
		for _, x := range fastExprs {
			sameAsEngine(t, d, x, fmt.Sprintf("index=%v: ", index))
		}
	}
	for _, x := range notFastExprs {
		if _, ok := CompileFast(x); ok {
			t.Errorf("%s: taken into the subset", x)
		}
	}
}

// mutate changes d as patch operations do; k picks the change.
func mutate(d *Doc, r *rand.Rand, k int) string {
	root := d.DocElement()
	tops := d.Children(root)
	pick := func() int32 { return tops[r.Intn(len(tops))] }
	def := func(typ, name, attr string) int32 {
		e := d.NewElement(typ)
		if name != "" {
			dn := d.NewElement("defName")
			d.AppendChild(dn, d.NewText(name))
			d.AppendChild(e, dn)
		}
		if attr != "" {
			d.SetAttr(e, "Name", attr)
		}
		return e
	}
	names := []string{"A", "B", "C", "New", "HYx", "Ind"}
	types := []string{"ThingDef", "RecipeDef", "thingDef", "FactionDef", "NewDef"}
	nm, ty := names[r.Intn(len(names))], types[r.Intn(len(types))]
	switch k % 12 {
	case 0:
		d.AppendChild(root, def(ty, nm, ""))
		return "append " + ty + " " + nm
	case 1:
		d.InsertBefore(pick(), def(ty, nm, "N"+nm))
		return "insert before"
	case 2:
		d.InsertAfter(pick(), def(ty, "", nm))
		return "insert after"
	case 3:
		if len(tops) > 6 {
			d.Detach(pick())
		}
		return "detach a Def"
	case 4:
		d.SetAttr(pick(), "Name", nm)
		return "set Name"
	case 5:
		d.RemoveAttr(pick(), "Name")
		return "remove Name"
	case 6: // a second defName
		dn := d.NewElement("defName")
		d.AppendChild(dn, d.NewText(nm))
		d.PrependChild(pick(), dn)
		return "add defName"
	case 7: // remove a defName
		if c := d.Child(pick(), "defName"); c != None {
			d.Detach(c)
		}
		return "remove defName"
	case 8: // replace a defName's text
		if c := d.Child(pick(), "defName"); c != None {
			for _, x := range d.ChildNodes(c) {
				d.Detach(x)
			}
			d.AppendChild(c, d.NewText(nm))
		}
		return "replace defName text"
	case 9: // text added beside a defName's text, then merged
		if c := d.Child(pick(), "defName"); c != None {
			d.AppendChild(c, d.NewText("x"))
			d.Normalize(c)
		}
		return "extend defName text"
	case 10: // a Def replaced by a copy under another element name (SetName)
		old := pick()
		nn := d.NewElement(ty)
		for _, c := range d.ChildNodes(old) {
			d.AppendChild(nn, d.Clone(d, c))
		}
		d.InsertBefore(old, nn)
		d.Detach(old)
		return "set name"
	default: // several new Defs in a row before one, as a Replace of a Def by many
		at := pick()
		for i := 0; i < 3; i++ {
			d.InsertBefore(at, def(ty, fmt.Sprint(nm, i), ""))
		}
		d.Detach(at)
		return "replace by three"
	}
}

// TestFastIndexFollowsChanges: after any sequence of changes the indexed document answers
// as the engine does (the index is kept current, never rebuilt whole, except when order
// keys run out).
func TestFastIndexFollowsChanges(t *testing.T) {
	keyed := []string{
		`Defs/ThingDef[defName="A"]`, `Defs/*[defName="B"]`, `Defs/*[defName="New" or @Name="NNew" or @Name="A"]`, `Defs/ThingDef`, `Defs/RecipeDef/defName`,
		`Defs/thingDef`, `Defs/NewDef[defName]`, `Defs/*[@Name="C"]`, `Defs/*[defName="Ax"]`, `Defs/*[defName="HYx" or defName="Ind" or defName="C"]/defName`,
		`Defs/*[(self::ThingDef or self::RecipeDef) and defName="A"]`, `Defs/*[self::thingDef and (defName="B" or @Name="NNew")]/defName`, `Defs/*[self::NewDef]`,
		`Defs/*[defName="New0" or defName="New1" or defName="New2" or defName="A0" or defName="B1"]`, `Defs/FactionDef[@Name="HYx"] | Defs/*[defName="A"]`,
	}
	r := rand.New(rand.NewSource(7))
	d := fastDoc(t, true)
	for step := 0; step < 600; step++ {
		what := mutate(d, r, r.Intn(12))
		for _, x := range keyed {
			sameAsEngine(t, d, x, fmt.Sprintf("step %d (%s): ", step, what))
		}
		if t.Failed() {
			return
		}
	}
	if d.ix.Builds != 1 {
		t.Errorf("the index was built %d times; want once", d.ix.Builds)
	}
	// order keys run out when the same gap is split again and again: the index numbers
	// everything again and stays right
	at := d.Children(d.DocElement())[1]
	for i := 0; i < 40; i++ {
		e := d.NewElement("ThingDef")
		d.InsertBefore(at, e)
		at = e
		sameAsEngine(t, d, `Defs/ThingDef`, fmt.Sprintf("split %d: ", i))
	}
	if d.ix.Builds < 2 {
		t.Errorf("40 splits of one gap did not use it up (builds %d)", d.ix.Builds)
	}
}

// TestFastRandomExpressions builds expressions from the subset's parts at random and
// compares every one both evaluators accept.
func TestFastRandomExpressions(t *testing.T) {
	// XDOC_FAST_SEEDS=n runs n more seeds (a longer hunt for disagreements)
	seeds, _ := strconv.Atoi(os.Getenv("XDOC_FAST_SEEDS"))
	for seed := int64(11); seed <= 11+int64(seeds) && !t.Failed(); seed++ {
		randomExpressions(t, seed)
	}
}

func randomExpressions(t *testing.T, seed int64) {
	r := rand.New(rand.NewSource(seed))
	names := []string{"ThingDef", "thingDef", "RecipeDef", "*", "comps", "li", "defName", "label", "statBases", "Mass", "linkableFacilities", "subNodes", "thinkRoot", "costList", "Steel", "text()", "node()", ".", "..", "self::ThingDef", "self::*", "self::li", "self::node()", "x", "FactionDef", "techLevel"}
	atoms := []string{`defName="A"`, `defName="B"`, `@Name="BaseA"`, `@Class="C2"`, `@Class`, `label`, `li`, `comps/li`, `.="ToolCabinet"`, `text()="A"`, `Mass > 1`, `count(li) = 2`, `count(*) > 3`,
		`not(defName)`, `starts-with(defName, "H")`, `contains(@Class, "Job")`, `name()="li"`, `../defName="A"`, `.//li`, `defName = /Defs/RecipeDef/defName`, `string-length(.) > 3`, `*`, `true()`, `x`, `techLevel="Spacer"`,
		`"A" = defName`, `label != "a"`, `. = ../defName`, `count(*) = count(li)`, `string(@Class)`, `normalize-space(.) = "Steel"`, `@*`, `text()`, `node()`, `li/@Class = "C2"`,
		`boolean(li) = true()`, `number(.) > 2`, `(label or x)`, `(count(li) > 1)`, `Mass = 1 or Mass = "2.5"`, `not(text())`, `../../@Name`, `concat(name(), "x") = "lix"`, `li[x]`, `li[not(@Class="C1")]/linkableFacilities`,
		`self::ThingDef`, `self::li`, `self::ThingDef or self::RecipeDef`, `not(self::li)`, `self::*`, `self::text()`, `self::ThingDef/defName="A"`, `self::li[x]`, `count(self::li) = 1`, `(self::ThingDef or self::li) and defName="A"`,
		`count(li | x) = 2`, `(li | comps/li)/@Class = "C2"`, `(label | defName) = "A"`, `@Class = ../@Class`, `Mass < ../costList/Steel`, `string() = "A"`, `translate(., "AB", "ba") = "b"`,
		`not("")`, `boolean(0)`, `1 = Mass`, `"A" != defName`, `true() = li`, `li = true()`, `count(.//li) > count(li)`, `1 < 2 < 3`, `(@Class = "C2") = (count(*) > 0)`,
		`ancestor::li`, `not(ancestor::li[@Class="C2"])`, `ancestor::*/@Class = "C2"`, `ancestor::ThingDef[defName="A"] and li`, `contains(@Class, "C") or ancestor::li[x]`}
	pred := func() string {
		a := atoms[r.Intn(len(atoms))]
		switch r.Intn(6) {
		case 0:
			return a + " or " + atoms[r.Intn(len(atoms))]
		case 1:
			return a + " and " + atoms[r.Intn(len(atoms))]
		case 2:
			return "not(" + a + ")"
		case 3:
			return "(" + a + " or " + atoms[r.Intn(len(atoms))] + ") and " + atoms[r.Intn(len(atoms))]
		}
		return a
	}
	path := func() string {
		var b strings.Builder
		switch r.Intn(5) {
		case 0:
			b.WriteString("/Defs")
		case 1:
			b.WriteString("*")
		case 2:
			b.WriteString("/")
		default:
			b.WriteString("Defs")
		}
		for i, n := 0, 1+r.Intn(4); i < n; i++ {
			if r.Intn(7) == 0 {
				b.WriteString("//")
			} else {
				b.WriteString("/")
			}
			b.WriteString(names[r.Intn(len(names))])
			for r.Intn(3) == 0 {
				b.WriteString("[" + pred() + "]")
			}
		}
		if r.Intn(12) == 0 {
			b.WriteString("/@Class")
		}
		return b.String()
	}
	docs := []*Doc{fastDoc(t, false), fastDoc(t, true)}
	both, bad := 0, 0
	for i := 0; i < 6000 && bad < 20; i++ {
		x := path()
		switch r.Intn(8) {
		case 0:
			x += " | " + path()
		case 1:
			x = "(" + x + " | " + path() + ")/" + names[r.Intn(len(names))]
		case 2:
			// a predicate on a group (#52), sometimes continued by a step
			x = "(" + x + " | " + path() + ")[" + pred() + "]"
			if r.Intn(3) == 0 {
				x += "/" + names[r.Intn(len(names))]
			}
		}
		f, ok := CompileFast(x)
		if !ok {
			continue
		}
		for _, d := range docs {
			for _, one := range []bool{false, true} {
				want, werr := engineSelect(d, x, one)
				got, err := d.SelectFast(f, one, 0)
				if (err != nil) != (werr != nil) || fmt.Sprint(got) != fmt.Sprint(want) {
					bad++
					t.Errorf("%s (one=%v, index=%v): own %v (%v), engine %v (%v)", x, one, d.ix != nil, got, err, want, werr)
				}
			}
		}
		both++
	}
	if both < 3000 {
		t.Errorf("only %d random expressions were in the subset", both)
	}
}

// TestFastBudget: an evaluation past its budget of visited nodes stops with ErrSteps.
func TestFastBudget(t *testing.T) {
	d := fastDoc(t, true)
	f, _ := CompileFast(`//li`)
	if _, err := d.SelectFast(f, false, 20); err != ErrSteps {
		t.Errorf("budget 20: %v; want ErrSteps", err)
	}
	if out, err := d.SelectFast(f, false, 0); err != nil || len(out) == 0 {
		t.Errorf("no budget: %v, %v", out, err)
	}
	if out, err := d.SelectFast(f, false, 1000); err != nil || len(out) == 0 || d.Steps() == 0 || d.Steps() > 1000 {
		t.Errorf("budget 1000: %d nodes, %v, %d steps", len(out), err, d.Steps())
	}
}

// TestTextIs: TextIs agrees with InnerText on every node, for its own text, a prefix,
// a longer string and another string.
func TestTextIs(t *testing.T) {
	d := fastDoc(t, false)
	for i := int32(0); i < int32(d.Len()); i++ {
		txt := d.InnerText(i)
		for _, s := range []string{txt, txt + "x", "", "x" + txt, "Steel"} {
			if got := d.TextIs(i, s); got != (txt == s) {
				t.Errorf("node %d (%q): TextIs(%q) = %v", i, txt, s, got)
			}
		}
		if len(txt) > 1 && d.TextIs(i, txt[:len(txt)-1]) {
			t.Errorf("node %d (%q): TextIs of a prefix", i, txt)
		}
	}
}

// TestFastNamesFollowChanges: `//name` passes over Defs whose subtree holds no such element
// (Index.MayHold), and stays right as elements of the name come and go deep inside Defs,
// move between Defs, change while detached, and arrive in copies.
func TestFastNamesFollowChanges(t *testing.T) {
	exprs := []string{`//rare`, `Defs//rare`, `//rare/..`, `//comps/li`, `//li[rare]`, `//rare[count(*) = 0]`, `//li[count(x) = 0]`, `//ThingDef`,
		`//defName`, `//x`, `/Defs/ThingDef//rare`, `//*[self::rare]`, `//NoSuch`,
		// string values (Index.MayHoldText), as texts change and move
		`//li[. = "Steel"]`, `//rare[. = "Steel" or . = "a"]`, `//x[.="ab"]`, `//li[. = ""]`, `//comps[. = "Steelab"]`, `//label[.="a"]`, `//defName[. = "Bx"]`}
	r := rand.New(rand.NewSource(5))
	d := fastDoc(t, true)
	var loose []int32 // detached subtrees
	inner := func() int32 {
		// a random element inside a random Def
		tops := d.Children(d.DocElement())
		n := tops[r.Intn(len(tops))]
		for r.Intn(3) != 0 {
			cs := d.Children(n)
			if len(cs) == 0 {
				break
			}
			n = cs[r.Intn(len(cs))]
		}
		return n
	}
	for step := 0; step < 800; step++ {
		var what string
		switch r.Intn(9) {
		case 0:
			n := inner()
			e := d.NewElement([]string{"rare", "li", "x", "comps"}[r.Intn(4)])
			if r.Intn(2) == 0 {
				d.AppendChild(e, d.NewElement("rare"))
			}
			d.AppendChild(n, e)
			what = "add inside"
		case 8:
			n := inner()
			d.AppendChild(n, d.NewText([]string{"Steel", "a", "b", ""}[r.Intn(4)]))
			if r.Intn(2) == 0 {
				d.Normalize(n)
			}
			what = "text inside"
		case 1:
			if n := inner(); d.at(n).parent != d.DocElement() {
				d.Detach(n)
				loose = append(loose, n)
			}
			what = "detach inside"
		case 2:
			if len(loose) > 0 {
				l := loose[len(loose)-1]
				loose = loose[:len(loose)-1]
				if r.Intn(2) == 0 {
					d.AppendChild(l, d.NewElement("rare")) // changed while detached
				}
				d.AppendChild(inner(), l)
			}
			what = "attach a detached subtree"
		case 3:
			d.AppendChild(inner(), d.Clone(d, inner()))
			what = "copy inside"
		case 4:
			if len(loose) > 0 {
				if r.Intn(2) == 0 {
					d.AppendChild(loose[0], d.NewElement("rare")) // changed while detached
				}
				d.AppendChild(d.DocElement(), loose[0])
				loose = loose[1:]
			}
			what = "a detached subtree as a Def"
		case 5:
			if tops := d.Children(d.DocElement()); len(tops) > 6 {
				n := tops[r.Intn(len(tops))]
				d.Detach(n)
				loose = append([]int32{n}, loose...)
			}
			what = "detach a Def, keep it"
		default:
			what = mutate(d, r, r.Intn(12))
		}
		for _, x := range exprs {
			sameAsEngine(t, d, x, fmt.Sprintf("step %d (%s): ", step, what))
		}
		if t.Failed() {
			return
		}
	}
}
