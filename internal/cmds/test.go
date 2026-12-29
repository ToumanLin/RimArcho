package cmds

import (
	"bytes"
	"encoding/json"
	"fmt"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/gametest"
	"github.com/ToumanLin/RimArcho/internal/render"
)

func init() {
	register(&Command{Name: "test run", Args: "[<plan>]", Summary: "run the game with isolated data, capture startup errors, then stop it", MaxArgs: 1,
		Flags: []Flag{
			{Name: "env", Value: "<name>", Help: "test another Game Config"},
			{Name: "map", Help: "load a quick test map instead of the main menu"},
			{Name: "save", Value: "<save>", Help: "load this save (a saves list reference, name or .rws path) in the run's own data and play --ticks (default 4000)"},
			{Name: "ticks", Value: "<n>", Help: "with --map or --save: play this many ticks (60 a second at normal speed), then stop"},
			{Name: "probe", Value: "<folder>", Help: "add this probe mod and run a test map until its [Probe] RESULT line"},
			{Name: "probe-after", Value: "<packageId>", Help: "load the probe right after this mod (default: last)"},
			{Name: "probe-before", Value: "<packageId>", Help: "load the probe right before this mod"},
			{Name: "timeout", Value: "<duration>", Help: "maximum run time (default 10m; a map or save run: twice the previous one's, at least 10m)"},
			{Name: "settle", Value: "<duration>", Help: "wait after the menu marker (default 5s), or for a probe to quit (default 15s)"},
			{Name: "visible", Help: "1.7 on Windows: show the game's window instead of using a hidden desktop"},
			{Name: "online", Help: "1.7: allow Steam. The game and Mods can use the network either way."},
			{Name: "resident", Help: "1.7: run on the Game Config's resident session (test session start) instead of starting the game"},
			{Name: "json", Help: "print the report as JSON"},
		}, Run: testRunCmd})
}

func testRunCmd(c *Ctx, args *Args) (*render.Doc, error) {
	o, err := testRunOptions(c, args)
	if err != nil {
		return nil, err
	}
	r, err := c.App.TestRun(c.Context, o)
	if err != nil {
		return nil, err
	}
	if !r.Success() {
		c.ExitCode = ExitError
	}
	if args.Bool("json") {
		b, err := lineJSON(testRunJSONReport(r))
		return &render.Doc{Raw: string(b) + "\n"}, err
	}
	return testRunDoc(r), nil
}

// testRunJSON is the --json report (20 §2 "Report size"): the verdict and the probe first,
// repeated clusters folded, the probe's lines cut (all in its lines_file). The outer
// fields hide the report's own of the same name.
type testRunJSON struct {
	Verdict string            `json:"verdict"`
	Probe   *app.TestRunProbe `json:"probe,omitempty"`
	*app.TestRunReport
	Clusters []app.TestRunCluster `json:"clusters"`
	Fixed    []app.TestRunCluster `json:"fixed,omitempty"`
	Gone     []app.TestRunCluster `json:"gone,omitempty"`
}

func testRunJSONReport(r *app.TestRunReport) *testRunJSON {
	// The launch arguments are for report.json (a later run's baseline), not for readers.
	out := *r
	out.Args = nil
	return &testRunJSON{Verdict: r.Verdict(), Probe: r.Probe.Brief(), TestRunReport: &out,
		Clusters: app.FoldClusters(r.Clusters), Fixed: app.FoldClusters(r.Fixed), Gone: app.FoldClusters(r.Gone)}
}

// testRunDoc is the text report of a test run.
func testRunDoc(r *app.TestRunReport) *render.Doc {
	d, root := render.New("test run: " + r.Plan + "  env:" + r.Env)
	testRunSummary(root, r)
	testRunEvidenceDoc(root, r)
	if p := r.Probe; p != nil {
		testProbe(root, p)
	}
	missing := root.Section(fmt.Sprintf("missing: %d", len(r.Missing)))
	for _, m := range r.Missing {
		n := missing.Add(m.PackageID + "  " + m.Name)
		if m.Reason != "" {
			n.KV("not loaded", m.Reason)
		}
	}
	testRunClusters(root, r)
	testRunCompared(root, r)
	root.KV("attribution", r.Attribution)
	root.KV("run dir", r.RunDir)
	return d
}

