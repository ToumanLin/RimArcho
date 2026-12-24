package mcp

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/cmds"
)

// MCP jobs (20 §2): a long call (a test run, a resident session's start) returns a job id at
// once, and `job` reads it, waiting up to JobWaitMax for it to finish. A job is its CLI command
// in a child archo process: it outlives the request that started it, does not hold the
// server's lock, and is cancelled by killing it (a test game dies with the archo that started
// it). Jobs live as long as the server; a resident session started by one ends with it.

// jobMarker and jobControl start argv that a tool turns into a job, or a job call.
const (
	jobMarker  = "\x00job"
	jobControl = "\x00job-control"
)

// JobWaitMax bounds a job call's wait, under the ~60 s some clients allow a call.
const JobWaitMax = 50 * time.Second

// JobCommand builds a job's child process. nil runs jobs in this process instead, on the
// server's App (tests, whose fake games live there); cancelling one cancels its context.
var JobCommand = func(home string, argv []string) *exec.Cmd {
	exe, err := os.Executable()
	if err != nil {
		exe = "archo"
	}
	cmd := exec.Command(exe, argv...)
	cmd.Env = append(app.ChildEnv(home), cmds.OwnerEnvVar+"="+strconv.Itoa(os.Getpid()))
	hideWindow(cmd)
	return cmd
}

type job struct {
	ID      string    `json:"job_id"`
	Command string    `json:"command"`
	State   string    `json:"state"` // running, done, failed, cancelled
	Started time.Time `json:"started"`
	Seconds float64   `json:"seconds"`
	Exit    *int      `json:"exit_code,omitempty"`
	cmd     *exec.Cmd
	out     bytes.Buffer // the command's output: its report
	log     bytes.Buffer // its progress lines (stderr)
	done    chan struct{}
	cancel  bool
	stop    context.CancelFunc // an in-process job's
	argv    []string
	env     string
}

type jobTable struct {
	mu   sync.Mutex
	next int
	jobs map[string]*job
}

// tail is the job's latest progress line.
func (j *job) tail() string {
	lines := strings.Split(strings.TrimSpace(j.log.String()), "\n")
	return strings.TrimPrefix(lines[len(lines)-1], "progress: ")
}

func (s *Server) startJob(env string, argv []string) (*sdk.CallToolResult, any, error) {
	child := argv
	if env != "" {
		env = s.app.ResolveEnvName(env)
		child = append(slices.Clone(argv), "--env", env)
	}
	s.jobs.mu.Lock()
	defer s.jobs.mu.Unlock()
	if s.jobs.jobs == nil {
		s.jobs.jobs = map[string]*job{}
	}
	s.jobs.next++
	j := &job{ID: fmt.Sprintf("j%d", s.jobs.next), Command: "archo " + strings.Join(child, " "), State: "running",
		Started: time.Now(), done: make(chan struct{}), argv: argv, env: env}
	if JobCommand == nil {
		s.jobs.jobs[j.ID] = j
		s.runInProcess(j)
		return s.jobStarted(j)
	}
	j.cmd = JobCommand(s.app.Home, child)
	j.cmd.Stdout, j.cmd.Stderr = syncWriter{&s.jobs.mu, &j.out}, syncWriter{&s.jobs.mu, &j.log}
	if err := j.cmd.Start(); err != nil {
		return textResult("error: start job: "+err.Error()+"\n", true), nil, nil
	}
	tieJob(j.cmd.Process.Pid)
	s.jobs.jobs[j.ID] = j
	go func() {
		err := j.cmd.Wait()
		s.jobs.mu.Lock()
		code := j.cmd.ProcessState.ExitCode()
		j.Exit = &code
		var exitErr *exec.ExitError
		switch {
		case j.cancel:
			j.State = "cancelled"
		case err == nil || errors.As(err, &exitErr):
			j.State = "done" // its exit code says how the command went, as the CLI's does
		default:
			j.State = "failed"
			fmt.Fprintf(&j.log, "%v\n", err)
		}
		j.Seconds = time.Since(j.Started).Seconds()
		s.jobs.mu.Unlock()
		close(j.done)
	}()
	return s.jobStarted(j)
}

