package view

import (
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/ToumanLin/RimArcho/internal/app"
)

// Background tasks (16 §2.16): the record of app.Tasks as the page shows it. The rows go by group
// (running, waiting, today, yesterday, earlier); a row carries its summary, its actions
// (with their keys) and its items, so the page draws without asking again.

// Task kinds of RimArcho's own jobs (the lane "self"); the files and Steam lanes' kinds
// are Mod library's ops (LibDelete, LibUnsub, …).
const (
	TaskSuspectUpload    = "suspect-upload"
	TaskAutomatic        = "automatic-check"
	TaskCreditReplace    = "steam-credit-replace"
	TaskSteamSwitch      = "steam-switch"       // Steam's cached copies, now
	TaskSteamQueue       = "steam-switch-queue" // the Steam switch queue (app.SwitchRunner)
	TaskScan             = "scan"
	TaskSecurityRead     = "security-read" // new Mods read for what they can do after a scan (05 §5.7)
	TaskAccount          = "account-operation"
	TaskSiteDownload     = "site-download"
	TaskAnalyze          = "analyze"
	TaskLag              = "lag"             // the lag analysis of a save (19 §10)
	TaskRecord           = "settings-record" // recording every settings window (16 §2.9)
	TaskSaves            = "saves"           // the Saves page's full read of the saves (16 §2.11, 12 §1.7)
	TaskPack             = "pack"
	TaskMigrate          = "migrate"     // moving in from another manager (16 §2.18)
	TaskPackImport       = "pack-import" // adding a pack from an .archopack file
	TaskTextures         = OpTextures
	TaskRecovery         = "workshop-recover"
	TaskVerify           = "workshop-verify"
	TaskTexClean         = OpTexClean
	TaskDownload         = "download"
	TaskCopyGame         = "copy-game" // a game folder copied as a new game (03 §3.5)
	TaskSteamCMD         = "install-steamcmd"
	TaskTodds            = "install-todds"
	TaskImageText        = "install-image-text"
	TaskRSC              = "install-rsc" // RSC's own program, on first use (17 §5)
	TaskDepRemove        = "remove-dependency"
	TaskData             = "data-update"
	TaskCache            = "cache-clear"
	TaskBackup           = "db-backup"
	TaskVacuum           = "db-vacuum"
	TaskGC               = "gc"
	TaskSourceDecompile  = "source-decompile"
	TaskSourceClean      = "source-clean"
	TaskSubscribe        = "subscribe"
	TaskSourceCheck      = "source-check"
	TaskWorkshopUpdate   = "workshop-update"
	TaskSubUpdateAll     = "subscription-update-all" // Keep Update All intent on single-item retries.
	TaskSubscriptionFrom = "subscription-from"
	// TaskSyncUpdate: sync update of a local copy behind the Workshop (GitHub #80): back it
	// up, then replace it with the installed Workshop copy (app.SyncUpdate).
	TaskSyncUpdate = "sync-update"
	// TaskDriveMove: the lock library, packs and Archo Monitor moved to the game's drive
	// (app.MoveToGameDrive, Can it run's app.CodeOffGameDrive item).
	TaskDriveMove = "move-to-game-drive"
	PageTasks     = "tasks"
	taskKeyStop   = "x"
	taskKeyRetry  = "r"
	taskKeyGoto   = "o"
	taskKeyFailed = "O"
	taskKeyFolder = "ctrl+o"
	taskKeyForget = "Del"
)

// IsSettingTask identifies maintenance tasks shared by settings and the guide.
func IsSettingTask(kind string) bool {
	switch kind {
	case TaskSourceDecompile, TaskSourceClean, TaskSourceCheck, TaskWorkshopUpdate, TaskSubscribe, TaskSubscriptionFrom, TaskSteamCMD, TaskTodds, TaskImageText, TaskDepRemove, TaskData, TaskCache, TaskBackup, TaskVacuum, TaskGC, TaskSelfUpdate, TaskSelfCheck, TaskAgentInstall, TaskDriveMove:
		return true
	}
	return false
}

// TaskLane returns the lane a Mod library op runs in ("" when it is not a background task:
// plan edits run at once).
func TaskLane(kind string) string {
	kind, _ = splitKind(kind)
	switch kind {
	case LibUnsub, LibResub:
		return app.LaneSteam
	case OpSubRemove, OpSubRemoveFast, OpSubCheck, OpSubUpdate, TaskSubUpdateAll, LibDelete, LibMove, LibUnhide, LibPin, LibPinMods, LibPinUpdate, LibUnpin, TaskSyncUpdate:
		return app.LaneFiles
	}
	return ""
}

