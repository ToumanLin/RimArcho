package main

import (
	"bytes"
	"os"
	"os/exec"
	"strings"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/testkit/hide"
)

// TestMain runs archo's main itself, as `archo version`, when a test asks for it.
func TestMain(m *testing.M) {
	if os.Getenv("RULE17_RUN_MAIN") != "" {
		os.Args = []string{"archo", "version"}
		main()
	}
	os.Exit(m.Run())
}

// 17 §7.5: ARCHO_MEMSTATS=1 makes archo print its process memory on stderr before it exits;
// without it nothing is added.
func TestRule17MemStatsBeforeExit(t *testing.T) {
	run := func(memstats string) (string, string) {
		cmd := hide.Cmd(exec.Command(os.Args[0], "-test.run=^$"))
		cmd.Env = append(os.Environ(), "RULE17_RUN_MAIN=1", "RIMARCHO_HOME="+t.TempDir(), "ARCHO_MEMSTATS="+memstats)
		var out, errOut bytes.Buffer
		cmd.Stdout, cmd.Stderr = &out, &errOut
		if err := cmd.Run(); err != nil {
			t.Fatalf("archo version: %v\n%s", err, errOut.String())
		}
		return out.String(), errOut.String()
	}
	out, errOut := run("1")
	if !strings.Contains(errOut, "memstats: working set") || strings.Contains(out, "memstats") {
		t.Errorf("with ARCHO_MEMSTATS=1: stdout %q, stderr %q; want the memory line on stderr", out, errOut)
	}
	if _, errOut := run(""); strings.Contains(errOut, "memstats") {
		t.Errorf("without ARCHO_MEMSTATS: stderr %q", errOut)
	}
}
