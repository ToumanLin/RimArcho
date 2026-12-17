package view

import (
	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/loadcost"
	"runtime"
)

type LoadCostRow struct {
	Category string `json:"category"`
	Files    string `json:"files"`
	Disk     string `json:"disk"`
	RAM      string `json:"ram"`
	VRAM     string `json:"vram"`
}

type LoadCostTop struct {
	Name string `json:"name"`
	Ref  string `json:"ref"`
	Page string `json:"page"`
	RAM  string `json:"ram"`
	VRAM string `json:"vram"`
}

// PlanCost contains only display text and navigation targets.
type PlanCost struct {
	Summary string        `json:"summary"`
	Loading string        `json:"loadingBudget"`
	Detail  string        `json:"detail"`
	Mods    string        `json:"mods"`
	Parts   []LoadCostRow `json:"parts"`
	Top     []LoadCostTop `json:"top"`
	Notes   []string      `json:"notes"`
	// Bars: the GUI draws RAM and VRAM as game and Mods on the computer's capacity in
	// place of Summary, Loading and Detail, which name them (16 §7 principle 9)
	Bars []MemoryBar `json:"bars,omitempty"`
}

// costRange is low–high, or one size when both ends read the same ("1.2 GB", not
// "1.2 GB–1.2 GB").
func costRange(low, high int64) string {
	if low == 0 && high == 0 {
		return "—"
	}
	l, h := SizeText(low), SizeText(high)
	if l == h {
		return l
	}
	return l + "–" + h
}

// PlanLoadCost renders a completed measurement without reading the filesystem.
func PlanLoadCost(r *app.LoadCost) *PlanCost {
	// 1.6: VRAM that the graphics card cannot hold (all of it without one) is RAM too.
	// 1.7: textures beyond the card's upload watermark stay in the disk cache.
	f := r.Fit()
	heldLow, heldHigh := f.HeldLow, f.HeldHigh
	// RAM is the expected working set (what Task Manager shows, #31); the loading budget is
	// commit and says so.
	wsBase, _ := loadcost.WorkingSet(r.Game, loadcost.Report{}, 0)
	p := &PlanCost{
		Summary: Tf(ramSummaryFormat(runtime.GOOS), costRange(f.WSLow, f.WSHigh), costRange(f.VRAMLow, f.VRAMHigh)),
		Loading: Tf(loadingFormat(runtime.GOOS), costRange(f.LoadingLow, f.LoadingHigh)),
		Detail:  Tf("Vanilla and DLC about %s / %s; mods about %s / %s", SizeText(wsBase), SizeText(r.Baseline.VRAM), costRange(max(0, f.WSLow-heldLow-wsBase), max(0, f.WSHigh-heldHigh-wsBase)), costRange(f.VRAMLow-r.Baseline.VRAM, f.VRAMHigh-r.Baseline.VRAM)),
		Mods:    Tf("%d mods", r.Mods),
		Parts:   []LoadCostRow{}, Top: []LoadCostTop{},
	}
	c := r.Capacity
	p.Bars = []MemoryBar{
		ramBar(c, joinSentences([]string{p.Summary, p.Detail, p.Loading}),
			BarPart{Kind: "game", Low: wsBase, High: wsBase},
			BarPart{Kind: "mods", Low: max(0, f.WSLow-wsBase), High: max(0, f.WSHigh-wsBase)}),
		vramBar(c, p.Summary,
			BarPart{Kind: "game", Low: r.Baseline.VRAM, High: r.Baseline.VRAM},
			BarPart{Kind: "mods", Low: max(0, f.VRAMLow-r.Baseline.VRAM), High: max(0, f.VRAMHigh-r.Baseline.VRAM)}),
	}
	categories := map[string]string{"textures": "textures", "dds": "DDS", "sounds": "sounds", "defs": "Defs", "patches": "Patches", "assemblies": "assemblies", "mod overhead": "mod overhead"}
	for _, part := range r.Parts {
		count := Tf("%d files", part.Count)
		if part.Count == 1 {
			count = Tf("%d file", 1)
		}
		if part.Key == "mod overhead" {
			count = Tf("%d mods", part.Count)
		}
		p.Parts = append(p.Parts, LoadCostRow{T(categories[part.Key]), count, SizeText(part.Bytes), costRange(part.RAMLow, part.RAMHigh), costRange(part.VRAMLow, part.VRAMHigh)})
	}
	for _, m := range r.Top {
		p.Top = append(p.Top, LoadCostTop{m.Name, m.Ref, m.Page, SizeText(m.RAMHigh), SizeText(m.VRAMHigh)})
	}
	if r.Game == loadcost.Game17 {
		p.Notes = []string{
			T("Textures: the range is measured on 1.7 with 100–484 mods (0.9–2.6× the BC7 + mipmap size in VRAM, 1.5–3.5× in RAM); first launches sit lower, later launches higher."),
			T("The game uploads textures on demand and starts evicting at a share of the graphics card's memory, so a smaller card shows less VRAM."),
		}
		if f.OnDemand > 0 {
			p.Notes = append(p.Notes, Tf("On this graphics card the game keeps about %s of VRAM; about %s of textures stay in the disk cache and load when drawn. The totals above count only what is kept; the texture rows do not.", SizeText(f.VRAMHigh), SizeText(f.OnDemand)))
		}
		p.Notes = append(p.Notes,
			T("Sounds: decoded clips up to 2 MiB stay in RAM; larger clips stream."),
			T("The 1.7 loading reserve is uncalibrated."),
		)
	} else {
		p.Notes = []string{
			T("Textures use DXT or RGBA32 with mipmaps; all textures load into VRAM. The upper bound includes static atlas copies."),
			T("1.6 keeps no RAM copy of loaded textures. Texture RAM is the engine and Mono memory that grows with them; VRAM the graphics card cannot hold, or all of it without a dedicated card (as in a VM), is added to RAM."),
			T("Calibrated in a VM with up to 7.5 GiB of textures; larger loads are extrapolated. On a real graphics card the RAM / VRAM split is inferred, not yet measured."),
			T("Sounds: files up to 300 KiB are decoded into RAM; larger clips stream."),
		}
		if heldHigh > 0 {
			p.Notes = append(p.Notes, Tf("RAM includes %s of VRAM held in system memory on this computer.", costRange(heldLow, heldHigh)))
		}
	}
	p.Notes = append(p.Notes,
		T("Def and Patch XML estimates cover objects retained after loading; peak RAM during loading is higher."),
		T("Assemblies stay in RAM after loading."),
		T(ramNoteText(runtime.GOOS)),
		T("Excludes saves, maps and growth during play."),
		T("JPG/PSD dimensions and audio without readable WAV headers are approximated; DDS disk size excludes its header."),
	)
	return p
}