// TaskPage is the page's data.
type TaskPage struct {
	Warning string    `json:"warning,omitempty"`
	Rows    []TaskRow `json:"rows"`
	Running int       `json:"running"`
	Queued  int       `json:"queued"`
	Unseen  int       `json:"unseen"` // failures not looked at: the sidebar's red count
	Pct     int       `json:"pct"`    // the running tasks' progress together
	Foot    string    `json:"foot"`   // the sidebar's line ("" none)
}

// TaskRow is one task.
type TaskRow struct {
	Transfer  *app.SiteTransfer `json:"transfer,omitempty"`
	ID        string            `json:"id"`
	Kind      string            `json:"kind"`
	Lane      string            `json:"lane"`
	LaneText  string            `json:"laneText"`
	LaneNote  string            `json:"laneNote"`
	Group     string            `json:"group"` // run, queue, today, yesterday, earlier
	State     string            `json:"state"`
	StateText string            `json:"stateText"`
	Title     string            `json:"title"`
	Obj       string            `json:"obj"`
	Time      string            `json:"time"` // when it started ("" while waiting)
	Dur       string            `json:"dur"`
	Line      string            `json:"line"`  // the list's second line: what it does now, or how it ended
	Say       string            `json:"say"`   // the summary's sentence
	Count     string            `json:"count"` // "10 / 14"
	Pct       int               `json:"pct"`
	Bar       bool              `json:"bar"` // a progress bar in the summary
	Steps     []TaskStep        `json:"steps,omitempty"`
	Acts      []TaskAct         `json:"acts"`
	Items     []TaskItemRow     `json:"items,omitempty"`
	Counts    string            `json:"counts,omitempty"` // "done 12  failed 2"
	NoItems   string            `json:"noItems,omitempty"`
	// Detail is the raw error behind a failure the line says in a few words (app.DetailError),
	// in the details with a copy icon (decision 2026-12-11 Q3)
	Detail string `json:"detail,omitempty"`
	Target string `json:"target,omitempty"` // the page o opens
	Seen   bool   `json:"seen"`
	Search string `json:"search"` // what the search box matches (lower case)
}

// TaskStatus is the completion sentence shared with the GUI status line.
func TaskStatus(r TaskRow) string {
	if r.Obj == "" {
		return joinFacts(r.Title, r.Line)
	}
	return r.Title + "  " + Tf("%s: %s", r.Obj, Fragment(r.Line))
}

// TaskStep is a step of a pack build (16 §2.6).
type TaskStep struct {
	Label string `json:"label"`
	State string `json:"state"` // ok, run, wait, fail
}

// TaskAct is an action on a task: the button, the menu entry and the key are one.
type TaskAct struct {
	ID      string `json:"id"`
	Label   string `json:"label"`
	Key     string `json:"key"`
	Primary bool   `json:"primary,omitempty"`
	Danger  bool   `json:"danger,omitempty"`
	// Query is the Mod library query the action opens with ("failed": the failed items).
	Query string `json:"query,omitempty"`
}

// TaskItemRow is one item of a task.
type TaskItemRow struct {
	Ref          string `json:"ref"`
	Name         string `json:"name"`
	State        string `json:"state"`
	StateText    string `json:"stateText"`
	Rank         int    `json:"rank"` // the result column's order: failures first
	Why          string `json:"why"`
	Size         string `json:"size"`
	Bytes        int64  `json:"bytes"`
	Got          int64  `json:"got"`
	DownloadSize int64  `json:"downloadSize"` // bytes; size is the existing formatted file-size label
	Permanent    bool   `json:"permanent,omitempty"`
	WorkshopURL  string `json:"workshopURL,omitempty"`
}

