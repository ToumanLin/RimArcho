package cmds

import (
	"cmp"
	"errors"
	"fmt"
	"os"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/render"
)

// `archo perf …`: performance reports (19 §10.1). `archo lag` makes one of a single run;
// these make comparisons, and read, compare, export and manage every kept report.

// PerfExport makes a report's export (view.PerfExport, set by package view: cmds cannot
// import it).
var PerfExport func(c *Ctx, r *app.PerfReport, format string) ([]byte, error)

const perfRefNote = "A report is named by its id, its name or `last`. `<report>+<report>` is the two side by side; `<report>:a` and `<report>:b` are the sides of a comparison."

func init() {
	register(&Command{Name: "perf run", Args: "<save>…", Summary: "measure a save's speed and each Mod's time (1.7) and keep the report; compare two lists, saves or Game Configs in turn, or several saves of one colony", MinArgs: 1, MaxArgs: -1,
		Flags: []Flag{
			{Name: "env", Value: "<name>", Help: "the Game Config (side A's)"},
			{Name: "plan", Value: "<plan>", Help: "the list (side A's; default: the current plan)"},
			{Name: "compare", Help: "run two sides, A and B, in turn (A B B A …); B is A with what --plan-b, --save-b and --env-b change"},
			{Name: "plan-b", Value: "<plan>", Help: "side B's list"},
			{Name: "save-b", Value: "<save>", Help: "side B's save"},
			{Name: "env-b", Value: "<name>", Help: "side B's Game Config"},
			{Name: "without", Value: "<packageId>", Multi: true, Help: "side B is the list without this Mod and the Mods that need it; the list itself is not changed"},
			{Name: "keep", Value: "<packageId>", Multi: true, Help: "with --without: leave this Mod in although it needs one that is left out"},
			{Name: "times", Value: "<n>", Help: "runs a side (default 1; 3 or 5 can tell a change from noise)"},
			{Name: "deep", Help: "also time every Mod's Harmony patches and own methods (about a minute and a half more a run)"},
			{Name: "name", Value: "<name>", Help: "the report's name"},
			{Name: "timeout", Value: "<duration>", Help: "each run's limit (default: as test run)"},
			{Name: "estimate", Help: "only say how long it should take"},
			{Name: "json", Help: "print the report as JSON"},
		},
		Notes: []string{"Several saves make a growth report: the same list over each, oldest first. Every finished run is kept at once, so a stop or a failed run loses no other."},
		Run:   perfRunCmd})
	register(&Command{Name: "perf list", Summary: "list the kept performance reports", MaxArgs: 0, Run: perfListCmd})
	register(&Command{Name: "perf show", Args: "<report>", Summary: "show a performance report", MinArgs: 1, MaxArgs: 1,
		Flags: []Flag{{Name: "json", Help: "print the whole report as JSON"}}, Notes: []string{perfRefNote}, Run: perfShowCmd})
	register(&Command{Name: "perf compare", Args: "<report> <report>", Summary: "put two kept reports side by side", MinArgs: 2, MaxArgs: 2, Notes: []string{perfRefNote}, Run: perfCompareCmd})
	register(&Command{Name: "perf export", Args: "<report>", Summary: "write a report for others: a web page, a data file another RimArcho opens, or text; without user name, file paths or save contents", MinArgs: 1, MaxArgs: 1,
		Flags: []Flag{{Name: "format", Value: "html|data|text", Help: "default: text"}, {Name: "out", Value: "<file>", Help: "default: print to stdout"}}, Notes: []string{perfRefNote}, Run: perfExportCmd})
	register(&Command{Name: "perf open", Args: "<file>", Summary: "keep a report's data file (" + app.PerfFileExt + ") from another RimArcho, to read and compare", MinArgs: 1, MaxArgs: 1, Run: perfOpenCmd})
	register(&Command{Name: "perf rename", Args: "<report> <name>", Summary: `name a report ("" takes the name away)`, MinArgs: 2, MaxArgs: 2, Run: perfRenameCmd})
	register(&Command{Name: "perf pin", Args: "<report>", Summary: "keep a report at the top of the list", MinArgs: 1, MaxArgs: 1, Flags: []Flag{{Name: "off", Help: "no longer"}}, Run: perfPinCmd})
	register(&Command{Name: "perf delete", Args: "<report>", Summary: "delete a report (perf restore brings it back for a week)", MinArgs: 1, MaxArgs: 1, Run: perfDeleteCmd})
	register(&Command{Name: "perf restore", Args: "<id>", Summary: "bring a deleted report back", MinArgs: 1, MaxArgs: 1, Run: perfRestoreCmd})
}

