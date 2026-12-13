package view

import (
	"fmt"
	"strings"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/finding"
	"github.com/ToumanLin/RimArcho/internal/logs"
)

// crashProblems are the last run's problems for a native Linux 1.7 game's crash at start for
// a missing lib, read from the crash handler's lines as the log reader reads them; the
// claims as app's toFinding writes them.
func crashProblems(t *testing.T, lib string) []*app.Problem {
	t.Helper()
	f, err := logs.Parse(strings.NewReader("=== Waylith log ===\n" +
		"Version:   1.7.5028.893\n\n" +
		"2026-12-10 08:21:00.795 ERROR [Vulkan] !!!CRASH!!!\n" +
		"    at RimWorldWaylith.Program.Main(String[] args) [0x216]\n" +
		"2026-12-10 08:21:00.797  CRIT [Crash] === CRASH ===\n" +
		"System.DllNotFoundException: Unable to load shared library '" + lib + "' or one of its dependencies.\n" +
		"/game/" + lib + ": cannot open shared object file: No such file or directory\n\n" +
		"   at Waylith.Windowing.Backends.X11.Interop.XcbInput.XiQueryDevice(IntPtr connection, UInt16 deviceId) in Waylith.Windowing.dll:token 0x6001f95+0x0\n"))
	if err != nil {
		t.Fatal(err)
	}
	var ps []*app.Problem
	for _, c := range logs.Clusters(f) {
		msg := c.First.Message
		if len(msg) > 160 {
			msg = msg[:157] + "..."
		}
		ps = append(ps, runProblem(c.Class, finding.Error, fmt.Sprintf("log:%s x%d: %s", c.ID, c.Count, msg), finding.Possible))
	}
	return ps
}

// TestRule16MissingLibraryCrashNamesThePackage: when the last run crashed with a
// DllNotFoundException for libxcb-xinput.so.0, the crash's explanation adds one sentence,
// install the system package libxcb-xinput0 (with the apt command), wherever the crash shows:
// Can it run's item and its last-run block, and the Launch page's problem line, which it
// heads. Another missing library adds nothing (16 §2.3, §2.4; 06 §1).
func TestRule16MissingLibraryCrashNamesThePackage(t *testing.T) {
	defer SetLang("en")
	for lang, fix := range map[string]string{
		"en": "Install the system package libxcb-xinput0, for example: sudo apt install libxcb-xinput0",
		"ru": "Установите системный пакет libxcb-xinput0, например: sudo apt install libxcb-xinput0",
	} {
		SetLang(lang)
		n := lastRunNeed(T("Unknown source"), crashProblems(t, "libxcb-xinput.so.0"), "", false)
		if mid := Fragment(fix); !strings.HasSuffix(n.Why, T("; ")+mid) || !strings.Contains(n.Text, mid) || strings.Count(n.Why, mid) != 1 { // mid-line: lowered (GitHub #78)
			t.Errorf("%s: Can it run's item %q", lang, n.Why)
		}
		n.Section = SectionRun
		r := runSummary([]Need{n}, func(string) string { return "" })
		if len(r.Mods) != 1 || r.Mods[0].Means != fix {
			t.Errorf("%s: last-run block %+v", lang, r.Mods)
		}
		other := Need{code: app.LaunchChecks[0].Code, Counted: true, Group: GroupList, Title: "Core is not in the list"}
		if h := launchHint([]Need{other, n}); h == nil || h.Text != fix || h.Why == "" {
			t.Errorf("%s: Launch page %+v", lang, h)
		}
	}
	SetLang("en")
	n := lastRunNeed("Unknown source", crashProblems(t, "libvulkan.so.1"), "", false)
	if n.runFix != "" || strings.Contains(n.Why, "install") {
		t.Errorf("another library: %q", n.Why)
	}
	if h := launchHint([]Need{n}); h != nil {
		t.Errorf("another library heads the Launch page: %+v", h)
	}
}
