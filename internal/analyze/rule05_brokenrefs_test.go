package analyze

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/finding"
	"github.com/ToumanLin/RimArcho/internal/scan"
)

func xmlBin(t *testing.T, name string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("..", "..", "testdata", "dotnet", "bin", "xml", name))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// refMod is one Mod of a broken reference test: its files by path ("Defs/a.xml" holds only
// what goes into <Defs>, "Patches/a.xml" what goes into <Patch>; "@Name.dll" is a fixture).
type refMod struct {
	pkg   string
	off   bool // installed, not enabled
	decl  scan.Decl
	files map[string]string
}

const refGame = `<ThingDef><defName>Steel</defName></ThingDef>
<ThingDef Name="BaseGun" Abstract="True"><thingClass>ThingWithComps</thingClass></ThingDef>
<HediffDef><defName>Flu</defName></HediffDef><SoundDef><defName>Click</defName><eventNames><li>ClickEvent</li></eventNames></SoundDef>
<StatDef><defName>Mass</defName></StatDef><WorkTypeDef><defName>Cooking</defName></WorkTypeDef><TerrainDef><defName>Sand</defName></TerrainDef>`

// refRun checks a list of Core and mods; it returns the input (to run it again), the
// findings and every broken reference that they name, "<package>: <what>".
func refRun(t *testing.T, mods ...refMod) (Input, []*Finding, []string) {
	t.Helper()
	root := t.TempDir()
	in := Input{MM: "1.6", Managed: filepath.Join(root, "Managed")}
	write(t, filepath.Join(in.Managed, "Assembly-CSharp.dll"), xmlBin(t, "Assembly-CSharp.dll"))
	all := append([]refMod{{pkg: "ludeon.rimworld", files: map[string]string{"Defs/Core.xml": refGame}}}, mods...)
	pos := 0
	for _, r := range all {
		m := &Mod{Instance: r.pkg, Pkg: r.pkg, Name: r.pkg, Dir: filepath.Join(root, r.pkg), SnapHash: []byte(r.pkg), Decl: r.decl}
		if !r.off {
			pos++
			m.Pos = pos
		}
		for p, s := range r.files {
			switch {
			case strings.HasPrefix(s, "@"):
				s = xmlBin(t, s[1:])
			case strings.Contains(p, "Defs/"):
				s = defs(s)
			case strings.Contains(p, "Patches/"):
				s = patch(s)
			}
			write(t, filepath.Join(m.Dir, filepath.FromSlash(p)), s)
		}
		in.Mods = append(in.Mods, m)
	}
	fs, got := refAgain(t, in)
	return in, fs, got
}

func refAgain(t *testing.T, in Input) ([]*Finding, []string) {
	t.Helper()
	var got []string
	in.BrokenRefs = func(_, kept []*BrokenRef, _ map[string]bool) {
		for _, b := range kept {
			if !b.Hidden {
				got = append(got, b.Mod.Pkg+": "+b.what())
			}
		}
	}
	out, err := Run(in)
	if err != nil {
		t.Fatal(err)
	}
	slices.Sort(got)
	return findingsOf(out, "def.refs-missing"), got
}