// perfSpec is the setup the words of `perf run` name.
func perfSpec(args *Args) (app.PerfSpec, error) {
	s := app.PerfSpec{Kind: app.PerfSingle, A: app.PerfSideSpec{Env: args.Str("env"), Plan: args.Str("plan"), Save: args.Pos[0]},
		B: app.PerfSideSpec{Env: args.Str("env-b"), Plan: args.Str("plan-b"), Save: args.Str("save-b"), Without: args.List("without"), Keep: args.List("keep")}, Deep: args.Bool("deep"), Name: args.Str("name")}
	two := args.Bool("compare") || !s.B.IsZero()
	switch {
	case two && len(args.Pos) > 1:
		return s, &UsageError{Msg: "a comparison has one save (and --save-b); several saves are a growth report"}
	case two:
		s.Kind = app.PerfCompare
	case len(args.Pos) > 1:
		s.Kind, s.Saves, s.A.Save = app.PerfGrowth, args.Pos, ""
	}
	if args.Bool("times") {
		n, err := strconv.Atoi(args.Str("times"))
		if err != nil || n < 1 {
			return s, &UsageError{Msg: "--times needs a number, such as 3"}
		}
		s.Times = n
	}
	return s, nil
}

func perfRunCmd(c *Ctx, args *Args) (*render.Doc, error) {
	spec, err := perfSpec(args)
	if err != nil {
		return nil, err
	}
	total, runs, err := c.App.EstimatePerf(spec)
	if err != nil {
		return nil, err
	}
	if args.Bool("estimate") {
		d, root := render.New("performance run: " + render.Plural(runs, "run"))
		root.KV("time", perfAbout(total))
		return d, c.perfWithoutDoc(root, spec)
	}
	h := app.PerfHooks{Progress: c.progressCtx()}
	if args.Bool("timeout") {
		if h.Timeout, err = time.ParseDuration(args.Str("timeout")); err != nil || h.Timeout <= 0 {
			return nil, &UsageError{Msg: "--timeout needs a positive duration, such as 20m"}
		}
	}
	if h.Progress != nil {
		h.Event = func(e app.PerfEvent) { h.Progress(app.PerfEventLine(e)) }
	}
	ctx := app.StopOnStdin(c.Context)
	r, err := c.App.RunPerf(ctx, spec, h)
	if err != nil {
		return nil, err
	}
	if args.Bool("json") {
		return perfJSON(r)
	}
	return perfDocOf(c, r, r.ID), nil
}

// perfWithoutDoc says which Mods side B leaves out, and which other parts of them stay.
func (c *Ctx) perfWithoutDoc(root *render.Node, spec app.PerfSpec) error {
	if len(spec.B.Without) == 0 {
		return nil
	}
	side := spec.B
	side.Env, side.Plan = cmp.Or(side.Env, spec.A.Env), cmp.Or(side.Plan, spec.A.Plan)
	w, err := c.App.PerfWithoutOf(side)
	if err != nil {
		return err
	}
	n := root.Section("B runs without")
	for _, m := range w.Asked {
		n.Add(m.ID + " " + m.Name)
	}
	for _, m := range w.Needs {
		if m.Out {
			n.Add(m.ID + " " + m.Name + "  needs it (--keep " + m.ID + " leaves it in)")
		}
	}
	for _, id := range w.Gone {
		n.Add(id + "  is not in the list")
	}
	var f *render.Node
	for _, m := range w.Family {
		if m.Out {
			continue
		}
		if f == nil {
			f = root.Section("other parts of the same Mod, which stay in B (--without takes one out)")
		}
		f.Add(m.ID + " " + m.Name)
	}
	return nil
}

func perfAbout(d time.Duration) string {
	if d <= 0 {
		return "unknown (no earlier test run of this Game Config to go by)"
	}
	return "about " + d.Round(time.Minute).String()
}

func perfJSON(r *app.PerfReport) (*render.Doc, error) {
	b, err := lineJSON(r)
	return &render.Doc{Raw: string(b) + "\n"}, err
}

