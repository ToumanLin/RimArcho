// Spike: reproduce the #34 patch phase whose "facts" remainder took 64 s (2026-12-04
// report: 786 of 993 Mods, 18,297 operations, 6.6 million nodes) on a synthetic list, and
// profile analyze.Run. Writes only under -dir. See README.md.
//
//	go run ./spikes/slow34 -dir D:\RimArcho-test\slow34\list -gen
//	go run ./spikes/slow34 -dir D:\RimArcho-test\slow34\list -cpuprofile cpu.pprof
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"math/rand"
	"os"
	"path/filepath"
	"runtime"
	"runtime/pprof"
	"strings"
	"time"

	"github.com/ToumanLin/RimArcho/internal/analyze"
	"github.com/ToumanLin/RimArcho/internal/scan"
)

var (
	dir      = flag.String("dir", `D:\RimArcho-test\slow34\list`, "where the synthetic Mods are")
	gen      = flag.Bool("gen", false, "(re)write the synthetic Mods first")
	active   = flag.Int("active", 786, "enabled Mods")
	inactive = flag.Int("inactive", 207, "disabled Mods")
	defsPer  = flag.Int("defs", 190, "Defs per Mod")
	opsPer   = flag.Int("ops", 23, "top-level operations per enabled Mod")
	texPer   = flag.Int("tex", 120, "texture files per Mod (what a walk of the Mod's folder lists)")
	fwTex    = flag.Int("fwtex", 4000, "texture files of each of the 4 framework Mods")
	// failed operations per enabled Mod, by the reason path they take
	missing = flag.Int("missing", 2, "ops naming a defName nobody defines (target-missing / stale-name)")
	later   = flag.Int("later", 0, "ops that match only after a later Mod's patch (target-later)")
	offTgt  = flag.Int("offtgt", 1, "ops naming a disabled Mod's def (target-inactive)")
	workers = flag.Int("workers", 4, "analysis workers")
	cpuProf = flag.String("cpuprofile", "", "CPU profile of the patch facts (after simulation)")
	allProf = flag.String("allprofile", "", "CPU profile of the whole run")
	dump    = flag.String("dump", "", "write the patch facts and findings as JSON (to compare builds)")
)

const frameworks = 4

func main() {
	flag.Parse()
	if *gen {
		generate()
	}
	mods := load()
	in := analyze.Input{Mods: mods, MM: "1.7", Workers: *workers}
	var pf *os.File
	var tSim time.Time
	in.AfterSimulation = func() {
		tSim = time.Now()
		if *cpuProf != "" {
			pf, _ = os.Create(*cpuProf)
			pprof.StartCPUProfile(pf)
		}
	}
	if *allProf != "" {
		f, _ := os.Create(*allProf)
		pprof.StartCPUProfile(f)
		defer pprof.StopCPUProfile()
	}
	var tHarm time.Time
	in.Progress = func(s string) {
		if strings.HasPrefix(s, "harmony") || strings.HasPrefix(s, "assemblies") {
			if tHarm.IsZero() {
				tHarm = time.Now()
			}
		}
	}
	t0 := time.Now()
	out, err := analyze.Run(in)
	if err != nil {
		panic(err)
	}
	if pf != nil {
		pprof.StopCPUProfile()
		pf.Close()
	}
	st := out.Stats
	reasons := map[string]int{}
	for _, p := range out.Patches {
		for _, r := range p.Reasons {
			reasons[r]++
		}
	}
	_ = tSim
	if *dump != "" {
		b, _ := json.Marshal(struct {
			P []*analyze.PatchFact
			F []*analyze.Finding
		}{out.Patches, out.Findings})
		must(os.WriteFile(*dump, b, 0o644))
	}
	fmt.Printf("GOMAXPROCS=%d mods=%d/%d ops=%d nodes=%d failed=%d evals=%d engine=%d\n",
		runtime.GOMAXPROCS(0), st.ActiveMods, st.InstalledMods, st.TopOps, st.Nodes, st.Failed, st.Evaluations, st.EngineEvals)
	fmt.Printf("defs_ms=%d patches_ms=%d parse_ms=%d sim_ms=%d facts_ms=%d harmony_ms=%d total=%v\n",
		st.DefsMs, st.PatchMs, st.PatchParseMs, st.PatchSimMs, st.PatchMs-st.PatchParseMs-st.PatchSimMs, st.HarmonyMs, time.Since(t0).Round(time.Millisecond))
	fmt.Printf("reasons=%v findings=%d\n", reasons, len(out.Findings))
}

