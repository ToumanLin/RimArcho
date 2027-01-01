package cmds

import (
	"fmt"
	"strings"
	"time"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/render"
)

func init() {
	register(&Command{Name: "lag", Args: "[<save>]", Summary: "find what slows a save down: run it with Archo Monitor's profiler (1.7) and list the costliest Mods", MaxArgs: 1,
		Flags: []Flag{
			{Name: "env", Value: "<name>", Help: "analyse in another Game Config"},
			{Name: "plan", Value: "<plan>", Help: "the list to load (default: the current plan)"},
			{Name: "deep", Help: "also time every Mod's Harmony patches and own methods, to name the Mods that cost the most (a few minutes longer)"},
			{Name: "last", Help: "show the newest analysis instead of running one"},
			{Name: "timeout", Value: "<duration>", Help: "maximum run time (default: as test run)"},
			{Name: "json", Help: "print the result as JSON"},
		}, Run: lagCmd})
}

func lagCmd(c *Ctx, args *Args) (*render.Doc, error) {
	var r *app.LagResult
	if args.Bool("last") {
		prev := c.App.EnvName
		if e := args.Str("env"); e != "" {
			c.App.EnvName = e
			defer func() { c.App.EnvName = prev }()
		}
		e, err := c.App.Env()
		if err != nil {
			return nil, err
		}
		if r = c.App.LastLag(e.ID); r == nil {
			return nil, &UsageError{Msg: "no lag analysis yet for " + e.Name + ": archo lag <save> --deep"}
		}
	} else {
		if len(args.Pos) == 0 {
			return nil, &UsageError{Msg: "name the save to analyse (archo saves lists them), or --last"}
		}
		progress := c.progressCtx()
		o := app.LagOptions{Env: args.Str("env"), Plan: args.Str("plan"), Save: args.Pos[0], Deep: args.Bool("deep"), Progress: progress}
		if progress != nil {
			// the window's card and task follow these (app.ChildPerf)
			o.Step = func(s app.LagStep) { progress(app.LagStepLine(s)) }
		}
		if args.Bool("timeout") {
			d, err := time.ParseDuration(args.Str("timeout"))
			if err != nil || d <= 0 {
				return nil, &UsageError{Msg: "--timeout needs a positive duration, such as 20m"}
			}
			o.Timeout = d
		}
		var err error
		if r, err = c.App.AnalyzeLag(c.Context, o); err != nil {
			return nil, err
		}
	}
	if args.Bool("json") {
		b, err := lineJSON(r)
		return &render.Doc{Raw: string(b) + "\n"}, err
	}
	return lagDoc(r), nil
}

func lagDoc(r *app.LagResult) *render.Doc {
	d, root := render.New("lag analysis: " + r.Save + "  env:" + r.Env)
	p := r.Perf
	root.KV("when", r.At.Format("2006-01-02 15:04"))
	if !p.Complete {
		root.KV("incomplete", p.Reason)
	}
	sp := root.Section("speeds")
	for _, s := range p.Stages {
		n := sp.Add(fmt.Sprintf("%-9s %6.1f fps  %6.1f ticks/s  frame p50 %.1f ms  p99 %.1f ms", s.Speed, s.FPS, s.TPS, s.P50Ms, s.P99Ms))
		if s.Target > 0 { // record v4
			n.KV("target", fmt.Sprintf("%.0f ticks/s (%.0f%% reached)", s.Target, 100*s.TPS/s.Target))
		}
		if g := s.GC; g != nil { // record v2
			n.KV("hitches", fmt.Sprintf("%d frames over 50 ms, %d of them mostly a GC pause", s.Hitches, g.Hitches))
			n.KV("GC", fmt.Sprintf("%d collections (%d gen 2), %.0f ms paused, longest %.0f ms, %.0f MB/s allocated", g.Count, g.Gen2, g.PauseMs, g.MaxPauseMs, g.AllocMBps))
		}
	}
	if l := p.Load; l != nil && l.MenuMs > 0 { // record v3
		ld := root.Section(fmt.Sprintf("load to the menu: %.0f s, %.0f s of it before Monitor could time it (engine, code, textures)", l.MenuMs/1000, l.BeforeMs/1000))
		for _, st := range l.Steps {
			if st.Ms >= 1000 {
				ld.Add(fmt.Sprintf("%6.1f s  %s", st.Ms/1000, st.Step))
			}
		}
		for i, m := range l.Mods {
			if i == 10 {
				break
			}
			ld.Add(fmt.Sprintf("%6.1f s  %s (xml %.1f, patches %.1f, defs %.1f, mod class %.1f, static constructors %.1f)", m.Ms/1000, m.ID, m.XMLMs/1000, m.PatchMs/1000, m.DefsMs/1000, m.ClassMs/1000, m.StaticMs/1000))
		}
	}
	if c := p.Cost; c != nil {
		m := root.Section(fmt.Sprintf("Mods by main-thread time: %d timed Mods; %s of the sampled time in Mods' timed code, %s in the game's", c.ModCount, pct(c.ModsMs, c.TotalMs), pct(c.GameMs, c.TotalMs)))
		for _, x := range c.Mods {
			n := m.Add(fmt.Sprintf("%6s  %s", pct(x.Ms, c.TotalMs), x.ID))
			n.KV("costliest", x.Top)
			if x.PatchMs > 0 {
				n.KV("in Harmony patches", pct(x.PatchMs, x.Ms)+" of it")
			}
			if x.Spikes > 0 {
				n.KV("spikes", fmt.Sprintf("%d (over 1 ms and 5x usual), slowest %.1f ms, most in %s", x.Spikes, x.MaxMs, x.SpikeTop))
			}
		}
		root.KV("not attributed", pct(c.UnattributedMs, c.TotalMs)+" (code two Mods share, or no Mod owns)")
	} else if p.Deep {
		root.KV("Mods", "not timed: the analysis ended before it had measured them")
	} else {
		root.KV("Mods", "run with --deep to time the Mods' code")
	}
	if len(r.SteamRefused) > 0 {
		root.KV("asked for Steam, which this run refuses, so their time may differ", strings.Join(r.SteamRefused, ", "))
	}
	root.KV("run dir", r.RunDir)
	return d
}

func pct(part, whole float64) string {
	if whole <= 0 {
		return "-"
	}
	return fmt.Sprintf("%.1f%%", 100*part/whole)
}
