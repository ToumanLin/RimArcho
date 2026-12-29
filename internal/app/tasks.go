package app

import (
	"context"
	"errors"
	"fmt"
	"log"
	"maps"
	"os"
	"runtime/debug"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/ToumanLin/RimArcho/internal/netcfg"
)

// Background tasks (16 §2.16): what RimArcho does after a click that takes a while, kept
// as one record per task so the window can say what runs, what waits and what each item
// came to. Two lanes run here, one task at a time, one item at a time: "files" (Mod library's
// actions on folders) and "steam" (unsubscribe and resubscribe through the Steam client). The third
// lane, "self", is RimArcho's own jobs (scan, analysis, packs, textures, downloads); they
// keep their own runners (Begin, Update, Finish), or queue work by kind (EnqueueSelf).
//
// The record survives the window in <data>/tasks.json; what still runs when the window
// closes is marked stopped (00 §4 principle 6: RimArcho does not stay in the background).
// Several windows share the file, each answering for its own tasks (taskfile.go).

// Task lanes.
const (
	LaneFiles = "files"
	LaneSteam = "steam"
	LaneSelf  = "self"
)

// Task states.
const (
	TaskQueued  = "queue"
	TaskRunning = "run"
	TaskDone    = "done"
	TaskFailed  = "fail"
	TaskPartial = "part" // some items done, some failed
	TaskStopped = "stop"
)

// Item states.
const (
	ItemWait = "wait"
	ItemRun  = "run"
	ItemOK   = "ok"
	ItemFail = "fail"
	ItemSkip = "skip" // left when the task stopped
)

// TaskItem is one thing a task works on (a copy of a mod).
type TaskItem struct {
	Ref string `json:"ref"`
	// ID is the copy's full Instance ID when the task was queued: Ref is its shortest unique
	// prefix then, which a later scan can shorten or make ambiguous (16 §2.16 "see the N
	// failed"). Records written before it have none.
	ID          string     `json:"id,omitempty"`
	Name        string     `json:"name"`
	Bytes       int64      `json:"bytes,omitempty"`
	Got         int64      `json:"got,omitempty"`
	Size        int64      `json:"size,omitempty"`
	State       string     `json:"state"`
	Why         string     `json:"why,omitempty"`     // a failure's reason
	WhyText     []TaskText `json:"whyText,omitempty"` // Why as the interface strings it was made from (Tasks.Source)
	Note        string     `json:"note,omitempty"`    // what a done item came to (a migration's part)
	FailureKind string     `json:"failureKind,omitempty"`
	Permanent   bool       `json:"permanent,omitempty"`
	Again       string     `json:"again,omitempty"` // the task that took this item over (retry, continue the rest)
	// Steam: the Steam client is downloading it after confirming the subscription (Got and
	// Size are its bytes so far and in all, 16 §2.16).
	Steam bool `json:"steam,omitempty"`
	// Step is what SteamCMD is doing for a running item (a SteamCMD* step, 11 §1, GitHub
	// #75); Got and Size are then the bytes it has written of the item's files and their
	// size. Moved is when SteamCMD's output or bytes last moved (Unix ms): a running item that
	// has not moved for a while says where it waits.
	Step  string `json:"step,omitempty"`
	Moved int64  `json:"moved,omitempty"`
}

// Task is one background task.
type SiteTransfer struct {
	Source string `json:"source"`
	Bytes  int64  `json:"bytes"`
	Total  int64  `json:"total"`
	Check  string `json:"check"`
}
type Task struct {
	Transfer *SiteTransfer `json:"transfer,omitempty"`
	ID       string        `json:"id"`
	Kind     string        `json:"kind"` // a Mod library op (view.Lib*) or one of view.Task* kinds
	Lane     string        `json:"lane"`
	Obj      string        `json:"obj"` // what it works on: "14 mods", a pack's name
	State    string        `json:"state"`
	Phase    string        `json:"phase,omitempty"`  // what it does now
	Result   string        `json:"result,omitempty"` // its end in a sentence (self tasks; the lanes' is counted from the items)
	// Detail: the raw error behind a failure Result says in a few words (DetailError), shown
	// in the task's details to copy
	Detail string `json:"detail,omitempty"`
	// ObjText and ResultText are Obj and Result as the interface strings they were made from
	// (Tasks.Source), so the window shows them in the language of the moment.
	ObjText    []TaskText `json:"objText,omitempty"`
	ResultText []TaskText `json:"resultText,omitempty"`
	Closed     bool       `json:"closed,omitempty"` // stopped because the window closed
	// Detached: the work runs in its own process and goes on when the window closes (a
	// pack build, 10 §2): closing ends the record here but does not call its stop.
	Detached bool `json:"detached,omitempty"`
	// Stops: this process can stop the running self task part way (Begin with a stop).
	Stops bool `json:"-"`
	// Standing: the row of work kept elsewhere that waits for something outside RimArcho,
	// for days if need be (the Steam switch queue). It goes with its window; the next one
	// makes its own row. While it waits it holds nothing up (Idle).
	Standing bool       `json:"standing,omitempty"`
	Queued   int64      `json:"queued"` // unix ms
	Start    int64      `json:"start,omitempty"`
	End      int64      `json:"end,omitempty"`
	Done     int        `json:"done,omitempty"`
	Total    int        `json:"total,omitempty"`
	Frac     float64    `json:"frac,omitempty"` // a self task's progress when it has no count
	Step     int        `json:"step,omitempty"` // a pack build's step (1–5)
	Items    []TaskItem `json:"items,omitempty"`
	Seen     bool       `json:"seen,omitempty"`   // a failure the player has looked at
	Target   string     `json:"target,omitempty"` // a pack's name, for its page
	Args     []string   `json:"args,omitempty"`   // maintenance command, for retry after reopening
	Env      string     `json:"env,omitempty"`    // the environment captured at submission
	Owner    string     `json:"owner,omitempty"`  // the window that runs it (newTaskOwner)
	// Net: requests this process made while the task ran that answered only on a later
	// route, as "host route" (17 §2.2: "github.com mirror gh-proxy.com").
	Net []string `json:"net,omitempty"`
}

