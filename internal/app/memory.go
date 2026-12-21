package app

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"time"

	"github.com/ToumanLin/RimArcho/internal/loadcost"
	"github.com/ToumanLin/RimArcho/internal/logs"
	"github.com/ToumanLin/RimArcho/internal/machine"
	"github.com/ToumanLin/RimArcho/internal/store"
)

// MemoryAssessment is shared by view models and CLI/MCP. Unknown is never zero
// capacity: missing hardware or estimates must not produce a shortage warning.
type MemoryAssessment struct {
	Hardware  machine.Memory `json:"hardware"`
	RAMBudget int64          `json:"ramBudget"`
	// WorkingSetLow / High: the expected working set (what Task Manager shows), the
	// headline figure; compared with RAMBudget for the warning (16 §2.4).
	WorkingSetLow  int64 `json:"workingSetLow"`
	WorkingSetHigh int64 `json:"workingSetHigh"`
	// RAMLow / RAMHigh: the loading budget in private bytes (commit), compared with
	// CommitBudget for the severe level.
	RAMLow       int64  `json:"ramLow"`
	RAMHigh      int64  `json:"ramHigh"`
	VRAMLow      int64  `json:"vramLow"`
	VRAMHigh     int64  `json:"vramHigh"`
	RAMSeverity  string `json:"ramSeverity"`
	// PagefileGrows: the loading budget fits only because a page file can still grow
	// (machine.Memory.PagefileGrowth, GitHub #96): a warning, loading may be slower, not severe.
	PagefileGrows bool `json:"pagefileGrows,omitempty"`
	VRAMSeverity string `json:"vramSeverity"`
	// VRAMInRAM: the part of the VRAM estimate held in system memory on this machine
	// (loadcost.Spill), already included in RAMLow / RAMHigh.
	VRAMInRAMLow  int64 `json:"vramInRAMLow"`
	VRAMInRAMHigh int64 `json:"vramInRAMHigh"`
	// TexturesOnDemand: 1.7 texture VRAM beyond what the game keeps on this card
	// (LoadFit.OnDemand). Not a shortage: those textures load when drawn.
	TexturesOnDemand int64 `json:"texturesOnDemand,omitempty"`
	Estimated        bool  `json:"estimated"`
	// LastRun: what the game itself used in the newest run Archo Monitor recorded for this
	// environment (19 §2), to compare with the estimate; nil without such a record.
	LastRun *LastRunMemory `json:"lastRun,omitempty"`
	// Stale: the totals are over an hour old. They still count; callers re-measure in
	// the background, so the launch button does not flicker back to unknown.
	Stale bool `json:"stale,omitempty"`
}

func (a *App) MemorySnapshot() machine.Memory {
	if a.MemoryProbe != nil {
		return a.MemoryProbe()
	}
	return machine.Cached()
}
func (a *App) measuredMemory() machine.Memory {
	if a.MemoryProbe != nil {
		return a.MemoryProbe()
	}
	return machine.Measure()
}

// RAMBudget uses current available physical RAM (16 §2.3).
// It is not the commit limit and cannot prove that a launch will crash.
func RAMBudget(m machine.Memory) int64 { return m.AvailableRAM }

// CommitBudget is what the system can still commit (physical RAM plus page file),
// the limit the game's private bytes actually run into; available RAM when unknown.
func CommitBudget(m machine.Memory) int64 {
	if m.CommitAvailable > 0 {
		return m.CommitAvailable
	}
	return m.AvailableRAM
}

// AssessMemory: severe when the loading budget's lower bound (private bytes) exceeds what
// can still be committed, also once the page files grow as far as they can; a warning when it
// fits only because they grow (GitHub #96); a warning when the expected working set's upper bound reaches past
// available physical RAM (paging). Private bytes are not compared with physical RAM: on
// 1.7 they run 2–3× the working set (#31).
func AssessMemory(m machine.Memory, r *LoadCost) MemoryAssessment {
	c := MemoryAssessment{Hardware: m, RAMBudget: RAMBudget(m), RAMSeverity: "unknown", VRAMSeverity: "unknown"}
	if r == nil {
		return c
	}
	c.Estimated = true
	f := r.FitTo(m.VRAM())
	c.RAMLow, c.RAMHigh = f.LoadingLow, f.LoadingHigh
	c.WorkingSetLow, c.WorkingSetHigh = f.WSLow, f.WSHigh
	c.VRAMLow, c.VRAMHigh = f.VRAMLow, f.VRAMHigh
	c.VRAMInRAMLow, c.VRAMInRAMHigh = f.HeldLow, f.HeldHigh
	c.TexturesOnDemand = f.OnDemand
	if m.TotalRAM > 0 && !m.RAMAvailableUnknown && !m.SampledAt.IsZero() {
		c.RAMSeverity = "ok"
		if CommitBudget(m) < c.RAMLow {
			c.RAMSeverity = "severe"
			if m.CommitAvailable > 0 && m.CommitAvailable+m.PagefileGrowth >= c.RAMLow {
				c.RAMSeverity, c.PagefileGrows = "warning", true
			}
		} else if c.RAMBudget < c.WorkingSetHigh {
			c.RAMSeverity = "warning"
		}
	}
	if m.VRAM() > 0 {
		c.VRAMSeverity = "ok"
		// 1.7 never holds more than its watermark, which Cap17 already applied.
		if r.Game != loadcost.Game17 && m.VRAM() < c.VRAMHigh {
			c.VRAMSeverity = "warning"
		}
	}
	return c
}

