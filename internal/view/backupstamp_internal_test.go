package view

import (
	"testing"
	"time"
)

// 16 §2.9: a backup's label has its year only when it is not this one, so that the labels of
// several backups differ within a narrow column.
func TestBackupStamp(t *testing.T) {
	now := time.Now()
	this := time.Date(now.Year(), 3, 4, 15, 6, 0, 0, time.Local)
	if got := libStamp(this); got != "03/04 15:06" {
		t.Error(got)
	}
	if got := libStamp(this.AddDate(-1, 0, 0)); got != this.AddDate(-1, 0, 0).Format("2006/01/02 15:04") {
		t.Error(got)
	}
}
