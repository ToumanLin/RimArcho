package view

import (
	"fmt"
	"runtime"
	"sort"
	"strings"

	"github.com/ToumanLin/RimArcho/internal/app"
)

// MemoryNeed keeps the comparison and the severity common to GUI and TUI.
func MemoryNeed(c app.MemoryAssessment, plan int64) Need {
	it := Need{Group: GroupList, Section: SectionHint, Status: StatusHint, Kind: "memory.capacity", code: "memory.capacity", Title: T("RAM / VRAM"),
		Actions: []Action{{Kind: ActView, Key: "v", Label: T("Refresh memory estimate"), Argv: []string{"plan", "cost", fmt.Sprint(plan)}}}}
	ram, vram := T("Not measured"), T("Not measured")
	if c.Estimated {
		ram = costRange(c.WorkingSetLow, c.WorkingSetHigh)
		vram = costRange(c.VRAMLow, c.VRAMHigh)
	}
	available, total := T("unavailable"), T("unavailable")
	if c.Hardware.TotalRAM > 0 {
		available = SizeText(c.RAMBudget)
		total = SizeText(c.Hardware.TotalRAM)
	}
	video := T("unavailable")
	if c.Hardware.VRAM() > 0 {
		video = SizeText(c.Hardware.VRAM())
	}
	// The headline is the expected working set, the figure Task Manager shows (#31); the
	// commit the loading budget needs follows in the details.
	lines := []string{
		ramLine(runtime.GOOS, c, ram, available, total),
		Tf("VRAM: estimated %s · dedicated capacity %s", vram, video),
	}
	if runtime.GOOS != "windows" {
		if c.Hardware.VRAM() <= 0 {
			lines[1] = Tf("VRAM: estimated %s · dedicated capacity unknown", vram)
		}
	}
	// the commit line: in the text and the tooltip always, under the bars only when RAM is
	// short (16 §7 principle 9: the bars carry the normal case)
	commitAt := len(lines)
	if c.Estimated && c.Hardware.CommitAvailable > 0 {
		lines = append(lines, Tf(commitRoomFormat(runtime.GOOS), costRange(c.RAMLow, c.RAMHigh), SizeText(c.Hardware.CommitAvailable)))
	} else if c.Estimated {
		lines = append(lines, Tf(commitFormat(runtime.GOOS), costRange(c.RAMLow, c.RAMHigh)))
	}
	// What the game itself used in the newest recorded run of a list this size (Archo
	// Monitor, 19 §2): the check the estimate can be held to.
	var notes []string
	if l := LastRunMemoryText(c.LastRun); l != "" {
		notes = append(notes, l)
	}
	if c.RAMSeverity == app.RAMWhileRunning {
		notes = append(notes, T("The game is running and holds part of this RAM now: RAM is compared once it exits."))
	}
	lines = append(lines, notes...)
	it.BarsNote = strings.Join(notes, "\n")
	if c.Estimated && c.VRAMInRAMHigh > 0 {
		lines = append(lines, Tf("RAM includes %s of VRAM held in system memory on this computer.", costRange(c.VRAMInRAMLow, c.VRAMInRAMHigh)))
	}
	if c.Estimated && c.TexturesOnDemand > 0 {
		lines = append(lines, Tf("The game keeps only what fits this card; about %s of textures load from the disk cache when drawn, which may stutter but does not stop the game.", SizeText(c.TexturesOnDemand)))
	}
	// Only a shortage of committable memory breaks the game; past available physical
	// RAM it pages, which is slow but runs, so a warning stays in worth knowing.
	if c.RAMSeverity == "severe" {
		it.Status = StatusErr
		it.Section = SectionStart
		it.Counted = true
		lines = append(lines, T("RAM may be insufficient: close other apps or reduce the list before launching."))
	} else if c.RAMSeverity == "warning" || c.VRAMSeverity == "warning" {
		it.Status = StatusWarn
	}
	// a hidden RAM warning does not hide a later VRAM one (dismissKey)
	it.DismissKey = "ram:" + c.RAMSeverity + " vram:" + c.VRAMSeverity
	switch {
	case c.PagefileGrows: // it fits once Windows grows the page file (GitHub #96)
		lines = append(lines, Tf("The page file will grow by at least %s to hold this: loading may be slower.", SizeText(c.RAMLow-c.Hardware.CommitAvailable)))
	case c.RAMSeverity == "warning":
		lines = append(lines, T("RAM is tight: closing other apps leaves more room."))
	}
	if c.VRAMSeverity == "warning" {
		lines = append(lines, T("VRAM may be insufficient: optimize textures or reduce texture mods."))
	}
	// the GUI draws lines[0], lines[1] and the GPU as bars and shows the rest (16 §7 principle 9)
	var shown []string
	ramText := lines[0]
	for i, l := range lines[2:] {
		if i+2 != commitAt || c.RAMSeverity == "warning" || c.RAMSeverity == "severe" {
			shown = append(shown, l)
		} else { // hidden under the bars: the RAM bar's name says it
			ramText = lines[0] + "\n" + l
		}
	}
	gpu := ""
	if len(c.Hardware.Adapters) > 0 {
		gpu = Tf("GPU: %s (by the system's preference)", c.Hardware.Adapters[0].Name)
		lines = append(lines, gpu)
	}
	if it.Status != StatusHint {
		note := T("Saves and memory mods allocate themselves are not counted; a shortfall is a risk, not a certain crash.")
		lines = append(lines, note)
		shown = append(shown, note)
	}
	it.Evidence = evidence(EvInferred, T("File estimates and OS memory snapshot"))
	it.Why = strings.Join(lines, "\n")
	it.Bars = []MemoryBar{ramBar(c, ramText), vramBar(c, joinSentences(nonEmpty(lines[1], gpu)))}
	it.BarsWhy = strings.Join(shown, "\n")
	it.Text = Tf("%s: %s", it.Title, Fragment(joinSentences(lines)))
	identifyNeed(&it)
	return it
}

