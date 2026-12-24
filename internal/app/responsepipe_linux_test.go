package app

import (
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"syscall"
	"testing"
	"time"
)

// pipeResponse answers as Wails does on Linux: the first header makes a pipe that child
// processes inherit.
type pipeResponse struct {
	h    http.Header
	r, w *os.File
	code int
}

func (p *pipeResponse) Header() http.Header { return p.h }
func (p *pipeResponse) WriteHeader(code int) {
	if p.w != nil {
		return
	}
	var fd [2]int
	if err := syscall.Pipe2(fd[:], 0); err != nil {
		panic(err)
	}
	p.code, p.r, p.w = code, os.NewFile(uintptr(fd[0]), "r"), os.NewFile(uintptr(fd[1]), "w")
}
func (p *pipeResponse) Write(b []byte) (int, error) {
	p.WriteHeader(http.StatusOK)
	return p.w.Write(b)
}

// answered serves one request whose handler answers body, starts a helper that outlives the
// answer while the answer's pipe is open, and reports how long the page waits for its end.
func answered(t *testing.T, seal bool, header func(http.Header), body string) (string, http.Header, time.Duration) {
	t.Helper()
	p := &pipeResponse{h: http.Header{}}
	h := http.Handler(http.HandlerFunc(func(rw http.ResponseWriter, _ *http.Request) {
		header(rw.Header())
		_, _ = io.WriteString(rw, body)
	}))
	if seal {
		h = SealResponsePipes(h)
	}
	h.ServeHTTP(p, httptest.NewRequest("POST", "/wails/runtime", nil))
	child := exec.Command("sleep", "3")
	if err := child.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = child.Process.Kill(); _ = child.Wait() }()
	p.w.Close()
	start := time.Now()
	got, err := io.ReadAll(p.r)
	p.r.Close()
	if err != nil {
		t.Fatal(err)
	}
	return string(got), p.h, time.Since(start)
}

// An answer to the page ends when RimArcho has written it, whatever helper runs meanwhile
// (VM round 13, finding 1). The unsealed case shows the fault the seal is for: should it stop
// failing there, Go or the test changed and the seal is no longer proven.
func TestHelperDoesNotHoldThePagesAnswer(t *testing.T) {
	json := func(h http.Header) { h.Set("Content-Type", "application/json") }
	if _, _, d := answered(t, false, json, "null"); d < 2*time.Second {
		t.Fatalf("unsealed: the answer ended after %v; the helper should have held it", d)
	}
	got, h, d := answered(t, true, json, "null")
	if got != "null" || h.Get("Content-Type") != "application/json" || d > time.Second {
		t.Errorf("sealed: %q, %v, ended after %v", got, h, d)
	}
	got, h, d = answered(t, true, func(http.Header) {}, "<!doctype html><p>x")
	if got != "<!doctype html><p>x" || h.Get("Content-Type") != "text/html; charset=utf-8" || d > time.Second {
		t.Errorf("sealed, no type given: %q, %v, ended after %v", got, h, d)
	}
}

// Helpers started at any moment while answers are written hold none of them: the pipe is
// never open to a fork before it is marked.
func TestHelpersStartedDuringAnswersHoldNone(t *testing.T) {
	stop, ended := make(chan struct{}), make(chan struct{})
	go func() {
		defer close(ended)
		for {
			select {
			case <-stop:
				return
			default:
			}
			c := exec.Command("sleep", "0.8")
			if c.Start() == nil {
				go func() { _ = c.Wait() }()
			}
			time.Sleep(time.Millisecond)
		}
	}()
	h := SealResponsePipes(http.HandlerFunc(func(rw http.ResponseWriter, _ *http.Request) {
		rw.Header().Set("Content-Type", "text/plain")
		_, _ = io.WriteString(rw, "x")
	}))
	held, n := 0, 0
	for end := time.Now().Add(time.Second); time.Now().Before(end) && held == 0; n++ {
		p := &pipeResponse{h: http.Header{}}
		h.ServeHTTP(p, httptest.NewRequest("GET", "/", nil))
		p.w.Close()
		start := time.Now()
		_, _ = io.ReadAll(p.r)
		p.r.Close()
		if time.Since(start) > 300*time.Millisecond {
			held++
		}
	}
	close(stop)
	<-ended
	if held > 0 {
		t.Errorf("answer %d waited for a helper", n)
	}
}