// TaskTitle names a kind.
func TaskTitle(kind string) string {
	kind, _ = splitKind(kind)
	switch kind {
	case TaskSteamSwitch, TaskSteamQueue:
		return T("Switch to Steam")
	case TaskRecovery:
		return T("Restore Workshop list")
	case TaskVerify:
		return T("Verify integrity")
	case "command":
		return T("archo command")
	case TaskAutomatic:
		return T("Automatic checks")
	case OpSubRemoveFast:
		return T("Quick delete (can't be undone)")
	case TaskSuspectUpload:
		return T("Upload flagged files")
	case TaskCreditReplace:
		return T("Replace SteamCMD mods with Steam subscriptions")
	case TaskSourceCheck:
		return T("Check for updates")
	case TaskWorkshopUpdate, TaskSubUpdateAll:
		return T("Update subscription")
	case TaskSyncUpdate:
		return T("Sync update")
	case TaskAccount:
		return T("Account operation")
	case TaskSiteDownload:
		return T("LoversLab download / install")
	case TaskSubscribe:
		return T("Subscribe")
	case TaskSubscriptionFrom:
		return T("Update subscription")
	case TaskScan:
		return T("Rescan")
	case TaskSecurityRead:
		return T("Read what new mods can do")
	case TaskAnalyze:
		return T("Diagnostics check")
	case TaskLag:
		return T("Find what slows the game")
	case TaskRecord:
		return T("Record settings windows")
	case TaskSaves:
		return T("Read saves")
	case TaskPack:
		return T("Create a pack")
	case TaskMigrate:
		return T("Move in from another manager")
	case TaskPackImport:
		return T("Add a pack")

	case TaskDownload:
		return T("Download the game")
	case TaskCopyGame:
		return T("Back up the game")
	case TaskSteamCMD:
		return T("Download SteamCMD")
	case TaskTodds:
		return T("Download todds…")
	case TaskImageText:
		return T("Download the image text reader")
	case TaskRSC:
		return T("Download RSC")
	case TaskSelfUpdate:
		return T("Update RimArcho")
	case TaskSelfCheck:
		return T("Check for RimArcho updates")
	case TaskAgentInstall:
		return T("Install Archo Agent")
	case TaskDepRemove:
		return T("Remove external tool")
	case TaskData:
		return T("Update the community data")
	}
	if l := upkeepTitle(kind); l != "" {
		return l
	}
	if l := opLabel(kind); l != "" {
		return l
	}
	return kind
}

// upkeepTitle names the tasks that tidy RimArcho's own data; "" for the others.
func upkeepTitle(kind string) string {
	switch kind {
	case TaskCache:
		return T("Clear cache")
	case TaskBackup:
		return T("Back up the database")
	case TaskVacuum:
		return T("Compact the database")
	case TaskGC:
		return T("Remove old tombstones")
	case TaskSourceDecompile:
		return T("Decompile the current list's mods")
	case TaskSourceClean:
		return T("Remove unused folders from the source library")
	case TaskDriveMove:
		return T("Move RimArcho's folders to the game's drive")
	}
	return ""
}

func TaskLaneText(l string) (string, string) {
	switch l {
	case app.LaneFiles:
		return T("Files"), T("One at a time, in order")
	case app.LaneSteam:
		return "Steam", T("Handed to the running Steam client one by one")
	}
	return "RimArcho", T("One of each kind at a time. Different kinds can run together.")
}

// TaskStateText is a task state in words.
func TaskStateText(s string) string {
	return map[string]string{
		app.TaskQueued: T("Queued"), app.TaskRunning: T("Running"), app.TaskDone: T("Done"),
		app.TaskFailed: T("Failed"), app.TaskPartial: T("Partly done"), app.TaskStopped: T("Stopped"),
	}[s]
}

func itemStateText(s string) string {
	return map[string]string{
		app.ItemWait: T("Waiting"), app.ItemRun: T("Working"), app.ItemOK: T("Done"),
		app.ItemFail: T("Failed"), app.ItemSkip: T("Not touched"),
	}[s]
}

var itemRank = map[string]int{app.ItemFail: 0, app.ItemRun: 1, app.ItemWait: 2, app.ItemSkip: 3, app.ItemOK: 4}

// TaskObj is what a lane task works on, for its row: the mod's name, or "N mods".
func TaskObj(names []string) string {
	if len(names) == 1 {
		return names[0]
	}
	return Tf("%d mods", len(names))
}

func clock(ms int64, now time.Time) string {
	if ms == 0 {
		return ""
	}
	t := time.UnixMilli(ms).Local()
	n := now.Local()
	y, m, d := n.Date()
	day := time.Date(y, m, d, 0, 0, 0, 0, n.Location())
	switch {
	case !t.Before(day):
		return t.Format("15:04")
	case !t.Before(day.AddDate(0, 0, -1)):
		return T("Yesterday") + " " + t.Format("15:04")
	}
	return ShortDate(t)
}

func dayGroup(ms int64, now time.Time) string {
	t := time.UnixMilli(ms).Local()
	n := now.Local()
	y, m, d := n.Date()
	day := time.Date(y, m, d, 0, 0, 0, 0, n.Location())
	switch {
	case !t.Before(day):
		return "today"
	case !t.Before(day.AddDate(0, 0, -1)):
		return "yesterday"
	}
	return "earlier"
}

// DurText: "12 sec", "3 min 34 sec".
func DurText(d time.Duration) string {
	s := int(d.Round(time.Second) / time.Second)
	if s < 60 {
		return Tf("%d s", s)
	}
	return Tf("%d min %d s", s/60, s%60)
}

// packSteps are the build's steps as its page names them (16 §2.6); packStep maps
// PackProgress.Step to them (the copy leaves out what is not used and locks the versions
// in one go).
var packSteps = []string{"Diagnostics check", "Copy without unused content", "Textures", "Put it in place"}
var packStep = map[int]int{0: 0, 1: 0, 2: 1, 3: 2, 4: 3, 5: 4}