// testRunOptions reads and checks the flags of test run.
func testRunOptions(c *Ctx, args *Args) (app.TestRunOptions, error) {
	o := app.TestRunOptions{Env: args.Str("env"), Map: args.Bool("map"), Progress: c.progressCtx(), Save: args.Str("save"), Visible: args.Bool("visible"), Online: args.Bool("online"), Resident: args.Bool("resident"),
		Probe: args.Str("probe"), ProbeAfter: args.Str("probe-after"), ProbeBefore: args.Str("probe-before")}
	if args.Bool("ticks") {
		n, err := strconv.Atoi(args.Str("ticks"))
		if err != nil || n <= 0 {
			return o, &UsageError{Msg: "--ticks needs a positive number of ticks, such as 4000"}
		}
		o.Ticks = n
	}
	switch {
	case o.Save != "" && (o.Map || o.Probe != ""):
		return o, &UsageError{Msg: "--save loads a save; give --save or --map/--probe, not both"}
	case o.Ticks > 0 && (o.Probe != "" || !o.Map && o.Save == ""):
		return o, &UsageError{Msg: "--ticks needs --map or --save (a probe run ends at its RESULT line)"}
	}
	if o.Probe == "" && (o.ProbeAfter != "" || o.ProbeBefore != "") {
		return o, &UsageError{Msg: "--probe-after and --probe-before need --probe <folder>"}
	}
	if o.ProbeAfter != "" && o.ProbeBefore != "" {
		return o, &UsageError{Msg: "give --probe-after or --probe-before, not both"}
	}
	if len(args.Pos) > 0 {
		o.Plan = args.Pos[0]
	}
	for _, flag := range []struct {
		name string
		dst  *time.Duration
	}{{"timeout", &o.Timeout}, {"settle", &o.Settle}} {
		if args.Bool(flag.name) {
			d, err := time.ParseDuration(args.Str(flag.name))
			if err != nil || d <= 0 {
				return o, &UsageError{Msg: fmt.Sprintf("--%s needs a positive duration, such as 30s or 10m", flag.name)}
			}
			*flag.dst = d
		}
	}
	return o, nil
}

// testRunSummary adds the run's status, timing, save, map, memory and the Mod folders it
// linked, moved aside and loaded.
func testRunSummary(root *render.Node, r *app.TestRunReport) {
	if r.NotTested != "" {
		root.Add("NOT TESTED: " + r.NotTested)
	}
	root.KV("status", r.Status)
	for _, l := range r.StoppedSessions {
		root.KV("first", l)
	}
	if r.Stalled != "" && r.Status != "timeout" { // a timeout's NOT TESTED line has it
		root.KV("stalled", r.Stalled)
	}
	for _, l := range r.Links {
		root.Addf("%s: %s -> %s: %s", l.Code, l.Path, l.Target, l.ShortReason())
	}
	root.KV("game", r.GameVersion)
	root.KV("load", fmt.Sprintf("%.1fs (total %.1fs, limit %.0fs)", r.LoadSeconds, r.TotalSeconds, r.TimeoutSeconds))
	if s := r.Save; s != nil {
		n := root.Addf("save: %s (%s)", s.Name, s.Path)
		if len(s.Added) > 0 {
			n.KV("not in the save", strings.Join(s.Added, ", ")+" (added to the colony)")
		}
		if s.OrderDiffers {
			n.KV("order", "the plan loads the save's Mods in another order")
		}
	}
	if line := testMapLine(r); line != "" {
		root.KV("map", line)
	}
	root.KV("peak memory", fmt.Sprintf("%d MB", r.PeakMemoryMB))
	root.KV("requested", fmt.Sprint(r.Requested))
	if len(r.Linked) > 0 {
		title, dir := "linked for this run (removed after it)", "Mods/"
		if e := r.Evidence; e != nil && e.Offline != nil {
			title, dir = "linked into the run's own Mods folder", ""
		}
		linked := root.Section(fmt.Sprintf("%s: %d", title, len(r.Linked)))
		for _, name := range r.Linked {
			linked.Add(dir + name)
		}
	}
	if len(r.Hidden) > 0 {
		hidden := root.Section(fmt.Sprintf("moved aside for this run (same packageId as a linked Mod; back after it): %d", len(r.Hidden)))
		for _, name := range r.Hidden {
			hidden.Add("Mods/" + name)
		}
	}
	if len(r.Loaded) > 0 {
		loaded := root.Section(fmt.Sprintf("loaded from: %d of %d", len(r.Loaded), r.LoadedTotal))
		for _, l := range r.Loaded {
			loaded.Addf("%s  %s  (%s)", l.PackageID, l.Folder, l.From)
		}
	}
}

