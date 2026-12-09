package view

import (
	"strings"

	"github.com/ToumanLin/RimArcho/internal/app"
)

// LagView is Can it run's "what slows your game" card (16 §2.4, 19 §10): the newest lag
// analysis of this Game Config, its 3x speed and the Mods that took the most main-thread
// time, as bars. Supported is false on a game without the profiler (before 1.7); then
// Why says so and the card offers nothing.
type LagView struct {
	Supported bool   `json:"supported"`
	Why       string `json:"why,omitempty"`
	Has       bool   `json:"has"` // an analysis is kept
	Save      string `json:"save,omitempty"`
	When      string `json:"when,omitempty"` // "Dec 9 12:04"
	Deep      bool   `json:"deep,omitempty"`
	Complete  bool   `json:"complete,omitempty"`
	// Speed: ticks per second at 3x (180 is full speed), Frame: its median frame time.
	TPS     float64  `json:"tps,omitempty"`
	FPS     float64  `json:"fps,omitempty"`
	Mods    []LagMod `json:"mods,omitempty"`
	More    int      `json:"more,omitempty"` // timed Mods not in Mods
	Game    float64  `json:"game,omitempty"` // the game's own timed share, 0..1
	Other   float64  `json:"other,omitempty"`
	Command string   `json:"command"`
}

// LagMod is one Mod's share of the sampled main-thread time (0..1) and its costliest method.
type LagMod struct {
	Name  string  `json:"name"`
	ID    string  `json:"id"` // packageId
	Share float64 `json:"share"`
	Top   string  `json:"top,omitempty"`
	Patch bool    `json:"patch,omitempty"` // most of it in Harmony patches
}

// LagShown is how many Mods the card names.
const LagShown = 5

// lagView builds the card for st's Game Config.
func lagView(a *app.App, st *app.LoadoutState) *LagView {
	e := st.Ix.Env
	v := &LagView{Command: "archo lag <save> --deep"}
	if ok, why := app.LagSupported(e.GameVersion); !ok {
		v.Why = T("needs RimWorld 1.7: older versions have no built-in profiler")
		_ = why // the CLI and MCP say it in full
		return v
	}
	v.Supported = true
	r := a.LastLag(e.ID)
	if r == nil || r.Perf == nil {
		return v
	}
	p := r.Perf
	v.Has, v.Save, v.Deep, v.Complete = true, r.Save, p.Deep, p.Complete
	v.When = ShortDate(r.At) + " " + r.At.In(a.Loc).Format("15:04")
	v.Command = "archo lag --last"
	for _, s := range p.Stages {
		if s.Speed == "Superfast" {
			v.TPS, v.FPS = s.TPS, s.FPS
		}
	}
	if c := p.Cost; c != nil && c.TotalMs > 0 {
		names := lagNames(st)
		for i, m := range c.Mods {
			if i >= LagShown {
				break
			}
			n := names[strings.ToLower(m.ID)]
			if n == "" {
				n = m.ID
			}
			v.Mods = append(v.Mods, LagMod{Name: n, ID: m.ID, Share: m.Share, Top: m.Top, Patch: m.PatchMs*2 > m.Ms})
		}
		v.More = c.ModCount - len(v.Mods)
		v.Game = c.GameMs / c.TotalMs
		v.Other = c.UnattributedMs / c.TotalMs
	}
	return v
}

// lagNames maps the packageIds of st's Mods to their display names.
func lagNames(st *app.LoadoutState) map[string]string {
	out := map[string]string{}
	for _, m := range st.Ix.Mods {
		k := strings.ToLower(m.PackageID)
		if _, ok := out[k]; !ok && m.Name != "" {
			out[k] = m.Name
		}
	}
	return out
}