// Broken references (05 §5.2): XML of an enabled Mod that names a Def, a class or a field
// that neither the game nor the enabled Mods have is found before the game starts: a Def
// by a field of any depth, in lists and dictionaries, by the element's own name where the
// class reads it so, and a Def of another type under that name; a class in Class="…", in a
// field of type Type and as a Def's own element; a field by its class, base classes
// included. It is one warning a Mod, never an error, and names the thing, the file with its
// line, the Def, and a Mod that has it but is not enabled.
func TestRule05BrokenReferences(t *testing.T) {
	_, fs, got := refRun(t,
		refMod{pkg: "t.x", files: map[string]string{
			"Assemblies/XmlMod.dll": "@XmlMod.dll",
			"Defs/A.xml": `<ThingDef ParentName="BaseGun"><defName>A</defName>
<hediff>NoHediff</hediff><filth>Flu</filth><thingClass>Nope.Thing</thingClass><typo>1</typo>
<costList><Steel>5</Steel><Gold>5</Gold></costList>
<smallerThings><li>Steel</li><li>NoThing</li></smallerThings>
<byStat><li><key>Mass</key><value>NoValue</value></li><li><key>NoStat</key><value>Steel</value></li></byStat>
<building><trap>NoTrap</trap></building><soundInteract>NoSound</soundInteract>
<comps><li Class="ModX.CompProperties_Spin"><compClass>CompSpinn</compClass><hediff>NoSpin</hediff><sped>2</sped></li></comps></ThingDef>
<ThingDef><defName>B</defName><comps><li Class="ModX.Gone"/></comps></ThingDef>
<ModX.WidgetDef><defName>W</defName><thing>FromOff</thing></ModX.WidgetDef>
<ModX.NoDef><defName>N</defName></ModX.NoDef>`}},
		refMod{pkg: "t.y", files: map[string]string{"Defs/Y.xml": `<PawnKindDef><defName>Y</defName><race>FromOff</race></PawnKindDef>`}},
		refMod{pkg: "t.off", off: true, files: map[string]string{"Defs/O.xml": `<ThingDef><defName>FromOff</defName></ThingDef>`}})
	want := []string{"t.x: HediffDef NoHediff", "t.x: HediffDef NoSpin", "t.x: SoundDef NoSound", "t.x: StatDef NoStat", "t.x: ThingDef Flu", "t.x: ThingDef FromOff",
		"t.x: ThingDef Gold", "t.x: ThingDef NoThing", "t.x: ThingDef NoTrap", "t.x: ThingDef NoValue", "t.x: class CompSpinn", "t.x: class ModX.Gone", "t.x: class ModX.NoDef",
		"t.x: class Nope.Thing", "t.x: field sped of CompProperties_Spin", "t.x: field typo of ThingDef", "t.y: ThingDef FromOff"}
	if !slices.Equal(got, want) {
		t.Fatalf("got  %q\nwant %q", got, want)
	}
	if len(fs) != 2 {
		t.Fatalf("one finding a Mod: %+v", fs)
	}
	x := fs[0]
	if x.Severity != finding.Warning || !slices.Equal(x.Subjects, []string{finding.Inst("t.x"), finding.Inst("t.off")}) || !slices.Equal(x.Suggestions, []string{"archo enable " + finding.Inst("t.off")}) ||
		!strings.Contains(x.Claim, "its XML names 16 things") {
		t.Errorf("finding %+v", x)
	}
	var text []string
	for _, e := range x.Evidence {
		text = append(text, e.Text)
	}
	all := strings.Join(text, "\n")
	for _, w := range []string{
		"Defs/A.xml:3: HediffDef NoHediff is not there: ThingDef A, hediff",
		"ThingDef Flu is not there (a HediffDef has that name): ThingDef A, filth",
		"class ModX.Gone is not there, so ThingDef B does not load",
		"ThingDef FromOff is not there: ModX.WidgetDef W, thing; @{t.off} (not enabled) has it",
	} {
		if !strings.Contains(all, w) {
			t.Errorf("no %q in\n%s", w, all)
		}
	}
}

