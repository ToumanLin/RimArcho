package logs

import (
	"bytes"
	"fmt"
	"math/rand"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

// incrFeeder feeds a growing file's bytes to a section parser the way the live analysis of a
// growing log does (06 §6): complete lines go to the parser, an unterminated last line waits.
type incrFeeder struct {
	p       *Parser
	pending []byte
}

func (f *incrFeeder) add(b []byte) {
	f.pending = append(f.pending, b...)
	for {
		i := bytes.IndexByte(f.pending, '\n')
		if i < 0 {
			return
		}
		f.p.SectionLine(f.pending[:i+1])
		f.pending = f.pending[i+1:]
	}
}

// unityBlocks are pieces of a 1.6 log that exercise the parser's state across lines: stacks,
// Ref originals before and after their duplicates, XML Extensions blocks, phase markers, a
// trim marker, entries repeated past the five kept samples, long lines and CRLF.
func unityBlocks(t *testing.T) []string {
	t.Helper()
	blocks := []string{
		"[Archo Monitor] phase menu\n",
		"[Archo Monitor] phase play\n",
		"[Archo Monitor] phase save\n",
		"Exception ticking Pawn_1: System.NullReferenceException: Object reference not set\n[Ref 3A1B2C3D]\n  at Mod.Comp.Tick () [0x00010] in <x>:0\n  at Verse.Pawn.Tick () [0x00000] in <x>:0\n    - PREFIX mod.harmony: Void Verse.Pawn:Tick()\n\n",
		"Exception ticking Pawn_2: System.NullReferenceException: Object reference not set\n[Ref 3A1B2C3D] Duplicate stacktrace, see ref for original\n\n",
		"Later original: System.InvalidOperationException: boom\n[Ref 77AA00FF] Duplicate stacktrace, see ref for original\n\n",
		"Later original: System.InvalidOperationException: boom\n[Ref 77AA00FF]\n  at Other.Mod.Run () [0x00001] in <y>:0\n\n",
		// the same Ref again with another stack: the last original wins for earlier duplicates
		"Later original: System.InvalidOperationException: boom\n[Ref 77AA00FF]\n  at Third.Mod.Go () [0x00002] in <z>:0\n\n",
		"[ReBuild: Doors - Start of stack trace]\nVerse.PatchOperationAdd(xpath=\"Defs/ThingDef[defName=\"A\"]\"): Failed to find a node with the given xpath\nVerse.PatchOperationSequence: Error in the operation at position=2\n[End of stack trace]\nSource file: C:\\Mods\\ReBuild\\Patches\\Doors.xml\n",
		"Could not resolve cross-reference: No Verse.ThingDef named KaexMissing found to give to Verse.RecipeDef Foo_Recipe\n(Filename: C:\\buildslave\\unity\\build\\Runtime/Export/Debug/Debug.bindings.h Line: 39)\n\n",
		"Could not load Texture2D at 'Things/Kaex/Kaex_south' in any active mod or in base resources.\n",
		"[Synthetic Mod 0001] InvalidOperationException: Kaex failed while ticking\n  at Synthetic.CompKaex.Step0 () [0x00000] in <test>:0\n\n",
		"[Synthetic Mod 0001] InvalidOperationException: Kaex failed while ticking\r\n  at Synthetic.CompKaex.Step0 () [0x00000] in <test>:0\r\n\r\n",
		"Config error in Foo_Thing: Bar has no label\n",
		"XML error: <foo>bar</foo> doesn't correspond to any field in type ThingDef. Context: <ThingDef><defName>X</defName></ThingDef>\nSubnode:\n<foo>bar</foo>\n",
		"Verse.Root/<>c:<Start>b__10_1 ()\nUnityEngine.StackTraceUtility:ExtractStackTrace ()\nVerse.Log:Error (string)\nMod.Thing:Do (int)\n",
		"Initializing new game with mods:\nHarmony\nCore\n",
		"Loading game from file Colony 1 with mods:\nHarmony\n",
		"Some status line without a problem\n",
		"Exception in Verse.Mod constructor: System.Reflection.TargetInvocationException: boom\n  at HarmonyLib.Harmony.PatchAll () [0x0001d] in <8124>:0 \n<0x2693319a2b0 + 0x000d2> <unknown method>\n(wrapper managed-to-native) System.Reflection.RuntimeConstructorInfo.InternalInvoke(System.Reflection.RuntimeConstructorInfo,object,object[],System.Exception&)\n  at MyMod.Startup..ctor () [0x00005] in <51f>:0 \n",
		"Failed to find Verse.ThingDef named Kaex. There are 1200 defs of this type loaded.\n" + strings.Repeat("x", 5000) + "\n",
		strings.Repeat("y", 4095) + "\n",
		strings.Repeat("z", 4096) + "\n",
		"Tried to add pawn Jane 'Doe' to lord with lord job Mod.LordJob_A but this pawn is already a member of lord with lord job RimWorld.LordJob_B.\n",
		"\n",
		"[RimArcho] Trimmed log middle: 12345 bytes omitted\n  at Leftover.Frame () [0x0] in <x>:0\n  at Leftover.Frame2 () [0x0] in <x>:0\n",
	}
	files, _ := filepath.Glob(filepath.Join("testdata", "corpus", "*.log"))
	for _, p := range files {
		b, err := os.ReadFile(p)
		if err != nil {
			t.Fatal(err)
		}
		blocks = append(blocks, string(b)+"\n")
	}
	return blocks
}

func waylithBlocks() []string {
	ts := func(i int) string { return fmt.Sprintf("2026-10-22 11:31:%02d.%03d", 10+i%40, i%1000) }
	return []string{
		ts(1) + " ERROR [Verse] [Progression: Arsenal - Start of stack trace]\nVerse.PatchOperationReplace(xpath=\"Defs/X[defName=\"A\"]/label\"): Failed to find a node with the given xpath\n[End of stack trace]\nSource file: D:\\Mods\\Arsenal\\Patches\\A.xml\n\n    at XmlExtensions.ErrorManager.PrintErrors(String source, ModContentPack mod) [0x6A]\n",
		ts(2) + "  INFO [Verse] Loaded 12 patches\n",
		ts(3) + " ERROR [Verse] Exception ticking Pawn_3: System.NullReferenceException: Object reference not set\n    at .Mod.Comp.Tick_Patch1(Comp this) [0x10]\n    at Verse.Pawn.Tick() [0x0] in Pawn.cs:12\n    - PREFIX mod.harmony: Verse.Pawn.Tick <- Void Verse.Pawn:Tick()\n",
		ts(4) + "  WARN [Verse] Could not load Texture2D at 'Things/A/B'\n    at Brutal.Logging.Log.Warn() [0x1]\n    at Mod.Gfx.Init() [0x2]\n",
		ts(5) + "  INFO [Verse] [Archo Monitor] phase play\n",
		ts(6) + " ERROR [Verse] Could not resolve cross-reference: No Verse.ThingDef named KaexMissing found\n",
		ts(7) + "  INFO [Verse] Loading game from file Colony 2 with mods:\n",
	}
}

// buildLog strings random blocks together after a header, with runs of repeats so samples
// fill past five.
func buildLog(rng *rand.Rand, header string, blocks []string, n int) []byte {
	var b strings.Builder
	b.WriteString(header)
	for i := 0; i < n; i++ {
		blk := blocks[rng.Intn(len(blocks))]
		for r := rng.Intn(3); r >= 0; r-- {
			if rng.Intn(4) == 0 {
				for k := 0; k < 7; k++ {
					b.WriteString(blk)
				}
			} else {
				b.WriteString(blk)
			}
		}
	}
	return []byte(b.String())
}

// cuts are random chunk boundaries, with extra cuts just before and after newlines and inside
// stacks (right after a frame's "  at ").
func cuts(rng *rand.Rand, data []byte) []int {
	var out []int
	for i := 0; i < len(data); {
		switch rng.Intn(5) {
		case 0: // inside a stack line
			if j := bytes.Index(data[i:], []byte("  at ")); j >= 0 {
				i += j + 3 + rng.Intn(4)
				break
			}
			i += 1 + rng.Intn(200)
		case 1: // right at or around a newline
			if j := bytes.IndexByte(data[i:], '\n'); j >= 0 {
				i += j + rng.Intn(3)
				break
			}
			i += 1 + rng.Intn(200)
		default:
			i += 1 + rng.Intn(700)
		}
		out = append(out, min(i, len(data)))
	}
	return out
}

// The live analysis's parser state, snapshotted after every appended chunk, equals a full
// ParseSections of the same bytes (06 §6), for 1.6 and 1.7 logs cut anywhere: mid-line,
// mid-stack, at CRLF, inside XML Extensions blocks and HugsLib headers.
func TestSectionSnapshotEqualsFullParse(t *testing.T) {
	headers := []struct {
		name, head string
		blocks     []string
	}{
		{"unity", "Mono path[0] = 'C:/Games/RimWorld/RimWorldWin64_Data/Managed'\nRimWorld 1.6.4633 rev1261\n", unityBlocks(t)},
		{"hugslib", "Log uploaded on Friday\nLoaded mods:\nHarmony(brrainz.harmony)\nLog file contents:\nRimWorld 1.6.4633 rev1261\n", unityBlocks(t)},
		{"waylith", "=== Waylith log ===\nVersion:   1.7.4985.1269\n\n", waylithBlocks()},
	}
	for _, h := range headers {
		for seed := int64(1); seed <= 5; seed++ {
			rng := rand.New(rand.NewSource(seed))
			data := buildLog(rng, h.head, h.blocks, 25+rng.Intn(25))
			fd := &incrFeeder{p: NewSectionParser()}
			prev := 0
			for step, end := range cuts(rng, data) {
				fd.add(data[prev:end])
				prev = end
				got := fd.p.Snapshot(fd.pending)
				want, err := ParseSections(bytes.NewReader(data[:end]), nil, 0)
				if err != nil {
					t.Fatal(err)
				}
				if !reflect.DeepEqual(got, want) {
					t.Fatalf("%s seed %d step %d (%d bytes): snapshot differs from a full parse\n%s", h.name, seed, step, end, fileDiff(got, want))
				}
			}
		}
	}
}

// fileDiff names the first difference between two parsed files.
func fileDiff(a, b *File) string {
	if len(a.Entries) != len(b.Entries) {
		return fmt.Sprintf("entries %d, full %d", len(a.Entries), len(b.Entries))
	}
	for i := range a.Entries {
		if !reflect.DeepEqual(a.Entries[i], b.Entries[i]) {
			return fmt.Sprintf("entry %d:\n%+v\nfull:\n%+v", i, *a.Entries[i], *b.Entries[i])
		}
	}
	ca, cb := *a, *b
	ca.Entries, cb.Entries = nil, nil
	return fmt.Sprintf("%+v\nfull:\n%+v", ca, cb)
}
