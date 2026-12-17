package logs

import (
	"os"
	"path/filepath"
	"testing"
)

const perfLine = `{"timestamp":"2026-12-09 12:30:00.000","level":"INFO","message":"[Archo Monitor] perf analysis deep","details":"","count":1,"context":{"perf":{"v":1,"mode":"analysis","deep":true,"complete":true,"save":"Colony","mods":962,"instrumented":2900,"setupMs":610.5,"stages":[{"speed":"Paused","frames":700,"ticks":0,"seconds":12,"fps":58.3,"tps":0,"meanMs":17.1,"p50Ms":16.7,"p95Ms":18,"p99Ms":20,"maxMs":31},{"speed":"Superfast","frames":400,"ticks":1500,"seconds":12,"fps":33.3,"tps":125,"meanMs":30,"p50Ms":29,"p95Ms":41,"p99Ms":49,"maxMs":57}],"cost":{"totalMs":19900,"measuredMs":5600,"modsMs":5500,"gameMs":90,"unattributedMs":10,"modCount":2,"mods":[{"id":"astryl.asabovesobelow2","ms":4900,"share":0.246,"patchMs":4900,"calls":120000,"methods":3,"top":"Patch_GenClosest.Prefix"},{"id":"guezzy.modernui","ms":408,"share":0.0205,"patchMs":0,"calls":9000,"methods":12,"top":"Hud.OnGUI"}]}}},"source":"archo-monitor","schema":1,"kind":"perf"}
`

// TestRule19PerfRecord: 19 §10 and 06 §2: a lag analysis's perf record (version 1) is read
// with its stages and its Mods' costs, newest last, and is not a log entry; a perf record of
// an unknown version or without context is skipped.
func TestRule19PerfRecord(t *testing.T) {
	c := NewCompanion("x")
	c.Feed([]byte(settingsSession+settingsError+perfLine), true)
	if len(c.Entries) != 1 || c.BadLines != 0 {
		t.Fatalf("the perf record became an entry: entries %d, bad %d", len(c.Entries), c.BadLines)
	}
	path := filepath.Join(t.TempDir(), MonitorLog)
	old := `{"timestamp":"2026-12-09 12:00:00.000","level":"INFO","message":"[Archo Monitor] perf analysis","details":"","count":1,"context":{"perf":{"v":0}},"source":"archo-monitor","schema":1,"kind":"perf"}` + "\n"
	if err := os.WriteFile(path, []byte(settingsSession+old+settingsError+perfLine), 0o644); err != nil {
		t.Fatal(err)
	}
	mr, err := ReadMonitorRecords(path, nil)
	if err != nil || mr == nil || len(mr.Perf) != 1 {
		t.Fatalf("records %+v, %v", mr, err)
	}
	p := mr.Perf[0]
	if p.V != 1 || !p.Deep || !p.Complete || p.Save != "Colony" || p.Mods != 962 || p.At.IsZero() || len(p.Stages) != 2 {
		t.Fatalf("record %+v", p)
	}
	if s := p.Stages[1]; s.Speed != "Superfast" || s.TPS != 125 || s.P99Ms != 49 {
		t.Fatalf("stage %+v", s)
	}
	if c := p.Cost; c == nil || c.ModCount != 2 || c.Mods[0].ID != "astryl.asabovesobelow2" || c.Mods[0].PatchMs != 4900 || c.Mods[1].Top != "Hud.OnGUI" {
		t.Fatalf("cost %+v", p.Cost)
	}
}

// TestRule19PerfStep: 19 §10: the lag analysis's progress lines (kind perf-step) are not log
// entries; the newest is kept, so a run without a perf record shows where it stopped.
func TestRule19PerfStep(t *testing.T) {
	step := func(at, s, text string) string {
		return `{"timestamp":"2026-12-09 12:` + at + `.000","level":"INFO","message":"[Archo Monitor] perf ` + s + `: ` + text + `","details":"","count":1,"context":{"perfStep":{"step":"` + s + `","text":"` + text + `"}},"source":"archo-monitor","schema":1,"kind":"perf-step"}` + "\n"
	}
	lines := step("01:00", "wait", "map") + step("02:00", "wait", "long event")
	c := NewCompanion("x")
	c.Feed([]byte(settingsSession+settingsError+lines), true)
	if len(c.Entries) != 1 || c.BadLines != 0 {
		t.Fatalf("a perf-step line became an entry: entries %d, bad %d", len(c.Entries), c.BadLines)
	}
	path := filepath.Join(t.TempDir(), MonitorLog)
	if err := os.WriteFile(path, []byte(settingsSession+lines), 0o644); err != nil {
		t.Fatal(err)
	}
	mr, err := ReadMonitorRecords(path, nil)
	if err != nil || mr == nil || mr.PerfStep == nil || mr.PerfStep.Step != "wait" || mr.PerfStep.Text != "long event" || mr.PerfStep.At.IsZero() || len(mr.Perf) != 0 {
		t.Fatalf("records %+v, %v", mr, err)
	}
}