func perfListCmd(c *Ctx, _ *Args) (*render.Doc, error) {
	l := c.App.PerfReports()
	d, root := render.New("performance reports: " + strconv.Itoa(len(l)))
	rows := make([][]string, 0, len(l))
	for _, s := range l {
		var tps []string
		for _, x := range s.Sides {
			tps = append(tps, fmt.Sprintf("%.0f", x.TPS))
		}
		what := s.Kind
		if s.Done < s.Asked {
			what += fmt.Sprintf(" (%d of %d runs)", s.Done, s.Asked)
		}
		var marks []string
		if s.Pinned {
			marks = append(marks, "pinned")
		}
		if s.Opened {
			marks = append(marks, "from a file")
		}
		rows = append(rows, []string{s.ID, s.Title, what, strings.Join(tps, " / ") + " ticks/s at speed 3", perfSummaryVerdict(s), strings.Join(marks, ", ")})
	}
	root.AddColumns(rows)
	if len(l) == 0 {
		d.AddNext("archo perf run <save> --deep")
	}
	return d, nil
}

func perfSummaryVerdict(s app.PerfSummary) string {
	switch s.Kind {
	case app.PerfCompare:
		v := perfVerdictText(s.Change)
		if s.NewErrors > 0 {
			v += fmt.Sprintf("; %s only in B", render.Plural(s.NewErrors, "error kind"))
		}
		return v
	case app.PerfGrowth:
		return perfTrendWord[s.Trend.Verdict]
	}
	return ""
}

var perfTrendWord = map[string]string{"down": "slower from save to save", "up": "faster from save to save", "same": "no steady change",
	"unsure": "too few runs to tell a trend from noise", "": "not measured"}

// perfVerdictText is a comparison's result at one speed: a change only by the rule.
func perfVerdictText(c app.PerfChange) string {
	switch c.Verdict {
	case "up":
		return fmt.Sprintf("B %.0f%% faster (the runs do not overlap)", 100*c.Change)
	case "down":
		return fmt.Sprintf("B %.0f%% slower (the runs do not overlap)", -100*c.Change)
	case "same":
		return "no difference found (the runs overlap or are under 5% apart)"
	case "unsure":
		return fmt.Sprintf("cannot tell a change from noise with one run on a side (this time B %+.0f%%)", 100*c.Change)
	case "target":
		return "not comparable: the game aimed at another speed on each side"
	}
	return "not measured on both sides"
}

func perfShowCmd(c *Ctx, args *Args) (*render.Doc, error) {
	r, err := c.App.PerfReport(args.Pos[0])
	if err != nil {
		return nil, err
	}
	if args.Bool("json") {
		return perfJSON(r)
	}
	return perfDocOf(c, r, args.Pos[0]), nil
}

func perfCompareCmd(c *Ctx, args *Args) (*render.Doc, error) {
	ref := args.Pos[0] + "+" + args.Pos[1]
	r, err := c.App.PerfReport(ref)
	if err != nil {
		return nil, err
	}
	return perfDocOf(c, r, ref), nil
}

// perfDocOf prints a report as an outline: a single run as `archo lag` does.
func perfDocOf(c *Ctx, r *app.PerfReport, ref string) *render.Doc {
	var d *render.Doc
	if r.Kind == app.PerfSingle {
		i := slices.IndexFunc(r.Runs, func(x app.PerfRun) bool { return x.Perf != nil })
		if i >= 0 {
			d = lagDoc(c.App.Lag(r, i))
		}
	}
	if d == nil {
		var root *render.Node
		d, root = render.New("performance report: " + r.Title() + "  " + r.Kind)
		root.KV("when", r.At.In(c.App.Loc).Format("2006-01-02 15:04"))
		for i, s := range r.Sides {
			root.KV(perfSideWord(r, i), fmt.Sprintf("save %s, plan %s (%s), env:%s %s", s.Save, s.Plan, render.Plural(len(s.Mods), "Mod"), s.Env, s.GameVersion))
		}
		if r.Apart {
			root.KV("note", "the two ran at different times, so the computer's state may differ too")
		}
		switch r.Kind {
		case app.PerfCompare:
			perfCompareDoc(root, r)
		case app.PerfGrowth:
			perfGrowthDoc(root, r)
		}
		perfRunsDoc(root, r)
	}
	if r.ID != "" {
		d.AddNext("archo perf export " + quoteArg(ref) + " --format html --out report.html")
	}
	return d
}

