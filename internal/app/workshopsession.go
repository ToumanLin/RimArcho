package app

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os/exec"
	"path/filepath"
	"time"
)

type verifySessionKey struct{}
type historyOffsetKey struct{}

// The batch loop is sequential: an item keeps its own lock, guard checks,
// staging folder and receipt. Only the anonymous helper process is reused.
type verifySession struct {
	cmd    *exec.Cmd
	cancel context.CancelFunc
	in     io.WriteCloser
	out    *bufio.Scanner
	count  int
}

func withVerifySession(ctx context.Context, n int) (context.Context, func()) {
	if n < 2 || ctx.Value(verifySessionKey{}) != nil {
		return ctx, func() {}
	}
	s := new(verifySession)
	return context.WithValue(ctx, verifySessionKey{}, s), s.close
}

func (s *verifySession) close() {
	if s.cmd == nil {
		return
	}
	s.in.Close()
	// not scheduled: limit how long a stopped batch waits for helper shutdown.
	timer := time.AfterFunc(3*time.Second, s.cancel)
	_ = s.cmd.Wait()
	timer.Stop()
	s.cancel()
	*s = verifySession{}
}

func (s *verifySession) start(ctx context.Context, exe string) error {
	child, cancel := context.WithTimeout(ctx, 20*time.Minute)
	cmd := exec.CommandContext(child, exe)
	cmd.Dir = filepath.Dir(exe)
	hideWindow(cmd)
	in, err := cmd.StdinPipe()
	if err != nil {
		cancel()
		return err
	}
	out, err := cmd.StdoutPipe()
	if err != nil {
		in.Close()
		cancel()
		return err
	}
	if err = cmd.Start(); err != nil {
		in.Close()
		out.Close()
		cancel()
		return err
	}
	s.cmd, s.cancel, s.in, s.out = cmd, cancel, in, bufio.NewScanner(out)
	return nil
}

func (s *verifySession) run(ctx context.Context, exe, dir string, id uint64, payload map[string]any, emit func(connectorEvent)) error {
	if filepath.Dir(dir) != filepath.Dir(exe) {
		return errors.New("unexpected verification staging directory")
	}
	if s.count >= 25 || s.cmd != nil && s.cmd.Path != exe {
		s.close()
	}
	if s.cmd == nil {
		if err := s.start(ctx, exe); err != nil {
			return err
		}
	}
	s.count++
	payload["session"], payload["stageDir"] = true, filepath.Base(dir)
	// not scheduled: cancel an in-flight helper if it stops reporting progress.
	timer := time.AfterFunc(90*time.Second, s.cancel)
	defer timer.Stop()
	if err := json.NewEncoder(s.in).Encode(payload); err != nil {
		s.cancel()
		s.close()
		return err
	}
	if code, ok := readVerifyReceipt(s.out, id, emit, func() { timer.Reset(90 * time.Second) }); ok {
		if code != 0 {
			return fmt.Errorf("Workshop %d revision unavailable", id)
		}
		return nil
	}
	s.cancel()
	s.close()
	if ctx.Err() != nil {
		return ctx.Err()
	}
	return errors.New("Steam verification session ended without an item receipt")
}

func readVerifyReceipt(out *bufio.Scanner, id uint64, emit func(connectorEvent), touch func()) (int, bool) {
	for out.Scan() {
		var ev connectorEvent
		if json.Unmarshal(out.Bytes(), &ev) != nil {
			break
		}
		touch()
		if ev.Stage == "search" || ev.Stage == "login" {
			continue
		}
		if ev.ID != id {
			break
		}
		if ev.Stage == "end" {
			return ev.Code, true
		}
		emit(ev)
	}
	return 0, false
}
