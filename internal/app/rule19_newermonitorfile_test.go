package app_test

import (
	"path/filepath"
	"strings"
	"testing"
)

// TestRule19NewerMonitorLogReadAsTheFile: `archo log --file` on an Archo Monitor log written
// by a newer Monitor (schema above the one this RimArcho reads) says "Monitor is newer than
// RimArcho, update RimArcho", as the game log page does, and lists none of its lines (19 §4;
// 1.1.11 VM round V1, Bug 11: it printed only "0 clusters"). A Monitor log of the schema
// this RimArcho reads says nothing of the kind.
func TestRule19NewerMonitorLogReadAsTheFile(t *testing.T) {
	t.Parallel()
	e := setup(t, false)
	dir := t.TempDir()
	newer := filepath.Join(dir, "AM-schema2.log")
	e.WriteFile(newer, `{"timestamp":"2026-12-10 04:26:00.000","level":"INFO","message":"[Archo Monitor] session abc","source":"archo-monitor","schema":2,"kind":"session","context":{"session":"abc","version":"2.0.0"}}
{"timestamp":"2026-12-10 04:26:01.000","level":"ERROR","message":"boom","source":"archo-monitor","schema":2,"id":"0000abcd","count":1,"total":1}
`)
	out := e.MustRun("log", "--file", newer)
	if !strings.Contains(out, "Monitor is newer than RimArcho. Update RimArcho.") || strings.Contains(out, "boom") {
		t.Errorf("archo log on a newer Monitor log:\n%s", out)
	}
	current := filepath.Join(dir, "AM-schema1.log")
	e.WriteFile(current, `{"timestamp":"2026-12-10 04:26:01.000","level":"ERROR","message":"boom","source":"archo-monitor","schema":1,"id":"0000abcd","count":1,"total":1}
`)
	if out := e.MustRun("log", "--file", current); strings.Contains(out, "Monitor is newer") {
		t.Errorf("archo log on a schema-1 Monitor log:\n%s", out)
	}
}
