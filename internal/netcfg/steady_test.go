package netcfg

import (
	"context"
	"errors"
	"io"
	"strings"
	"testing"
	"time"
)

// TestRule17SteadyDownload: a large download has no limit on its length, only on standing
// still (17 §2.2).
func TestRule17SteadyDownload(t *testing.T) {
	s := NewSteady(context.Background(), 20*time.Millisecond, 1)
	defer s.Stop()
	select {
	case <-s.Ctx.Done():
	case <-time.After(10 * time.Second):
		t.Fatal("a download that brings nothing goes on")
	}
	if err := s.Err(context.Canceled); !errors.Is(err, ErrStalled) {
		t.Fatal(err)
	}

	s = NewSteady(context.Background(), 200*time.Millisecond, 1)
	defer s.Stop()
	for end := time.Now().Add(time.Second); time.Now().Before(end); time.Sleep(10 * time.Millisecond) {
		io.Copy(io.Discard, s.Read(strings.NewReader("x")))
	}
	if s.Ctx.Err() != nil {
		t.Fatal("a moving download was stopped")
	}
	s.Stop()
	if err := s.Err(io.EOF); err != io.EOF {
		t.Fatal(err)
	}
}
