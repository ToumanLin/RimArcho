package view

import (
	"strings"
	"testing"
	"time"

	"github.com/ToumanLin/RimArcho/internal/app"
)

// 16 §2.16 (subscription results): the failure reasons are grouped one line each, never with
// the "failed:" a recorded reason starts with, for Workshop and non-Workshop items alike.
func TestRule16216FSubscriptionReasonsWithoutFailedPrefix(t *testing.T) {
	SetLang("en")
	task := app.Task{Kind: TaskSubscribe, Lane: app.LaneSelf, State: app.TaskFailed, Total: 3, Done: 3, Items: []app.TaskItem{
		{Ref: "git:https://example.invalid/a.git", Name: "Git Mod", State: app.ItemFail, Why: "failed: the repository cannot be reached"},
		{Ref: "git:https://example.invalid/b.git", Name: "Git Mod 2", State: app.ItemFail, Why: "failed: the repository cannot be reached"},
		{Ref: "ws:7", Name: "Workshop Mod", State: app.ItemFail, Why: "failed: Steam refused the download"},
	}}
	r := BuildTasks([]app.Task{task}, time.Now()).Rows[0]
	if strings.Contains(r.Say, "failed:") || strings.Count(r.Say, "the repository cannot be reached") != 1 {
		t.Fatalf("summary %q", r.Say)
	}
}