func modDir(i int, on bool) string {
	if on {
		return filepath.Join(*dir, fmt.Sprintf("on%04d", i))
	}
	return filepath.Join(*dir, fmt.Sprintf("off%04d", i))
}

func pkg(i int, on bool) string {
	if on {
		return fmt.Sprintf("syn.on%04d", i)
	}
	return fmt.Sprintf("syn.off%04d", i)
}

// load builds the Mods: frameworks first, every other enabled Mod depends on one of them.
func load() []*analyze.Mod {
	var out []*analyze.Mod
	for i := range *active {
		m := &analyze.Mod{Instance: fmt.Sprintf("on%04d", i), Pkg: pkg(i, true), Name: fmt.Sprintf("On %d", i), Pos: i + 1,
			Dir: modDir(i, true), SnapHash: []byte(fmt.Sprint(i))}
		if i >= frameworks {
			m.Decl.Dependencies = []scan.Dependency{{PackageID: pkg(i%frameworks, true)}}
		}
		out = append(out, m)
	}
	for i := range *inactive {
		out = append(out, &analyze.Mod{Instance: fmt.Sprintf("off%04d", i), Pkg: pkg(i, false), Name: fmt.Sprintf("Off %d", i),
			Dir: modDir(i, false), SnapHash: []byte(fmt.Sprint("off", i))})
	}
	return out
}

func write(p, s string) {
	must(os.MkdirAll(filepath.Dir(p), 0o755))
	must(os.WriteFile(p, []byte(s), 0o644))
}

func must(err error) {
	if err != nil {
		panic(err)
	}
}

var types = []string{"ThingDef", "ThingDef", "ThingDef", "HediffDef", "RecipeDef", "PawnKindDef", "AbilityDef", "GeneDef"}

// def is one Def of about 40 nodes: a few fields, comps with li Class entries, a list.
func def(typ, name string, r *rand.Rand) string {
	var b strings.Builder
	fmt.Fprintf(&b, "<%s ParentName=\"BaseThing\"><defName>%s</defName><label>%s label</label><description>Synthetic def %s.</description>", typ, name, name, name)
	b.WriteString("<statBases><MaxHitPoints>100</MaxHitPoints><MarketValue>25</MarketValue><Mass>1</Mass></statBases>")
	b.WriteString("<comps>")
	for k := range 3 {
		fmt.Fprintf(&b, `<li Class="CompProperties_%d"><compClass>Comp%d</compClass></li>`, (r.Intn(40)+k)%40, k)
	}
	b.WriteString("</comps><thingCategories><li>Items</li><li>Misc</li></thingCategories>")
	fmt.Fprintf(&b, "<graphicData><texPath>Things/%s</texPath><graphicClass>Graphic_Single</graphicClass></graphicData>", name)
	fmt.Fprintf(&b, "</%s>\n", typ)
	return b.String()
}

func defsFile(body string) string {
	return "<?xml version=\"1.0\" encoding=\"utf-8\"?>\n<Defs>\n" + body + "</Defs>\n"
}
func patchFile(ops []string) string {
	return "<?xml version=\"1.0\" encoding=\"utf-8\"?>\n<Patch>\n" + strings.Join(ops, "\n") + "\n</Patch>\n"
}

func defName(i, k int, on bool) string {
	if on {
		return fmt.Sprintf("On%04d_D%03d", i, k)
	}
	return fmt.Sprintf("Off%04d_D%03d", i, k)
}

