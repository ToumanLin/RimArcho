package feedback

import (
	"encoding/json"
	"strings"
	"testing"
	"unicode/utf16"
)

// The body: one field to a line, phases as one ordered object, each slow operation on
// one line; 1.1.5's phase array still reads back.
func TestTimingsBody(t *testing.T) {
	tm := Timings{Version: "1.1.6", Priority: "normal", WallMs: 75400, Phases: Phases{{"read", 33}, {"patches", 43800}, {"other", 900}},
		Patches: &TimingPatches{Ops: 7495, Slowest: []TimingOp{{Ms: 12100.5, Pkg: "a.b", WS: "123", Class: "PatchOperationReplace", XPath: "Defs/X", File: "Patches/A.xml"}}},
		Harmony: &TimingHarmony{DLLs: 3}}
	want := `{
  "version": "1.1.6",
  "os": "",
  "active_mods": 0,
  "total_mods": 0,
  "automatic": false,
  "priority": "normal",
  "wall_ms": 75400,
  "phases": {"read":33,"patches":43800,"other":900},
  "patches": {
    "ops": 7495,
    "nodes": 0,
    "too_slow": 0,
    "parse_ms": 0,
    "sim_ms": 0,
    "facts_ms": 0,
    "slowest": [
      {"ms":12100.5,"pkg":"a.b","ws":"123","class":"PatchOperationReplace","xpath":"Defs/X","file":"Patches/A.xml"}
    ]
  },
  "harmony": {
    "dlls": 3,
    "cached": 0,
    "patches": 0,
    "methods": 0
  }
}`
	if got := tm.Body(); got != want {
		t.Fatalf("body\n%s\nwant\n%s", got, want)
	}
	var back Timings
	if err := json.Unmarshal([]byte(tm.Body()), &back); err != nil || back.Phases.Ms("patches") != 43800 || back.Phases[2].Name != "other" {
		t.Fatal(err, back.Phases)
	}
	old := `{"wall_ms":1,"phases":[{"name":"read","ms":33},{"name":"other","ms":27200}]}`
	if err := json.Unmarshal([]byte(old), &back); err != nil || back.Phases.Ms("other") != 27200 {
		t.Fatal(err, back.Phases)
	}
}

// Nothing that looks like a path on this computer is sent; Mod-relative files are kept.
func TestTimingsScrub(t *testing.T) {
	home := `C:\Users\Someone`
	tm := Timings{Patches: &TimingPatches{Slowest: []TimingOp{
		{Pkg: "a.b", XPath: `Defs/ThingDef[defName="C:\Mods\x"]`, File: `C:\Games\Mods\1\Patches\A.xml`},
		{Pkg: "a.b", XPath: `Defs/X`, File: `Patches\Sub\B.xml`, Class: `/home/someone/x`},
		{Pkg: "a.b", XPath: `Defs/` + strings.Repeat("y", 500), File: `\\server\share\C.xml`},
		{Pkg: "a.b", XPath: `Defs/li[text()="someone"]`, File: `/opt/mods/E.xml`, Class: `X.someone.Op`},
	}}, Harmony: &TimingHarmony{Slowest: []TimingDLL{{Pkg: "a.b", File: `../../Users/Someone/D.dll`}}}}
	tm.Scrub(home)
	s := tm.Patches.Slowest
	if s[0].XPath != "" || s[0].File != "A.xml" || s[1].File != "Patches/Sub/B.xml" || s[1].XPath != "Defs/X" || s[1].Class != "" ||
		len([]rune(s[2].XPath)) != XPathMax || s[2].File != "C.xml" || s[3].File != "E.xml" || tm.Harmony.Slowest[0].File != "D.dll" {
		t.Fatalf("%+v %+v", s, tm.Harmony.Slowest)
	}
	if b := tm.Body(); strings.Contains(b, `:\\`) || strings.Contains(strings.ToLower(b), "users") {
		t.Fatalf("a path in %s", b)
	}
}

