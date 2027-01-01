package app

import (
	"testing"
	"time"
)

// TestRule17StudyInterval: 17 §2.2 midnight or clock rollback does not reset the 24-hour wait.
func TestRule17StudyInterval(t *testing.T) {
	now := time.Date(2027, 1, 1, 23, 59, 59, 0, time.UTC)
	old := now.Format(time.RFC3339)
	if !studyDue("", now) || studyDue(old, now.Add(time.Minute)) || studyDue(old, now.Add(-time.Hour)) || !studyDue(old, now.Add(24*time.Hour)) {
		t.Fatal("daily gate")
	}
}