// A reference is only reported when it is certainly broken (05 §5.2 "Broken references"):
// where a Mod's code, a condition or an operation that cannot be simulated may provide the
// thing, or the game would say nothing, neither does the check. Measured on 189 real lists
// with their game logs: each case here was a false alarm or is how the game reads XML.
func TestRule05BrokenReferencesSilent(t *testing.T) {
	thing := func(fields string) string {
		return `<ThingDef><defName>A</defName>` + fields + `</ThingDef>`
	}
	x := func(files map[string]string) []refMod { return []refMod{{pkg: "t.x", files: files}} }
	d := func(xml string) []refMod { return x(map[string]string{"Defs/A.xml": xml}) }
	needsLib := scan.Decl{Dependencies: []scan.Dependency{{PackageID: "t.lib"}}}
	for _, c := range []struct {
		name string
		mods []refMod
		want []string
	}{
		{"MayRequire of a Mod that is not enabled, on a Def, a field and a list item", d(thing(`<hediff MayRequire="t.no">H</hediff><smallerThings><li MayRequire="t.no">T</li><li MayRequireAnyOf="t.no,t.no2">T2</li></smallerThings>`) +
			`<ThingDef MayRequire="t.no"><defName>B</defName><hediff>H2</hediff></ThingDef>`), nil},
		{"MayRequire of an enabled Mod", d(thing(`<hediff MayRequire="t.x">H</hediff>`)), []string{"t.x: HediffDef H"}},
		{"a folder of another game version", x(map[string]string{"1.5/Defs/Old.xml": thing(`<hediff>H</hediff>`), "1.6/Defs/New.xml": thing(``)}), nil},
		{"a Def another Mod's patch adds", append(d(thing(`<hediff>Added</hediff>`)), refMod{pkg: "t.p", files: map[string]string{
			"Patches/P.xml": `<Operation Class="PatchOperationAdd"><xpath>Defs</xpath><value><HediffDef><defName>Added</defName></HediffDef></value></Operation>`}}), nil},
		{"a Def a patch removes", append(d(thing(`<hediff>Flu</hediff>`)), refMod{pkg: "t.p", files: map[string]string{
			"Patches/P.xml": `<Operation Class="PatchOperationRemove"><xpath>Defs/HediffDef[defName="Flu"]</xpath></Operation>`}}), []string{"t.x: HediffDef Flu"}},
		{"a broken reference a patch adds is the patch's Mod's", append(d(thing(``)), refMod{pkg: "t.p", files: map[string]string{
			"Patches/P.xml": `<Operation Class="PatchOperationAdd"><xpath>Defs/ThingDef[defName="A"]</xpath><value><hediff>H</hediff></value></Operation>`}}), []string{"t.p: HediffDef H"}},
		{"a Mod's own operation that names the missing Def", append(d(thing(`<hediff>Added</hediff>`)), refMod{pkg: "t.p", files: map[string]string{
			"Patches/P.xml": `<Operation Class="My.PatchOperationIfSetting"><match Class="PatchOperationAdd"><xpath>Defs</xpath><value><HediffDef><defName>Added</defName></HediffDef></value></match></Operation>`}}), nil},
		{"a Mod's own operation on the Def with the reference", append(d(thing(`<hediff>H</hediff>`)), refMod{pkg: "t.p", files: map[string]string{
			"Patches/P.xml": `<Operation Class="My.PatchOperationRewrite"><xpath>Defs/ThingDef[defName="A"]</xpath></Operation>`}}), nil},
		{"abstract Defs on their own", d(`<ThingDef Name="P" Abstract="True"><hediff>H</hediff></ThingDef>`), nil},
		{"what a parent gives its children, said once", d(`<ThingDef Name="P" Abstract="True"><hediff>H</hediff></ThingDef><ThingDef ParentName="P"><defName>B</defName></ThingDef><ThingDef ParentName="P"><defName>C</defName></ThingDef>`), []string{"t.x: HediffDef H"}},
		{"what every child writes over", d(`<ThingDef Name="P" Abstract="True"><hediff>H</hediff><smallerThings><li>T</li></smallerThings></ThingDef>
<ThingDef ParentName="P"><defName>B</defName><hediff>Flu</hediff><smallerThings Inherit="False"><li>Steel</li></smallerThings></ThingDef>`), nil},
		{"a Def with its parent's defName", d(`<ThingDef Name="P" Abstract="True"><defName>FromParent</defName></ThingDef><ThingDef ParentName="P"/>` + thing(`<filth>FromParent</filth>`)), nil},
		{"Defs the game makes in code", d(thing(`<filth>Meat_Steel</filth><smallerThings><li>Corpse_Steel</li><li>Blueprint_Install_A</li><li>Frame_A</li><li>Techprint_A</li></smallerThings>`) + `<HediffDef><defName>X</defName><spawnThingOnRemoved>UnnaturalCorpse_Steel</spawnThingOnRemoved></HediffDef>`), nil},
		{"a made Def of nothing that is there", d(thing(`<filth>Meat_Nothing</filth>`)), []string{"t.x: ThingDef Meat_Nothing"}},
		{"Defs a Mod makes in code from a fixed part and a Def's name", x(map[string]string{"Assemblies/XmlMod.dll": "@XmlMod.dll", "Defs/A.xml": thing(`<filth>Widget_Steel</filth><hediff>Widget_Some_Flu</hediff>`)}), nil},
		{"a sound in a list and a sound's event name", d(thing(`<sounds><li>NoSound</li></sounds><soundInteract>ClickEvent</soundInteract>`)), nil},
		{"LoadDataFromXmlCustom's own elements", d(thing(`<costList><Steel>1</Steel></costList>`)), nil},
		{"aliases, private fields, any case, elements the class ignores", d(thing(`<stackMax>1</stackMax><hidden>1</hidden><LABEL>a</LABEL><oldSetting>1</oldSetting><gone IgnoreIfNoMatchingField="True">1</gone>`)), nil},
		{"IsNull and empty references", d(thing(`<comps IsNull="True"/><hediff></hediff><filth IsNull="True">N</filth>`)), nil},
		{"short class names of the game's namespaces and nullable fields", d(thing(`<thingClass>Building_Bed</thingClass><building><rows>2</rows></building><comps><li Class="CompProperties_Glower"><compClass>thingcomp</compClass></li></comps>`)), nil},
		{"a class name the game translates", d(`<HediffDef><defName>X</defName><hediffClass>Hediff_PsychicAmplifier</hediffClass></HediffDef>`), nil},
		{"an attribute the game does not know: a Mod's loader decides", d(`<ThingDef BadHygiene="True"><defName>B</defName><hediff>H</hediff></ThingDef>` + thing(`<filth>B</filth><building Mine="1"><trap>T</trap></building>`)), nil},
		{"later errors of a Def a missing class keeps from loading, and references to it", d(thing(`<comps><li Class="Gone.Comp"/></comps><hediff>H</hediff>`) + `<PawnKindDef><defName>K</defName><race>A</race></PawnKindDef>`), []string{"t.x: class Gone.Comp"}},
		{"references to a Def of a missing class", x(map[string]string{"Assemblies/XmlMod.dll": "@XmlMod.dll", "Defs/A.xml": `<Gone.HDef><defName>H</defName></Gone.HDef>` + thing(`<hediff>H</hediff>`)}), []string{"t.x: class Gone.HDef"}},
		{"a class in a DLL outside the folders the game reads", x(map[string]string{"Optional/Hidden.dll": "@Hidden.dll", "Defs/A.xml": thing(`<modExtensions><li Class="Extra.HiddenExtension"/><li Class="Extra.Other"/></modExtensions>`)}), nil},
		{"only an old version's folder has the class", x(map[string]string{"1.5/Assemblies/Hidden.dll": "@Hidden.dll", "1.6/Defs/A.xml": thing(`<modExtensions><li Class="Extra.HiddenExtension"/></modExtensions>`)}), []string{"t.x: class Extra.HiddenExtension"}},
		{"classes in a file of an unknown kind beside the DLLs", x(map[string]string{"Assemblies/Code.rimunity": strings.Repeat("x", 5000), "Defs/A.xml": thing(`<modExtensions><li Class="Extra.X"/></modExtensions>`)}), nil},
		{"a needed Mod loads assemblies from bytes", []refMod{{pkg: "t.lib", files: map[string]string{"Assemblies/Loader.dll": "@Loader.dll"}},
			{pkg: "t.x", decl: needsLib, files: map[string]string{"Defs/A.xml": thing(`<modExtensions><li Class="Extra.X"/></modExtensions>`)}},
			{pkg: "t.z", files: map[string]string{"Defs/Z.xml": `<ThingDef><defName>Z</defName><thingClass>Extra.Z</thingClass></ThingDef>`}}}, []string{"t.z: class Extra.Z"}},
		{"a class an enabled Mod's code gives a new name", append(d(thing(`<modExtensions><li Class="Gone.OldExtension"/></modExtensions>`)), refMod{pkg: "t.r", files: map[string]string{"Assemblies/Rename.dll": "@Rename.dll"}}), nil},
		{"the game's own content", []refMod{{pkg: "ludeon.rimworld.royalty", files: map[string]string{"Defs/R.xml": thing(`<hediff>H</hediff>`)}}}, nil},
		{"a Mod that is not enabled", []refMod{{pkg: "t.x", off: true, files: map[string]string{"Defs/A.xml": thing(`<hediff>H</hediff>`)}}}, nil},
	} {
		t.Run(c.name, func(t *testing.T) {
			_, _, got := refRun(t, c.mods...)
			if !slices.Equal(got, c.want) {
				t.Errorf("got %q, want %q", got, c.want)
			}
		})
	}
}

