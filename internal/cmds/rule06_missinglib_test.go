package cmds_test

import (
	"strings"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/testkit"
)

// crashLog is a native Linux 1.7 game's crash at start, as RimWorld 1.7's crash handler
// writes it, for a missing lib (Linux VM round 2026-12-10: libxcb-xinput.so.0).
func crashLog(lib string) string {
	return "=== Waylith log ===\n" +
		"Version:   1.7.5028.893\n\n" +
		"2026-12-10 08:21:00.795 ERROR [Vulkan] !!!CRASH!!!\n" +
		"    at RimWorldWaylith.Program.Main(String[] args) [0x216]\n" +
		"2026-12-10 08:21:00.797  CRIT [Crash] === CRASH ===\n" +
		"System.DllNotFoundException: Unable to load shared library '" + lib + "' or one of its dependencies.\n" +
		"/game/" + lib + ": cannot open shared object file: No such file or directory\n" +
		"\n" +
		"   at Waylith.Windowing.Backends.X11.Interop.XcbInput.XiQueryDevice(IntPtr connection, UInt16 deviceId) in Waylith.Windowing.dll:token 0x6001f95+0x0\n" +
		"   at RimWorldWaylith.Program.Main(String[] args) in RimWorld.dll:token 0x600004a+0x216\n"
}

// TestRule06MissingLibraryCrashNamesThePackage: a 1.7 crash that is a DllNotFoundException
// for libxcb-xinput.so.0 says to install the system package libxcb-xinput0 (with the apt
// command): `archo log` under the crash's line and `archo log --cluster` as a detail. Only
// that library: another missing library gets no package (06 §1; Ubuntu 24.04 minimal lacks it).
func TestRule06MissingLibraryCrashNamesThePackage(t *testing.T) {
	t.Parallel()
	e := testkit.New(t)
	e.HarmonyLogFixture() // a Game Config and a scanned library
	const fix = "install the system package libxcb-xinput0, for example with: sudo apt install libxcb-xinput0"
	text := crashLog("libxcb-xinput.so.0")
	out := e.MustRun("log", "--text", text)
	if !strings.Contains(out, "=== CRASH === System.DllNotFoundException") || !strings.Contains(out, fix) {
		t.Fatalf("archo log lacks the crash or its fix:\n%s", out)
	}
	if strings.Count(out, fix) != 1 {
		t.Errorf("the fix is not under the crash's line alone:\n%s", out)
	}
	if one := e.MustRun("log", "--text", text, "--cluster", "E2"); !strings.Contains(one, "detail: "+fix) {
		t.Errorf("archo log --cluster E2 lacks the fix:\n%s", one)
	}
	if other := e.MustRun("log", "--text", crashLog("libvulkan.so.1")); strings.Contains(other, "install the system package") {
		t.Errorf("another library got a package:\n%s", other)
	}
}
