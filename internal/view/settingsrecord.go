package view

import (
	"math"
	"time"

	"github.com/ToumanLin/RimArcho/internal/app"
)

// SettingsRecordView is Mod options' "Record settings windows" (16 §2.9): how many windows
// have no current record, what recording them takes, and what the last recording left out.
type SettingsRecordView struct {
	// Label is the button's text, with a number only when every Mod's windows are known;
	// Count the windows without a record or from before their Mod's update, Have those with
	// a current one.
	Label string `json:"label"`
	Count int    `json:"count"`
	Have  int    `json:"have"`
	// Block is why the list's Archo Monitor cannot record, with the button that changes it
	// (SettingsHint's Act and its label).
	Block    string `json:"block,omitempty"`
	Act      string `json:"act,omitempty"`
	ActLabel string `json:"actLabel,omitempty"`
	// Plan is the confirmation's lines; Load and Expected the game's load and the whole time
	// in ms (0 unknown), for the progress bar.
	Plan     []LagFact `json:"plan"`
	Load     int64     `json:"load,omitempty"`
	Expected int64     `json:"expected,omitempty"`
	Keep     string    `json:"keep"`
	// Left are the Mods the last recording could not record, with the reason.
	Left []LagFact `json:"left,omitempty"`
	// Busy: a recording runs now, at Step.
	Busy bool            `json:"busy,omitempty"`
	Step *app.RecordStep `json:"step,omitempty"`
	Ms   int64           `json:"ms,omitempty"`
}

// SettingsRecordOf is l's recording; nil in a game Archo Monitor does not run in.
func SettingsRecordOf(l *app.ModSettingsList, rec *app.SettingsRecording, estimate func(n int) app.RecordEstimate) *SettingsRecordView {
	if rec.Monitor == app.MonitorOldGame {
		return nil
	}
	missing, old := l.Unrecorded()
	v := &SettingsRecordView{Count: missing + old, Keep: T("Keep RimArcho open until it ends: closing it stops the recording and its game.")}
	for i := range l.Mods {
		for j := range l.Mods[i].Files {
			if f := &l.Mods[i].Files[j]; f.Window != nil && !f.WindowOld {
				v.Have++
			}
		}
	}
	switch {
	case v.Count > 0 && v.Have > 0 && l.Unchecked == 0:
		v.Label = Tf("Record %d settings windows", v.Count)
	case v.Have > 0 && l.Unchecked == 0:
		v.Label = T("Record settings windows again")
	default:
		v.Label = T("Record settings windows")
	}
	if h := monitorHint(rec); h != nil {
		v.Block, v.Act, v.ActLabel = h.Lead, h.Act, h.Label
	} else if !rec.CanRun {
		v.Block, v.Act, v.ActLabel = Tf("Archo Monitor %s cannot open the windows by itself: that needs %s", rec.Version, app.RecordMonitorMin), "install-monitor", T("Update Archo Monitor")
	}
	n := v.Count
	if n == 0 {
		n = v.Have
	}
	est := estimate(n)
	v.Load, v.Expected = est.Load.Milliseconds(), est.Total.Milliseconds()
	what := T("Runs the real game: starts RimWorld hidden and without Steam, opens each settings window once, then closes the game. Your settings and saves stay as they are.")
	if !est.Hidden {
		what = T("Runs the real game: starts RimWorld in a window of its own, opens each settings window once, then closes it: leave that window alone meanwhile. Your settings and saves stay as they are.")
	}
	v.Plan = append(v.Plan, LagFact{T("What it does"), what})
	if v.Count+l.Unchecked > 0 {
		v.Plan = append(v.Plan, LagFact{T("Windows"), joinFacts(countFact(missing, "%d not recorded"), countFact(old, "%d from another version of the Mod or the game"), countFact(l.Unchecked, "%d Mods not opened yet"))})
	}
	took := T("As long as the game takes to load this list, then less than a second for most windows.")
	if est.Total > 0 {
		took = Tf("About %s, most of it loading the list.", AboutText(est.Total))
	}
	v.Plan = append(v.Plan, LagFact{T("Time"), took})
	if est.PeakMB > 0 {
		v.Plan = append(v.Plan, LagFact{T("Memory"), Tf("About %s, as the last test run's game used.", SizeText(est.PeakMB<<20))})
	}
	if l.Recorded != nil {
		for _, s := range l.Recorded.Skipped {
			v.Left = append(v.Left, LagFact{s.Name, RecordSkipText(&s)})
		}
	}
	return v
}

func countFact(n int, text string) string {
	if n == 0 {
		return ""
	}
	return Tf(text, n)
}

// RecordSkipText is why a recording left a settings window out.
func RecordSkipText(s *app.RecordSkip) string {
	switch s.Why {
	case app.SkipHung:
		return T("the game stopped answering with its window open")
	case app.SkipCrashed:
		return T("the game closed with its window open")
	case app.SkipError:
		return T("its window failed to open")
	}
	return T("its window showed nothing")
}

// RecordTaskPhase is a running recording's task line.
func RecordTaskPhase(s app.RecordStep, elapsed, expected time.Duration) string {
	if s.Phase == app.RecordWindow {
		return joinFacts(Tf("%d of %d", s.N, s.Of), s.Name)
	}
	doing := T("Starting the game")
	if s.N > 0 {
		doing = T("Starting the game again after a Mod's window")
	}
	return joinFacts(doing, lagTimeText(elapsed, expected))
}

// recordLoadShare is the game load's share of the bar when no earlier run says.
const recordLoadShare = 0.6

// recordLoadGuess is how fast the bar slows down while a load of unknown length runs.
const recordLoadGuess = 10 * time.Minute

// RecordTotal is the whole time expected (0 unknown) once step s is reached: a game that
// starts again after a window that hung or crashed it loads the list once more.
func RecordTotal(s app.RecordStep, elapsed, load, total time.Duration) time.Duration {
	if s.Phase != app.RecordStart || s.N == 0 || load <= 0 || total <= 0 {
		return total
	}
	left := 1.0
	if s.Of > 0 {
		left = float64(max(s.Of-s.N, 0)) / float64(s.Of)
	}
	return elapsed + load + time.Duration(float64(max(total-load, 0))*left)
}

// RecordFrac is a running recording's progress (0..1): the load by its time, then the
// windows by their number; never full before it ends.
func RecordFrac(s app.RecordStep, elapsed, load, total time.Duration) float64 {
	share := recordLoadShare
	if load > 0 && total > load {
		share = min(float64(load)/float64(total), 0.9)
	}
	if s.Phase == app.RecordWindow && s.Of > 0 {
		return min(share+(1-share)*float64(s.N-1)/float64(s.Of), 0.98)
	}
	if load <= 0 { // unknown: ever slower, so that a long list's load still moves the bar
		return share * 0.95 * (1 - math.Exp(-float64(elapsed)/float64(recordLoadGuess)))
	}
	return share * min(float64(elapsed)/float64(load), 0.95)
}

// RecordDoneText is how a recording ended.
func RecordDoneText(r *app.RecordResult) string {
	if r == nil {
		return T("Settings windows recorded")
	}
	return joinFacts(Tf("%d settings windows recorded", r.Windows), countFact(len(r.Skipped), "%d left out"), countFact(r.Left, "%d not tried"), countFact(len(r.SteamRefused), "%d Mods asked for Steam, which a recording runs without"))
}
