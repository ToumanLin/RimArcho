package mcp

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/ToumanLin/RimArcho/internal/testkit"
)

// 14 §1: tool calls within one server process run one at a time on its one App: a call
// waits while another holds the server.
func TestRule14CallsOneAtATime(t *testing.T) {
	e := testkit.New(t)
	s := New(e.App, Core)
	s.mu.Lock() // another call is running
	done := make(chan string, 1)
	go func() { out, _ := s.Execute("", []string{"version"}); done <- out }()
	select {
	case out := <-done:
		s.mu.Unlock()
		t.Fatalf("a call ran beside another one:\n%s", out)
	case <-time.After(100 * time.Millisecond):
	}
	s.mu.Unlock()
	select {
	case <-done:
	case <-time.After(10 * time.Second):
		t.Fatal("the waiting call never ran")
	}
}

// 14 §1: the server talks over stdio and is not resident: when the client closes its
// end, Run returns and the process can exit.
func TestRule14ServeEndsWhenClientCloses(t *testing.T) {
	e := testkit.New(t)
	inR, inW, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	outR, outW, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	stdin, stdout := os.Stdin, os.Stdout
	os.Stdin, os.Stdout = inR, outW
	t.Cleanup(func() { os.Stdin, os.Stdout = stdin, stdout; inR.Close(); outR.Close(); outW.Close() })
	done := make(chan error, 1)
	go func() { done <- Run(context.Background(), e.App, Core) }()
	time.Sleep(50 * time.Millisecond)
	inW.Close() // the harness ends the session
	select {
	case <-done:
	case <-time.After(10 * time.Second):
		t.Fatal("the server kept running after its client closed stdin")
	}
}