// BuildTasks makes the page from the record.
func BuildTasks(list []app.Task, now time.Time) *TaskPage {
	p := &TaskPage{}
	var done, total float64
	for i := range list {
		t := &list[i]
		r := taskRow(t, now)
		switch t.State {
		case app.TaskRunning:
			p.Running++
			done += float64(r.Pct)
			total += 100
		case app.TaskQueued:
			if t.Idle() {
				break // it may wait for days: the sidebar does not count it as work
			}
			p.Queued++
			total += 100
		case app.TaskFailed, app.TaskPartial:
			if !t.Seen {
				p.Unseen++
			}
		}
		p.Rows = append(p.Rows, r)
	}
	if total > 0 {
		p.Pct = int(done * 100 / total)
	}
	if n := p.Running + p.Queued; n > 0 {
		p.Foot = Tf("Background: %d", n)
	} else if p.Unseen > 0 {
		p.Foot = T("Background tasks")
	}
	// the groups in order; waiting tasks in the order they will run
	order := map[string]int{"run": 0, "queue": 1, "today": 2, "yesterday": 3, "earlier": 4}
	rows := p.Rows
	byQueued := map[string]int64{}
	for _, t := range list {
		byQueued[t.ID] = t.Queued
	}
	sortStable(rows, func(a, b TaskRow) bool {
		if order[a.Group] != order[b.Group] {
			return order[a.Group] < order[b.Group]
		}
		if a.Group == "queue" {
			return byQueued[a.ID] < byQueued[b.ID]
		}
		return byQueued[a.ID] > byQueued[b.ID]
	})
	return p
}

func sortStable(rows []TaskRow, less func(a, b TaskRow) bool) {
	for i := 1; i < len(rows); i++ {
		for j := i; j > 0 && less(rows[j], rows[j-1]); j-- {
			rows[j], rows[j-1] = rows[j-1], rows[j]
		}
	}
}

// taskRow is one task's row in the Tasks page: its state, progress, items and actions.
func taskRow(t *app.Task, now time.Time) TaskRow {
	r := TaskRow{Transfer: t.Transfer, ID: t.ID, Kind: t.Kind, Lane: t.Lane, State: t.State, StateText: TaskStateText(t.State),
		Title: TaskTitle(t.Kind), Obj: Render(t.ObjText, t.Obj), Seen: t.Seen}
	r.LaneText, r.LaneNote = TaskLaneText(t.Lane)
	if t.Kind == TaskSourceCheck && len(t.Args) > 1 {
		// queued as "RimArcho" (VM 2026-11-23: "check for updates  RimArcho: 259 have
		// updates"); the row names the source it checked
		if n := subscriptionSourceName(t.Args[1]); n != "" {
			r.Obj = n
		}
	}
	r.Time = clock(t.Start, now)
	switch t.State {
	case app.TaskRunning:
		r.Group = "run"
		r.Dur = DurText(now.Sub(time.UnixMilli(t.Start)))
	case app.TaskQueued:
		r.Group = "queue"
	default:
		r.Group = dayGroup(t.Queued, now)
		if t.Start > 0 && t.End >= t.Start {
			r.Dur = DurText(time.Duration(t.End-t.Start) * time.Millisecond)
		}
	}
	taskProgress(t, &r)
	c := t.Counts()
	result := taskResult(t, &r, c)
	phase := taskPhase(t)
	if line := steamCMDLine(t, now); line != "" {
		phase = line // SteamCMD downloading an item (GitHub #75)
	}
	if t.Kind == TaskVerify && t.State == app.TaskDone && len(t.Items) > 0 {
		result = taskCountsText(c)
		if len(t.Items) == 1 {
			result = t.Items[0].Note
		}
	}
	taskLine(t, &r, phase, result)
	if t.Kind == TaskPack {
		r.Steps = packTaskSteps(t)
	}
	if t.Kind == TaskLag && t.Step > 0 {
		r.Steps = lagTaskSteps(t)
	}
	for _, it := range t.Items {
		r.Items = append(r.Items, taskItemRow(t, it))
	}
	if len(t.Items) > 0 {
		r.Counts = taskCountsText(c)
	}
	if t.Kind == TaskSubscribe && len(t.Items) == 0 && t.WorkshopSubscription() {
		var names []string
		for _, arg := range t.Args[2:] {
			if !strings.HasPrefix(arg, "--") {
				names = append(names, "Workshop "+arg)
			}
		}
		r.Title, r.Obj = Tf("Subscribe %s", TaskObj(names)), ""
	}
	if t.Kind == TaskSubscribe && len(t.Items) > 0 {
		subscriptionTaskText(t, &r, c, now)
	}
	r.Target = taskTarget(t)
	if t.State == app.TaskFailed || t.Standing {
		r.Detail = t.Detail
	}
	if len(t.Items) == 0 {
		r.NoItems = T("No per-item results for this task")
	}
	r.Acts = taskActs(t, c)
	var hay []string
	hay = append(hay, r.Title, r.Obj, result, r.LaneText)
	for _, it := range t.Items {
		hay = append(hay, it.Name)
	}
	r.Search = strings.ToLower(strings.Join(hay, " "))
	return r
}

