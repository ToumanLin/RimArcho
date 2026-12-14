package logs

import (
	"strings"
	"testing"
)

func rule06Parse(t *testing.T, text string) *File {
	t.Helper()
	f, err := Parse(strings.NewReader(text))
	if err != nil {
		t.Fatal(err)
	}
	return f
}

// 06 §1: engine status lines (shader fallback, XML Extensions statistics, Curl callback
// aborted, missing supported versions list) are no error cluster without an exception stack,
// but stay one with a stack.
func TestRule06StatusLinesExcludedWithoutStack(t *testing.T) {
	for _, msg := range []string{
		"Shader 'Camera+/Bordered': fallback shader 'Diffuse' not found",
		"[XML Extensions] 17555 total patch operations run in 199805ms, 4 failed",
		"Curl error 42: Callback aborted",
		"Mod Some Mod is missing supported versions list in About.xml",
	} {
		if Interesting(&Entry{Message: msg}) {
			t.Errorf("%q without a stack: an error cluster, want excluded", msg)
		}
		withStack := &Entry{Message: msg, Frames: []Frame{{Type: "Ns.T", Method: "M"}}}
		if !Interesting(withStack) {
			t.Errorf("%q with an exception stack: excluded, want an error cluster", msg)
		}
	}
}

// 06 §1: the SteamAPI.Init() warning every game writes when it starts without the Steam
// client (RimArcho's own direct start with Steam closed, 09 §2) is no error of the run, in
// the 1.7 log file's form with its caller stack and in the console form a direct start
// writes (release VM round 2026-12-14: Start and Can it run counted it as "1 error").
func TestRule06SteamInitWarningIsNoError(t *testing.T) {
	for name, text := range map[string]string{
		"log file": "=== Waylith log ===\nVersion:   1.7.5014.1195\n\n" +
			"2026-12-14 05:12:41.407  WARN [Verse] [Steamworks.NET] SteamAPI.Init() failed. Possible causes: Steam client not running, launched from outside Steam without steam_appid.txt in place\n" +
			"    at Verse.Log.Warning(String text) [0x19]\n" +
			"    at Verse.Steam.SteamManager.InitIfNeeded() [0x75]\n" +
			"    at RimWorldWaylith.Program.Main(String[] args) [0x43]\n" +
			"2026-12-14 05:16:39.349  INFO Log closed.\n",
		"console": "=== Waylith log ===\nVersion:   1.7.5028.893\n\n" +
			"05:24:31  WARN [Steamworks.NET] SteamAPI.Init() failed. Possible causes: Steam client not running\n" +
			"05:24:32  INFO Vulkan loader: bundled\n",
	} {
		if cs := Clusters(rule06Parse(t, text)); len(cs) != 0 {
			t.Errorf("%s: %d clusters (%q), want none", name, len(cs), cs[0].First.Message)
		}
	}
	// Steam's warning next to a real exception stack still counts.
	withStack := &Entry{Message: "[Steamworks.NET] SteamAPI.Init() failed.", Level: "WARN", Frames: []Frame{{Type: "Ns.T", Method: "M"}}}
	if !Interesting(withStack) {
		t.Error("with an exception stack: excluded, want an error cluster")
	}
}

// 06 §1: in a 1.7 log only WARN, WARNING, ERROR, FATAL, CRITICAL and CRIT (the crash
// handler's level) count; INFO, DEBUG and TRACE never form error clusters, whatever their words.
func TestRule06WaylithLevels(t *testing.T) {
	for lvl, want := range map[string]bool{"WARN": true, "WARNING": true, "ERROR": true, "FATAL": true, "CRITICAL": true, "CRIT": true,
		"INFO": false, "DEBUG": false, "TRACE": false} {
		e := &Entry{Message: "Exception: something failed", Level: lvl}
		if got := Interesting(e); got != want {
			t.Errorf("level %s: interesting %v, want %v", lvl, got, want)
		}
	}
}

// 06 §1: lines longer than 4 KiB are cut; `Rethrow as`, `--- End of`, `Object name: ` and
// `Actual value was ` lines continue the entry; a `(Filename: ` line or a blank line ends it.
// 06 §1: a 1.7 crash is an error of the run, never informational: the crash handler's
// "!!!CRASH!!!" line and its "CRIT [Crash] === CRASH ===" block are exception clusters, and
// the block's message carries the exception that stopped the game (Linux VM round 12-10: a
// missing libxcb-xinput.so.0 was reported as "no errors").
func TestRule06CrashIsAnError(t *testing.T) {
	f := rule06Parse(t, "=== Waylith log ===\n"+
		"Version:   1.7.5028.893\n\n"+
		"2026-12-10 08:21:00.795 ERROR [Vulkan] !!!CRASH!!!\n"+
		"    at RimWorldWaylith.Program.Main(String[] args) [0x216]\n"+
		"2026-12-10 08:21:00.797  CRIT [Crash] === CRASH ===\n"+
		"System.DllNotFoundException: Unable to load shared library 'libxcb-xinput.so.0' or one of its dependencies.\n"+
		"/game/libxcb-xinput.so.0: cannot open shared object file: No such file or directory\n"+
		"\n"+
		"   at Waylith.Windowing.Backends.X11.Interop.XcbInput.XiQueryDevice(IntPtr connection, UInt16 deviceId) in Waylith.Windowing.dll:token 0x6001f95+0x0\n"+
		"   at RimWorldWaylith.Program.Main(String[] args) in RimWorld.dll:token 0x600004a+0x216\n")
	cs := Clusters(f)
	if len(cs) != 2 {
		t.Fatalf("clusters %d, want 2 (the marker and the crash)", len(cs))
	}
	for _, c := range cs {
		if c.Class != ClassException || Informational(c.Class) {
			t.Errorf("%q: class %s, want %s", c.First.Message, c.Class, ClassException)
		}
	}
	if m := cs[1].First.Message; !strings.HasPrefix(m, "=== CRASH === System.DllNotFoundException: ") {
		t.Errorf("crash message %q: want the exception after the header", m)
	}
}