// Without the game's classes nothing is checked, and a DLL or Def file that cannot be read
// silences what it might hold (05 §5.2 "Broken references").
func TestRule05BrokenReferencesUnread(t *testing.T) {
	in, _, got := refRun(t, refMod{pkg: "t.x", files: map[string]string{"Assemblies/XmlMod.dll": "@XmlMod.dll",
		"Defs/A.xml": `<ThingDef><defName>A</defName><hediff>H</hediff><thingClass>No.Class</thingClass></ThingDef>`}})
	if len(got) != 2 {
		t.Fatalf("got %q", got)
	}
	old := readXMLCode
	defer func() { readXMLCode = old }()
	readXMLCode = func(p string) ([]byte, error) {
		if filepath.Base(p) == "XmlMod.dll" {
			return nil, &os.PathError{Op: "open", Path: p, Err: os.ErrPermission}
		}
		return old(p)
	}
	if _, got := refAgain(t, in); !slices.Equal(got, []string{"t.x: HediffDef H"}) {
		t.Errorf("with a DLL that cannot be read: %q", got)
	}
	readXMLCode = old
	in.Managed = ""
	if _, got := refAgain(t, in); got != nil {
		t.Errorf("without the game's folder: %q", got)
	}
}

// codeCache is a sumCache that also keeps the DLLs' classes.
type codeCache struct {
	sumCache
	code map[string]string
}

