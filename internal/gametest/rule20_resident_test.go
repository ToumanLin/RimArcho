package gametest

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// 20 §2 "Resident sessions": a request to a resident game's hook carries an id, and Ask takes
// only the answer with that id: an answer left from another request is never read as this
// one's. A request's argument cannot add lines to it.
func TestRule20AskTakesOnlyItsAnswer(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	stale := `{"id":"old","result":{"program_state":"Playing"}}`
	if err := os.WriteFile(filepath.Join(dir, "response.json"), []byte(stale), 0o644); err != nil {
		t.Fatal(err)
	}
	go func() {
		for end := time.Now().Add(10 * time.Second); time.Now().Before(end); time.Sleep(20 * time.Millisecond) {
			b, err := os.ReadFile(filepath.Join(dir, "request.txt"))
			if err != nil {
				continue
			}
			id, cmd := "", ""
			for _, l := range strings.Split(string(b), "\n") {
				if v, ok := strings.CutPrefix(l, "id="); ok {
					id = v
				}
				if v, ok := strings.CutPrefix(l, "cmd="); ok {
					cmd = v
				}
			}
			if cmd != "state" {
				continue
			}
			// First another request's answer, then this one's.
			os.WriteFile(filepath.Join(dir, "response.json"), []byte(stale), 0o644)
			time.Sleep(150 * time.Millisecond)
			os.WriteFile(filepath.Join(dir, "response.json"), []byte(`{"id":"`+id+`","result":{"program_state":"Entry"}}`), 0o644)
			return
		}
	}()
	r, err := Ask(context.Background(), dir, Request{Cmd: "state"}, 5*time.Second, nil)
	if err != nil || !strings.Contains(string(r.Result), "Entry") {
		t.Fatalf("reply %+v, %v", r, err)
	}
	if _, err := Ask(context.Background(), dir, Request{Cmd: "load", Arg: "a\ncmd=menu"}, time.Second, nil); err == nil {
		t.Fatal("an argument with a line break was sent")
	}
	if _, err := Ask(context.Background(), dir, Request{Cmd: "state"}, 300*time.Millisecond, func() bool { return false }); err != ErrNoAnswer {
		t.Fatalf("a gone game: %v", err)
	}
}