// writeMod: Defs in 1.7/ and Common/, older versions' Defs in 1.5/ and 1.6/ (another
// version's files, what otherVersion reads), textures, and the patch operations.
func writeMod(i int, on bool) {
	r := rand.New(rand.NewSource(int64(i)*7 + map[bool]int64{true: 1}[on]))
	d := modDir(i, on)
	must(os.RemoveAll(d))
	write(filepath.Join(d, "About", "About.xml"), fmt.Sprintf("<ModMetaData><packageId>%s</packageId><name>M%d</name></ModMetaData>", pkg(i, on), i))
	if on && i == 0 {
		write(filepath.Join(d, "Common", "Defs", "Base.xml"), defsFile(`<ThingDef Name="BaseThing" Abstract="True"><thingClass>ThingWithComps</thingClass></ThingDef>`+"\n"))
	}
	per := 10
	for f := 0; f*per < *defsPer; f++ {
		var b strings.Builder
		for k := f * per; k < min(*defsPer, (f+1)*per); k++ {
			b.WriteString(def(types[k%len(types)], defName(i, k, on), r))
		}
		sub := "1.7"
		if f%3 == 0 {
			sub = "Common"
		}
		write(filepath.Join(d, sub, "Defs", fmt.Sprintf("Defs_%02d.xml", f)), defsFile(b.String()))
		if f%4 == 0 {
			write(filepath.Join(d, "1.5", "Defs", fmt.Sprintf("Old_%02d.xml", f)), defsFile(b.String()))
			write(filepath.Join(d, "1.6", "Defs", fmt.Sprintf("Old_%02d.xml", f)), defsFile(b.String()))
		}
	}
	tex := *texPer
	if on && i < frameworks {
		tex = *fwTex
	}
	for k := range tex {
		write(filepath.Join(d, "Textures", "Things", fmt.Sprintf("Set%02d", k/50), fmt.Sprintf("Tex_%04d.png", k)), "")
	}
	if !on {
		return
	}
	var ops []string
	add := func(s string) { ops = append(ops, s) }
	other := func() int { return r.Intn(*active) }
	for k := 0; k < *opsPer; k++ {
		j := other()
		dn := defName(j, r.Intn(*defsPer), true)
		switch k % 12 {
		case 0, 1, 2, 3:
			add(fmt.Sprintf(`<Operation Class="PatchOperationAdd"><xpath>Defs/ThingDef[defName="%s"]/statBases</xpath><value><Flammability>%d</Flammability></value></Operation>`, defName(j, 8*r.Intn(*defsPer/8), true), k))
		case 4:
			add(fmt.Sprintf(`<Operation Class="PatchOperationReplace"><xpath>/Defs/*[defName="%s"]/label</xpath><value><label>patched %d</label></value></Operation>`, dn, k))
		case 5:
			add(fmt.Sprintf(`<Operation Class="PatchOperationSequence"><operations>
<li Class="PatchOperationAdd"><xpath>Defs/ThingDef[defName="%s"]/comps</xpath><value><li Class="CompProperties_Seq%d"/></value></li>
<li Class="PatchOperationReplace"><xpath>Defs/ThingDef[defName="%s"]/statBases/Mass</xpath><value><Mass>2</Mass></value></li>
<li Class="PatchOperationAttributeSet"><xpath>Defs/ThingDef[defName="%s"]</xpath><attribute>Name</attribute><value>N%d_%d</value></li>
</operations></Operation>`, defName(j, 0, true), k, defName(j, 8, true), defName(j, 16, true), i, k))
		case 6:
			add(fmt.Sprintf(`<Operation Class="PatchOperationConditional"><xpath>Defs/ThingDef[defName="%s"]/tickerType</xpath><nomatch Class="PatchOperationAdd"><xpath>Defs/ThingDef[defName="%s"]</xpath><value><tickerType>Normal</tickerType></value></nomatch></Operation>`, defName(j, 24, true), defName(j, 24, true)))
		case 7:
			add(fmt.Sprintf(`<Operation Class="PatchOperationFindMod"><mods><li>M%d</li></mods><match Class="PatchOperationAdd"><xpath>Defs/ThingDef[defName="%s"]/comps</xpath><value><li Class="CompProperties_Find"/></value></match></Operation>`, j, defName(j, 32, true)))
		case 8:
			add(fmt.Sprintf(`<Operation Class="PatchOperationAdd"><xpath>Defs/ThingDef[defName="%s" or defName="%s" or defName="%s"]/thingCategories</xpath><value><li>Extra</li></value></Operation>`, defName(j, 40, true), defName(other(), 40, true), defName(other(), 48, true)))
		case 9:
			add(fmt.Sprintf(`<Operation Class="PatchOperationRemove"><xpath>Defs/ThingDef[defName="%s"]/thingCategories/li[text()="Misc"]</xpath></Operation>`, defName(j, 56, true)))
		case 10:
			add(fmt.Sprintf(`<Operation Class="PatchOperationAdd"><xpath>Defs/HediffDef[defName="%s"]</xpath><value><extra%d/></value></Operation>`, defName(j, 3, true), k))
		case 11:
			add(fmt.Sprintf(`<Operation Class="PatchOperationAddModExtension"><xpath>Defs/ThingDef[defName="%s"]</xpath><value><li Class="Ext.M%d"/></value></Operation>`, defName(j, 64, true), i))
		}
	}
	// whole-document shapes, rare: a few Mods have them (the report's slowest ops)
	if i%40 == 7 {
		add(`<Operation Class="PatchOperationAdd"><xpath>*/*[ translate(name(),'ABCDEFGHIJKLMNOPQRSTUVWXYZ','abcdefghijklmnopqrstuvwxyz') = 'thingdef' and (defName != "X" or not(defName)) ]/comps[ li[ @Class = "CompProperties_3" ] ]</xpath><value><li Class="CompProperties_Wireless"/></value></Operation>`)
	}
	if i%40 == 17 {
		add(fmt.Sprintf(`<Operation Class="PatchOperationSequence"><operations><li Class="PatchOperationAdd"><xpath>//li[@Class="CompProperties_%d"][not(ancestor::li[@Class="CompProperties_1"])]</xpath><value><x/></value></li></operations></Operation>`, i%40))
	}
	if i%40 == 27 {
		add(`<Operation Class="PatchOperationInsert"><xpath>.//li[@Class="CompProperties_5"]</xpath><value><li Class="CompProperties_Before5"/></value></Operation>`)
	}
	// failed operations
	fw := i % frameworks
	for k := range *missing {
		// a def the framework is assumed to have, misspelled or from another version
		add(fmt.Sprintf(`<Operation Class="PatchOperationAdd"><xpath>Defs/ThingDef[defName="%s_Gone%d"]/comps</xpath><value><li Class="CompProperties_X"/></value></Operation>`, defName(fw, k, true), i))
	}
	for k := range *offTgt {
		add(fmt.Sprintf(`<Operation Class="PatchOperationAdd"><xpath>Defs/ThingDef[defName="%s"]/comps</xpath><value><li Class="CompProperties_X"/></value></Operation>`, defName(r.Intn(*inactive), k, false)))
	}
	for k := range *later {
		// matches nothing now; a later Mod adds CompProperties_Later%d under many defs
		add(fmt.Sprintf(`<Operation Class="PatchOperationAdd"><xpath>Defs/ThingDef/comps/li[@Class="CompProperties_Later%d"]</xpath><value><x/></value></Operation>`, (i+k)%5))
		if i > *active-6 {
			add(fmt.Sprintf(`<Operation Class="PatchOperationAdd"><xpath>Defs/ThingDef/comps</xpath><value><li Class="CompProperties_Later%d"/></value></Operation>`, i%5))
		}
	}
	write(filepath.Join(d, "1.7", "Patches", "Patches.xml"), patchFile(ops))
}

func generate() {
	t0 := time.Now()
	must(os.MkdirAll(*dir, 0o755))
	jobs := make(chan func())
	done := make(chan bool)
	for range 8 {
		go func() {
			for j := range jobs {
				j()
			}
			done <- true
		}()
	}
	for i := range *active {
		jobs <- func() { writeMod(i, true) }
	}
	for i := range *inactive {
		jobs <- func() { writeMod(i, false) }
	}
	close(jobs)
	for range 8 {
		<-done
	}
	fmt.Println("generated in", time.Since(t0).Round(time.Millisecond))
}
