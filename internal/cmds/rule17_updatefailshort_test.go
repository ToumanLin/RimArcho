package cmds_test

import (
	"context"
	"errors"
	"net"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/netcfg"
	"github.com/ToumanLin/RimArcho/internal/testkit"
	"github.com/ToumanLin/RimArcho/internal/view"
)

// TestRule17UpdateCheckFailureIsShort: 17 §5.1, decision 2026-12-11 Q3: a failed GitHub
// release lookup says "GitHub release lookup failed" (in the interface's language) where the
// player reads it, `archo update`, the check task's line and so the status line, never Go's
// `release lookup: Get "https://…": dial tcp …`; the raw error stays behind it, to copy: in
// the task's details and on the `detail:` line of `archo update --check`.
func TestRule17UpdateCheckFailureIsShort(t *testing.T) {
	e := testkit.New(t)
	a := e.App
	a.SelfVersion, a.SelfUpdateAPI = "1.1.12", "http://127.0.0.1:9"
	const raw = "dial tcp 127.0.0.1:9: connectex: No connection could be made because the target machine actively refused it."
	base := &http.Transport{DialContext: func(context.Context, string, string) (net.Conn, error) { return nil, errors.New(raw) }}
	a.HTTP = &http.Client{Transport: netcfg.New(base)}
	t.Cleanup(func() { netcfg.Configure(netcfg.Settings{}) })
	netcfg.Configure(netcfg.Settings{Proxy: "off", Fallback: "off"})
	for k, v := range map[string]string{"cfg:updates.source": "github", "cfg:network.proxy": "off", "cfg:network.fallback": "off"} {
		if err := a.Store.SetMeta(k, v); err != nil {
			t.Fatal(err)
		}
	}

	// archo update: the few words
	got, _ := e.Run("update")
	if !strings.Contains(got, "cannot check for updates: GitHub release lookup failed") || strings.Contains(got, `Get "`) || strings.Contains(got, "dial tcp") {
		t.Errorf("archo update says:\n%s", got)
	}
	// archo update --check: the few words, and the raw error on its own line to copy
	out, _ := e.Run("update", "--check")
	if !strings.Contains(out, "github: failed: GitHub release lookup failed") || !strings.Contains(out, "detail:") || !strings.Contains(out, raw) {
		t.Errorf("update --check lacks the short failure or its detail:\n%s", out)
	}

	// the check task: its line is the few words, its details the raw error
	ts := app.OpenTasks("")
	ts.Source = view.Source
	ended := make(chan app.Task, 1)
	ts.Ended = func(t app.Task) { ended <- t }
	ts.EnqueueSelf(app.Task{Kind: view.TaskSelfCheck, Obj: "RimArcho"}, func(string) (string, error) {
		_, _, err := a.CheckSelfUpdate(context.Background())
		return "", err
	})
	var task app.Task
	select {
	case task = <-ended:
	case <-time.After(30 * time.Second):
		t.Fatal("the check task did not end")
	}
	if task.State != app.TaskFailed || !strings.HasPrefix(task.Result, "GitHub release lookup failed") || !strings.Contains(task.Detail, raw) {
		t.Fatalf("task %s: result %q, detail %q", task.State, task.Result, task.Detail)
	}
	for _, lang := range []struct{ code, short string }{{"en", "GitHub release lookup failed"}, {"zh", ""}} {
		view.SetLang(lang.code)
		if lang.short == "" {
			lang.short = view.T("GitHub release lookup failed")
			if lang.short == "GitHub release lookup failed" {
				t.Fatal("zh has no words for the short failure")
			}
		}
		row := view.BuildTasks([]app.Task{task}, time.Now()).Rows[0]
		if !strings.HasPrefix(row.Line, lang.short) || strings.Contains(row.Line, "dial tcp") || strings.Contains(row.Line, `Get "`) {
			t.Errorf("%s: the task's line %q", lang.code, row.Line)
		}
		if !strings.Contains(view.TaskStatus(row), lang.short) {
			t.Errorf("%s: the status line %q", lang.code, view.TaskStatus(row))
		}
		if !strings.Contains(row.Detail, raw) {
			t.Errorf("%s: the task's details %q lack the raw error", lang.code, row.Detail)
		}
	}
	view.SetLang("en")
	// a task that did not fail has no details
	task.State = app.TaskDone
	if d := view.BuildTasks([]app.Task{task}, time.Now()).Rows[0].Detail; d != "" {
		t.Errorf("a done task shows details %q", d)
	}
}