// taskProgress sets the row's item count and percentage.
func taskProgress(t *app.Task, r *TaskRow) {
	if t.Total > 0 {
		r.Count = fmt.Sprintf("%d / %d", t.Done, t.Total)
		r.Pct = t.Done * 100 / t.Total
	} else if t.Frac > 0 {
		r.Pct = int(t.Frac * 100)
	}
	if (t.Lane == app.LaneSteam || t.Kind == TaskSubscribe) && t.Frac > 0 {
		r.Pct = int(t.Frac * 100)
	}
	if t.State == app.TaskDone {
		r.Pct = 100
	}
	if (t.Kind == TaskSubscribe || t.Kind == TaskSuspectUpload) && t.State == app.TaskRunning {
		r.Pct = min(r.Pct, 99)
	}
}

// taskResult is how the task ended in words; a detached task's row also says it went on.
func taskResult(t *app.Task, r *TaskRow, c map[string]int) string {
	result := Text(t.Result)
	if len(t.ResultText) > 0 {
		result = Render(t.ResultText, t.Result) // in the language of the moment, not the one it ended in
	}
	if t.Lane != app.LaneSelf && len(t.Items) > 0 && result == "" {
		switch {
		case t.State == app.TaskDone && len(t.Items) == 1:
			result = T("Done")
		case t.State == app.TaskDone:
			result = Tf("All %d done", c[app.ItemOK])
		case t.State == app.TaskStopped && c[app.ItemOK] == 0:
			result = T("Nothing was touched")
		case t.State == app.TaskStopped:
			result = Tf("%d done · %d untouched", c[app.ItemOK], c[app.ItemSkip])
		case c[app.ItemOK] == 0 && len(t.Items) == 1:
			result = Humanize(nil, itemWhy(t.Items[0])) // as its row says it
		default:
			result = Tf("%d done · %d failed", c[app.ItemOK], c[app.ItemFail])
		}
	}
	if t.Closed && t.Detached {
		// its own process went on; this record cannot know how it ended (16 §2.16)
		r.StateText = T("Continued in the background")
		result = T("The window closed. The Packs page shows how it ended.")
	} else if t.Closed {
		result = joinFacts(T("Stopped when the window closed"), result)
	}
	if n := handedOver(t); n > 0 {
		result = joinFacts(result, Tf("%d handed to a new task", n))
	}
	return result
}

// taskPhase is the running step in words, by lane.
func taskPhase(t *app.Task) string {
	phase := t.Phase
	if t.Kind == TaskSteamSwitch {
		return T("Switching to Steam")
	}
	if t.Kind == TaskSteamQueue {
		return switchPhaseText(phase)
	}
	if t.Kind == TaskRecovery && phase != "" {
		if t.Done == t.Total {
			return T("Checking the Workshop list before saving")
		}
		return Tf("Verifying Workshop item %s", phase)
	}
	if strings.HasPrefix(phase, "Steam is downloading ") {
		// a resubscribe, or a subscription that follows Steam's download (16 §2.16)
		return Tf("Steam is downloading %d of %d", min(t.Done+1, t.Total), t.Total)
	}
	if phase != "" && t.Lane == app.LaneFiles {
		phase = Tf("on %s", phase)
	} else if phase != "" && t.Lane == app.LaneSteam {
		phase = Tf("Waiting for Steam: %s", phase)
	}
	return phase
}

// taskLine sets the row's line, what a screen reader says and whether it shows a bar.
func taskLine(t *app.Task, r *TaskRow, phase, result string) {
	switch t.State {
	case app.TaskRunning:
		r.Line = phase
		r.Say = joinFacts(T("Running"), r.Count, phase)
		r.Bar = true
	case app.TaskQueued:
		if t.Standing {
			r.StateText, r.Line = T("Waiting"), phase
			r.Say = joinFacts(r.StateText, phase)
			return
		}
		r.Line = Tf("Queued in %s · waiting for the previous task", r.LaneText)
		r.Say = joinFacts(T("Queued"), r.Line)
	default:
		r.Line = result
		r.Say = joinFacts(r.StateText, result)
		for _, n := range t.Net {
			if host, route, ok := strings.Cut(n, " "); ok {
				r.Say = joinFacts(r.Say, Tf("reached %s %s", host, RouteText(route)))
			}
		}
		r.Bar = t.State == app.TaskStopped || t.State == app.TaskPartial || (t.State == app.TaskFailed && t.Total > 1 && t.Kind != TaskVerify)
	}
}