// TaskText is one interface string with its arguments (Key "": Raw, text that is none).
type TaskText struct {
	Key  string   `json:"k,omitempty"`
	Args []string `json:"a,omitempty"`
	Raw  string   `json:"r,omitempty"`
}

// Ended reports whether the task has finished one way or another.
func (t *Task) Ended() bool {
	return t.State != TaskQueued && t.State != TaskRunning
}

// Idle reports whether the task only waits for something outside RimArcho: other
// background work goes on meanwhile.
func (t *Task) Idle() bool { return t.Standing && t.State == TaskQueued }

func (t *Task) WorkshopSubscription() bool {
	if t.Kind != "subscribe" {
		return false
	}
	if len(t.Args) > 1 && t.Args[1] == "workshop" {
		return true
	}
	for _, it := range t.Items {
		if strings.HasPrefix(it.Ref, "ws:") {
			return true
		}
	}
	return false
}

// Counts are the items by state.
func (t *Task) Counts() map[string]int {
	c := map[string]int{}
	for _, it := range t.Items {
		c[it.State]++
	}
	return c
}

// TaskLimit is how many finished tasks the record keeps.
const TaskLimit = 200

// TaskKeepNewest is how many of the newest finished tasks the record never drops, whatever
// their state (trimTasks).
const TaskKeepNewest = 50

// Tasks is the record and the two lanes' runners. Do runs one item of a lane's task (the
// window passes Mod library's single-item action); Gate holds a lane while it says false (the
// files lane waits for a scan); Changed is told after every change; Ended after a task
// ends. None is called with the record's lock held.
type Tasks struct {
	Do func(kind, ref string) error
	// Batch, when it takes the kind (true), runs a whole task at once: it may check every
	// item first, work on several together and rescan once at the end. It reports each item
	// through b; an item it never reports was not touched.
	Batch func(kind string, refs []string, b BatchCalls) bool
	Gate  func(lane string) bool
	// Source, when set, finds the interface strings a task's text was made from (view.Source):
	// called as a result, a reason or the object is recorded.
	Source  func(string) []TaskText
	Changed func()
	Ended   func(t Task)

	mu       sync.Mutex
	path     string
	list     []*Task
	stopping map[string]bool
	stops    map[string]func() error // a self task's stop
	working  map[string]bool         // lanes with a runner
	selfRuns map[string]func(string) (string, error)
	now      func() time.Time
	forgot   [][2]any // the last Forget: tasks and their places, for Unforget

	owner      string          // this window (Task.Owner)
	written    map[string]bool // this window's tasks in the file as it last wrote it
	gone       map[string]bool // other windows' tasks taken out here, until the next write
	pending    bool            // retry a failed write on the next sync
	syncFailed bool
	stampSeen  fileStamp // the file as last read or written
}

// BatchCalls are how a Batch reports on its items (by their index in the task).
type BatchCalls struct {
	Stopped  func() bool // the player asked the task to stop
	Start    func(i int) // item i is being worked on
	Done     func(i int, err error)
	Progress func(i int, got, total int64)
	// Step: SteamCMD's step for running item i, the bytes of its files written so far and in
	// all, and when its output last moved (TaskItem.Step).
	Step func(i int, step string, got, size, moved int64)
}

