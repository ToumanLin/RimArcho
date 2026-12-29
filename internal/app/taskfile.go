package app

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"sync"
	"sync/atomic"
	"time"
)

// The record file is shared by every window open on the same data folder (the GUI, the
// TUI, a second GUI; 16 §2.16). Each window runs and answers for the tasks it started
// (Task.Owner); another window's tasks come from the file: the ended ones are shown, the
// unfinished ones are not (their window has them in memory and writes them when they
// end). A write reads the file back first, keeps the other windows' records and drops
// the ones this window took out, under a lock across processes.

// taskSeq numbers task IDs within the process; the process ID keeps two windows apart.
var taskSeq atomic.Int64

// openOwners are this process's open records (Tasks not yet closed), by owner.
var (
	ownersMu   sync.Mutex
	openOwners = map[string]bool{}
	selfStart  = sync.OnceValue(func() int64 { s, _ := processStart(uint32(os.Getpid())); return s })
)

// newTaskOwner names one open record: process, its start time (so a reused process ID is
// not taken for the window that ended) and a number for several records in one process.
func newTaskOwner() string {
	o := fmt.Sprintf("%d.%d.%d", os.Getpid(), selfStart(), taskSeq.Add(1))
	ownersMu.Lock()
	openOwners[o] = true
	ownersMu.Unlock()
	return o
}

func closeTaskOwner(o string) {
	ownersMu.Lock()
	delete(openOwners, o)
	ownersMu.Unlock()
}

// ownerAlive reports whether the window that started a task is still open.
func ownerAlive(owner string) bool {
	if owner == "" {
		return false // written before records had owners
	}
	ownersMu.Lock()
	open := openOwners[owner]
	ownersMu.Unlock()
	if open {
		return true
	}
	var pid uint32
	var start, n int64
	if _, err := fmt.Sscanf(owner, "%d.%d.%d", &pid, &start, &n); err != nil {
		return false
	}
	if int(pid) == os.Getpid() && start == selfStart() {
		return false // this process, a record it closed
	}
	s, alive := processStart(pid)
	return alive && (s == 0 || start == 0 || s == start)
}

// readTaskFile reads the record; ok is false when the file is there but cannot be read
// (then nothing in it is taken as removed).
func readTaskFile(path string) (list []*Task, ok bool) {
	b, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, true
	}
	if err != nil || json.Unmarshal(b, &list) != nil {
		return nil, false
	}
	for _, t := range list {
		if t == nil || t.ID == "" {
			return nil, false
		}
	}
	return list, true
}

type fileStamp struct {
	mod  time.Time
	size int64
}

func stampOf(path string) fileStamp {
	fi, err := os.Stat(path)
	if err != nil {
		return fileStamp{}
	}
	return fileStamp{fi.ModTime(), fi.Size()}
}

// carryMarks copies what only goes one way (a failure looked at, an item taken over by
// another task) from src to dst, so marks made in either window survive the other's write.
func carryMarks(dst, src *Task) {
	dst.Seen = dst.Seen || src.Seen
	if len(dst.Items) != len(src.Items) {
		return
	}
	for i := range dst.Items {
		if a := src.Items[i].Again; a != "" && (dst.Items[i].Again == "" || dst.Items[i].Again == "pending") {
			dst.Items[i].Again = a
		}
	}
}

// trimTasks keeps everything running or waiting and the newest TaskLimit that ended (16
// §2.16 Records). The newest TaskKeepNewest that ended always stay, so a task that just
// finished is never the one dropped; past those, complete and stopped tasks go first, then
// the rest (failures and partial results are kept longer), each oldest first. Age is when
// the task ended, or was queued when it has no end.
func trimTasks(list []*Task) []*Task {
	var ended []*Task
	for _, t := range list {
		if t.Ended() {
			ended = append(ended, t)
		}
	}
	over := len(ended) - TaskLimit
	if over <= 0 {
		return list
	}
	sort.SliceStable(ended, func(a, b int) bool { return taskAge(ended[a]) > taskAge(ended[b]) })
	drop := map[*Task]bool{}
	for _, tier := range []func(*Task) bool{
		func(t *Task) bool { return t.State == TaskDone || t.State == TaskStopped },
		func(*Task) bool { return true },
	} {
		for i := len(ended) - 1; i >= TaskKeepNewest && over > 0; i-- {
			if t := ended[i]; !drop[t] && tier(t) {
				drop[t] = true
				over--
			}
		}
	}
	return slicesFilter(list, func(t *Task) bool { return !drop[t] })
}

// taskAge orders ended tasks for trimTasks: the end time, or the queue time without one.
func taskAge(t *Task) int64 {
	if t.End > 0 {
		return t.End
	}
	return t.Queued
}

