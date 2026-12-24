package mcp_test

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/surface/mcp"
	"github.com/ToumanLin/RimArcho/internal/testkit"
)

func TestMain(m *testing.M) {
	// Jobs run on the test's App, where its fake games are (a child archo would not have them).
	mcp.JobCommand = nil
	os.Exit(m.Run())
}

// jobID reads the job id a long call returned.
func jobID(t *testing.T, out string) string {
	t.Helper()
	var j struct {
		ID    string `json:"job_id"`
		State string `json:"state"`
	}
	if json.Unmarshal([]byte(out), &j) != nil || j.ID == "" || j.State != "running" {
		t.Fatalf("no job started: %s", out)
	}
	return j.ID
}

// jobResult is a finished job's command output: what follows its job line.
func jobResult(t *testing.T, out string) string {
	t.Helper()
	line, rest, _ := strings.Cut(out, "\n")
	var j struct {
		State string `json:"state"`
	}
	if json.Unmarshal([]byte(line), &j) != nil || j.State == "running" {
		t.Fatalf("job not finished: %s", out)
	}
	return rest
}

// callJob calls a long tool, then waits for its job's result.
func callJob(t *testing.T, cs *sdk.ClientSession, name string, args map[string]any) (string, bool) {
	t.Helper()
	out, isErr := call(t, cs, name, args)
	if isErr {
		return out, isErr
	}
	id := jobID(t, out)
	for {
		out, isErr = call(t, cs, "job", map[string]any{"action": "status", "job_id": id})
		if !strings.Contains(out, `"state":"running"`) {
			return jobResult(t, out), isErr
		}
	}
}

// 20 §2 "MCP jobs": a test_run call returns a job id at once, while the game still runs; the
// job outlives that call, job status waits for it and then returns the command's own report,
// list shows it, and cancel stops a running job.
func TestRule20LongCallsReturnAJob(t *testing.T) {
	t.Parallel()
	e := testkit.New(t)
	e.AddEnv(false)
	e.MustRun("scan")
	e.App.GameProbe = func(string) *app.GameRun { return nil }
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	e.App.TestGameStart = func(cmd *exec.Cmd) error {
		var path string
		for i, arg := range cmd.Args {
			if arg == "-logfile" {
				path = cmd.Args[i+1]
			}
		}
		cmd.Env = append(os.Environ(), "ARCHO_MCP_TEST_LOG="+path, "ARCHO_MCP_TEST_SLEEP=1500ms")
		cmd.Path, cmd.Args = exe, []string{exe, "-test.run=^TestMCPGameHelper$"}
		return cmd.Start()
	}
	cs := connect(t, e)
	start := time.Now()
	out, isErr := call(t, cs, "test_run", map[string]any{"env": "main", "timeout_seconds": 10})
	if isErr || time.Since(start) > time.Second {
		t.Fatalf("test_run took %s: %s", time.Since(start), out)
	}
	id := jobID(t, out)
	if out, _ := call(t, cs, "job", map[string]any{"job_id": id, "wait_seconds": 0}); !strings.Contains(out, `"state":"running"`) {
		t.Fatalf("status at once: %s", out)
	}
	if out, _ := call(t, cs, "job", map[string]any{"action": "list"}); !strings.Contains(out, `"job_id":"`+id+`"`) {
		t.Fatalf("list: %s", out)
	}
	out, _ = call(t, cs, "job", map[string]any{"job_id": id})
	var r app.TestRunReport
	if report := jobResult(t, out); json.Unmarshal([]byte(report), &r) != nil || r.Status != "exited" || !strings.HasPrefix(report, "{\n  \"verdict\":") {
		t.Fatalf("finished job: %s", out)
	}
	out, _ = call(t, cs, "test_run", map[string]any{"env": "main", "timeout_seconds": 10})
	id = jobID(t, out)
	if out, isErr := call(t, cs, "job", map[string]any{"action": "cancel", "job_id": id}); !strings.Contains(out, `"state":"cancelled"`) || isErr {
		t.Fatalf("cancel: %s", out)
	}
	if out, isErr := call(t, cs, "job", map[string]any{"job_id": "j99"}); !isErr {
		t.Fatalf("an unknown job: %s", out)
	}
}

// 14 §1 "Hints": a job's refusal names the tool to call next, not an archo command.
func TestRule20JobRefusalNamesTheTool(t *testing.T) {
	t.Parallel()
	e := testkit.New(t)
	e.WriteFile(filepath.Join(e.Game, "Version.txt"), "1.7.5033 rev1153\n")
	e.WriteModsConfig("1.7.5033 rev1153", "ludeon.rimworld")
	e.AddEnv(false)
	e.MustRun("scan")
	e.App.GameProbe = func(string) *app.GameRun { return nil }
	out, isErr := callJob(t, connect(t, e), "test_run", map[string]any{"env": "main", "resident": true})
	if !isErr || !strings.Contains(out, "test_session action=start") || strings.Contains(out, "archo test session") {
		t.Fatalf("refusal: %s", out)
	}
}