func TestRule06EntryBoundaries(t *testing.T) {
	long := "Could not load something " + strings.Repeat("x", 6000)
	text := long + "\n" +
		"System.ObjectDisposedException: gone\n" +
		"Object name: 'thing'\n" +
		"Actual value was 3.\n" +
		"Rethrow as InvalidOperationException: wrapped\n" +
		"--- End of inner exception stack trace ---\n" +
		"(Filename: C:/x.cpp Line: 1)\n" +
		"Exception in second\n" +
		"\n" +
		"Exception in third\n"
	f := rule06Parse(t, text)
	if len(f.Entries) != 4 {
		var ms []string
		for _, e := range f.Entries {
			ms = append(ms, e.Message[:min(len(e.Message), 40)])
		}
		t.Fatalf("%d entries %q, want 4", len(f.Entries), ms)
	}
	if n := len(f.Entries[0].Message); n > 4096 {
		t.Errorf("first message is %d bytes, want at most 4096", n)
	}
	e := f.Entries[1]
	if len(e.Extra) < 4 {
		t.Errorf("continuations %q: want Object name, Actual value, Rethrow as, End of", e.Extra)
	}
	if f.Entries[2].Message != "Exception in second" || f.Entries[3].Message != "Exception in third" {
		t.Errorf("entries after (Filename: and a blank line: %q, %q", f.Entries[2].Message, f.Entries[3].Message)
	}
}

// 06 §1 clustering, 06 §9 B4: the same exception repeated 500 times is one cluster x500
// that records only its first 5 line numbers; clusters are numbered E1, E2 … by first
// appearance; paths, hex addresses and numbers do not split a cluster.
func TestRule06RepeatsAreOneCluster(t *testing.T) {
	var b strings.Builder
	b.WriteString("Exception first kind\n\n")
	for i := 0; i < 500; i++ {
		b.WriteString("Exception at C:\\Games\\Mods\\" + itoa(i) + "\\x.xml in 0x7f" + itoa(i) + "ab item " + itoa(i) + "\n\n")
	}
	cs := Clusters(rule06Parse(t, b.String()))
	if len(cs) != 2 {
		t.Fatalf("%d clusters, want 2", len(cs))
	}
	if cs[0].ID != "E1" || cs[0].First.Message != "Exception first kind" || cs[1].ID != "E2" {
		t.Errorf("IDs %s %s: want E1 for the first appearance", cs[0].ID, cs[1].ID)
	}
	if cs[1].Count != 500 || len(cs[1].Lines) != 5 {
		t.Errorf("count %d, %d line numbers; want 500 and 5", cs[1].Count, len(cs[1].Lines))
	}
}

// 06 §1 categories: mod-report, other and noise are informational; the rest are problems.
// 06 §2: game namespaces are the fixed list Verse., RimWorld., System., UnityEngine.,
// HarmonyLib., Mono., Unity., MonoMod., Ionic., LudeonTK., Steamworks., Waylith., Brutal.,
// RimWorldWaylith.
func TestRule06InformationalAndGameNamespaces(t *testing.T) {
	for _, c := range Classes {
		want := c == ClassModReport || c == ClassOther || c == ClassNoise
		if Informational(c) != want {
			t.Errorf("Informational(%s) = %v, want %v", c, !want, want)
		}
	}
	for _, ns := range []string{"Verse.", "RimWorld.", "System.", "UnityEngine.", "HarmonyLib.", "Mono.", "Unity.", "MonoMod.", "Ionic.", "LudeonTK.", "Steamworks.", "Waylith.", "Brutal.", "RimWorldWaylith."} {
		if !GameNamespace(ns + "X") {
			t.Errorf("%sX is not a game namespace", ns)
		}
	}
	for _, ns := range []string{"VanillaExpanded.X", "RimWorldMod.X", "Harmony.X"} {
		if GameNamespace(ns) {
			t.Errorf("%s is a game namespace", ns)
		}
	}
}