// testRunEvidenceDoc adds the short form of the run's evidence (20 §2): offline, window, the
// failed step, screenshots, the self-checks and the first error.
func testRunEvidenceDoc(root *render.Node, r *app.TestRunReport) {
	e := r.Evidence
	if e == nil {
		return
	}
	offline := e.OfflineNote
	for _, s := range e.Steps {
		if s.Step == "offline" {
			offline = "Without Steam: " + s.Detail
			if !s.OK {
				offline = "Steam check failed: " + s.Detail
			}
		}
	}
	if offline != "" {
		root.Add(offline)
	}
	window := "window: " + e.Window
	if e.WindowNote != "" {
		window += " (" + e.WindowNote + ")"
	}
	root.Add(window)
	if e.FailedStep != "" {
		for _, s := range e.Steps {
			if s.Step == e.FailedStep {
				step := s.Step
				if step == "offline" {
					step = "Steam check"
				}
				line := "failed step: " + step
				if s.Detail != "" {
					line += " (" + s.Detail + ")"
				}
				root.Add(line)
			}
		}
	}
	for _, shot := range e.Screens {
		root.KV("screenshot", shot)
	}
	if e.ScreenshotNote != "" {
		root.KV("screenshot", "none: "+e.ScreenshotNote)
	}
	if sc := r.SelfCheck; sc != nil {
		if sc.Error != "" {
			root.KV("self-check", "not run: "+sc.Error)
		} else {
			n := root.Section(fmt.Sprintf("self-check (cost lists, recipes): %d new, %d without Mods left out", sc.NewTotal, sc.Baseline))
			for _, i := range sc.New {
				line := fmt.Sprintf("%s %s: %s", i.Def, i.Field, i.Issue)
				if i.Mod != "" {
					line += "  [" + i.Mod + "]"
				} else {
					line += "  [official def, changed by a Mod]"
				}
				n.Add(line)
			}
		}
	}
	if l := e.Log; l != nil && l.First != nil {
		line := fmt.Sprintf("first error: %s x%d: %s", l.First.Class, l.First.Count, l.First.Message)
		if len(l.First.Mods) > 0 {
			line += "  [" + strings.Join(l.First.Mods, ", ") + "]"
		}
		root.Add(line)
	}
}