func RefreshMemory(a *app.App, st *app.LoadoutState, old *Needs) *Needs {
	defer sayingWordings()()
	if st == nil {
		return old
	}
	n := *old
	n.Items = nil
	for _, it := range old.Items {
		if it.Kind != "memory.capacity" {
			n.Items = append(n.Items, it)
		}
	}
	c := a.CachedMemoryAssessment(st)
	n.Memory = &c
	n.Lag = lagView(a, st, &c) // a lag analysis may have ended since (19 §10)
	if old.Lag != nil {
		n.Lag.SaveFrom = old.Lag.SaveFrom
	}
	n.Items = append(n.Items, MemoryNeed(c, st.Plan.ID))
	playersChoice(a, n.Items) // a severe shortage's I (16 §2.4)
	sort.SliceStable(n.Items, func(i, j int) bool {
		if n.Items[i].Section != n.Items[j].Section {
			return n.Items[i].Section < n.Items[j].Section
		}
		return n.Items[i].Status != StatusHint && n.Items[j].Status == StatusHint
	})
	indexNeeds(&n)
	return &n
}

// MemoryBar is one resource drawn as a stacked bar (16 §7 principle 9): what is in use
// now, the estimate's parts after it, and the free rest of Total. The bytes are for the
// drawing only; Text is the sentence it stands for, the bar's accessible name and tooltip,
// so nothing the sentence says is lost.
type MemoryBar struct {
	Label string    `json:"label"`          // RAM, VRAM
	Total int64     `json:"total"`          // capacity; 0 when unknown
	Used  int64     `json:"used,omitempty"` // in use by everything else now (RAM only)
	Parts []BarPart `json:"parts,omitempty"`
	Size  string    `json:"size"`           // printed after the bar: the capacity, or the estimate when it is unknown
	Note  string    `json:"note,omitempty"` // small text after it: the graphics card
	Text  string    `json:"text"`
}

// BarPart is one segment of the estimate: Low solid, then up to High hatched. Kind is
// "need" (one estimate), "game" (the game and DLC) or "mods".
type BarPart struct {
	Kind string `json:"kind"`
	Low  int64  `json:"low"`
	High int64  `json:"high"`
}