func (c *codeCache) XMLCode(sum string) (string, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	s, ok := c.code[sum]
	return s, ok
}

func (c *codeCache) PutXMLCode(sum, code string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.code[sum] = code
}

// A repeated check takes the DLLs' classes from the cache and opens no DLL for them, and
// finds the same (05 §5.2 "Broken references", 18 §2).
func TestRule05BrokenReferencesCached(t *testing.T) {
	in, fs, _ := refRun(t, refMod{pkg: "t.x", files: map[string]string{"Assemblies/XmlMod.dll": "@XmlMod.dll",
		"Defs/A.xml": `<ModX.WidgetDef><defName>W</defName><thing>No</thing><nofield>1</nofield></ModX.WidgetDef><ThingDef><defName>A</defName><filth>Widget_Steel</filth></ThingDef>`}})
	root := filepath.Dir(in.Managed)
	age(t, root)
	in.Assemblies = &codeCache{sumCache{memCache{m: map[string][]byte{}}, map[string]string{}}, map[string]string{}}
	old := readXMLCode
	defer func() { readXMLCode = old }()
	first, _ := refAgain(t, in)
	readXMLCode = func(p string) ([]byte, error) { t.Errorf("opened %s", p); return old(p) }
	second, _ := refAgain(t, in)
	if len(fs) != 1 || len(first) != 1 || len(second) != 1 || fs[0].Key != second[0].Key || first[0].Claim != second[0].Claim {
		t.Errorf("findings %+v %+v %+v", fs, first, second)
	}
}
