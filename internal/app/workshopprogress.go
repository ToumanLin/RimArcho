package app

import (
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/ToumanLin/RimArcho/internal/env"
)

// What SteamCMD is doing for the running item of a Workshop download (TaskItem.Step, 11 §1,
// GitHub #75). SteamCMD's console says only "Downloading item <id> ..." until the item is
// done; its other logs say more: bootstrap_log.txt its own update at start, content_log.txt
// each item's stages and size. Seen in SteamCMD's logs 2026-12-09 and 2026-12-12.
const (
	SteamCMDQueued   = "queued"   // another SteamCMD run holds SteamCMD (accounts.Lock)
	SteamCMDStart    = "start"    // started; nothing in its logs yet
	SteamCMDUpdate   = "update"   // SteamCMD checks for and installs its own update
	SteamCMDLogin    = "login"    // signing in to Steam (anonymously or with the account)
	SteamCMDPrepare  = "prepare"  // asking Steam for the item and its file list, allocating
	SteamCMDDownload = "download" // downloading the item's files
	SteamCMDVerify   = "verify"   // checking files already there
	SteamCMDCommit   = "commit"   // moving the downloaded files into the content folder
)

// steamCMDProgressEvery is how often bytes alone republish the items; a step change does at
// once, and output with no change of step every steamCMDMovedEvery.
const (
	steamCMDProgressEvery = 500 * time.Millisecond
	steamCMDMovedEvery    = 5 * time.Second
	// steamCMDQuietEvery: with nothing new, the items publish again this often, so that a
	// page drawn from them says how long nothing has moved (the page draws on a change only)
	steamCMDQuietEvery = 10 * time.Second
)

var (
	// `AppID 294100 update started : download 0/356445856, store 0/0, reuse 0/0, delta 0/0,
	// stage 0/526408073`: stage is the bytes of files SteamCMD writes for the item.
	steamCMDUpdateStarted = regexp.MustCompile(`(?i)update started\s*:\s*download\s+\d+/(\d+).*?stage\s+\d+/(\d+)`)
	steamCMDContentApp    = regexp.MustCompile(`(?i)\bappid\s+` + env.WorkshopAppID + `\b`)
)

// steamCMDStepOf is the step a line of SteamCMD's console, bootstrap or content log shows,
// "" when it shows none.
func steamCMDStepOf(line string) string {
	low := strings.ToLower(strings.TrimSpace(stampRe.ReplaceAllString(line, "")))
	switch {
	case low == "":
		return ""
	case workshopCurrent.MatchString(line):
		return SteamCMDPrepare
	case strings.Contains(low, "checking for available update"), strings.Contains(low, "checking for update"),
		strings.Contains(low, "downloading update"), strings.Contains(low, "downloading manifest"),
		strings.Contains(low, "manifest download"), strings.Contains(low, "applying update"),
		strings.Contains(low, "extracting package"), strings.Contains(low, "installing update"),
		strings.Contains(low, "verifying installation"):
		return SteamCMDUpdate
	case strings.Contains(low, "loading steam api"), strings.Contains(low, "connecting anonymously"),
		strings.Contains(low, "logging in user"), strings.Contains(low, "waiting for client config"),
		strings.Contains(low, "waiting for user info"), strings.Contains(low, "waiting for license"):
		return SteamCMDLogin
	case strings.Contains(low, "validating active workshop item"):
		return SteamCMDVerify
	}
	if !steamCMDContentApp.MatchString(low) {
		return ""
	}
	switch {
	case steamCMDUpdateStarted.MatchString(low):
		return SteamCMDDownload
	case strings.Contains(low, "workshop update changed"):
		// "Running Update,Downloading,Staging," and the like; a bare "Running Update," or
		// "None" comes between the stages and changes nothing
		_, states, _ := strings.Cut(low, "workshop update changed")
		switch {
		case strings.Contains(states, "committing"):
			return SteamCMDCommit
		case strings.Contains(states, "verifying"), strings.Contains(states, "validating"):
			return SteamCMDVerify
		case strings.Contains(states, "downloading"), strings.Contains(states, "staging"):
			return SteamCMDDownload
		case strings.Contains(states, "reconfiguring"), strings.Contains(states, "preallocating"):
			return SteamCMDPrepare
		}
	case strings.Contains(low, "preallocated"), strings.Contains(low, "starting commit"):
		if strings.Contains(low, "starting commit") {
			return SteamCMDCommit
		}
		return SteamCMDPrepare
	}
	return ""
}