// packTaskSteps are a pack task's steps with their states.
func packTaskSteps(t *app.Task) []TaskStep {
	var steps []TaskStep
	for i, l := range packSteps {
		st := app.ItemWait
		at := packStep[t.Step]
		switch {
		case t.State == app.TaskDone || i < at:
			st = app.ItemOK
		case i == at && t.State == app.TaskRunning:
			st = app.ItemRun
		case t.Closed && t.Detached:
			st = app.ItemWait
		case i == at:
			st = app.ItemFail
		}
		steps = append(steps, TaskStep{Label: T(l), State: st})
	}
	return steps
}

// lagTaskSteps are a lag analysis's steps with their states (Task.Step: 1 + the index of
// the step under way in app.LagSteps).
func lagTaskSteps(t *app.Task) []TaskStep {
	var steps []TaskStep
	at := t.Step - 1
	for i, l := range LagStepLabels() {
		st := app.ItemWait
		switch {
		case t.State == app.TaskDone || i < at:
			st = app.ItemOK
		case i == at && t.State == app.TaskRunning:
			st = app.ItemRun
		case i == at && !t.Closed:
			st = app.ItemFail
		}
		steps = append(steps, TaskStep{Label: l, State: st})
	}
	return steps
}

// itemWhy is a failed item's reason in the language of the moment (TaskItem.WhyText).
func itemWhy(it app.TaskItem) string { return Render(it.WhyText, it.Why) }

// taskItemRow is one item's row under its task.
func taskItemRow(t *app.Task, it app.TaskItem) TaskItemRow {
	row := TaskItemRow{Ref: it.Ref, Name: it.Name, State: it.State, StateText: itemStateText(it.State), Rank: itemRank[it.State], Why: Text(Humanize(nil, itemWhy(it))), Bytes: it.Bytes, Got: it.Got, DownloadSize: it.Size}
	if t.Kind == TaskVerify && it.Note != "" {
		row.Why = it.Note
	}
	row.Permanent = it.Permanent
	if it.Again != "" {
		row.Why = joinFacts(row.Why, T("Handed to a new task"))
	}
	if t.Kind == TaskSubscribe && strings.HasPrefix(it.Ref, "ws:") {
		row.WorkshopURL = "https://steamcommunity.com/sharedfiles/filedetails/?id=" + strings.TrimPrefix(it.Ref, "ws:")
		row.Why = ""
		if it.State == app.ItemFail {
			row.Why = subscriptionReason(it, false)
		}
		if it.State == app.ItemSkip {
			row.StateText = T("Cancelled")
		}
	}
	if it.State == app.ItemRun && (t.Lane == app.LaneSteam && t.Kind == LibResub || it.Steam) {
		row.StateText = T("Waiting for Steam")
		if it.Size > 0 && it.Got > 0 {
			row.StateText = Tf("Downloading %d%%", min(int(float64(it.Got)*100/float64(it.Size)), 100))
		}
	}
	if it.State == app.ItemRun && it.Step != "" {
		row.StateText = steamCMDStepText(it)
	}
	if it.Bytes > 0 {
		row.Size = SizeText(it.Bytes)
	}
	return row
}

// taskCountsText is the items' count by state, "done 3  failed 1".
func taskCountsText(c map[string]int) string {
	var parts []string
	for _, s := range []string{app.ItemOK, app.ItemFail, app.ItemRun, app.ItemWait, app.ItemSkip} {
		if c[s] > 0 {
			parts = append(parts, itemStateText(s)+" "+fmt.Sprint(c[s]))
		}
	}
	return strings.Join(parts, "  ")
}

func joinFacts(parts ...string) string {
	var out []string
	for _, p := range parts {
		if p != "" {
			out = append(out, p)
		}
	}
	return strings.Join(out, "  ")
}