// OpenTasks reads the record at path (missing: empty). Tasks that were running or queued
// when their window closed (or ended without closing) become stopped, and this window
// takes them over; another open window's unfinished tasks are left to it.
func OpenTasks(path string) *Tasks {
	ts := &Tasks{path: path, stopping: map[string]bool{}, stops: map[string]func() error{}, working: map[string]bool{}, now: time.Now,
		owner: newTaskOwner(), written: map[string]bool{}, gone: map[string]bool{}}
	if path == "" {
		return ts
	}
	ts.mu.Lock()
	defer ts.mu.Unlock()
	ts.syncLocked(false)
	disk, _ := readTaskFile(path)
	changed := false
	for _, t := range disk {
		if t.Ended() || ownerAlive(t.Owner) {
			continue
		}
		changed = true
		if t.Standing {
			ts.gone[t.ID] = true
			continue
		}
		ts.closeLocked(t)
		t.Owner = ts.owner
		ts.list = append(ts.list, t)
	}
	if changed {
		newestFirst(ts.list)
		ts.saveLocked()
	}
	return ts
}

func (ts *Tasks) ms() int64 { return ts.now().UnixMilli() }

// stamp is a queue time later than every one given before, so the order is the order of
// submission even within a millisecond.
func (ts *Tasks) stamp() int64 {
	n := ts.ms()
	for _, t := range ts.list {
		if t.Queued >= n {
			n = t.Queued + 1
		}
	}
	return n
}

func (ts *Tasks) newID() string {
	return fmt.Sprintf("t%d-%d-%d", ts.now().UnixNano()/1e6, os.Getpid(), taskSeq.Add(1))
}

// List is a copy of the record, newest first, with what other windows ended since.
func (ts *Tasks) List() []Task {
	ts.mu.Lock()
	defer ts.mu.Unlock()
	ts.reloadLocked()
	out := make([]Task, len(ts.list))
	for i, t := range ts.list {
		out[i] = *t
		out[i].Items = slices.Clone(t.Items)
		out[i].Args = slices.Clone(t.Args)
	}
	return out
}

func (ts *Tasks) find(id string) *Task {
	for _, t := range ts.list {
		if t.ID == id {
			return t
		}
	}
	return nil
}

// Submit queues a task of the files or steam lane on items (their Ref and Name; the rest
// is filled in) and starts the lane's runner if it is idle.
func (ts *Tasks) Submit(kind, lane, obj string, items []TaskItem) *Task {
	objText := ts.source(obj) // matching runs outside the lock
	ts.mu.Lock()
	t := &Task{ID: ts.newID(), Kind: kind, Lane: lane, Obj: obj, ObjText: objText, State: TaskQueued, Queued: ts.stamp(), Total: len(items), Owner: ts.owner}
	for _, it := range items {
		it.State, it.Why, it.Again = ItemWait, "", ""
		it.Got, it.Size = 0, 0
		t.Items = append(t.Items, it)
	}
	ts.list = append([]*Task{t}, ts.list...)
	ts.saveLocked() // on file from the start: a window killed before it ends leaves it stopped
	start := !ts.working[lane]
	ts.working[lane] = true
	cp := *t
	ts.mu.Unlock()
	ts.changed()
	if start {
		go ts.run(lane)
	}
	return &cp
}

// Begin records a self task that has started; stop (nil: it cannot be stopped) is what x
// does to it.
func (ts *Tasks) Begin(kind, obj string, stop func() error) string {
	objText := ts.source(obj)
	ts.mu.Lock()
	t := &Task{ID: ts.newID(), Kind: kind, Lane: LaneSelf, Obj: obj, ObjText: objText, State: TaskRunning, Queued: ts.stamp(), Start: ts.ms(), Owner: ts.owner, Stops: stop != nil}
	ts.list = append([]*Task{t}, ts.list...)
	if stop != nil {
		ts.stops[t.ID] = stop
	}
	// on file from the start, so a window killed before it ends leaves it for the next
	// window to mark stopped (OpenTasks) instead of leaving no trace (Linux VM round
	// 2026-12-10, bug 7: a killed automatic check)
	ts.saveLocked()
	ts.mu.Unlock()
	ts.changed()
	return t.ID
}

// Stand records a standing self task (Task.Standing), which starts out waiting. Update
// moves it between waiting and running; Drop takes it away, Finish ends it.
func (ts *Tasks) Stand(kind, obj string, stop func() error) string {
	objText := ts.source(obj)
	ts.mu.Lock()
	t := &Task{ID: ts.newID(), Kind: kind, Lane: LaneSelf, Obj: obj, ObjText: objText, State: TaskQueued, Standing: true, Queued: ts.stamp(), Owner: ts.owner}
	ts.list = append([]*Task{t}, ts.list...)
	ts.stops[t.ID] = stop
	ts.saveLocked()
	ts.mu.Unlock()
	ts.changed()
	return t.ID
}

