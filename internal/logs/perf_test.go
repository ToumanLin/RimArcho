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

// TestRule19PerfRecordV2: 19 §10: record v2 (Archo Monitor 0.17.0) adds to each stage its
// hitches (frames over 50 ms) and the garbage collector (collections, full ones, pause time,
// the longest pause, hitches that were mostly a pause, MB allocated per second), and to
// each Mod its spikes (a method over 1 ms and 5 times its usual in a frame), its slowest
// run and the method that spiked most. A v1 record reads with none of them.
func TestRule19PerfRecordV2(t *testing.T) {
	v2 := `{"timestamp":"2026-12-19 12:00:00.000","level":"INFO","message":"[Archo Monitor] perf analysis deep","details":"","count":1,"context":{"perf":{"v":2,"mode":"analysis","deep":true,"complete":true,"save":"","mods":463,` +
		`"stages":[{"speed":"Normal","frames":700,"ticks":706,"seconds":12,"fps":58,"tps":58.8,"meanMs":17,"p50Ms":16.7,"p95Ms":21,"p99Ms":60,"maxMs":274,"hitches":5,"gc":{"count":31,"gen2":1,"pauseMs":180.5,"maxPauseMs":96.2,"hitches":3,"allocMBps":212.4}}],` +
		`"cost":{"totalMs":1000,"measuredMs":800,"modsMs":500,"gameMs":250,"unattributedMs":50,"modCount":1,"mods":[{"id":"a.mod","ms":500,"share":0.5,"patchMs":100,"calls":9,"methods":2,"top":"A.Tick","spikes":7,"maxMs":42.5,"spikeTop":"A.Rare"}]}}},"source":"archo-monitor","schema":1,"kind":"perf"}` + "\n"
	path := filepath.Join(t.TempDir(), MonitorLog)
	if err := os.WriteFile(path, []byte(settingsSession+v2+perfLine), 0o644); err != nil {
		t.Fatal(err)
	}
	mr, err := ReadMonitorRecords(path, nil)
	if err != nil || mr == nil || len(mr.Perf) != 2 {
		t.Fatalf("records %+v, %v", mr, err)
	}
	p := mr.Perf[0]
	s := p.Stages[0]
	if p.V != 2 || s.Hitches != 5 || s.GC == nil || *s.GC != (PerfGC{Count: 31, Gen2: 1, PauseMs: 180.5, MaxPauseMs: 96.2, Hitches: 3, AllocMBps: 212.4}) {
		t.Fatalf("v2 stage %+v gc %+v", s, s.GC)
	}
	if m := p.Cost.Mods[0]; m.Spikes != 7 || m.MaxMs != 42.5 || m.SpikeTop != "A.Rare" {
		t.Fatalf("v2 mod %+v", m)
	}
	if old := mr.Perf[1]; old.V != 1 || old.Stages[0].GC != nil || old.Cost.Mods[0].Spikes != 0 {
		t.Fatalf("v1 reads with no v2 fields: %+v", old)
	}
}

// TestRule19PerfRecordV3: 19 §10: record v3 (Archo Monitor 0.18.0) adds each stage's frame
// history (each value the slowest of historyStep frames) and the analysis game's load to the
// menu: what came before Monitor could time it, the steps timed whole and the costliest
// Mods' share. A v2 record reads with neither.
func TestRule19PerfRecordV3(t *testing.T) {
	v3 := `{"timestamp":"2026-12-19 13:00:00.000","level":"INFO","message":"[Archo Monitor] perf analysis deep","details":"","count":1,"context":{"perf":{"v":3,"mode":"analysis","deep":true,"complete":true,"save":"","mods":463,` +
		`"stages":[{"speed":"Normal","frames":721,"seconds":12,"fps":60,"tps":60,"p50Ms":16.7,"historyStep":3,"history":[16.9,17,90.5]}],` +
		`"load":{"menuMs":125000,"beforeMs":60000,"modCount":420,"steps":[{"step":"patches","ms":9000},{"step":"static","ms":20000}],"mods":[{"id":"a.mod","ms":8000,"xmlMs":500,"patchMs":1500,"defsMs":0,"staticMs":6000,"share":0.064}]}}},"source":"archo-monitor","schema":1,"kind":"perf"}` + "\n"
	path := filepath.Join(t.TempDir(), MonitorLog)
	if err := os.WriteFile(path, []byte(settingsSession+v3+perfLine), 0o644); err != nil {
		t.Fatal(err)
	}
	mr, err := ReadMonitorRecords(path, nil)
	if err != nil || mr == nil || len(mr.Perf) != 2 {
		t.Fatalf("records %+v, %v", mr, err)
	}
	p := mr.Perf[0]
	if s := p.Stages[0]; p.V != 3 || s.HistoryStep != 3 || len(s.History) != 3 || s.History[2] != 90.5 {
		t.Fatalf("v3 stage %+v", s)
	}
	l := p.Load
	if l == nil || l.MenuMs != 125000 || l.BeforeMs != 60000 || l.ModCount != 420 || len(l.Steps) != 2 || l.Steps[1] != (PerfLoadStep{Step: "static", Ms: 20000}) ||
		len(l.Mods) != 1 || l.Mods[0] != (PerfLoadMod{ID: "a.mod", Ms: 8000, XMLMs: 500, PatchMs: 1500, StaticMs: 6000, Share: 0.064}) {
		t.Fatalf("v3 load %+v", l)
	}
	if old := mr.Perf[1]; old.Load != nil || old.Stages[0].History != nil {
		t.Fatalf("older record reads with no v3 fields: %+v", old)
	}
}

// TestRule19PerfRecordV4: 19 §10: record v4 (Archo Monitor 0.20.0) adds each running stage's
// target, the ticks per second the game aimed at. Without it (older, or paused) it is 0.
func TestRule19PerfRecordV4(t *testing.T) {
	v4 := `{"timestamp":"2026-12-26 13:00:00.000","level":"INFO","message":"[Archo Monitor] perf analysis","details":"","count":1,"context":{"perf":{"v":4,"mode":"analysis","deep":false,"complete":true,"save":"","mods":2,` +
		`"stages":[{"speed":"Paused","frames":720,"seconds":12,"fps":60,"tps":0},{"speed":"Superfast","frames":720,"seconds":12,"fps":60,"tps":149,"target":150}]}},"source":"archo-monitor","schema":1,"kind":"perf"}` + "\n"
	path := filepath.Join(t.TempDir(), MonitorLog)
	if err := os.WriteFile(path, []byte(settingsSession+v4+perfLine), 0o644); err != nil {
		t.Fatal(err)
	}
	mr, err := ReadMonitorRecords(path, nil)
	if err != nil || mr == nil || len(mr.Perf) != 2 {
		t.Fatalf("records %+v, %v", mr, err)
	}
	if s := mr.Perf[0].Stages; s[0].Target != 0 || s[1].Target != 150 {
		t.Fatalf("v4 stages %+v", s)
	}
	if old := mr.Perf[1]; old.Stages[0].Target != 0 {
		t.Fatalf("older record reads with a target: %+v", old)
	}
}