// ramBar: in use is what is not available now; unknown (0) when the OS gives no figure.
// No parts: the assessment's estimate as one "need" part.
func ramBar(c app.MemoryAssessment, text string, parts ...BarPart) MemoryBar {
	b := MemoryBar{Label: T("RAM"), Total: c.Hardware.TotalRAM, Text: text, Parts: parts}
	if b.Total > 0 {
		b.Size = SizeText(b.Total)
		if !c.Hardware.RAMAvailableUnknown && c.Hardware.AvailableRAM > 0 && c.Hardware.AvailableRAM < b.Total {
			b.Used = b.Total - c.Hardware.AvailableRAM
		}
	}
	if parts == nil && c.Estimated {
		b.Parts = []BarPart{{Kind: "need", Low: c.WorkingSetLow, High: c.WorkingSetHigh}}
	}
	return b.sized()
}

func vramBar(c app.MemoryAssessment, text string, parts ...BarPart) MemoryBar {
	b := MemoryBar{Label: T("VRAM"), Total: c.Hardware.VRAM(), Text: text, Parts: parts}
	if b.Total > 0 {
		b.Size = SizeText(b.Total)
	}
	if len(c.Hardware.Adapters) > 0 {
		b.Note = c.Hardware.Adapters[0].Name
	}
	if parts == nil && c.Estimated {
		b.Parts = []BarPart{{Kind: "need", Low: c.VRAMLow, High: c.VRAMHigh}}
	}
	return b.sized()
}

// sized: with the capacity unknown nothing can be drawn to scale, so the bar prints the
// estimate instead (the GUI draws an empty, dashed track).
func (b MemoryBar) sized() MemoryBar {
	if b.Total <= 0 && len(b.Parts) > 0 {
		var low, high int64
		for _, p := range b.Parts {
			low += p.Low
			high += p.High
		}
		b.Size = costRange(low, high)
	}
	return b
}

// MemoryLaunch binds a cached comparison to the exact environment/list snapshot.
// It performs no file measurement on the page's paint or launch paths.
type MemoryLaunch struct {
	Env        string               `json:"env"`
	Plan       int64                `json:"plan"`
	Token      string               `json:"token"`
	Assessment app.MemoryAssessment `json:"assessment"`
	Needed     string               `json:"needed"`    // the loading budget (commit)
	Available  string               `json:"available"` // what can still be committed
	// AvailableLabel names Available in the system's terms (CommitRoomLabel)
	AvailableLabel string `json:"availableLabel"`
	// RAM: the launch warning's bar, the loading commit against the commit room
	RAM MemoryBar `json:"ram"`
}

func BuildMemoryLaunch(a *app.App, st *app.LoadoutState) *MemoryLaunch {
	if st == nil || st.Plan == nil {
		return nil
	}
	c := a.CachedMemoryAssessment(st)
	// The launch warning is the severe level: commit, so it names the commit and its room.
	return &MemoryLaunch{Env: st.Ix.Env.Name, Plan: st.Plan.ID, Token: app.MemoryFingerprint(st), Assessment: c, Needed: costRange(c.RAMLow, c.RAMHigh), Available: SizeText(app.CommitBudget(c.Hardware)),
		AvailableLabel: CommitRoomLabel(), RAM: commitBar(c)}
}

// commitBar draws the severe comparison: the loading budget against what the system can
// still commit (RAM plus page file or swap), named by the details' commit sentence.
func commitBar(c app.MemoryAssessment) MemoryBar {
	room := app.CommitBudget(c.Hardware)
	text := Tf(commitRoomFormat(runtime.GOOS), costRange(c.RAMLow, c.RAMHigh), SizeText(room))
	b := MemoryBar{Label: T("RAM"), Total: room, Text: text}
	if room > 0 {
		b.Size = SizeText(room)
	}
	if c.Estimated {
		b.Parts = []BarPart{{Kind: "need", Low: c.RAMLow, High: c.RAMHigh}}
	}
	return b.sized()
}