// Drop takes a standing task's row away without an end: its work goes on another time.
func (ts *Tasks) Drop(id string) {
	ts.mu.Lock()
	ts.list = slices.DeleteFunc(ts.list, func(t *Task) bool { return t.ID == id && t.Standing })
	delete(ts.stops, id)
	delete(ts.stopping, id)
	ts.saveLocked()
	ts.mu.Unlock()
	ts.changed()
}

// BeginOnce is Begin for work that repeats by itself (the files' check, 16 §8.9): an
// earlier task with the same kind and object that ended done, this window's or an earlier
// window's, gives its row to this one, so the task list keeps one row for it, updated in
// place, instead of a line of finished copies. Failed, stopped and partial ones stay.
func (ts *Tasks) BeginOnce(kind, obj string, stop func() error) string {
	ts.mu.Lock()
	keep := ts.list[:0:0]
	for _, t := range ts.list {
		if t.Kind == kind && t.Obj == obj && t.State == TaskDone {
			if t.Owner != ts.owner {
				ts.gone[t.ID] = true // as Forget: the record's merge does not bring it back
			}
			continue
		}
		keep = append(keep, t)
	}
	if len(keep) < len(ts.list) {
		ts.list = keep
		ts.saveLocked()
	}
	ts.mu.Unlock()
	return ts.Begin(kind, obj, stop)
}

// EnqueueSelf schedules work in the RimArcho lane: one of each kind at a time,
// different kinds concurrently (16 §2.16). run reports progress through Update. A request
// equal to a task still waiting (kind, object, arguments, Game Config) joins it: that task
// is returned and nothing more is queued (16 §8.9). So repeated clicks give at most one
// run after the one running, never a line of the same work.
func (ts *Tasks) EnqueueSelf(request Task, run func(string) (string, error)) Task {
	objText := ts.source(request.Obj)
	ts.mu.Lock()
	if ts.selfRuns == nil {
		ts.selfRuns = map[string]func(string) (string, error){}
	}
	if request.ID == "" {
		for _, t := range ts.list {
			if t.Lane == LaneSelf && t.State == TaskQueued && t.Kind == request.Kind && t.Obj == request.Obj && t.Env == request.Env && slices.Equal(t.Args, request.Args) {
				cp := *t
				ts.mu.Unlock()
				return cp
			}
		}
	}
	t := &Task{ID: ts.newID(), Kind: request.Kind, Lane: LaneSelf, Obj: request.Obj, ObjText: objText, Args: slices.Clone(request.Args), Env: request.Env, State: TaskQueued, Queued: ts.stamp(), Owner: ts.owner}
	if prior := ts.find(request.ID); prior != nil && prior.WorkshopSubscription() {
		if prior.State != TaskStopped {
			cp := *prior
			ts.mu.Unlock()
			return cp
		}
		// Continuing a cancelled download keeps its original items and progress; this
		// window runs it now, whichever started it.
		t = prior
		t.State, t.End, t.Result, t.Closed, t.Phase, t.Owner = TaskQueued, 0, "", false, "", ts.owner
		t.ResultText, t.Detail = nil, ""
		for i := range t.Items {
			if t.Items[i].State == ItemSkip {
				t.Items[i].State, t.Items[i].Why, t.Items[i].WhyText = ItemWait, "", nil
			}
		}
	} else {
		ts.list = append([]*Task{t}, ts.list...)
	}
	ts.saveLocked() // on file from the start: a window killed before it ends leaves it stopped
	ts.selfRuns[t.ID] = run
	key := LaneSelf + ":" + t.Kind
	start := !ts.working[key]
	ts.working[key] = true
	cp := *t
	kind := t.Kind
	ts.mu.Unlock()
	ts.changed()
	if start {
		go ts.runSelf(kind, key)
	}
	return cp
}

func (ts *Tasks) runSelf(kind, key string) {
	for {
		ts.mu.Lock()
		var next *Task
		for _, t := range ts.queuedLocked(LaneSelf) {
			if t.Kind == kind {
				next = t
				break
			}
		}
		if next == nil {
			delete(ts.working, key)
			ts.mu.Unlock()
			return
		}
		next.State, next.Start = TaskRunning, ts.ms()
		run := ts.selfRuns[next.ID]
		delete(ts.selfRuns, next.ID)
		id := next.ID
		ts.mu.Unlock()
		ts.changed()
		result, err := func() (result string, err error) {
			defer func() {
				if r := recover(); r != nil {
					err = panicError(next.Kind, r)
				}
			}()
			return run(id)
		}()
		state := TaskDone
		if err != nil {
			state, result = TaskFailed, err.Error()
			if d := ErrorDetail(err); d != "" {
				ts.mu.Lock()
				next.Detail = d
				ts.mu.Unlock()
			}
		}
		if errors.Is(err, context.Canceled) && ts.StopAsked(id) {
			state, result = TaskStopped, "stopped"
		}
		if next.Kind == "subscribe" {
			ts.mu.Lock()
			c := next.Counts()
			next.Done = c[ItemOK] + c[ItemFail]
			if len(next.Items) > 0 && next.Done == len(next.Items) {
				next.Frac = 1
			}
			switch {
			case ts.stopping[id] && c[ItemSkip] > 0:
				state = TaskStopped
			case ts.stopping[id] && len(next.Items) > 0 && c[ItemFail] == 0:
				state = TaskDone
			case c[ItemFail] > 0 && c[ItemOK] > 0:
				state = TaskPartial
			}
			ts.mu.Unlock()
		}
		ts.Finish(id, state, result)
	}
}