func (s *Server) jobStarted(j *job) (*sdk.CallToolResult, any, error) {
	read := "job action=status job_id=" + j.ID
	if s.grouped {
		read = callForm("job", []cmds.CallArg{{Name: "action", Value: "status"}, {Name: "job_id", Value: j.ID}})
	}
	b, _ := json.Marshal(map[string]any{"job_id": j.ID, "state": "running", "command": j.Command,
		"next": fmt.Sprintf("%s (waits up to %d s for the result)", read, int(JobWaitMax.Seconds()))})
	return textResult(string(b)+"\n", false), nil, nil
}

// runInProcess runs an in-process job on the server's App (JobCommand nil). Called with the
// table locked.
func (s *Server) runInProcess(j *job) {
	ctx, stop := context.WithCancel(context.Background())
	j.stop = stop
	ctx = cmds.WithProgress(ctx, func(line string) { syncWriter{&s.jobs.mu, &j.log}.Write([]byte(line + "\n")) })
	go func() {
		out, code := s.executeContext(ctx, j.env, j.argv)
		s.jobs.mu.Lock()
		j.out.WriteString(out)
		j.Exit = &code
		j.State = "done"
		if j.cancel {
			j.State = "cancelled"
		}
		j.Seconds = time.Since(j.Started).Seconds()
		s.jobs.mu.Unlock()
		stop()
		close(j.done)
	}()
}

type syncWriter struct {
	mu *sync.Mutex
	b  *bytes.Buffer
}

func (w syncWriter) Write(p []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.b.Write(p)
}

func textResult(text string, isErr bool) *sdk.CallToolResult {
	return &sdk.CallToolResult{Content: []sdk.Content{&sdk.TextContent{Text: text}}, IsError: isErr}
}

// jobCall answers the job tool: status (waits), list, cancel.
func (s *Server) jobCall(ctx context.Context, argv []string) (*sdk.CallToolResult, any, error) {
	action, id, wait := argv[0], argv[1], JobWaitMax
	if n, err := strconv.Atoi(argv[2]); err == nil && n >= 0 {
		wait = min(time.Duration(n)*time.Second, JobWaitMax)
	}
	if action == "list" {
		s.jobs.mu.Lock()
		list := []map[string]any{}
		for _, j := range s.jobs.jobs {
			list = append(list, j.view())
		}
		s.jobs.mu.Unlock()
		slices.SortFunc(list, func(x, y map[string]any) int { return strings.Compare(x["job_id"].(string), y["job_id"].(string)) })
		b, _ := json.Marshal(list)
		return textResult(string(b)+"\n", false), nil, nil
	}
	s.jobs.mu.Lock()
	j := s.jobs.jobs[id]
	s.jobs.mu.Unlock()
	if j == nil {
		return textResult(fmt.Sprintf("error: no job %q (job action=list)\n", id), true), nil, nil
	}
	switch action {
	case "cancel":
		s.jobs.mu.Lock()
		running := j.State == "running"
		if running {
			j.cancel = true
			if j.stop != nil {
				j.stop()
			} else {
				j.cmd.Process.Kill()
			}
		}
		s.jobs.mu.Unlock()
		if running {
			<-j.done
			if len(j.argv) >= 3 && j.argv[0] == "test" && j.argv[1] == "session" && j.argv[2] == "start" {
				// The session outlives its start: stop it too.
				s.executeContext(ctx, j.env, []string{"test", "session", "stop"})
			}
		}
	case "status":
		end := time.After(wait)
		tick := time.NewTicker(100 * time.Millisecond) // not scheduled: a call's poll of its job
		defer tick.Stop()
	wait:
		for {
			select {
			case <-j.done:
				break wait
			case <-ctx.Done():
				break wait
			case <-end:
				break wait
			case <-tick.C:
				// The job's latest line names the step in the call's progress notifications.
				if f := cmds.ProgressOf(ctx); f != nil {
					s.jobs.mu.Lock()
					line := j.tail()
					s.jobs.mu.Unlock()
					if line != "" {
						f(line)
					}
				}
			}
		}
	default:
		return textResult(fmt.Sprintf("error: job: unknown action %q (status, list, cancel)\n", action), true), nil, nil
	}
	s.jobs.mu.Lock()
	v := j.view()
	text, ended := "", j.State != "running"
	if ended {
		// A finished job: its line, then the command's own output as the CLI prints it (13 §1.1).
		text = j.out.String()
		if strings.TrimSpace(text) == "" || *j.Exit != 0 && j.tail() != "" && !strings.HasPrefix(strings.TrimSpace(text), "{") {
			text += j.tail() + "\n"
		}
	}
	failed := j.State == "failed" || j.State == "done" && *j.Exit != 0 // a cancel asked for is no error
	s.jobs.mu.Unlock()
	b, _ := json.Marshal(v)
	if t := strings.TrimSpace(text); !strings.HasPrefix(t, "{") && !strings.HasPrefix(t, "[") {
		text = cmds.MCPHintsIn(ctx, text) // a refusal names the tool to call; a JSON report stays as it is
	}
	return textResult(string(b)+"\n"+text, failed), nil, nil
}