func taskTarget(t *app.Task) string {
	switch t.Kind {
	case TaskSuspectUpload:
		return "feedback"
	case TaskAutomatic:
		if t.Target == "mods" {
			return PageChanges
		}
		return PageSettings
	case TaskSubscribe, TaskSubscriptionFrom, TaskSourceCheck, TaskWorkshopUpdate, TaskSiteDownload, OpSubCheck, OpSubUpdate, TaskSubUpdateAll, OpSubRemove, OpSubRemoveFast:
		return PageChanges
	case TaskAccount:
		return PageSettings
	case TaskSourceDecompile, TaskSourceClean, TaskSteamCMD, TaskTodds, TaskImageText, TaskRSC, TaskDepRemove, TaskData, TaskCache, TaskBackup, TaskVacuum, TaskGC, TaskSelfUpdate, TaskSelfCheck, TaskDriveMove:
		return PageSettings
	case TaskScan:
		return PageChanges
	case TaskAnalyze, TaskLag, TaskSecurityRead, TaskRecovery:
		// what the new Mods can do shows on Can it run, not among the updates (1.1.11 VM
		// round V3, nit 10)
		return PageNeeds
	case TaskRecord:
		return PageModSettings
	case TaskSaves:
		return PageSaves
	case TaskPack:
		if t.State == app.TaskDone && t.Target != "" {
			return "pack:" + t.Target
		}
		return PagePacks
	case TaskTextures, TaskTexClean:
		return PageTextures
	case TaskDownload, TaskCopyGame:
		return PageEnv
	}
	return PageLibrary
}

// goTo is "Go to <page>", with the space Chinese puts before a Latin word ("Mod …").
func goTo(page string) string {
	s := Tf("Go to %s", page)
	if i := strings.Index(s, page); i > 0 && page[0] < 0x80 && s[i-1] >= 0x80 && strings.HasPrefix(Lang(), "zh") {
		return s[:i] + " " + s[i:]
	}
	return s
}

// TaskTargetName is the page o opens, for the action's label.
func TaskTargetName(target string) string {
	switch {
	case target == "feedback":
		return T("Feedback")
	case target == PageChanges:
		return T("Updates")
	case target == PageNeeds:
		return T("Diagnostics")
	case target == PagePacks || strings.HasPrefix(target, "pack:"):
		return T("Packs")
	case target == PageTextures:
		return T("Texture optimisation")
	case target == PageEnv:
		return T("Game config")
	case target == PageSettings:
		return T("Settings")
	case target == PageSaves:
		return T("Saves")
	case target == PageModSettings:
		return T("Mod options")
	}
	return T("Mod library")
}

// taskFailedRefs are the copies a finished Files or Steam task failed on, for "see the N
// failed in the mod library" (16 §2.16): the player selects them there and recycles or
// unsubscribes them together. Items a new task took over (retry) are left out; so are tasks
// whose items are not library copies (a subscription from the updates page).
func taskFailedRefs(t *app.Task) []string {
	if !t.Ended() || (t.Lane != app.LaneFiles && t.Lane != app.LaneSteam) || taskTarget(t) != PageLibrary {
		return nil
	}
	var refs []string
	for _, it := range t.Items {
		ref := it.Ref
		if it.ID != "" {
			ref = "#" + it.ID // the full ID: the short ref may name another copy by now
		}
		if it.State == app.ItemFail && it.Again == "" && ref != "" && !slices.Contains(refs, ref) {
			refs = append(refs, ref)
		}
	}
	return refs
}

// LibRefsQuery is the Mod library query that shows exactly these copies: one id: condition
// per reference (one key's values are alternatives, 16 §3.7).
func LibRefsQuery(refs []string) string {
	parts := make([]string, 0, len(refs))
	for _, r := range refs {
		parts = append(parts, "id:"+r)
	}
	return strings.Join(parts, " ")
}

// TaskCanStop says which self tasks stop part way (a pack build, a texture run, a game copy,
// a lag analysis's test run). A rescan stops where the window runs it (Task.Stops).
func TaskCanStop(kind string) bool {
	if kind == TaskSuspectUpload || kind == TaskSteamSwitch || kind == TaskSteamQueue {
		return true
	}
	return kind == TaskRecovery || kind == TaskSourceDecompile || kind == TaskSourceClean || kind == TaskCreditReplace || kind == TaskPack || kind == TaskTextures || kind == TaskTexClean ||
		kind == TaskSaves || kind == TaskCopyGame || kind == TaskLag || kind == TaskRecord
}

// handedOver counts the items a new task took over.
func handedOver(t *app.Task) int {
	n := 0
	for _, it := range t.Items {
		if it.Again != "" {
			n++
		}
	}
	return n
}

// waitingActs are a waiting task's actions: the wait can end, and the queues be reordered.
func waitingActs(t *app.Task) []TaskAct {
	switch {
	case t.Standing:
		return append([]TaskAct{{ID: "stop", Label: T("Cancel"), Key: taskKeyStop}}, switchNowAct(t)...)
	case t.Kind == TaskAccount || t.Kind == TaskSiteDownload:
		return nil
	}
	return []TaskAct{{ID: "stop", Label: T("Cancel the wait"), Key: taskKeyStop},
		{ID: "up", Label: T("Sooner"), Key: "K"}, {ID: "down", Label: T("Later"), Key: "J"}}
}

