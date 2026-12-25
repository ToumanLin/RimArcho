package app

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

// TestSessionFileIsReplacedWhileRead: a test session's record is replaced even while another
// process has it open, which Windows refuses for as long as it is open: the session used to
// end there, its state left at "starting" (20 §2 "Resident sessions").
func TestSessionFileIsReplacedWhileRead(t *testing.T) {
	t.Parallel()
	s := &ResidentSession{State: "starting", dir: t.TempDir()}
	if err := writeResident(s); err != nil {
		t.Fatal(err)
	}
	reader, err := os.Open(filepath.Join(s.dir, "session.json"))
	if err != nil {
		t.Fatal(err)
	}
	defer reader.Close()
	time.AfterFunc(200*time.Millisecond, func() { reader.Close() })
	s.State = "ended"
	if err := writeResident(s); err != nil {
		t.Fatal(err)
	}
	if got, err := readResident(s.dir); err != nil || got.State != "ended" {
		t.Fatalf("%+v %v", got, err)
	}
}