// view is a job's line in the job tool's answers.
func (j *job) view() map[string]any {
	v := map[string]any{"job_id": j.ID, "state": j.State, "command": j.Command, "started": j.Started.UTC().Format(time.RFC3339)}
	if j.State == "running" {
		v["seconds"] = int(time.Since(j.Started).Seconds())
		if p := j.tail(); p != "" {
			v["progress"] = p
		}
		return v
	}
	v["seconds"] = int(j.Seconds)
	v["exit_code"] = *j.Exit
	return v
}

// JobIn is the job tool's arguments.
type JobIn struct {
	Action      string `json:"action,omitempty" jsonschema:"status (default; waits), list, cancel"`
	JobID       string `json:"job_id,omitempty" jsonschema:"from test_run or test_session start"`
	WaitSeconds *int   `json:"wait_seconds,omitempty" jsonschema:"status: wait up to this long, at most 50 (default 50)"`
}

func JobArgv(in JobIn) []string {
	action := in.Action
	if action == "" {
		action = "status"
	}
	wait := ""
	if in.WaitSeconds != nil {
		wait = strconv.Itoa(*in.WaitSeconds)
	}
	return []string{jobControl, action, in.JobID, wait}
}

// TestSessionIn is test_session's arguments.
type TestSessionIn struct {
	Env         string `json:"env,omitempty" jsonschema:"Game Config (default: current)"`
	Action      string `json:"action" jsonschema:"start (a job), list, stop, or a read-only query: state, mods, defs, errors"`
	Plan        string `json:"plan,omitempty" jsonschema:"start: plan (default current)"`
	IdleMinutes int    `json:"idle_minutes,omitempty" jsonschema:"start: end after this idle time (default 30)"`
	Visible     bool   `json:"visible,omitempty" jsonschema:"start: show the window"`
}

func TestSessionArgv(in TestSessionIn) []string {
	switch in.Action {
	case "start":
		b := argv("test", "session", "start").pos(in.Plan).flag("visible", in.Visible)
		if in.IdleMinutes > 0 {
			b.str("idle", fmt.Sprintf("%dm", in.IdleMinutes))
		}
		return append([]string{jobMarker}, b.flag("json", true).a...)
	case "list":
		return []string{"test", "session", "list", "--json"}
	case "stop":
		return []string{"test", "session", "stop", "--json"}
	case "state", "mods", "defs", "errors":
		return []string{"test", "query", in.Action}
	}
	return unknown("test_session", in.Action)
}
