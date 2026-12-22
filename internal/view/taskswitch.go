package view

import (
	"slices"

	"github.com/ToumanLin/RimArcho/internal/app"
)

// The Steam switch queue's row in Background tasks (11 §1): one line for the whole queue,
// waiting most of the time. It says what the player's next exit or start of Steam does; it
// never asks for one.

func switchPhaseText(phase string) string {
	switch phase {
	case app.SwitchPhaseCheck:
		return T("Checking and copying the files")
	case app.SwitchPhaseExit:
		return T("Ready. Continues once you exit Steam")
	case app.SwitchPhaseUpdates:
		return T("Steam has Workshop updates left. Continues after its next exit")
	case app.SwitchPhaseGame:
		return T("Continues once the game closes")
	case app.SwitchPhaseStart:
		return T("Files in place. Subscribes when you next open Steam")
	case app.SwitchPhaseSubscribe:
		return T("Subscribes as soon as Steam is ready")
	case app.SwitchPhaseInstall:
		return T("Subscribed. Steam is installing")
	case app.SwitchPhaseRetry:
		return T("Couldn't check some files. Tries again later")
	}
	return ""
}

// switchNowAct is the way out of a long wait: subscribe now and let Steam download again.
// It is there while nothing has been handed to Steam.
func switchNowAct(t *app.Task) []TaskAct {
	if t.Kind != TaskSteamQueue || !slices.Contains([]string{app.SwitchPhaseCheck, app.SwitchPhaseExit, app.SwitchPhaseUpdates, app.SwitchPhaseRetry}, t.Phase) {
		return nil
	}
	return []TaskAct{{ID: "now", Label: T("Switch now, download again"), Key: taskKeyRetry}}
}

// SwitchTask puts the queue on its task row; why is the raw reason of a delay, for the details.
func SwitchTask(t *app.Task, st app.SwitchStatus, why string) {
	names := make([]string, len(st.Items))
	t.Items, t.Done, t.Total = make([]app.TaskItem, len(st.Items)), 0, len(st.Items)
	for i, it := range st.Items {
		names[i] = it.Name
		row := app.TaskItem{Ref: it.InstanceID, ID: it.InstanceID, Name: it.Name, Bytes: it.Size, State: app.ItemWait}
		switch it.State {
		case app.SwitchSubscribing, app.SwitchSubscribed:
			row.State, row.Steam = app.ItemRun, true
		case app.SwitchDone:
			row.State = app.ItemOK
		case app.SwitchLeft:
			row.State, row.Permanent, row.Why, row.WhyText = app.ItemFail, true, it.Reason, Source(it.Reason)
		}
		if it.Ended() || st.Phase == app.SwitchPhaseCheck && it.State != app.SwitchQueued {
			t.Done++
		}
		t.Items[i] = row
	}
	t.Obj = TaskObj(names)
	t.ObjText = Source(t.Obj)
	t.Phase, t.Detail = st.Phase, why
}

// SwitchResult is how a finished queue ended: the task's state and its sentence.
func SwitchResult(items []app.SwitchItem) (state, text string) {
	done := 0
	for _, it := range items {
		if it.State == app.SwitchDone {
			done++
		}
	}
	switch left := len(items) - done; {
	case left == 0:
		return app.TaskDone, T("Handed to Steam. The lists and old copies follow in the background")
	case done > 0:
		return app.TaskPartial, Tf("%d switched · %d kept as SteamCMD copies", done, left)
	case left == 1:
		return app.TaskFailed, T(items[0].Reason)
	default:
		return app.TaskFailed, Tf("None switched · %d kept as SteamCMD copies", left)
	}
}