// steamCMDStage is the bytes an item's download writes, from content_log.txt's "update
// started" line (its staged bytes, or the downloaded bytes when it stages none); 0 otherwise.
func steamCMDStage(line string) int64 {
	m := steamCMDUpdateStarted.FindStringSubmatch(line)
	if m == nil || !steamCMDContentApp.MatchString(line) {
		return 0
	}
	download, _ := strconv.ParseInt(m[1], 10, 64)
	stage, _ := strconv.ParseInt(m[2], 10, 64)
	if stage > 0 {
		return stage
	}
	return download
}

// steamCMDLog is one of SteamCMD's logs a run reads, with the console log's lines passed on
// as results (workshopTransfer.line) and the others only as progress.
type steamCMDLog struct {
	tail    *logTail
	console bool
	rank    int // the order of logs within one second: bootstrap, console, content
}

// steamCMDLogs are the logs a Workshop run reads: the console log, and bootstrap_log.txt and
// content_log.txt where SteamCMD writes them: beside the console log (Windows, macOS), and on
// Linux also in SteamCMD's home (~/Steam/logs). Each starts at its end now, as the console
// log does.
func steamCMDLogs(exe, console string, off int64) []steamCMDLog {
	logs := []steamCMDLog{{tail: &logTail{path: console, off: off}, console: true, rank: 1}}
	dirs := []string{filepath.Dir(console)}
	if runtime.GOOS == "linux" {
		// steamCMDHome makes the folder: only Linux SteamCMD keeps its logs there
		if home, err := steamCMDHome(exe); err == nil {
			dirs = append(dirs, filepath.Join(home, "Steam", "logs"))
		}
	}
	var seen []string
	for _, dir := range dirs {
		for _, name := range []string{"bootstrap_log.txt", "content_log.txt"} {
			path := filepath.Join(dir, name)
			key := env.PathKey(path)
			if slices.Contains(seen, key) || samePath(path, console) {
				continue
			}
			seen = append(seen, key)
			rank := 2
			if name == "bootstrap_log.txt" {
				rank = 0 // SteamCMD's updater runs before the client that writes the console log
			}
			logs = append(logs, steamCMDLog{tail: &logTail{path: path, off: fileSize(path)}, rank: rank})
		}
	}
	return logs
}

// steamCMDLine is one line read from one of the logs, with the time stamp it sorts by.
type steamCMDLine struct {
	text    string
	stamp   string
	console bool
	rank    int
}

// readSteamCMDLogs reads what the logs gained, in the order SteamCMD wrote it: by time stamp,
// and within a second (their resolution) the bootstrap log first, whose updater runs before
// the client starts, then the console log, so that the next item's "Downloading item" comes
// before its stages in the content log. A line without a stamp takes the one before it
// in its log; a log without stamps (Linux SteamCMD's console output) sorts first.
func readSteamCMDLogs(logs []steamCMDLog) []steamCMDLine {
	var all []steamCMDLine
	for _, l := range logs {
		stamp := ""
		for _, text := range l.tail.lines() {
			if m := stampRe.FindString(text); m != "" {
				stamp = m
			}
			all = append(all, steamCMDLine{text: text, stamp: stamp, console: l.console, rank: l.rank})
		}
	}
	slices.SortStableFunc(all, func(a, b steamCMDLine) int {
		if c := strings.Compare(a.stamp, b.stamp); c != 0 {
			return c
		}
		return a.rank - b.rank
	})
	return all
}

// steamCMDStatus is the progress of a Workshop run's running item.
type steamCMDStatus struct {
	step     string
	stage    int64 // the item's bytes to write (steamCMDStage), 0 unknown
	base     int64 // bytes written when its download started
	written  int64 // the highest reading of bytes written
	got      int64
	moved    time.Time
	notified time.Time // when the items were last published for progress alone
	from     string    // the time stamp of the log line the step or size comes from
	pending  bool      // bytes not yet published
}