// stopActs is a running task's Stop, none where it cannot stop part way.
func stopActs(t *app.Task) []TaskAct {
	if t.Lane == app.LaneSelf && !TaskCanStop(t.Kind) && !((t.Kind == TaskScan || t.Kind == TaskDownload) && t.Stops) && !t.WorkshopSubscription() {
		return nil
	}
	label := T("Stop the rest")
	switch t.Kind {
	case TaskSubscribe, TaskSteamSwitch, TaskSteamQueue:
		label = T("Cancel")
	case TaskDownload, TaskSuspectUpload, TaskScan, TaskLag, TaskRecord, TaskRecovery: // one run, not items: nothing is "the rest"
		label = T("Stop")
	}
	return []TaskAct{{ID: "stop", Label: label, Key: taskKeyStop}}
}

// OfferSuspectRetry adds the action only while the session holds the attachment.
func (r *TaskRow) OfferSuspectRetry() {
	r.Acts = append([]TaskAct{{ID: "retry", Label: T("Retry file upload"), Key: taskKeyRetry, Primary: true}}, r.Acts...)
}

func taskActs(t *app.Task, c map[string]int) []TaskAct {
	var a []TaskAct
	// items a new task took over (retry, continue the rest) are not offered again
	retry, left := 0, 0
	for _, it := range t.Items {
		switch {
		case it.Again != "":
		case it.State == app.ItemFail && !it.Permanent:
			retry++
		case it.State == app.ItemSkip:
			left++
		}
	}
	switch t.State {
	case app.TaskRunning:
		a = append(a, stopActs(t)...)
		a = append(a, switchNowAct(t)...)
	case app.TaskQueued:
		a = waitingActs(t)
	case app.TaskFailed, app.TaskPartial:
		switch {
		case retry > 0 && t.Kind != TaskCreditReplace:
			a = append(a, TaskAct{ID: "retry", Label: Tf("Retry %d items", retry), Key: taskKeyRetry, Primary: true})
		case len(t.Items) == 0 && t.Lane == app.LaneSelf && (t.Kind == TaskScan || t.Kind == TaskSecurityRead || t.Kind == TaskAnalyze || t.Kind == TaskCreditReplace || IsSettingTask(t.Kind)):
			a = append(a, TaskAct{ID: "retry", Label: T("Try again"), Key: taskKeyRetry, Primary: true})
		}
	case app.TaskStopped:
		if t.Kind == TaskCreditReplace {
			a = append(a, TaskAct{ID: "resume", Label: T("Continue replacement"), Key: taskKeyRetry, Primary: true})
		}
		if IsSettingTask(t.Kind) && len(t.Items) == 0 {
			a = append(a, TaskAct{ID: "retry", Label: T("Try again"), Key: taskKeyRetry, Primary: true})
		}
		if left > 0 && t.Kind != TaskVerify && t.Kind != TaskRecovery && t.Kind != TaskSteamQueue {
			a = append(a, TaskAct{ID: "resume", Label: Tf("Do the %d left", left), Key: taskKeyRetry, Primary: true})
			if t.Kind == TaskSubscribe {
				a[len(a)-1].Label = Tf("Continue %d items", left)
			}
		}
	}
	a = append(a, TaskAct{ID: "goto", Label: goTo(TaskTargetName(taskTarget(t))), Key: taskKeyGoto})
	if refs := taskFailedRefs(t); len(refs) > 0 {
		a = append(a, TaskAct{ID: "failed", Label: Tf("See the %d failed in the mod library", len(refs)), Key: taskKeyFailed, Query: LibRefsQuery(refs)})
	}
	if t.Kind == TaskSubscribe && t.Ended() && len(a) == 1 {
		a[0].Primary = true
		a[0].Label = T("Go to updates")
	}
	if t.Lane == app.LaneFiles && len(t.Items) == 1 {
		a = append(a, TaskAct{ID: "folder", Label: T("Open the folder"), Key: taskKeyFolder})
	}
	if t.Ended() {
		a = append(a, TaskAct{ID: "forget", Label: T("Take off the record"), Key: taskKeyForget, Danger: true})
	}
	return a
}

// ScanWarning reads the scan command's top-level error fields. The library
// scan itself succeeded, so callers still refresh it.
func ScanWarning(out string) string {
	var warnings []string
	for _, line := range strings.Split(out, "\n") {
		if reason, ok := strings.CutPrefix(line, "monitor: error: "); ok {
			warnings = append(warnings, Tf("Library updated · Archo Monitor failed: %s", ErrorText(strings.TrimSpace(reason))))
		}
		if reason, ok := strings.CutPrefix(line, "security: error: "); ok {
			warnings = append(warnings, Tf("Library updated · security check failed: %s", ErrorText(strings.TrimSpace(reason))))
		}
	}
	return strings.Join(warnings, "  ")
}
