package app_test

import (
	"bytes"
	"encoding/json"
	"fmt"
	"math/rand"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/testkit"
)

// growRun is a synthetic run: Player.log and ArchoMonitor.log built from random blocks that
// exercise attribution (patch failures, cross-references with referrers, Harmony stacks, a def
// file that failed to load and its consequences, a type-load error whose assembly is named a
// few lines later, Monitor entries with files, inferred types, counts and phases).
func growRun(t *testing.T, e *testkit.Env, rng *rand.Rand, session, monitor string) (player, comp []byte) {
	compat := filepath.Join(e.Game, "Mods", "Compat", "Patches", "Compat.xml")
	lib := filepath.Join(e.Game, "Mods", "Lib", "Defs", "Lib.xml")
	blocks := []string{
		fmt.Sprintf("[Compat] Patch operation Verse.PatchOperationAdd(Defs/ThingDef[defName=\"Lib_Gun\"]) failed\nfile: %s\n\n", compat),
		"Could not resolve cross-reference: No Verse.ThingDef named Lib_Gun found to give to Verse.ThingDefCountClass Verse.ThingDefCountClass\n\n",
		"Exception ticking Pawn1: System.NullReferenceException: Object reference not set to an instance of an object\n[Ref 1A2B3C]\n" +
			"  at (wrapper dynamic-method) Verse.Pawn.Verse.Pawn.Tick_Patch1(Verse.Pawn)\n" +
			"    - PREFIX tester.moda.harmony: Boolean ModA.Pawn_Tick:Prefix(Verse.Pawn __instance)\n" +
			"    - POSTFIX tester.modb: Void ModB.Pawn_Tick_B:Postfix()\n" +
			"    - TRANSPILER tester.modc: IEnumerable`1 ModC.Pawn_Tick_C:Rewrite(IEnumerable`1 instructions)\n" +
			"  at Verse.TickList.Tick () [0x00000] in <00000000000000000000000000000000>:0\n\n",
		"Exception ticking Pawn7: System.NullReferenceException: Object reference not set to an instance of an object\n[Ref 1A2B3C] Duplicate stacktrace, see ref for original\n\n",
		"Exception ticking Pawn2: System.ArgumentOutOfRangeException: Index was out of range.\n[Ref 4D5E6F]\n" +
			"  at ModA.CompBroken.CompTick () [0x00000] in <00000000000000000000000000000000>:0\n" +
			"  at Verse.ThingWithComps.Tick () [0x00000] in <00000000000000000000000000000000>:0\n\n",
		"Exception loading def from file Lib.xml: System.Xml.XmlException: bad\n\n",
		"Could not load type 'ModA.Gone' from typeref (expected class 'ModA.Gone' in namespace 'ModA')\n",
		"ReflectionTypeLoadException getting types in assembly ModA: boom\n",
		"Could not load Texture2D at 'Things/Kaex/Kaex_south' in any active mod or in base resources.\n",
		"[Mod A] status: all good\n",
		"Config error in a_Thing: has no label\n(Filename: C:/x.cpp Line: 0)\n\n",
		"[Archo Monitor] phase play\n",
		"[Archo Monitor] phase save\n",
		"Loading game from file Colony with mods:\nHarmony\n",
		"Some line that is not a problem\n",
	}
	var p strings.Builder
	p.WriteString("Mono path[0] = 'x'\nRimWorld 1.6.4633 rev1261\n\n")
	p.WriteString("[Archo Monitor] 0.9.0 session " + session + ": " + monitor + "\n")
	n := 50 + rng.Intn(40)
	for i := 0; i < n; i++ {
		b := blocks[rng.Intn(len(blocks))]
		// the patch failure and the def file are loading errors: the first third only
		if i > n/3 && (strings.Contains(b, "Patch operation") || strings.HasPrefix(b, "Exception loading def")) {
			continue
		}
		for r := rng.Intn(4); r >= 0; r-- {
			p.WriteString(b)
		}
	}
	ml := func(level, msg, details string, count, total int, id string, ctx map[string]any) string {
		return monitorLine(t, "", level, msg, details, count, total, id, ctx)
	}
	mblocks := []func(int) string{
		func(int) string {
			return ml("ERROR", "Config error in a_Thing: has no label", "  at Verse.Log.Error ()", 1, 0, "11111111",
				map[string]any{"relatedModIds": []string{"tester.lib"}, "relatedFiles": []string{lib}, "inferredType": "DefConfigError", "roles": map[string]string{"tester.lib": "xml"}, "def": "a_Thing"})
		},
		func(n int) string {
			return ml("ERROR", "Exception ticking Pawn1: System.NullReferenceException: Object reference not set to an instance of an object", "", 3, 3*n, "22222222",
				map[string]any{"relatedModIds": []string{"tester.modb"}, "roles": map[string]string{"tester.modb": "patch"}, "refs": []string{"patch:Verse.Pawn.Tick@tester.modb"}})
		},
		func(int) string {
			return ml("ERROR", "Only the monitor saw this: System.InvalidOperationException: gone", "  at ModC.Thing.Do ()", 1, 0, "33333333", map[string]any{})
		},
		func(n int) string {
			return ml("WARNING", "Could not load Texture2D at 'Things/Kaex/Kaex_south' in any active mod or in base resources.", "", 1, n, "44444444", map[string]any{"inferredType": "MissingTexture"})
		},
		func(int) string {
			return monitorLine(t, "phase", "INFO", "[Archo Monitor] phase play", "", 1, 0, "", map[string]any{"phase": "play"})
		},
		func(int) string { return "{not json\n" },
	}
	var m strings.Builder
	m.WriteString(sessionLine(t, session))
	for i := 0; i < 30+rng.Intn(30); i++ {
		m.WriteString(mblocks[rng.Intn(len(mblocks))](i))
	}
	return []byte(p.String()), []byte(m.String())
}

