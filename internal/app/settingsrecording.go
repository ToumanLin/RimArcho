package app

import (
	"path/filepath"
	"strings"
	"time"

	"github.com/ToumanLin/RimArcho/internal/env"
	"github.com/ToumanLin/RimArcho/internal/logs"
)

// SettingsWindowMonitorMin is the first Archo Monitor version that records settings windows.
const SettingsWindowMonitorMin = "0.11.0"

// monitorGameMin is the oldest game Archo Monitor runs in (monitor/About/About.xml).
const monitorGameMin = "1.5"

// monitorStartsWithin is how long after its process a game has surely started Archo Monitor
// (its Mod class is made before the Defs load): a younger run without a record may still be
// loading.
const monitorStartsWithin = 5 * time.Minute

// What keeps Archo Monitor from recording settings windows (SettingsRecording.Monitor).
const (
	MonitorOldGame   = "game"    // the game is older than any Archo Monitor supports
	MonitorMissing   = "install" // not installed
	MonitorNotListed = "add"     // installed, not enabled in the current list
	MonitorTooOld    = "old"     // enabled, older than SettingsWindowMonitorMin
)

// SettingsRecording is whether Archo Monitor can record a settings window of the current
// list (16 §2.9): it records one as the player opens it in the game, and all of them in a
// recording (RecordSettings, 19 §2).
type SettingsRecording struct {
	Monitor string // MonitorOldGame, MonitorMissing, MonitorNotListed, MonitorTooOld; "" ready
	Version string // the enabled Archo Monitor's
	Running bool   // a game runs now
	// Unrecorded: the running game is not one Archo Monitor records for this Game Config:
	// another's, or started without Archo Monitor.
	Unrecorded bool
	Ran        bool // Archo Monitor has recorded a run of this Game Config
	CanRun     bool // the enabled Archo Monitor can open every window itself (RecordSettings)
	Recording  bool // the running game is that recording's (the window sets it)
}

// SettingsRecording reads the state SettingsRecording describes.
func (a *App) SettingsRecording() (*SettingsRecording, error) {
	s, err := a.MonitorState()
	if err != nil {
		return nil, err
	}
	ix, err := a.Index()
	if err != nil {
		return nil, err
	}
	r := &SettingsRecording{Ran: len(a.monitorSeen(ix.Env.UserDataRoot).Files) > 0}
	if s.InPlan != nil {
		r.Version = strings.TrimSpace(s.InPlan.Decl().ModVersion)
	}
	switch mm := env.MajorMinor(ix.Env.GameVersion); {
	case mm != "" && CompareVersions(mm, monitorGameMin) < 0:
		r.Monitor = MonitorOldGame
	case s.InPlan == nil && s.Newest == nil:
		r.Monitor = MonitorMissing
	case s.InPlan == nil:
		r.Monitor = MonitorNotListed
	case r.Version != "" && CompareVersions(r.Version, SettingsWindowMonitorMin) < 0:
		r.Monitor = MonitorTooOld
	}
	r.CanRun = r.Monitor == "" && (r.Version == "" || CompareVersions(r.Version, RecordMonitorMin) >= 0)
	g, err := a.RunningGame()
	if err != nil || g == nil {
		return r, nil // as the page's lock: an unreadable process table is no running game
	}
	r.Running = true
	root := ix.Env.UserDataRoot
	if g.Env == nil || g.Env.ID != ix.Env.ID || g.What.UserData != "" && !samePath(g.What.UserData, root) {
		r.Unrecorded = true
		return r, nil
	}
	if at := g.Run.Started; !at.IsZero() && time.Since(at) > monitorStartsWithin {
		mr, err := logs.ReadMonitorRecords(filepath.Join(root, logs.MonitorLog), nil)
		r.Unrecorded = err != nil || mr == nil || mr.Started.Before(at.Add(-time.Minute))
	}
	return r, nil
}
