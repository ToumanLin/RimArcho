package mcp

import "fmt"

// analyze_lag (19 §10): the lag analysis of a save, or the newest one kept.

const descLag = `Find what slows a save: run it in isolated data with Archo Monitor's profiler (RimWorld 1.7 only), give fps and ticks/s paused, 1x, 3x; deep also ranks Mods by main-thread time (several minutes). last: the newest result, no run.`

type LagIn struct {
	Env            string `json:"env,omitempty" jsonschema:"Game Config (default: current)"`
	Plan           string `json:"plan,omitempty" jsonschema:"plan name (default current)"`
	Save           string `json:"save,omitempty" jsonschema:"list_saves ref, name or .rws path"`
	Deep           bool   `json:"deep,omitempty" jsonschema:"time the Mods' code to rank them"`
	Last           bool   `json:"last,omitempty" jsonschema:"show the newest analysis instead of running one"`
	TimeoutSeconds int    `json:"timeout_seconds,omitempty" jsonschema:"seconds (default as test_run)"`
}

func LagArgv(in LagIn) []string {
	b := argv("lag").pos(in.Save).str("env", in.Env).str("plan", in.Plan).flag("deep", in.Deep).flag("last", in.Last)
	if in.TimeoutSeconds > 0 {
		b.str("timeout", fmt.Sprintf("%ds", in.TimeoutSeconds))
	}
	return b.flag("json", true).a
}

func lagTools() []tool {
	return []tool{reg("analyze_lag", false, false, descLag, LagArgv).section(secGame).reads("last", "true").allOnly()}
}