// Update changes a running task (a self task's progress).
func (ts *Tasks) Update(id string, f func(t *Task)) {
	ts.mu.Lock()
	t := ts.find(id)
	if t == nil || t.Ended() {
		ts.mu.Unlock()
		return
	}
	f(t)
	ts.mu.Unlock()
	ts.changed()
}

// Finish ends a self task: done, fail or stop, with its result in a sentence.
func (ts *Tasks) Finish(id, state, result string) {
	resultText := ts.source(result)
	ts.mu.Lock()
	t := ts.find(id)
	if t == nil || t.Ended() {
		ts.mu.Unlock()
		return
	}
	t.State, t.Result, t.End, t.Phase = state, result, ts.ms(), ""
	t.ResultText = resultText
	if t.Start > 0 {
		for _, u := range netcfg.FallbacksSince(time.UnixMilli(t.Start)) {
			t.Net = append(t.Net, u.Host+" "+u.Route)
		}
	}
	if state == TaskDone {
		t.Frac = 1
		t.Done = t.Total
	}
	delete(ts.stops, id)
	delete(ts.stopping, id)
	ts.saveLocked()
	cp := *t
	ts.mu.Unlock()
	ts.changed()
	if ts.Ended != nil {
		ts.Ended(cp)
	}
}

// ErrCannotStop: the task has no way to stop part way (a scan, an analysis).
var ErrCannotStop = errors.New("it cannot be stopped part way")

// Stop stops a task: a queued one never starts; a running one of a lane stops after the
// item it is on; a self task is asked to stop.
func (ts *Tasks) Stop(id string) error {
	ts.mu.Lock()
	t := ts.find(id)
	if t == nil {
		ts.mu.Unlock()
		return errors.New("no such task")
	}
	switch {
	case t.State == TaskQueued && !t.Standing:
		t.State, t.End = TaskStopped, ts.ms()
		delete(ts.selfRuns, id)
		for i := range t.Items {
			if t.Items[i].State == ItemWait || t.Items[i].State == ItemRun || t.Items[i].State == "" {
				t.Items[i].State = ItemSkip
			}
		}
		ts.saveLocked()
	case t.State == TaskRunning && t.Lane != LaneSelf:
		ts.stopping[id] = true
	case t.State == TaskRunning || t.Idle():
		stop := ts.stops[id]
		canStop := stop != nil || t.WorkshopSubscription()
		if canStop {
			ts.stopping[id] = true
		}
		ts.mu.Unlock()
		if !canStop {
			return ErrCannotStop
		}
		if stop == nil {
			return nil
		}
		return stop()
	default:
		ts.mu.Unlock()
		return errors.New("it has ended")
	}
	ts.mu.Unlock()
	ts.changed()
	return nil
}

// SetStop attaches a self runner's cancellation once it starts.
func (ts *Tasks) SetStop(id string, stop func() error) {
	ts.mu.Lock()
	t := ts.find(id)
	stopped := t == nil || t.Ended() || ts.stopping[id]
	if !stopped {
		ts.stops[id] = stop
	}
	ts.mu.Unlock()
	if stopped {
		stop()
	}
}

// StopAsked reports whether the player asked a self task to stop (its runner then ends
// it as stopped rather than failed).
func (ts *Tasks) StopAsked(id string) bool {
	ts.mu.Lock()
	defer ts.mu.Unlock()
	return ts.stopping[id]
}