func (w *workshopTransfer) clock() time.Time {
	if w.now != nil {
		return w.now()
	}
	return time.Now()
}

// Connector lanes report independently; only update the item that moved.
func (w *workshopTransfer) connectorProgress(id string, got int64) {
	for i := range w.items {
		it := &w.items[i]
		if it.Ref != "ws:"+id {
			continue
		}
		it.State, it.Step = ItemRun, SteamCMDDownload
		it.Got, it.Moved = got, w.clock().UnixMilli()
		if w.step != nil {
			w.step(id, *it)
		}
		w.publish()
		return
	}
}

// setStep sets the running item's step and publishes it when it changed.
func (w *workshopTransfer) setStep(step string) {
	if w == nil {
		return
	}
	w.status.moved = w.clock()
	if step == w.status.step {
		return
	}
	w.status.step = step
	w.applyStatus(true)
}

// nextItem starts the status over for the item SteamCMD has gone on to, from the console
// line that says so. The logs are read one after the other, so content_log.txt's lines for the
// new item can be read before that console line: a status from lines stamped later than it is
// the new item's and is kept.
func (w *workshopTransfer) nextItem(line string) {
	stamp := stampRe.FindString(line)
	if stamp != "" && w.status.from > stamp {
		return
	}
	w.status = steamCMDStatus{step: SteamCMDPrepare, written: w.status.written, moved: w.clock(), from: stamp}
}

// note follows a line of any of SteamCMD's logs: it moved, and may show a new step or the
// item's size. A line stamped before the one the status comes from changes neither (it was
// read late, nextItem).
func (w *workshopTransfer) note(line string) {
	if w == nil {
		return
	}
	now := w.clock()
	w.status.moved = now
	changed := false
	stamp := stampRe.FindString(line)
	if stamp == "" || stamp >= w.status.from {
		if stage := steamCMDStage(line); stage > 0 {
			w.status.stage, w.status.base, w.status.got = stage, w.status.written, 0
			changed = true
		}
		if step := steamCMDStepOf(line); step != "" && step != w.status.step {
			w.status.step, changed = step, true
		}
		if changed && stamp != "" {
			w.status.from = stamp
		}
	}
	w.applyStatus(changed || now.Sub(w.status.notified) >= steamCMDMovedEvery)
}

// sample takes a reading of the bytes SteamCMD has written (SteamCMDProc's Written): while an
// item downloads, those past the reading at its start are its files arriving. Bytes publish
// at most every steamCMDProgressEvery; a reading held back publishes with a later one.
func (w *workshopTransfer) sample(written int64) {
	if w == nil {
		return
	}
	if written > w.status.written {
		w.status.written, w.status.moved = written, w.clock()
		if w.status.stage > 0 && (w.status.step == SteamCMDDownload || w.status.step == SteamCMDVerify) {
			if got := min(max(written-w.status.base, 0), w.status.stage); got != w.status.got {
				w.status.got, w.status.pending = got, true
			}
		}
	}
	if w.status.pending && w.clock().Sub(w.status.notified) >= steamCMDProgressEvery {
		w.applyStatus(true)
	}
}

// quiet publishes the items again when nothing has for steamCMDQuietEvery (runWorkshopSteamCMD
// calls it every poll): the window's line about how long nothing has moved stays current.
func (w *workshopTransfer) quiet() {
	if w == nil || w.status.step == "" || w.clock().Sub(w.status.notified) < steamCMDQuietEvery {
		return
	}
	w.applyStatus(true)
}

// applyStatus writes the status into the running item and publishes the items when publish.
func (w *workshopTransfer) applyStatus(publish bool) {
	for i := range w.items {
		it := &w.items[i]
		if it.State != ItemRun {
			continue
		}
		it.Step, it.Moved = w.status.step, w.status.moved.UnixMilli()
		if w.status.stage > 0 {
			it.Got, it.Size = w.status.got, w.status.stage
		}
	}
	if w.step != nil {
		for _, it := range w.items {
			if it.State == ItemRun {
				w.step(strings.TrimPrefix(it.Ref, "ws:"), it)
			}
		}
	}
	if publish {
		w.status.notified, w.status.pending = w.clock(), false
		w.publish()
	}
}
