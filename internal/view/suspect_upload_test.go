package view

import (
	"errors"
	"testing"
	"time"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/feedback"
)

// 16 §4.5: upload consent covers the entire preview, except the editable
// note, and only a complete file list no larger than 20 MiB.
func TestSuspectUploadConsent(t *testing.T) {
	s := feedback.Suspect{Workshop: "1001", Updated: 15, Files: []feedback.SuspectFile{{Path: "a.dll", Size: 1}, {Path: "b.dll", Size: 20<<20 - 1}}}
	body := s.Body()
	s.Note = "new"
	if !matchesPreview(body, s) {
		t.Fatal("editing the note invalidated the preview")
	}
	s.Updated++
	if matchesPreview(body, s) {
		t.Fatal("accepted a different Workshop version")
	}
	s.Updated--
	s.Files[0].SHA256 = "changed"
	if matchesPreview(body, s) || matchesPreview("", s) {
		t.Fatal("accepted changed files")
	}
	check := func(available, can, large bool) {
		t.Helper()
		var p SuspectPreview
		p.setFiles(s, available)
		if p.CanUpload != can || p.TooLarge != large || p.Files == nil {
			t.Fatalf("selection %+v", p)
		}
	}
	check(true, true, false)
	check(false, false, false)
	s.Files[0].Size++
	check(true, false, true)
	s.Files[0].Size--
	s.Truncated = true
	check(true, false, false)
	s.Files = nil
	s.Truncated = false
	check(true, false, false)
	lost := errors.Join(app.ErrSuspectReceipt, &app.SuspectUploadError{Number: 1})
	warning, retry := SuspectFailure("home", SuspectRetry{}, lost)
	if warning == T("Report sent, but the files were not uploaded.") {
		t.Fatal("lost verdict receipt not disclosed")
	}
	if reason, r := SuspectFailure("home", SuspectRetry{}, app.ErrSuspectReceipt); r.Number != 0 || reason == "" {
		t.Fatal("successful upload must not offer retry")
	}
	if !retry.Available("home") || retry.Available("other") {
		t.Fatal("wrong retry scope")
	}
	retry.Until = time.Now().Add(-time.Second)
	if retry.Available("home") {
		t.Fatal("expired retry")
	}
}
