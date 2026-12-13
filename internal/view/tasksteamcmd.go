package view

import (
	"time"

	"github.com/ToumanLin/RimArcho/internal/app"
)

// steamCMDStallAfter is how long a running SteamCMD item goes without its output or bytes
// moving before its line says so and where it waits (GitHub #75).
const steamCMDStallAfter = time.Minute

// steamCMDStepText is SteamCMD's step for a running item in words (TaskItem.Step), with the
// share of its files written while it downloads; "" for an item SteamCMD does not run.
func steamCMDStepText(it app.TaskItem) string {
	switch it.Step {
	case app.SteamCMDQueued:
		return T("Waiting for another SteamCMD run")
	case app.SteamCMDStart:
		return T("Starting SteamCMD…")
	case app.SteamCMDUpdate:
		return T("SteamCMD is updating itself")
	case app.SteamCMDLogin:
		return T("Signing in to Steam")
	case app.SteamCMDPrepare:
		return T("Asking Steam for the file list")
	case app.SteamCMDDownload, app.SteamCMDVerify:
		if it.Size > 0 && it.Got > 0 {
			return Tf("Downloading %d%%", min(int(float64(it.Got)*100/float64(it.Size)), 99))
		}
		if it.Step == app.SteamCMDVerify {
			return T("Checking the files already there")
		}
		return T("Downloading")
	case app.SteamCMDCommit:
		return T("Moving the files into place")
	}
	return ""
}

// steamCMDLine is a running task's line while SteamCMD downloads one of its items: the item
// and SteamCMD's step, and how long nothing has moved once that is steamCMDStallAfter or
// more. "" when no running item has a step.
func steamCMDLine(t *app.Task, now time.Time) string {
	if t.State != app.TaskRunning {
		return ""
	}
	for _, it := range t.Items {
		if it.State != app.ItemRun || it.Step == "" {
			continue
		}
		text := steamCMDStepText(it)
		if it.Moved > 0 {
			if still := now.Sub(time.UnixMilli(it.Moved)); still >= steamCMDStallAfter {
				text = Tf("%s · no progress for %s", text, DurText(still))
			}
		}
		if it.Name == "" {
			return text
		}
		return Tf("%s: %s", it.Name, Fragment(text))
	}
	return ""
}