// Again queues a new task with the items of id in state (ItemFail for retry, ItemSkip for
// continue the rest); ref (not "") takes only that item.
func (ts *Tasks) Again(id, state, ref, obj string) (*Task, error) {
	ts.mu.Lock()
	t := ts.find(id)
	if t == nil || t.Lane == LaneSelf {
		ts.mu.Unlock()
		return nil, errors.New("no such task")
	}
	var items []TaskItem
	var took []int
	for i, it := range t.Items {
		if it.State == state && !it.Permanent && it.Again == "" && (ref == "" || it.Ref == ref) {
			items = append(items, it)
			took = append(took, i)
		}
	}
	if len(items) == 0 {
		ts.mu.Unlock()
		return nil, errors.New("nothing to do again")
	}
	// The items belong to the new task from now on: a second press finds nothing to do.
	for _, i := range took {
		t.Items[i].Again = "pending"
	}
	kind, lane := t.Kind, t.Lane
	t.Seen = true
	ts.mu.Unlock()
	nt := ts.Submit(kind, lane, obj, items)
	ts.mu.Lock()
	for _, i := range took {
		if i < len(t.Items) {
			t.Items[i].Again = nt.ID
		}
	}
	ts.mu.Unlock()
	ts.changed()
	return nt, nil
}

// Move moves a queued task by d places in its lane's order (-1: sooner).
func (ts *Tasks) Move(id string, d int) error {
	ts.mu.Lock()
	t := ts.find(id)
	if t == nil || t.State != TaskQueued {
		ts.mu.Unlock()
		return errors.New("only a waiting task moves")
	}
	q := ts.queuedLocked(t.Lane)
	if t.Lane == LaneSelf {
		q = slices.DeleteFunc(q, func(x *Task) bool { return x.Kind != t.Kind })
	}
	i := slices.Index(q, t)
	j := i + d
	if j < 0 || j >= len(q) {
		ts.mu.Unlock()
		return errors.New("it is already there")
	}
	q[i].Queued, q[j].Queued = q[j].Queued, q[i].Queued
	ts.sortLocked()
	ts.mu.Unlock()
	ts.changed()
	return nil
}

// queuedLocked: a lane's waiting tasks, the next one first.
func (ts *Tasks) queuedLocked(lane string) []*Task {
	var q []*Task
	for _, t := range ts.list {
		if t.Lane == lane && t.State == TaskQueued {
			q = append(q, t)
		}
	}
	sort.SliceStable(q, func(a, b int) bool { return q[a].Queued < q[b].Queued })
	return q
}

func (ts *Tasks) sortLocked() {
	sort.SliceStable(ts.list, func(a, b int) bool { return ts.list[a].Queued > ts.list[b].Queued })
}

// Forget takes ended tasks out of the record (their files are not touched); Unforget
// puts the last ones back.
func (ts *Tasks) Forget(ids []string) (int, bool) {
	ts.mu.Lock()
	before, removed := ts.list, maps.Clone(ts.gone)
	var gone [][2]any
	keep := ts.list[:0:0]
	for i, t := range ts.list {
		if slices.Contains(ids, t.ID) && t.Ended() {
			gone = append(gone, [2]any{t, i})
			if t.Owner != ts.owner {
				ts.gone[t.ID] = true
			}
			continue
		}
		keep = append(keep, t)
	}
	ts.list = keep
	if len(gone) > 0 {
		ts.saveLocked()
		if ts.syncFailed {
			ts.list, ts.gone = before, removed
		} else {
			ts.forgot = gone
		}
	}
	ok := !ts.syncFailed
	ts.mu.Unlock()
	ts.changed()
	return len(gone), ok
}

// ClearDone forgets every task that ended done (failures, partial and stopped ones stay).
func (ts *Tasks) ClearDone() (int, bool) {
	ts.mu.Lock()
	var ids []string
	for _, t := range ts.list {
		if t.State == TaskDone {
			ids = append(ids, t.ID)
		}
	}
	ts.mu.Unlock()
	return ts.Forget(ids)
}

// Unforget puts the tasks the last Forget took back where they were.
func (ts *Tasks) Unforget() (int, bool) {
	ts.mu.Lock()
	before, removed := slices.Clone(ts.list), maps.Clone(ts.gone)
	gone := ts.forgot
	for _, g := range gone {
		t, i := *g[0].(*Task), g[1].(int)
		if i > len(ts.list) {
			i = len(ts.list)
		}
		// Put back, it is this window's: the file has it again whoever wrote it first.
		t.Owner = ts.owner
		delete(ts.gone, t.ID)
		ts.list = slices.Insert(ts.list, i, &t)
	}
	if len(gone) > 0 {
		ts.saveLocked()
		if ts.syncFailed {
			ts.list, ts.gone = before, removed
		} else {
			ts.forgot = nil
		}
	}
	ok := !ts.syncFailed
	ts.mu.Unlock()
	ts.changed()
	return len(gone), ok
}

// MarkSeen marks every ended failure as looked at (the page was opened).
func (ts *Tasks) MarkSeen() {
	ts.mu.Lock()
	n := 0
	for _, t := range ts.list {
		if t.Ended() && !t.Seen {
			t.Seen = true
			n++
		}
	}
	if n > 0 {
		ts.saveLocked()
	}
	ts.mu.Unlock()
	if n > 0 {
		ts.changed()
	}
}