func newestFirst(list []*Task) {
	sort.SliceStable(list, func(a, b int) bool { return list[a].Queued > list[b].Queued })
}

// syncLocked merges the file with this window's record, and writes the result when write
// is set. This window's tasks are as it has them, except ended ones another window took
// out of the file or took over; the other windows' are as the file has them, less the
// ones this window took out.
func (ts *Tasks) syncLocked(write bool) {
	unlock := lockTaskFile(ts.path)
	defer unlock()
	disk, ok := readTaskFile(ts.path)
	write = write || ts.pending
	ts.pending, ts.syncFailed = write, true
	if !ok {
		return
	}
	onDisk := make(map[string]*Task, len(disk))
	for _, d := range disk {
		onDisk[d.ID] = d
	}
	inMem := make(map[string]*Task, len(ts.list))
	for _, t := range ts.list {
		inMem[t.ID] = t
	}
	var file, mem []*Task
	own := map[string]bool{}
	for _, t := range ts.list {
		if t.Owner != ts.owner {
			continue
		}
		d := onDisk[t.ID]
		if t.Ended() && ts.written[t.ID] {
			if d == nil {
				continue // taken out in another window
			}
			if d.Owner != t.Owner {
				continue // another window took it over since (continue the rest, put back)
			}
		}
		if d != nil {
			carryMarks(t, d)
		}
		own[t.ID] = true
		file = append(file, t)
		mem = append(mem, t)
	}
	for _, d := range disk {
		if own[d.ID] || d.Owner == ts.owner || ts.gone[d.ID] {
			continue
		}
		if m := inMem[d.ID]; m != nil {
			carryMarks(d, m)
		}
		file = append(file, d)
		if !d.Ended() {
			continue // runs in another window
		}
		if m := inMem[d.ID]; m != nil {
			*m = *d // keep the pointer: callers may hold it
			d = m
		}
		mem = append(mem, d)
	}
	newestFirst(file)
	newestFirst(mem)
	if write {
		file = trimTasks(file)
		kept := make(map[string]bool, len(file))
		written := map[string]bool{}
		for _, t := range file {
			kept[t.ID] = true
			if t.Owner == ts.owner {
				written[t.ID] = true
			}
		}
		mem = slicesFilter(mem, func(t *Task) bool { return kept[t.ID] || !t.Ended() })
		// Only a write that landed counts: a task marked written but missing from the
		// file reads as taken out in another window on the next sync.
		if !writeTaskFile(ts.path, file) {
			return
		}
		ts.written = written
		clear(ts.gone)
	}
	ts.pending, ts.syncFailed = false, false
	ts.list = mem
	ts.stampSeen = stampOf(ts.path)
}

// writeTaskFile replaces the record through a temporary file, and reports whether it did.
func writeTaskFile(path string, list []*Task) bool {
	b, err := json.Marshal(list)
	if err != nil {
		return false
	}
	os.MkdirAll(filepath.Dir(path), 0o755)
	tmp := path + ".tmp"
	if os.WriteFile(tmp, b, 0o644) != nil {
		return false
	}
	return os.Rename(tmp, path) == nil
}

func slicesFilter(list []*Task, keep func(*Task) bool) []*Task {
	out := list[:0]
	for _, t := range list {
		if keep(t) {
			out = append(out, t)
		}
	}
	return out
}

// Outside reads the record again when another program (the TUI, a CLI command, another
// window) wrote it since this window last did, and says whether it did: the window then
// tells its Background tasks page, which otherwise showed such a row only when opened again
// (VM 2026-12-10 recheck-r1). A record this window wrote itself is no news.
func (ts *Tasks) Outside() bool {
	ts.mu.Lock()
	if ts.path == "" || (!ts.syncFailed && stampOf(ts.path) == ts.stampSeen) {
		ts.mu.Unlock()
		return false
	}
	wasFailed := ts.syncFailed
	ts.syncLocked(false)
	changed := !wasFailed || !ts.syncFailed
	ts.mu.Unlock()
	return changed
}

// reloadLocked takes in what other windows wrote since this one last read the file. A
// file written in the last two seconds is read again even when it looks the same: two
// writes within the clock's tick can leave the same time and size.
func (ts *Tasks) reloadLocked() {
	if ts.path == "" {
		return
	}
	if s := stampOf(ts.path); !ts.syncFailed && s == ts.stampSeen && time.Since(s.mod) > 2*time.Second {
		return
	}
	ts.syncLocked(false)
}

// HistoryUnavailable stays true until the record and this window agree again.
func (ts *Tasks) HistoryUnavailable() bool {
	ts.mu.Lock()
	defer ts.mu.Unlock()
	return ts.syncFailed
}