func perfSideWord(r *app.PerfReport, i int) string {
	if r.Kind == app.PerfCompare {
		return string(rune('A' + i))
	}
	return strconv.Itoa(i + 1)
}

func perfCompareDoc(root *render.Node, r *app.PerfReport) {
	c := app.ComparePerf(r)
	if w := c.Without; w != nil {
		perfWithoutResultDoc(root, c)
	}
	n := root.Section("result")
	for _, s := range []struct{ speed, label string }{{app.PerfSpeed3, "speed 3"}, {app.PerfSpeed1, "speed 1"}} {
		ch := c.Speed(s.speed)
		n.Add(s.label+": "+perfVerdictText(ch)).KV("ticks/s", "A "+perfFigures(ch.A)+"; B "+perfFigures(ch.B))
	}
	if len(c.Errors) == 0 {
		root.KV("errors only one side has", "none")
	}
	var e *render.Node
	for _, x := range c.Errors {
		if e == nil {
			e = root.Section(fmt.Sprintf("errors only one side has (%d)", len(c.Errors)))
		}
		e.Add(fmt.Sprintf("%c  %s  [%s] in %d of %d runs", 'A'+x.Side, x.Message, strings.Join(x.Mods, ", "), x.Runs, x.Of))
	}
	if !c.Deep {
		root.KV("Mods", "not timed on both sides (--deep)")
	} else {
		m := root.Section("Mods whose time changed most (ms of the main thread per tick at speed 3)")
		for i, x := range c.Mods {
			if i == 15 {
				break
			}
			verdict := map[string]string{"up": "more in B", "down": "less in B", "same": "no difference found", "unsure": "cannot tell"}[x.Verdict]
			m.Add(fmt.Sprintf("%+.2f  %s  A %s, B %s: %s", x.B-x.A, x.ID, perfModMs(x.A, x.InA), perfModMs(x.B, x.InB), verdict))
		}
	}
	d := root.Section("what differs")
	for _, x := range c.Diff.OnlyA {
		d.Add("only in A: " + x.ID + " " + x.Version)
	}
	for _, x := range c.Diff.OnlyB {
		d.Add("only in B: " + x.ID + " " + x.Version)
	}
	for _, x := range c.Diff.Versions {
		d.Add(fmt.Sprintf("version: %s A %s, B %s", x.A.ID, orDash(x.A.Version), orDash(x.B.Version)))
	}
	for _, x := range []struct {
		on   bool
		text string
	}{{c.Diff.Save, "the save"}, {c.Diff.Config, "the Game Config"}, {c.Diff.Game, "the game version"}, {c.Diff.Order, "the load order"},
		{c.Diff.Unknown, "a list was not recorded"}, {c.Diff.Same(), "nothing: the same on both sides"}} {
		if x.on {
			d.Add(x.text)
		}
	}
	d.Truncate(20, "--json")
}

// perfWithoutResultDoc answers the question of a comparison without a Mod first: what it
// really cost beside what it was charged.
func perfWithoutResultDoc(root *render.Node, c *app.PerfComparison) {
	w, ch := c.Without, c.Speed(app.PerfSpeed3)
	names := func(l []app.PerfListMod) string {
		var out []string
		for _, m := range l {
			out = append(out, cmp.Or(m.Name, m.ID))
		}
		return strings.Join(out, ", ")
	}
	said := perfVerdictText(ch)
	if ch.Verdict == "up" || ch.Verdict == "down" {
		said = fmt.Sprintf("%+.0f ticks/s, %+.2f ms a tick at speed 3 (the runs do not overlap)", w.TPS, -w.SavedMs)
	}
	n := root.Section("without " + names(w.Mods))
	n.KV("measured", said)
	if w.Charged {
		n.KV("charged to it", fmt.Sprintf("%.1f%% of the main thread's time, %.2f ms a tick (this includes work it does for the game)", 100*w.Share, w.ChargedMs))
	}
	if len(w.Also) > 0 {
		n.KV("also left out, as they need it", names(w.Also))
	}
	if len(w.Kept) > 0 {
		n.KV("left in although they need it", names(w.Kept))
	}
}