// Close marks what still runs or waits as stopped by the window closing, and saves. It
// stops them too, except detached tasks, whose own process goes on.
func (ts *Tasks) Close() {
	ts.mu.Lock()
	var stops []func() error
	for _, t := range ts.list {
		if !t.Ended() {
			if stop := ts.stops[t.ID]; stop != nil && !t.Detached {
				stops = append(stops, stop)
			}
			ts.stopping[t.ID] = true
			ts.closeLocked(t)
		}
	}
	ts.list = slices.DeleteFunc(ts.list, func(t *Task) bool { return t.Standing && t.Closed })
	clear(ts.selfRuns)
	ts.saveLocked()
	ts.mu.Unlock()
	closeTaskOwner(ts.owner)
	for _, stop := range stops {
		stop()
	}
}

func (ts *Tasks) closeLocked(t *Task) {
	t.State, t.Closed, t.Phase = TaskStopped, true, ""
	if t.End == 0 {
		t.End = ts.ms()
	}
	for i := range t.Items {
		if t.Items[i].State == ItemWait || t.Items[i].State == ItemRun {
			t.Items[i].State = ItemSkip
		}
	}
}

func (ts *Tasks) changed() {
	if ts.Changed != nil {
		ts.Changed()
	}
}

// run is a lane's runner: the oldest waiting task, item by item, until none waits.
func (ts *Tasks) run(lane string) {
	for {
		ts.mu.Lock()
		q := ts.queuedLocked(lane)
		if len(q) == 0 {
			ts.working[lane] = false
			ts.mu.Unlock()
			return
		}
		t := q[0]
		t.State, t.Start = TaskRunning, ts.ms()
		ts.mu.Unlock()
		ts.changed()
		ts.runTask(t)
	}
}

func (ts *Tasks) runTask(t *Task) {
	if ts.runBatch(t) {
		ts.mu.Lock()
		ts.endLocked(t)
		return
	}
	for i := 0; ; i++ {
		ts.mu.Lock()
		if i >= len(t.Items) || ts.stopping[t.ID] || t.State != TaskRunning {
			break
		}
		ts.mu.Unlock()
		for ts.Gate != nil && !ts.Gate(t.Lane) {
			time.Sleep(300 * time.Millisecond)
			ts.mu.Lock()
			stop := ts.stopping[t.ID] || t.State != TaskRunning
			ts.mu.Unlock()
			if stop {
				break
			}
		}
		ts.mu.Lock()
		if ts.stopping[t.ID] || t.State != TaskRunning {
			break
		}
		t.Items[i].State = ItemRun
		t.Phase = t.Items[i].Name
		ref := t.Items[i].Ref
		ts.mu.Unlock()
		ts.changed()
		var err error
		if ts.Do == nil {
			err = errors.New("nothing runs this task")
		} else {
			err = ts.do(t.Kind, ref)
		}
		var why string
		var whyText []TaskText
		if err != nil {
			why = err.Error()
			whyText = ts.source(why)
		}
		ts.mu.Lock()
		if err != nil {
			t.Items[i].State, t.Items[i].Why = ItemFail, why
			t.Items[i].WhyText = whyText
		} else {
			t.Items[i].State = ItemOK
		}
		t.Done++
		ts.mu.Unlock()
		ts.changed()
	}
	ts.endLocked(t)
}