// The defs breakdown: one field to a line, a measured zero kept, what is not known left out.
func TestTimingsDefsBody(t *testing.T) {
	zero := int64(0)
	tm := Timings{Phases: Phases{{"defs", 838000}}, Run: &TimingRun{SleptMs: &zero, GameAtStart: "no", GameSeen: "unknown"},
		Defs: &TimingDefs{Ms: 838123, Steps: TimingDefSteps{Files: 838120, Other: 3}, Enabled: TimingFiles{Files: 12, Over1s: 2}}}
	body := tm.Body()
	for _, want := range []string{`
    "peak_heap_mb": 0,
    "slept_ms": 0,
    "game_at_start": "no",
    "game_seen": "unknown"
  },
  "defs": {
    "ms": 838123,
    "steps_ms": {
      "folders": 0,
      "dlls": 0,
      "list": 0,
      "files": 838120,
      "waited": 0,
      "cached": 0,
      "disabled_list": 0,
      "disabled_files": 0,
      "other": 3
    },
    "lookups": 0,
    "enabled": {
      "dirs": 0,
      "files": 12,
`, `
      "over_100ms": 0,
      "over_1s": 2
    }
  }
}`} {
		if !strings.Contains(body, want) {
			t.Errorf("no %s in\n%s", want, body)
		}
	}
	for _, not := range []string{"cpu_ms", "disabled\""} {
		if strings.Contains(body, not) {
			t.Errorf("%s in %s", not, body)
		}
	}
}

// relayMax is the relay's limit on the request (TIMINGS_MAX_BYTES in feedback-relay/worker.mjs).
const relayMax = 16000

// The largest realistic report: every list full, XPaths at their limits, long class, file
// and package names, every number long. It fits the relay, with room for escaped text.
func TestTimingsLargestBody(t *testing.T) {
	big := int64(99_999_999)
	pkg := strings.Repeat("LongAuthorName.", 4)
	file := "1.6/Mods/AnotherMod/Patches/" + strings.Repeat("ThingDefs_Buildings/", 4) + "Patch_Buildings.xml"
	xpath := strings.Repeat(`Defs/ThingDef[defName="Some_LongThingName"]/comps/li[@Class="CompProperties_X"]/`, 8)
	files := TimingFiles{Dirs: 99_999, Files: 999_999, Failed: 999_999, Bytes: 999_999_999_999, WaitMs: big, BuildMs: big, SumOpenMs: big,
		SumReadMs: big, SumParseMs: big, LongestMs: big, LongestBytes: 999_999_999, Over100Ms: 999_999, Over1s: 999_999}
	off := files
	tm := Timings{Version: "1.10.10", OS: strings.Repeat("W", 80), Game: "1.6", Active: 9999, Total: 9999, Automatic: true, Priority: "normal",
		WallMs: big, CPU: strings.Repeat("C", 80), Threads: 256, RAMGB: 1024, Disk: "hdd",
		Run: &TimingRun{Cold: true, First: true, List: "changed", ModsRead: 9999, ModsCached: 9999, Workers: 99, GCMs: big, PeakHeapMB: 9999,
			MemLimitMB: 9999, CPUMs: &big, SleptMs: &big, GameAtStart: "unknown", GameSeen: "unknown"},
		Defs: &TimingDefs{Ms: big, CPUMs: &big, Lookups: 9999, Enabled: files, Disabled: &off,
			Steps: TimingDefSteps{Folders: big, DLLs: big, List: big, Files: big, Cached: big, DisabledList: big, DisabledFiles: big, Other: big}},
		Patches: &TimingPatches{Ops: 99_999, Nodes: 99_999_999, TooSlow: 99_999, ParseMs: big, SimMs: big, FactsMs: big},
		Harmony: &TimingHarmony{DLLs: 9999, Cached: 9999, Patches: 99_999, Methods: 99_999}}
	for _, n := range strings.Fields("spawn boot open read defs patches harmony cache security save refs exit ui reload findings lock other") {
		tm.Phases = append(tm.Phases, TimingPhase{n, big})
	}
	for range 10 {
		tm.Patches.Slowest = append(tm.Patches.Slowest, TimingOp{Ms: 9_999_999.9, Pkg: pkg, WS: "3999999999", Class: strings.Repeat("Namespace.", 5) + "PatchOperation",
			XPath: xpath, File: file, TooSlow: true, InnerMs: 9_999_999.9, Ops: 99_999, SlowXPath: xpath, SlowMs: 9_999_999.9})
	}
	for range 5 {
		tm.Harmony.Slowest = append(tm.Harmony.Slowest, TimingDLL{Ms: 9_999_999.9, Pkg: pkg, WS: "3999999999", File: file, Cached: true})
	}
	body := tm.Body()
	n := len(utf16.Encode([]rune(body)))
	t.Logf("%d characters", n)
	if n > relayMax {
		t.Errorf("%d characters, the relay takes %d:\n%s", n, relayMax, body)
	}
	tm.Defs, tm.Run.CPUMs, tm.Run.SleptMs, tm.Run.GameAtStart, tm.Run.GameSeen = nil, nil, nil, "", ""
	if grown := n - len(utf16.Encode([]rune(tm.Body()))); grown > 1500 {
		t.Errorf("the new fields take %d characters", grown)
	} else {
		t.Logf("the new fields take %d", grown)
	}
}
