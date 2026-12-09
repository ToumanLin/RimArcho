package gametest

import (
	"os"
	"os/exec"
	"testing"
	"time"
)

// 20 §3 "Launch and arrival": a probe run is a map run, and its settle wait defaults to 15 s
// (other runs 5 s).
func TestRule20ProbeDefaults(t *testing.T) {
	probe := Options{Probe: true}
	applyDefaults(&probe)
	if !probe.Map || probe.Settle != 15*time.Second {
		t.Fatalf("probe run: map %v, settle %s", probe.Map, probe.Settle)
	}
	plain := Options{}
	applyDefaults(&plain)
	if plain.Map || plain.Settle != 5*time.Second {
		t.Fatalf("menu run: map %v, settle %s", plain.Map, plain.Settle)
	}
}

// 20 §2 "Report": the peak memory is the highest sample; a sample that cannot be read (the
// process has gone) does not replace an earlier peak.
func TestRule20PeakMemoryKeepsEarlierPeak(t *testing.T) {
	cmd := &exec.Cmd{Path: "unused"}        // never started
	cmd.Process = &os.Process{Pid: 1 << 30} // no such process: its sample reads 0
	g := &gameRun{cmd: cmd, proc: cmdProcess{cmd}, result: &Result{PeakMemoryMB: 512}}
	g.sample()
	if g.result.PeakMemoryMB != 512 {
		t.Fatalf("peak %d MiB after an unavailable sample", g.result.PeakMemoryMB)
	}
}
