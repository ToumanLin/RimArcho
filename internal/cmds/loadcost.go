package cmds

import (
	"encoding/json"
	"fmt"
	"runtime"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/loadcost"
	"github.com/ToumanLin/RimArcho/internal/render"
)

func init() {
	register(&Command{Name: "plan cost", Args: "[<plan>]", Summary: "estimate resident/loading RAM and VRAM, compare with hardware capacity", MaxArgs: 1,
		Flags: []Flag{
			{Name: "mods", Help: "include per-mod RAM and VRAM ranges in load order"},
			{Name: "json", Help: "print the full report and per-mod raw measurements as JSON"},
		}, Run: planCost})
}

func planCost(c *Ctx, args *Args) (*render.Doc, error) {
	p, err := c.App.CurrentPlan()
	if err != nil {
		return nil, err
	}
	if len(args.Pos) > 0 {
		p, err = c.App.FindPlan(args.Pos[0])
		if err != nil {
			return nil, err
		}
	}
	r, err := c.App.PlanLoadCost(c.Context, p.ID, nil)
	if err != nil {
		return nil, err
	}
	if args.Bool("json") {
		data, err := json.MarshalIndent(r, "", "  ")
		if err != nil {
			return nil, err
		}
		return &render.Doc{Raw: string(data) + "\n"}, nil
	}
	rangeText := func(low, high int64) string { return render.Size(low) + "–" + render.Size(high) }
	d, root := render.New("plan:" + p.Name + " load cost (estimate)")
	root.KV("mods", fmt.Sprintf("%d (%d measured, %d cached)", r.Mods, r.Measured, r.Cached))
	f := r.Fit()
	root.KV("RAM, working set", rangeText(f.WSLow, f.WSHigh)+" (estimated; "+workingSetShown(runtime.GOOS)+" a minute after the main menu; compared with RAM available now)")
	root.KV("RAM, baseline + mods", rangeText(f.RAMLow, f.RAMHigh)+" (private bytes, commit)")
	root.KV("VRAM, baseline + mods", rangeText(f.VRAMLow, f.VRAMHigh))
	root.KV("RAM, loading budget", rangeText(f.LoadingLow, f.LoadingHigh)+" (private bytes, commit)")
	if f.HeldHigh > 0 {
		root.KV("RAM, VRAM held in RAM", rangeText(f.HeldLow, f.HeldHigh)+" (included above: VRAM beyond the dedicated capacity, or all of it without one)")
	}
	if f.OnDemand > 0 {
		root.KV("VRAM, textures on demand", "about "+render.Size(f.OnDemand)+" (left out above: beyond the card's upload watermark, kept in the disk cache and loaded when drawn)")
	}
	capacity := r.Capacity
	hardware := capacity.Hardware
	ramAvailable, vramAvailable := "unknown", "unknown"
	if hardware.TotalRAM > 0 {
		ramAvailable = render.Size(capacity.RAMBudget) + " / total " + render.Size(hardware.TotalRAM)
		if hardware.RAMAvailableUnknown {
			ramAvailable = "unknown / total " + render.Size(hardware.TotalRAM)
		}
	}
	if hardware.VRAM() > 0 {
		vramAvailable = render.Size(hardware.VRAM())
	}
	ramLine := ramAvailable + " [" + capacity.RAMSeverity + "]"
	if capacity.RAMSeverity == app.RAMWhileRunning {
		ramLine += " (the game is running and holds part of it: RAM is compared once it exits)"
	}
	root.KV("RAM, available now", ramLine)
	if hardware.CommitAvailable > 0 {
		backing := "page file"
		if runtime.GOOS != "windows" {
			backing = "disk paging space"
		}
		root.KV("RAM, commit available", render.Size(hardware.CommitAvailable)+" (RAM + "+backing+"; below the loading budget's lower bound is severe)")
	}
	if hardware.PagefileGrowth > 0 {
		root.KV("Page file can grow by", render.Size(hardware.PagefileGrowth)+" (a budget that fits only with it is a warning: loading may be slower)")
	}
	root.KV("VRAM, dedicated capacity", vramAvailable+" ["+capacity.VRAMSeverity+"]")
	// what the game itself used in the newest run of a list this size (Archo Monitor, 19 §2)
	if lr := capacity.LastRun; lr != nil && lr.SameCount && lr.Menu != nil {
		v := render.Size(lr.Menu.InTaskManager()) + " at the main menu"
		if lr.Menu.After == 0 { // the run left the menu within a minute: not the settled figure the estimate is for
			v = render.Size(lr.Menu.InTaskManager()) + " as the main menu appeared"
		}
		if lr.Play != nil {
			v += ", " + render.Size(lr.Play.InTaskManager()) + " in play"
		}
		root.KV("RAM, last run", v+" (Archo Monitor)")
	}
	if len(hardware.Adapters) > 0 {
		root.KV("GPU candidate", hardware.Adapters[0].Name+" (OS adapter preference; game selection unverified)")
	}
	// The caveat names the game version the estimate is for (the view's notes, 16 §2.17).
	caveat := "Unity 1.6 calibrated in a VM without dedicated VRAM; the RAM / VRAM split on a real graphics card is inferred."
	if r.Game == loadcost.Game17 {
		caveat = "1.7 measured on one PC with a real graphics card; the 1.7 loading reserve is uncalibrated."
	}
	root.KV("capacity caveat", caveat+" Excludes saves and arbitrary mod allocations; shortage is a risk, not proof of a crash.")
	root.KV("RAM, mods only", rangeText(f.RAMLow-f.HeldLow-r.Baseline.RAM, f.RAMHigh-f.HeldHigh-r.Baseline.RAM))
	root.KV("VRAM, mods only", rangeText(f.VRAMLow-r.Baseline.VRAM, f.VRAMHigh-r.Baseline.VRAM))
	root.KV("vanilla + all DLC baseline", "RAM "+render.Size(r.Baseline.RAM)+", VRAM "+render.Size(r.Baseline.VRAM))
	rows := [][]string{{"category", "files / mods", "disk bytes (DDS payload)", "RAM", "VRAM"}}
	for _, p := range r.Parts {
		rows = append(rows, []string{p.Key, fmt.Sprint(p.Count), render.Size(p.Bytes), rangeText(p.RAMLow, p.RAMHigh), rangeText(p.VRAMLow, p.VRAMHigh)})
	}
	root.Section("parts (mods only)").AddColumns(rows)
	rows = [][]string{{"mod", "ref", "RAM high", "VRAM high"}}
	for _, m := range r.Top {
		rows = append(rows, []string{m.Name, m.Ref, render.Size(m.RAMHigh), render.Size(m.VRAMHigh)})
	}
	root.Section("top mods (five by VRAM, five by RAM; duplicates omitted)").AddColumns(rows)
	if args.Bool("mods") {
		rows = [][]string{{"load order", "mod", "ref", "RAM", "VRAM"}}
		for i, m := range r.PerMod {
			rows = append(rows, []string{fmt.Sprint(i + 1), m.Name, m.Ref, rangeText(m.Est.RAMLow, m.Est.RAMHigh), rangeText(m.Est.VRAMLow, m.Est.VRAMHigh)})
		}
		root.Section("per-mod estimates (mods only, load order)").AddColumns(rows)
	}
	return d, nil
}

// workingSetShown says where the player reads the working set the estimate is for, in the
// system's own words: Task Manager on Windows, Activity Monitor's Memory on macOS, the
// resident memory (RSS) on Linux, which has no one program for it (Linux VM round
// 2026-12-14: "what Task Manager shows" on Linux).
func workingSetShown(goos string) string {
	switch goos {
	case "windows":
		return "what Task Manager shows"
	case "darwin":
		return "what Activity Monitor shows as Memory"
	default:
		return "the resident memory (RSS) top or System Monitor shows"
	}
}
