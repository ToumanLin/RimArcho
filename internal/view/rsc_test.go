package view

import (
	"errors"
	"strings"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/app"
)

// TestRule16RSCDownloadError: a failed download of RSC says how much is kept, or what may
// help, never the bare error (16 §2.16).
func TestRule16RSCDownloadError(t *testing.T) {
	if s := RSCError(&app.ConnectorDownloadError{Err: app.ErrConnectorIntegrity}); !strings.Contains(s, "rejected") {
		t.Fatal(s)
	}
	if s := RSCError(&app.ConnectorDownloadError{ManualURL: "https://example.org/file", Refused: "RimArcho.Workshop-win-x64.exe", Err: errors.New("failed")}); !strings.Contains(s, "rejected") {
		t.Fatal(s) // a wrong file beside RimArcho.exe is named, not asked for again
	}
	if s := RSCError(&app.ConnectorDownloadError{ManualURL: "https://example.org/file", Err: errors.New("failed")}); !strings.Contains(s, "beside") {
		t.Fatal(s)
	}
	why := errors.New("HTTP 503")
	kept := RSCError(&app.ConnectorDownloadError{Done: 10 << 20, Total: 50 << 20, Err: why})
	if !strings.Contains(kept, "10.0 MB of 50.0 MB") {
		t.Error(kept)
	}
	if none := RSCError(&app.ConnectorDownloadError{Err: why}); strings.Contains(none, "503") || !strings.Contains(none, "network") {
		t.Error(none)
	}
	if other := RSCError(why); other != "HTTP 503" {
		t.Error(other)
	}
}

// TestRule16GameDownloadStop: Stop belongs only to a game transfer with
// a live cancellation callback, not a SteamCMD task (16 §2.15).
func TestRule16GameDownloadStop(t *testing.T) {
	task := app.Task{Kind: TaskDownload, Lane: app.LaneSelf, State: app.TaskRunning}
	if acts := stopActs(&task); len(acts) != 0 {
		t.Fatal(acts)
	}
	task.Stops = true
	if acts := stopActs(&task); len(acts) != 1 || acts[0].ID != "stop" || acts[0].Label != T("Stop") {
		t.Fatal(acts)
	}
}