// runBatch hands the whole task to Batch when it takes the kind.
func (ts *Tasks) runBatch(t *Task) bool {
	if ts.Batch == nil {
		return false
	}
	stopped := func() bool {
		ts.mu.Lock()
		defer ts.mu.Unlock()
		return ts.stopping[t.ID] || t.State != TaskRunning
	}
	for ts.Gate != nil && !ts.Gate(t.Lane) {
		if stopped() {
			return true
		}
		time.Sleep(300 * time.Millisecond)
	}
	ts.mu.Lock()
	refs := make([]string, len(t.Items))
	for i := range t.Items {
		refs[i] = t.Items[i].Ref
	}
	ts.mu.Unlock()
	var lastProgress time.Time
	downloading, steamCMD := false, false
	partial := func() {
		frac := float64(t.Done)
		for _, it := range t.Items {
			if it.State == ItemRun && it.Size > 0 {
				frac += min(float64(it.Got)/float64(it.Size), 0.99)
			}
		}
		if t.Total > 0 {
			t.Frac = frac / float64(t.Total)
		}
	}
	updateDownload := func() {
		partial()
		t.Phase = fmt.Sprintf("Steam is downloading %d of %d", min(t.Done+1, t.Total), t.Total)
	}
	b := BatchCalls{Stopped: stopped,
		Progress: func(i int, got, total int64) {
			ts.mu.Lock()
			if t.State != TaskRunning || i < 0 || i >= len(t.Items) || t.Items[i].State != ItemRun {
				ts.mu.Unlock()
				return
			}
			t.Items[i].Got, t.Items[i].Size = max(got, 0), max(total, 0)
			downloading = true
			updateDownload()
			notify := lastProgress.IsZero() || ts.now().Sub(lastProgress) >= 500*time.Millisecond
			if notify {
				lastProgress = ts.now()
			}
			ts.mu.Unlock()
			if notify {
				ts.changed()
			}
		},
		Step: func(i int, step string, got, size, moved int64) {
			ts.mu.Lock()
			if t.State != TaskRunning || i < 0 || i >= len(t.Items) || t.Items[i].State != ItemRun {
				ts.mu.Unlock()
				return
			}
			it := &t.Items[i]
			changed := it.Step != step
			it.Step, it.Moved = step, moved
			if size > 0 {
				it.Got, it.Size = max(got, 0), size
			}
			steamCMD = true
			partial()
			notify := changed || lastProgress.IsZero() || ts.now().Sub(lastProgress) >= 500*time.Millisecond
			if notify {
				lastProgress = ts.now()
			}
			ts.mu.Unlock()
			if notify {
				ts.changed()
			}
		},
		Start: func(i int) {
			ts.mu.Lock()
			if i >= 0 && i < len(t.Items) && t.Items[i].State == ItemWait {
				t.Items[i].State = ItemRun
				t.Phase = t.Items[i].Name
			}
			ts.mu.Unlock()
			ts.changed()
		},
		Done: func(i int, err error) {
			var why string
			var whyText []TaskText
			if err != nil {
				why = err.Error()
				whyText = ts.source(why) // matching runs outside the lock
			}
			ts.mu.Lock()
			if i >= 0 && i < len(t.Items) && (t.Items[i].State == ItemWait || t.Items[i].State == ItemRun) {
				if err != nil {
					t.Items[i].State, t.Items[i].Why = ItemFail, why
					t.Items[i].WhyText = whyText
				} else {
					t.Items[i].State = ItemOK
				}
				t.Items[i].Step = ""
				t.Done++
				if downloading {
					updateDownload()
				} else if steamCMD {
					partial()
				}
			}
			ts.mu.Unlock()
			ts.changed()
		}}
	return ts.Batch(t.Kind, refs, b)
}

// endLocked ends a lane task after its items (the lock is held; it is released).
func (ts *Tasks) endLocked(t *Task) {
	if t.State == TaskRunning {
		for i := range t.Items {
			if t.Items[i].State == ItemWait || t.Items[i].State == ItemRun {
				t.Items[i].State, t.Items[i].Step = ItemSkip, ""
			}
		}
		c := t.Counts()
		switch {
		case ts.stopping[t.ID] && c[ItemSkip] > 0:
			t.State = TaskStopped
		case c[ItemFail] == 0:
			t.State = TaskDone
		case c[ItemOK] == 0:
			t.State = TaskFailed
		default:
			t.State = TaskPartial
		}
		t.End, t.Phase = ts.ms(), ""
	}
	delete(ts.stopping, t.ID)
	ts.saveLocked()
	cp := *t
	cp.Items = slices.Clone(t.Items)
	ts.mu.Unlock()
	ts.changed()
	if ts.Ended != nil {
		ts.Ended(cp)
	}
}

// do runs one item; a panic in it fails the item, not the window.
func (ts *Tasks) do(kind, ref string) (err error) {
	defer func() {
		if r := recover(); r != nil {
			err = panicError(kind, r)
		}
	}()
	return ts.Do(kind, ref)
}

// panicError is a recovered task panic as the task's error; the stack goes to the log
// (gui.log in the window), since the task record keeps only the message.
func panicError(kind string, r any) error {
	log.Printf("task %s panicked: %v\n%s", kind, r, debug.Stack())
	return fmt.Errorf("%v", r)
}

// source is Source when set.
func (ts *Tasks) source(s string) []TaskText {
	if ts.Source == nil || s == "" {
		return nil
	}
	return ts.Source(s)
}

// Detach keeps the record in memory only from now on: its folder is gone with an uninstall,
// and a write (or the lock a read takes) would make it again.
func (ts *Tasks) Detach() {
	ts.mu.Lock()
	ts.path = ""
	ts.mu.Unlock()
}

// saveLocked writes the record (taskfile.go): everything running or waiting and the newest
// TaskLimit that ended, this window's and the others'.
func (ts *Tasks) saveLocked() {
	if ts.path == "" {
		ts.list = trimTasks(ts.list)
		return
	}
	ts.syncLocked(true)
}