// testRunClusters adds the run's error clusters and its informational ones.
func testRunClusters(root *render.Node, r *app.TestRunReport) {
	clusters := root.Section(fmt.Sprintf("error clusters: %d", r.ClustersTotal))
	for _, cluster := range app.FoldClusters(r.Clusters) {
		prefix := ""
		if cluster.Delta == "new" {
			prefix = "new "
		}
		n := clusters.Addf("%s%s x%d: %s", prefix, cluster.Class, cluster.Count, testClusterMessage(cluster))
		switch cluster.Before {
		case "present":
			n.KV("before", "in the player's log")
		case "absent":
			n.KV("before", "not in the player's log")
		}
		testClusterMods(n, cluster)
		if cluster.Note != "" {
			n.KV("note", cluster.Note)
		}
	}
	folded := 0
	for _, cluster := range r.Clusters {
		folded += cluster.Consequences
	}
	if more := r.ClustersTotal - len(r.Clusters) - folded; more > 0 {
		clusters.Addf("… %d more (full log: %s)", more, r.LogPath)
	}
	if len(r.SteamErrors) > 0 {
		steam := root.Section(fmt.Sprintf("caused by this run, which refuses Steam to Mods (not counted): %d", len(r.SteamErrors)))
		for _, cluster := range r.SteamErrors {
			testClusterMods(steam.Addf("%s x%d: %s", cluster.Class, cluster.Count, cluster.Message), cluster)
		}
	}
	if len(r.Info) > 0 {
		info := root.Section(fmt.Sprintf("informational: %d", len(r.Info)))
		for _, cluster := range r.Info {
			line := fmt.Sprintf("%s x%d: %s", cluster.Class, cluster.Count, cluster.Message)
			switch cluster.Before {
			case "present":
				line += "  (in the player's log)"
			case "absent":
				line += "  (not in the player's log)"
			}
			info.Add(line)
		}
	}
}

// testRunCompared adds the comparison with the player's log and with the plan's earlier run.
func testRunCompared(root *render.Node, r *app.TestRunReport) {
	if p := r.PlayerLog; p == nil {
		root.Add("compared with the player's log: none found")
	} else if p.Error != "" {
		root.Addf("compared with the player's log %s: %s", p.Path, p.Error)
	} else {
		line := fmt.Sprintf("compared with the player's log %s: %d present, %d absent, %d fixed", p.Path, p.Present, p.Absent, p.Fixed)
		if p.Unreached > 0 {
			line += fmt.Sprintf(", %d not reached by this run", p.Unreached)
		}
		root.Add(line)
		fixed := root.Section(fmt.Sprintf("fixed: %d", p.Fixed))
		for _, cluster := range app.FoldClusters(r.Fixed) {
			n := fixed.Addf("%s x%d: %s", cluster.Class, cluster.Count, testClusterMessage(cluster))
			testClusterMods(n, cluster)
			if cluster.Note != "" {
				n.KV("note", cluster.Note)
			}
		}
	}
	if b := r.Baseline; b != nil {
		line := fmt.Sprintf("compared with run %s (%s): %d new, %d present, %d gone", filepath.Base(b.RunDir), b.Status, b.New, b.Present, b.Gone)
		if b.Unreached > 0 {
			line += fmt.Sprintf(", %d not reached by this run", b.Unreached)
		}
		root.Addf("%s", line)
		gone := root.Section(fmt.Sprintf("gone: %d", b.Gone))
		for _, cluster := range app.FoldClusters(r.Gone) {
			testClusterMods(gone.Addf("%s x%d: %s", cluster.Class, cluster.Count, testClusterMessage(cluster)), cluster)
		}
	} else {
		root.Add("compared with: no earlier run of this plan")
	}
}

// testMapLine says how long the map ran and how many ticks that was (MCP eval h7: agents
// read load_seconds as the time the map ran).
func testMapLine(r *app.TestRunReport) string {
	marker := "the new-game marker"
	if r.Save != nil {
		marker = "the save load"
	}
	switch {
	case r.TicksReached > 0:
		return fmt.Sprintf("%d ticks played (first autosave), %.1fs after %s", r.TicksReached, r.MapSeconds, marker)
	case r.MapSeconds > 0:
		return fmt.Sprintf("ran %.1fs after %s (at most ~%d ticks at normal speed; map generation counts in that time)", r.MapSeconds, marker, r.TicksEstimated)
	}
	return ""
}

