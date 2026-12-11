package gametest

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// A resident session (20 §2) keeps one offline 1.7 game alive between test runs. The archo
// process that started it (the session's supervisor) holds the game through Live: it watches
// for Steam, a crash and the game's exit. Runs and queries in other archo processes talk to the
// game's test hook through files in the session's folder (Ask): request.txt and response.json
// carry an id, so an answer is never taken for another request's. Nothing listens on a port.

// Live is a resident session's game, started by Start and kept at the main menu.
type Live struct {
	g *gameRun
}

// Start starts an offline game like Run in menu mode and keeps it alive once it reached the
// menu. A game that did not get there is stopped: the result says why and Live is nil.
func Start(ctx context.Context, o Options) (*Live, *Result, error) {
	if o.Offline == nil {
		return nil, nil, errors.New("gametest: a resident game must be offline (1.7 with the test hook)")
	}
	if o.Map || o.Save != "" || o.Probe || o.Ticks > 0 {
		return nil, nil, errors.New("gametest: a resident game starts at the main menu")
	}
	o.keep = true
	g, result, err := run(ctx, o)
	if g == nil {
		return nil, result, err
	}
	return &Live{g: g}, result, err
}

func (l *Live) Pid() int        { return l.g.proc.Pid() }
func (l *Live) LogPath() string { return l.g.logPath }

// Watch checks the game once; it returns "" while it may keep running, else why it ended or
// must end now: exited, crashed, steam-touched or offline-failed.
func (l *Live) Watch() string {
	g := l.g
	if g.exitedEarly() {
		return "exited"
	}
	g.sample()
	now := g.o.Now()
	if err := g.tail.read(g.logPath, now); err == nil && g.tail.crashed {
		return "crashed"
	}
	if !g.checkOffline() {
		return offlineStatus(g.result.Offline)
	}
	return ""
}

// Evidence is the game's offline evidence so far.
func (l *Live) Evidence() *OfflineEvidence { return l.g.result.Offline }

// PeakMemoryMB is the game's peak memory so far.
func (l *Live) PeakMemoryMB() int64 { return l.g.result.PeakMemoryMB }

// Stop kills and reaps the game and closes its captures.
func (l *Live) Stop() error {
	g := l.g
	var err error
	if g.exitedEarly() {
		err = g.exited(<-g.done)
	} else {
		err = g.stop()
	}
	if g.logFile != nil {
		err = errors.Join(err, g.logFile.Close())
		g.logFile = nil
	}
	return errors.Join(err, g.stdout.Close())
}

// Request is one request to a resident game's test hook.
type Request struct {
	Cmd, Arg string
	// Shot: save the game's screenshot to this path. Check: run the self-checks.
	Shot  string
	Check bool
}

// Reply is the hook's answer to a Request.
type Reply struct {
	ID               string          `json:"id"`
	Result           json.RawMessage `json:"result"`
	SteamInitialized *bool           `json:"steam_initialized"`
	ProgramState     string          `json:"program_state"`
	Shot             string          `json:"shot"`
	ShotError        string          `json:"shot_error"`
	Check            *SelfCheck      `json:"check"`
	Error            string          `json:"error"`
}

// ResultError is the error a command's result reports, or "".
func (r *Reply) ResultError() string {
	var e struct {
		Error string `json:"error"`
	}
	if json.Unmarshal(r.Result, &e) == nil {
		return e.Error
	}
	return ""
}

// ErrNoAnswer: the hook did not answer in time (the game hangs, or is gone).
var ErrNoAnswer = errors.New("gametest: the game's test hook did not answer")

// Ask sends req to the hook of the game whose run folder is dir and waits up to wait for the
// answer with the same id. alive, when given, stops the wait once the game is gone. The caller
// holds the session's lock, so there is one request at a time.
func Ask(ctx context.Context, dir string, req Request, wait time.Duration, alive func() bool) (*Reply, error) {
	id := strconv.FormatInt(time.Now().UnixNano(), 36)
	var b strings.Builder
	fmt.Fprintf(&b, "id=%s\n", id)
	if req.Cmd != "" {
		fmt.Fprintf(&b, "cmd=%s\n", req.Cmd)
	}
	if req.Arg != "" {
		if strings.ContainsAny(req.Arg, "\r\n") {
			return nil, errors.New("gametest: a request argument has no line breaks")
		}
		fmt.Fprintf(&b, "arg=%s\n", req.Arg)
	}
	if req.Shot != "" {
		fmt.Fprintf(&b, "shot=%s\n", req.Shot)
	}
	if req.Check {
		b.WriteString("check=1\n")
	}
	respPath, reqPath := filepath.Join(dir, "response.json"), filepath.Join(dir, "request.txt")
	os.Remove(respPath)
	tmp := reqPath + ".tmp"
	if err := os.WriteFile(tmp, []byte(b.String()), 0o644); err != nil {
		return nil, err
	}
	if err := os.Rename(tmp, reqPath); err != nil {
		return nil, err
	}
	defer os.Remove(reqPath)
	end := time.Now().Add(wait)
	for {
		if raw, err := os.ReadFile(respPath); err == nil {
			var r Reply
			if json.Unmarshal(raw, &r) == nil && r.ID == id {
				os.Remove(respPath)
				if r.Shot != "" && r.ShotError == "" {
					settleShot(ctx, r.Shot, time.Now().Add(ShotWait))
				}
				return &r, nil
			}
		}
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if time.Now().After(end) || alive != nil && !alive() {
			return nil, ErrNoAnswer
		}
		time.Sleep(100 * time.Millisecond)
	}
}

// DisplaysOffNote says why a run has no screenshot when the displays were off.
const DisplaysOffNote = "the displays are off (asleep), and the game writes no screenshot then; the run did not wait for one"

// DisplaysOff reports whether the displays are off now, when a run asks the game for its
// screenshot: the game then writes none (20 §2), so the run skips it instead of waiting
// ShotWait. check replaces the system's answer (tests).
func DisplaysOff(check func() bool) bool {
	if check != nil {
		return check()
	}
	return displaysOff()
}

// ShotWait bounds the wait for the game's screenshot after the hook's answer: the game writes it
// at the end of the frame. With the displays asleep the game writes none (host 2026-12-11).
const ShotWait = 10 * time.Second

// settleShot waits until the game has written the screenshot (its size stops changing).
func settleShot(ctx context.Context, path string, end time.Time) {
	var size int64 = -1
	for time.Now().Before(end) && ctx.Err() == nil {
		if st, err := os.Stat(path); err == nil && st.Size() > 0 {
			if st.Size() == size {
				return
			}
			size = st.Size()
		}
		time.Sleep(300 * time.Millisecond)
	}
}