func orDash(s string) string {
	if s == "" {
		return "-"
	}
	return s
}

func perfModMs(v float64, in bool) string {
	if !in {
		return "not in the list"
	}
	return fmt.Sprintf("%.2f", v)
}

func perfFigures(v []float64) string {
	if len(v) == 0 {
		return "-"
	}
	out := make([]string, len(v))
	for i, x := range v {
		out[i] = fmt.Sprintf("%.1f", x)
	}
	return strings.Join(out, ", ")
}

func perfGrowthDoc(root *render.Node, r *app.PerfReport) {
	t := app.TrendPerf(r)
	root.KV("result", perfTrendWord[t.Verdict])
	n := root.Section("ticks/s at speed 3")
	for i, s := range app.PerfSideSpeeds(r, app.PerfSpeed3) {
		n.Add(r.Sides[i].SavedAt.Format("2006-01-02") + "  " + r.Sides[i].Save + "  " + perfFigures(s.Runs))
	}
}

func perfRunsDoc(root *render.Node, r *app.PerfReport) {
	n := root.Section(fmt.Sprintf("runs (%d of %d measured)", r.OK(), r.Asked()))
	var order []string
	for i, x := range r.Runs {
		order = append(order, perfSideWord(r, x.Side))
		if x.Error != "" {
			n.Add(fmt.Sprintf("run %d (%s) failed: %s", i+1, perfSideWord(r, x.Side), x.Error))
		}
	}
	n.KV("order", strings.Join(order, " "))
}

func perfExportCmd(c *Ctx, args *Args) (*render.Doc, error) {
	format := args.Str("format")
	if format == "" {
		format = "text"
	}
	if !slices.Contains([]string{"html", "data", "text"}, format) {
		return nil, &UsageError{Msg: "--format is html, data or text"}
	}
	r, err := c.App.PerfReport(args.Pos[0])
	if err != nil {
		return nil, err
	}
	if PerfExport == nil {
		return nil, errors.New("this program has no report export")
	}
	b, err := PerfExport(c, r, format)
	if err != nil {
		return nil, err
	}
	out := args.Str("out")
	if out == "" {
		return &render.Doc{Raw: string(b)}, nil
	}
	if _, err := os.Stat(out); err == nil {
		return nil, fmt.Errorf("%s exists; choose another --out (nothing is overwritten)", out)
	}
	if err := c.App.WritePerfExport(out, b); err != nil {
		return nil, err
	}
	d, root := render.New("exported " + r.Title() + " to " + out)
	root.KV("format", format)
	root.KV("left out", "the user name, file paths, the Steam account and the save's contents")
	return d, nil
}

func perfOpenCmd(c *Ctx, args *Args) (*render.Doc, error) {
	r, err := c.App.OpenPerf(args.Pos[0])
	if err != nil {
		return nil, err
	}
	return perfDocOf(c, r, r.ID), nil
}

func perfDone(what string, r *app.PerfReport) *render.Doc {
	d, root := render.New(what + ": " + r.Title())
	root.KV("id", r.ID)
	return d
}

func perfRenameCmd(c *Ctx, args *Args) (*render.Doc, error) {
	r, err := c.App.RenamePerf(args.Pos[0], args.Pos[1])
	if err != nil {
		return nil, err
	}
	return perfDone("renamed", r), nil
}

func perfPinCmd(c *Ctx, args *Args) (*render.Doc, error) {
	r, err := c.App.PinPerf(args.Pos[0], !args.Bool("off"))
	if err != nil {
		return nil, err
	}
	if args.Bool("off") {
		return perfDone("unpinned", r), nil
	}
	return perfDone("pinned", r), nil
}

func perfDeleteCmd(c *Ctx, args *Args) (*render.Doc, error) {
	id, err := c.App.DeletePerf(args.Pos[0])
	if err != nil {
		return nil, err
	}
	d, root := render.New("deleted " + id)
	root.KV("undo", "archo perf restore "+id+" (for a week)")
	return d, nil
}

func perfRestoreCmd(c *Ctx, args *Args) (*render.Doc, error) {
	if err := c.App.RestorePerf(args.Pos[0]); err != nil {
		return nil, err
	}
	d, _ := render.New("restored " + args.Pos[0])
	return d, nil
}
