package cli

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/cmds"
	"github.com/ToumanLin/RimArcho/internal/testkit"
)

// 13 §4.1: `archo gui` hands over to the GUI program beside it, with this data folder and
// Game Config, and returns without waiting for the window to close.
func TestRule13GUIHandOverReturns(t *testing.T) {
	dir := t.TempDir()
	got, release, done := filepath.Join(dir, "got.txt"), filepath.Join(dir, "release"), filepath.Join(dir, "done")
	// The stand-in GUI records what it was given, then runs until the test releases it (at
	// most about 30 s), and marks that it ended.
	sib := filepath.Join(dir, "gui.sh")
	script := "#!/bin/sh\necho \"$RIMARCHO_HOME $*\" > \"" + got + ".tmp\"\nmv \"" + got + ".tmp\" \"" + got + "\"\n" +
		"n=0\nwhile [ ! -f \"" + release + "\" ] && [ $n -lt 300 ]; do sleep 0.1; n=$((n+1)); done\ntouch \"" + done + "\"\n"
	if runtime.GOOS == "windows" {
		sib = filepath.Join(dir, "gui.bat")
		script = "@echo off\r\necho %RIMARCHO_HOME% %*> \"" + got + ".tmp\"\r\nmove /y \"" + got + ".tmp\" \"" + got + "\" >nul\r\n" +
			"set n=0\r\n:wait\r\nif exist \"" + release + "\" goto end\r\nset /a n+=1\r\nif %n% geq 30 goto end\r\nping -n 2 127.0.0.1 >nul\r\ngoto wait\r\n:end\r\necho done> \"" + done + "\"\r\n"
	}
	if err := os.WriteFile(sib, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	home := filepath.Join(dir, "home")
	if err := handOver(&app.App{Home: home, EnvName: "main"}, sib); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(done); err == nil {
		t.Error("handOver waited for the GUI program to end")
	}
	var b []byte
	for deadline := time.Now().Add(10 * time.Second); time.Now().Before(deadline); time.Sleep(20 * time.Millisecond) {
		if b, _ = os.ReadFile(got); len(b) > 0 {
			break
		}
	}
	if s := strings.TrimSpace(string(b)); s != home+" --env main" {
		t.Errorf("the GUI program got %q, want %q", s, home+" --env main")
	}
	// Release the stand-in and let it end before the temp folder goes.
	if err := os.WriteFile(release, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	for deadline := time.Now().Add(10 * time.Second); time.Now().Before(deadline); time.Sleep(20 * time.Millisecond) {
		if _, err := os.Stat(done); err == nil {
			break
		}
	}
	time.Sleep(50 * time.Millisecond)
}

// 13 §4.1: --open-plan <name> runs one command on another plan without changing the
// current plan.
func TestRule13OpenPlanLeavesCurrentPlan(t *testing.T) {
	e := testkit.New(t)
	e.AddEnv(false)
	e.MustRun("scan")
	e.MustRun("plan", "new", "other")
	t.Setenv("RIMARCHO_HOME", e.Home)
	var out, errOut strings.Builder
	if code := Run([]string{"--open-plan", "other", "status"}, &out, &errOut); code != cmds.ExitOK || !strings.Contains(out.String(), "plan: plan:other") {
		t.Fatalf("--open-plan other status: exit %d\n%s%s", code, out.String(), errOut.String())
	}
	if list := e.MustRun("plan", "list"); !strings.Contains(list, "plan:default  1 active  1 version  never played  [current]") {
		t.Errorf("--open-plan changed the current plan:\n%s", list)
	}
}
