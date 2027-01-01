package mcp

import "fmt"

// performance (19 §10.1): performance reports, the kept lag analyses. Every action is an
// `archo perf` command, so the text and the rule for what counts as a change are the CLI's;
// a run is a job, since a comparison starts the game several times.

const descPerf = `Performance reports (RimWorld 1.7): run measures a save, compares two lists, saves or Game Configs in turn, or follows several saves of a colony, as a job. list, show, compare two kept ones, export without private data, open, rename, pin, delete (restore undoes).`

// PerfIn is performance.
type PerfIn struct {
	Action         string  `json:"action,omitempty" jsonschema:"list (default), show, compare, export, run, open, rename, pin, unpin, delete or restore"`
	Report         string  `json:"report,omitempty" jsonschema:"id, name or last; :a or :b takes one side of a comparison"`
	With           string  `json:"with,omitempty" jsonschema:"compare: the other report"`
	Name           string  `json:"name,omitempty" jsonschema:"rename, run: the report's name"`
	Format         string  `json:"format,omitempty" jsonschema:"export: text (default), html or data"`
	File           string  `json:"file,omitempty" jsonschema:"export: write here; open: the data file"`
	Env            string  `json:"env,omitempty" jsonschema:"Game Config (default: current)"`
	Saves          StrList `json:"saves,omitempty" jsonschema:"run: the save; several for a colony over time"`
	Plan           string  `json:"plan,omitempty" jsonschema:"run: the plan (default current)"`
	PlanB          string  `json:"plan_b,omitempty" jsonschema:"run: side B's plan"`
	Without        StrList `json:"without,omitempty" jsonschema:"run: packageIds B leaves out, with what needs them"`
	Keep           StrList `json:"keep,omitempty" jsonschema:"run: but not these"`
	SaveB          string  `json:"save_b,omitempty" jsonschema:"run: side B's save"`
	EnvB           string  `json:"env_b,omitempty" jsonschema:"run: side B's Game Config"`
	Times          int     `json:"times,omitempty" jsonschema:"run: runs a side (default 1; 3 to tell a change from noise)"`
	Deep           bool    `json:"deep,omitempty" jsonschema:"run: time the Mods' code"`
	Estimate       bool    `json:"estimate,omitempty" jsonschema:"run: only how long it should take"`
	TimeoutSeconds int     `json:"timeout_seconds,omitempty" jsonschema:"run: each run's limit"`
}

// PerfArgv maps performance to the archo perf commands.
func PerfArgv(in PerfIn) []string {
	one := func(sub string) []string {
		if in.Report == "" {
			return []string{"performance action=" + in.Action + " needs report=<id, name or last>: action=list lists them"}
		}
		return argv("perf", sub).pos(in.Report).a
	}
	switch in.Action {
	case "", "list":
		return []string{"perf", "list"}
	case "show", "pin", "delete", "restore":
		return one(in.Action)
	case "unpin":
		if a := one("pin"); len(a) > 1 {
			return append(a, "--off")
		} else {
			return a
		}
	case "rename":
		if a := one("rename"); len(a) > 1 {
			return append(a, in.Name)
		} else {
			return a
		}
	case "compare":
		if in.With == "" || in.Report == "" {
			return []string{"performance action=compare needs report= and with=: action=list lists them"}
		}
		return argv("perf", "compare").pos(in.Report).pos(in.With).a
	case "export":
		if a := one("export"); len(a) > 1 {
			return (&builder{a}).str("format", in.Format).str("out", in.File).a
		} else {
			return a
		}
	case "open":
		if in.File == "" {
			return []string{"performance action=open needs file="}
		}
		return argv("perf", "open").pos(in.File).a
	case "run":
		return perfRunArgv(in)
	}
	return unknown("performance", in.Action)
}

func perfRunArgv(in PerfIn) []string {
	if len(in.Saves) == 0 {
		return []string{"performance action=run needs saves=[<save>]: list_saves lists them"}
	}
	b := argv("perf", "run")
	for _, s := range in.Saves {
		b.pos(s)
	}
	b.str("plan", in.Plan).str("plan-b", in.PlanB).str("save-b", in.SaveB).str("env-b", in.EnvB).str("name", in.Name).flag("deep", in.Deep)
	for _, id := range in.Without {
		b.str("without", id)
	}
	for _, id := range in.Keep {
		b.str("keep", id)
	}
	if in.Times > 0 {
		b.str("times", fmt.Sprint(in.Times))
	}
	if in.Estimate {
		return b.flag("estimate", true).a
	}
	if in.TimeoutSeconds > 0 {
		b.str("timeout", fmt.Sprintf("%ds", in.TimeoutSeconds))
	}
	return append([]string{jobMarker}, b.a...)
}

func perfTools() []tool {
	// A deleted report comes back with restore for a week and an export never overwrites: not
	// destructive.
	return []tool{reg("performance", false, false, descPerf, PerfArgv).section(secGame).reads("action", "", "list", "show", "compare").readsWithout("file", "action", "export").allOnly()}
}