// The working set the estimate is for, in the system's own words (#31): Task Manager on
// Windows, Activity Monitor on macOS, the resident memory (RSS) on Linux, which has no one
// program for it (Linux VM round 2026-12-14: "in Task Manager" on Linux; the CLI's
// workingSetShown). Each returns the English key; T translates it.
func ramSummaryFormat(goos string) string {
	switch goos {
	case "windows":
		return "RAM about %s in Task Manager  VRAM about %s"
	case "darwin":
		return "RAM about %s in Activity Monitor  VRAM about %s"
	}
	return "RAM about %s resident (RSS)  VRAM about %s"
}

func loadingFormat(goos string) string {
	if goos == "windows" {
		return "Reserved while loading (RAM + page file) %s"
	}
	return "Reserved while loading (RAM + disk paging space) %s"
}

func ramNoteText(goos string) string {
	switch goos {
	case "windows":
		return "RAM is the expected working set, what Task Manager shows a minute after the main menu. The game reserves more (private bytes: the category rows and the loading line), which needs RAM plus page file, not free RAM."
	case "darwin":
		return "RAM is the expected memory Activity Monitor shows for the game a minute after the main menu. The game reserves more (private bytes: the category rows and the loading line), which needs RAM plus space the system can page to on disk, not free RAM."
	}
	return "RAM is the expected resident memory (RSS, what top or System Monitor shows) a minute after the main menu. The game reserves more (private bytes: the category rows and the loading line), which needs RAM plus space the system can page to on disk, not free RAM."
}

func ramHeadlineFormat(goos string) string {
	switch goos {
	case "windows":
		return "RAM: about %s in Task Manager (estimated) · available now %s of %s"
	case "darwin":
		return "RAM: about %s in Activity Monitor (estimated) · available now %s of %s"
	}
	return "RAM: about %s resident (RSS, estimated) · available now %s of %s"
}