// randomCuts are chunk ends within data: mid-line, mid-stack and at newlines.
func randomCuts(rng *rand.Rand, data []byte, steps int) []int {
	out := make([]int, 0, steps)
	for i := 1; i <= steps; i++ {
		c := len(data) * i / steps
		switch rng.Intn(3) {
		case 0: // inside a stack line
			if j := bytes.Index(data[c:], []byte("  at ")); j >= 0 && j < 2000 {
				c += j + 2
			}
		case 1: // just after a newline
			if j := bytes.IndexByte(data[c:], '\n'); j >= 0 {
				c += j + 1
			}
		default:
			c += rng.Intn(40)
		}
		if i == steps || c > len(data) {
			c = len(data)
		}
		if len(out) > 0 && c < out[len(out)-1] {
			c = out[len(out)-1]
		}
		out = append(out, c)
	}
	return out
}

func appendBytes(t *testing.T, path string, b []byte) {
	t.Helper()
	f, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if _, err := f.Write(b); err != nil {
		t.Fatal(err)
	}
}

func reportJSON(t *testing.T, r *app.LogReport) string {
	t.Helper()
	b, err := json.MarshalIndent(r, "", " ")
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// firstDiff shows where two texts part.
func firstDiff(a, b string) string {
	al, bl := strings.Split(a, "\n"), strings.Split(b, "\n")
	for i := 0; i < len(al) && i < len(bl); i++ {
		if al[i] != bl[i] {
			lo := max(0, i-40)
			return fmt.Sprintf("line %d:\n  growing: %s\n  full:    %s\ncontext:\n%s", i+1, al[i], bl[i], strings.Join(bl[lo:min(len(bl), i+4)], "\n"))
		}
	}
	return fmt.Sprintf("lengths %d / %d lines", len(al), len(bl))
}

// A log the game is still writing, read after every appended chunk (cut mid-line and
// mid-stack, the companion log growing apart from it), gives the report a full analysis of
// the same bytes gives (06 §5 "A growing log"), also after the game restarts and rewrites
// both files, truncates them, or rotates Player.log away.
func TestGrowingLogEqualsFullAnalysis(t *testing.T) {
	e := testkit.New(t)
	e.HarmonyLogFixture()
	pl := filepath.Join(e.UserData, "Player.log")
	am := filepath.Join(e.UserData, "ArchoMonitor.log")
	full, err := app.Open(e.Home)
	if err != nil {
		t.Fatal(err)
	}
	defer full.Close()
	app.SetFullLogReads(full, true)
	for seed := int64(1); seed <= 3; seed++ {
		rng := rand.New(rand.NewSource(seed))
		session := fmt.Sprintf("%012x", 0xabc000+seed)
		pdata, mdata := growRun(t, e, rng, session, am)
		os.Remove(filepath.Join(e.UserData, "Player-prev.log"))
		switch seed {
		case 2: // the game restarted: both files rewritten from their start, longer than before
			os.WriteFile(pl, append([]byte("Mono path[0] = 'x'\n"), bytes.Repeat([]byte("Some earlier run's line\n"), 400)...), 0o644)
		case 3: // rotated: Player.log moved away, a new file in its place
			os.Rename(pl, filepath.Join(e.UserData, "Player-prev.log"))
		}
		if seed != 2 {
			os.WriteFile(pl, nil, 0o644)
		}
		os.WriteFile(am, nil, 0o644)
		steps := 12
		pc, mc := randomCuts(rng, pdata, steps), randomCuts(rng, mdata, steps)
		pPrev, mPrev := 0, 0
		for step := 0; step < steps; step++ {
			if seed == 2 && step == 0 {
				os.WriteFile(pl, nil, 0o644) // ... then truncated
			}
			appendBytes(t, pl, pdata[pPrev:pc[step]])
			appendBytes(t, am, mdata[mPrev:mc[step]])
			pPrev, mPrev = pc[step], mc[step]
			got, err := e.App.AnalyzeLog(pl)
			if err != nil {
				t.Fatalf("seed %d step %d: %v", seed, step, err)
			}
			want, err := full.AnalyzeLog(pl)
			if err != nil {
				t.Fatalf("seed %d step %d full: %v", seed, step, err)
			}
			if g, w := reportJSON(t, got), reportJSON(t, want); g != w {
				t.Fatalf("seed %d step %d (%d / %d bytes): the growing log's report differs from a full analysis\n%s", seed, step, pPrev, mPrev, firstDiff(g, w))
			}
			if step == steps-1 && len(got.Clusters) < 8 {
				t.Fatalf("seed %d: %d clusters; the run exercises too little", seed, len(got.Clusters))
			}
		}
	}
	if files, hits := app.GrowingLogs(); files == 0 || hits < 50 {
		t.Fatalf("kept state of %d files, %d clusters from the memo: the test compared full analyses", files, hits)
	}
}