// testProbe prints a probe run's result and lines (20 §3).
func testProbe(root *render.Node, p *app.TestRunProbe) {
	n := root.Addf("probe: %s, load order position %d (%s)", p.PackageID, p.Position, p.Folder)
	n.KV("outcome", p.Outcome)
	switch p.Outcome {
	case "result":
		n.KV("result", p.Result)
	case "exception":
		n.KV("exception", p.Exception)
	default:
		n.KV("result", "no [Probe] RESULT line: see the log, or raise --timeout")
	}
	if len(p.MissingDeps) > 0 {
		n.KV("missing dependencies", strings.Join(p.MissingDeps, ", "))
	}
	if p.Screenshot != "" {
		n.KV("screenshot", p.Screenshot)
	}
	if p.LinesFile != "" {
		n.KV("all lines", p.LinesFile)
	}
	if len(p.Screenshots) > 0 {
		n.KV("screenshots", fmt.Sprintf("%d named, probe-<name>.png in %s", len(p.Screenshots), filepath.Dir(p.Screenshots[0])))
	}
	title := fmt.Sprintf("[Probe] lines: %d", p.LinesTotal)
	if p.LinesTotal > len(p.Lines) {
		title += fmt.Sprintf(", first %d and last %d shown", min(10, len(p.Lines)), max(0, len(p.Lines)-10))
	}
	lines := n.Add(title)
	for i, l := range p.Lines {
		if i == 10 && p.LinesTotal > len(p.Lines) {
			lines.Add("…")
		}
		lines.Add(l)
	}
}

func testClusterMods(n *render.Node, cluster app.TestRunCluster) {
	if cluster.Consequences > 0 {
		n.KV("consequences", render.Plural(cluster.Consequences, "cluster")+" that follow from this def file failing to load, not listed")
	}
	if cluster.Class == gametest.ClassSettings {
		n.KV("source", "game preferences")
		return
	}
	if cluster.Confidence == "" && len(cluster.Mods) == 0 {
		return // a gone cluster of an earlier report that did not list it
	}
	mods := "no mod identified"
	if len(cluster.Mods) > 0 {
		names := slices.Clone(cluster.Mods)
		if len(cluster.ModClusters) == len(names) {
			for i, n := range cluster.ModClusters {
				names[i] += fmt.Sprintf(" (%d)", n)
			}
		}
		mods = strings.Join(names, ", ")
	}
	n.KV("mods", mods+" ("+cluster.Confidence+")")
}

// testClusterMessage is a cluster's message, or a folded entry's cluster count and examples.
func testClusterMessage(c app.TestRunCluster) string {
	if c.Folded == 0 {
		return c.Message
	}
	return fmt.Sprintf("%d clusters, e.g. %s", c.Folded, strings.Join(c.Examples, " | "))
}

// lineJSON writes v as JSON with each top-level field, and each item of a top-level list,
// on a line of its own and everything inside them compact: the --json test run report,
// readable without the indentation that made up a third of it.
func lineJSON(v any) ([]byte, error) {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false) // probe lines often have > and &
	if err := enc.Encode(v); err != nil {
		return nil, err
	}
	b := bytes.TrimSpace(buf.Bytes())
	var out []byte
	var stack []byte // the open brackets
	inString, escaped := false, false
	for _, c := range b {
		out = append(out, c)
		if inString {
			switch {
			case escaped:
				escaped = false
			case c == '\\':
				escaped = true
			case c == '"':
				inString = false
			}
			continue
		}
		switch c {
		case '"':
			inString = true
		case '{', '[':
			stack = append(stack, c)
			if len(stack) == 1 || len(stack) == 2 && c == '[' {
				out = append(out, '\n')
				out = append(out, strings.Repeat("  ", len(stack))...)
			}
		case '}', ']':
			if len(stack) == 1 || len(stack) == 2 && c == ']' {
				out = append(out[:len(out)-1], '\n')
				out = append(out, strings.Repeat("  ", len(stack)-1)...)
				out = append(out, c)
			}
			stack = stack[:len(stack)-1]
		case ',':
			if len(stack) == 1 || len(stack) == 2 && stack[1] == '[' {
				out = append(out, '\n')
				out = append(out, strings.Repeat("  ", len(stack))...)
			}
		}
	}
	return out, nil
}