// joinSentences puts the lines on one line, for the TUI's item text: the language's "; "
// between them, or a space after a line that already ends a sentence (VM 2026-11-10: the
// Chinese item put "; " right after a full stop).
func joinSentences(lines []string) string {
	var b strings.Builder
	for i, l := range lines {
		if i > 0 {
			prev := lines[i-1]
			switch {
			case strings.HasSuffix(prev, "\u3002"), strings.HasSuffix(prev, "\uff1b"): // full-width full stop, semicolon
			case strings.HasSuffix(prev, "."):
				b.WriteString(" ")
			default:
				b.WriteString(T("; "))
				l = Fragment(l) // mid-line (GitHub #78)
			}
		}
		b.WriteString(l)
	}
	return b.String()
}

// LastRunMemoryText is the "Last run: the game used …" sentence: what the game itself used
// in the newest run Archo Monitor recorded, when that run loaded as many Mods as the list
// has (16 §2.1); "" otherwise. The TUI shows it under its memory line whatever the level.
//
// The estimate is the working set a minute after the main menu; a run that left the menu
// sooner has only the sample taken as the menu appeared (After 0), which the sentence names
// as such (VM 2026-12-06: 945 MB on arrival against an estimate of 1.2–1.3 GB). Both are
// Task Manager's figure (MemorySample.InTaskManager), the one the estimate is for.
func LastRunMemoryText(r *app.LastRunMemory) string {
	if r == nil || !r.SameCount || r.Menu == nil {
		return ""
	}
	if r.Menu.After == 0 {
		if r.Play != nil {
			return Tf("Last run: the game used %s as the main menu appeared and %s in play (Archo Monitor).", SizeText(r.Menu.InTaskManager()), SizeText(r.Play.InTaskManager()))
		}
		return Tf("Last run: the game used %s as the main menu appeared (Archo Monitor).", SizeText(r.Menu.InTaskManager()))
	}
	if r.Play != nil {
		return Tf("Last run: the game used %s at the main menu and %s in play (Archo Monitor).", SizeText(r.Menu.InTaskManager()), SizeText(r.Play.InTaskManager()))
	}
	return Tf("Last run: the game used %s at the main menu (Archo Monitor).", SizeText(r.Menu.InTaskManager()))
}

// ramLine is Can it run's RAM line on goos: the expected working set in the system's own
// terms (Task Manager, Activity Monitor, resident memory: ramHeadlineFormat), or, where the
// system did not say how much memory there is, that it is unknown. The 1.2.1 Linux VM round
// found Linux and macOS always given the plain sentence, so the system's term never showed.
func ramLine(goos string, c app.MemoryAssessment, ram, available, total string) string {
	switch {
	case goos == "windows":
	case c.Hardware.TotalRAM <= 0:
		return Tf("RAM: the game uses about %s (estimated) · available and total memory unknown", ram)
	case c.Hardware.RAMAvailableUnknown:
		return Tf("RAM: the game uses about %s (estimated) · available memory unknown · total %s", ram, total)
	}
	return Tf(ramHeadlineFormat(goos), ram, available, total)
}

// The commit's backing store in the system's terms: Windows has a page file; Linux and macOS
// page to swap, which the player's words call "space the system can page to on disk" (16 §7.2
// refuses "swap"; eb97f05e). The 1.2.1 Linux VM round found "page file" on every system.

func commitRoomFormat(goos string) string {
	if goos == "windows" {
		return "While loading, the game reserves %s of RAM and page file; this computer can still reserve %s."
	}
	return "While loading, the game reserves %s of RAM and space the system can page to on disk; this computer can still reserve %s."
}

func commitFormat(goos string) string {
	if goos == "windows" {
		return "While loading, the game reserves %s of RAM and page file."
	}
	return "While loading, the game reserves %s of RAM and space the system can page to on disk."
}

func commitRoomLabelText(goos string) string {
	if goos == "windows" {
		return "Free RAM and page file"
	}
	return "Free RAM and disk paging space"
}

// CommitRoomLabel names what can still be committed, for the launch warning.
func CommitRoomLabel() string { return T(commitRoomLabelText(runtime.GOOS)) }