// LastRunMemory is the newest recorded run's memory: the main menu and the first map or
// save (play), each the sample a minute after the phase began when there is one.
// SameCount: the run loaded as many Mods as the list has, so it likely ran this list.
type LastRunMemory struct {
	Session   string             `json:"session"`
	Game      string             `json:"game,omitempty"`
	Started   time.Time          `json:"started"`
	Mods      int                `json:"mods"`
	SameCount bool               `json:"sameCount"`
	Menu      *logs.MemorySample `json:"menu,omitempty"`
	Play      *logs.MemorySample `json:"play,omitempty"`
}

// lastRunMemory reads Archo Monitor's memory records for st's environment (incrementally,
// like its settings records) and returns the newest run that has one.
func (a *App) lastRunMemory(st *LoadoutState) *LastRunMemory {
	if st == nil || st.Ix == nil || st.Ix.Env.UserDataRoot == "" {
		return nil
	}
	runs := a.monitorSeen(st.Ix.Env.UserDataRoot).Memory
	if len(runs) == 0 {
		return nil
	}
	r := runs[len(runs)-1]
	out := &LastRunMemory{Session: r.Session, Game: r.Game, Started: r.Started}
	pick := func(phase string) *logs.MemorySample {
		var best *logs.MemorySample
		for i := range r.Samples {
			s := &r.Samples[i]
			if s.Phase != phase {
				continue
			}
			if best == nil || best.After == 0 && s.After > 0 {
				best = s
			}
			if best.After > 0 {
				break
			}
		}
		return best
	}
	out.Menu, out.Play = pick("menu"), pick("play")
	for _, s := range []*logs.MemorySample{out.Menu, out.Play} {
		if s != nil && s.Mods > 0 {
			out.Mods = s.Mods
		}
	}
	out.SameCount = out.Mods > 0 && out.Mods == len(st.List)
	return out
}

type memoryEstimate struct {
	Key  string    `json:"key"`
	At   time.Time `json:"at"`
	Cost LoadCost  `json:"cost"`
}

func memoryKey(st *LoadoutState) string {
	h := sha256.New()
	fmt.Fprintf(h, "ws-v6|%s|%s|%s", st.Ix.Env.ID, st.GameMM(), ListFingerprint(st.List))
	for _, e := range st.List {
		if m := st.Ix.ByID[e.Instance]; m != nil {
			fmt.Fprintf(h, "|%s:%d:%x", m.ID, m.SnapID, m.SnapHash)
		}
	}
	return fmt.Sprintf("%x", h.Sum(nil))
}
func memoryMeta(st *LoadoutState) string {
	return fmt.Sprintf("memory-estimate:%s:%d", st.Ix.Env.ID, st.Plan.ID)
}
func (a *App) saveMemoryEstimate(ctx context.Context, st *LoadoutState, r *LoadCost) error {
	// Keep totals and the few category parts (loadcost.Cap17 needs the texture parts):
	// retaining raw per-mod measurements would duplicate the disk cache.
	copy := *r
	copy.PerMod = nil
	copy.Top = nil
	copy.Capacity = MemoryAssessment{}
	b, err := json.Marshal(memoryEstimate{Key: memoryKey(st), At: time.Now(), Cost: copy})
	if err != nil {
		return err
	}
	// The measurement read every enabled Mod's files; a check saving its results on a weak
	// machine can hold the write lock past one busy wait (5 s), and failing here threw the
	// measurement away with "database is locked". Wait for a few more.
	for try := 1; ; try++ {
		err = a.Store.SetMeta(memoryMeta(st), string(b))
		if err == nil || !store.IsBusy(err) || try == memoryEstimateTries || ctx.Err() != nil {
			return err
		}
	}
}

// memoryEstimateTries: how many busy waits saving a memory estimate takes before it fails.
const memoryEstimateTries = 4

// CachedMemoryAssessment reads SQLite totals only. Edits, scans or model changes
// invalidate the estimate; after an hour it is stale. Measuring files is a background task.
func (a *App) CachedMemoryAssessment(st *LoadoutState) MemoryAssessment {
	var saved memoryEstimate
	if st.GameMM() == "" || json.Unmarshal([]byte(a.Store.Meta(memoryMeta(st))), &saved) != nil || saved.Key != memoryKey(st) {
		return AssessMemory(a.MemorySnapshot(), nil)
	}
	c := AssessMemory(a.MemorySnapshot(), &saved.Cost)
	c.Stale = time.Since(saved.At) > time.Hour
	c.LastRun = a.lastRunMemory(st)
	if c.RAMSeverity != "unknown" && a.gameRunsNow() {
		c.RAMSeverity = RAMWhileRunning
	}
	return c
}

// RAMWhileRunning is RAMSeverity while a game runs on this computer (16 §2.4): the free
// memory then leaves out what that game holds, so it is no measure of the next launch and
// RAM is not compared until the game exits (VM 2026-12-06: a running 4-Mod game made its
// own list "cannot start"). VRAM is compared with the card's capacity, as always.
const RAMWhileRunning = "running"

// gameRunsNow reports whether a game of any registered environment runs, from a process
// table listed in the last second (readProbe): the memory item is drawn on every read.
func (a *App) gameRunsNow() bool {
	g, err := a.runningGame(a.readProbe())
	return err == nil && g != nil
}

// MemoryFingerprint changes with the environment, list, scan or calibrated model.
func MemoryFingerprint(st *LoadoutState) string { return memoryKey(st) }
