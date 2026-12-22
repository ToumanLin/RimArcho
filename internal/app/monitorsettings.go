package app

import (
	"encoding/json"
	"log"
	"maps"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/ToumanLin/RimArcho/internal/env"
	"github.com/ToumanLin/RimArcho/internal/logs"
	"github.com/ToumanLin/RimArcho/internal/store"
)

// Archo Monitor's settings records (19 §2) name, for one run, the folder each Mod class
// was seen under and the settings file it read, and what each settings window the player
// opened drew, and HugsLib's settings packs. ArchoMonitor.log keeps only two runs, so RimArcho keeps what it has read per
// save-data root in meta "mod-settings:<root>": a folder name used long ago still leads to
// its settings (09 §3), and a window's labels and HugsLib's titles and defaults stay after
// their run is gone (16 §2.9).

// seenSessionsMax bounds the session ids remembered as read; seenWindowsMax the windows kept
// (the newest): lists of one Game Config share a root, and 1,143 Mods had 454 windows.
const (
	seenSessionsMax = 10
	seenWindowsMax  = 2000
	seenPacksMax    = 200
)

type settingsSeen struct {
	Sessions []string             `json:"sessions"`       // whose settings record was merged, oldest first
	Read     map[string]int64     `json:"read,omitempty"` // session → bytes of its log read
	Files    []SeenSettingsFile   `json:"files"`
	Windows  []SeenSettingsWindow `json:"windows,omitempty"`
	HugsLib  []SeenHugsLibPack    `json:"hugslib,omitempty"`
	Memory   []RunMemory          `json:"memory,omitempty"` // the newest runs' memory records, oldest first
}

// RunMemory is one run's Archo Monitor memory records (19 §2, 16 §2.17).
type RunMemory struct {
	Session string              `json:"session"`
	Game    string              `json:"game,omitempty"`
	Started time.Time           `json:"started"`
	Samples []logs.MemorySample `json:"samples"`
}

// seenMemoryMax bounds the runs whose memory records are kept.
const seenMemoryMax = 5

func (s *settingsSeen) mergeMemory(mr *logs.MonitorRecords) {
	for i := range s.Memory {
		if s.Memory[i].Session == mr.Session {
			s.Memory[i].Samples = append(s.Memory[i].Samples, mr.Memory...)
			return
		}
	}
	s.Memory = append(s.Memory, RunMemory{Session: mr.Session, Game: mr.Game, Started: mr.Started, Samples: mr.Memory})
	sort.SliceStable(s.Memory, func(i, j int) bool { return s.Memory[i].Started.Before(s.Memory[j].Started) })
	if n := len(s.Memory); n > seenMemoryMax {
		s.Memory = s.Memory[n-seenMemoryMax:]
	}
}

// SeenSettingsFile is a settings file Archo Monitor recorded, with the newest run it was
// recorded in.
type SeenSettingsFile struct {
	logs.SettingsFile
	Game string    `json:"game,omitempty"`
	Seen time.Time `json:"seen"`
}

// SeenSettingsWindow is the newest record of what a Mod class's settings window drew.
type SeenSettingsWindow struct {
	logs.SettingsWindow
	Game string    `json:"game,omitempty"`
	Seen time.Time `json:"seen"`
}

// SeenHugsLibPack is the newest record of a HugsLib settings pack.
type SeenHugsLibPack struct {
	logs.HugsLibPack
	Game string    `json:"game,omitempty"`
	Seen time.Time `json:"seen"`
}

func settingsSeenKey(root string) string { return "mod-settings:" + env.PathKey(root) }

// monitorReadAt is how far this process read each session's log (home|key|session → bytes)
// past the stored offset: a running game's Monitor log grows with every error it logs, and
// storing the offset alone on each read made every reader write (several page readers at once
// failed with SQLITE_BUSY while the game ran). The record is stored when it gains something.
var monitorReadAt sync.Map

// MonitorSettings is every settings file Archo Monitor recorded in the save-data root, after
// reading what its logs added since the last read.
func (a *App) MonitorSettings(root string) []SeenSettingsFile { return a.monitorSeen(root).Files }

// monitorSeen reads the records Archo Monitor's logs added since the last read into the kept
// history and returns it.
func (a *App) monitorSeen(root string) settingsSeen {
	var seen settingsSeen
	if root == "" {
		return seen
	}
	key := settingsSeenKey(root)
	if v := a.Store.Meta(key); v != "" {
		_ = json.Unmarshal([]byte(v), &seen)
	}
	if seen.Read == nil {
		seen.Read = map[string]int64{}
	}
	changed := false
	live := map[string]bool{}
	// read on from where this process got to, when that is past the stored offset
	from := maps.Clone(seen.Read)
	prefix := a.Home + "|" + key + "|"
	monitorReadAt.Range(func(k, v any) bool {
		if s, ok := strings.CutPrefix(k.(string), prefix); ok && v.(int64) > from[s] {
			from[s] = v.(int64)
		}
		return true
	})
	for _, name := range []string{logs.MonitorPrevLog, logs.MonitorLog} {
		mr, err := logs.ReadMonitorRecords(filepath.Join(root, name), from)
		if err != nil || mr == nil || mr.Session == "" {
			continue
		}
		live[mr.Session] = true
		at := a.Home + "|" + key + "|" + mr.Session
		if mr.End == from[mr.Session] {
			continue
		}
		found := mr.Files != nil || len(mr.Windows) > 0 || len(mr.HugsLib) > 0 || len(mr.Memory) > 0
		if mr.Files != nil && !slices.Contains(seen.Sessions, mr.Session) {
			seen.merge(mr)
			seen.Sessions = append(seen.Sessions, mr.Session)
			if n := len(seen.Sessions); n > seenSessionsMax {
				seen.Sessions = seen.Sessions[n-seenSessionsMax:]
			}
		}
		for _, w := range mr.Windows {
			seen.mergeWindow(w, mr.Game)
		}
		for _, p := range mr.HugsLib {
			seen.mergePack(p, mr.Game, mr.Started)
		}
		if len(mr.Memory) > 0 {
			seen.mergeMemory(mr)
		}
		seen.Read[mr.Session] = mr.End
		if !found { // records read count as read only once they are stored
			monitorReadAt.Store(at, mr.End)
		}
		changed = changed || found
	}
	for s := range seen.Read {
		if !live[s] { // its log is gone: it is never read again
			delete(seen.Read, s)
			changed = true
		}
	}
	if changed {
		if b, err := json.Marshal(seen); err == nil {
			if err := a.keepSeen(key, string(b)); err != nil {
				log.Printf("keeping Archo Monitor's settings record: %v", err)
			}
		}
	}
	return seen
}

// keepSeen stores the kept history. A page's read holds a transaction it rolls back at its
// end (Store.ReadSnapshot), and what it wrote with it: there another connection stores it.
func (a *App) keepSeen(key, value string) error {
	if !a.Store.InReadSnapshot() {
		return a.Store.SetMeta(key, value)
	}
	s, err := store.OpenSession(a.Store.Path)
	if err != nil {
		return err
	}
	defer s.Close()
	return s.SetMeta(key, value)
}

func (s *settingsSeen) merge(mr *logs.MonitorRecords) {
	at := map[string]int{}
	for i, f := range s.Files {
		at[seenKey(f.SettingsFile)] = i
	}
	for _, f := range mr.Files {
		if f.PackageID == "" || f.Folder == "" || f.Class == "" {
			continue
		}
		rec := SeenSettingsFile{SettingsFile: f, Game: mr.Game, Seen: mr.Started}
		if i, ok := at[seenKey(f)]; ok {
			if !mr.Started.Before(s.Files[i].Seen) {
				s.Files[i] = rec
			}
			continue
		}
		at[seenKey(f)] = len(s.Files)
		s.Files = append(s.Files, rec)
	}
}

// mergeWindow keeps w as its Mod class's window unless a newer one is kept, and at most
// seenWindowsMax windows.
func (s *settingsSeen) mergeWindow(w logs.RecordedWindow, game string) {
	if w.PackageID == "" || w.Class == "" {
		return
	}
	rec := SeenSettingsWindow{SettingsWindow: w.SettingsWindow, Game: game, Seen: w.At}
	k := windowKey(w.PackageID, w.Class)
	if i := slices.IndexFunc(s.Windows, func(o SeenSettingsWindow) bool { return windowKey(o.PackageID, o.Class) == k }); i >= 0 {
		if !w.At.Before(s.Windows[i].Seen) {
			s.Windows[i] = rec
		}
		return
	}
	s.Windows = append(s.Windows, rec)
	if len(s.Windows) > seenWindowsMax {
		sort.SliceStable(s.Windows, func(i, j int) bool { return s.Windows[i].Seen.After(s.Windows[j].Seen) })
		s.Windows = s.Windows[:seenWindowsMax]
	}
}

// mergePack keeps p as its pack's record unless a newer one is kept, and at most seenPacksMax
// packs.
func (s *settingsSeen) mergePack(p logs.HugsLibPack, game string, at time.Time) {
	if p.ID == "" {
		return
	}
	rec := SeenHugsLibPack{HugsLibPack: p, Game: game, Seen: at}
	if i := slices.IndexFunc(s.HugsLib, func(o SeenHugsLibPack) bool { return strings.EqualFold(o.ID, p.ID) }); i >= 0 {
		if !at.Before(s.HugsLib[i].Seen) {
			s.HugsLib[i] = rec
		}
		return
	}
	s.HugsLib = append(s.HugsLib, rec)
	if len(s.HugsLib) > seenPacksMax {
		sort.SliceStable(s.HugsLib, func(i, j int) bool { return s.HugsLib[i].Seen.After(s.HugsLib[j].Seen) })
		s.HugsLib = s.HugsLib[:seenPacksMax]
	}
}

func seenKey(f logs.SettingsFile) string {
	return strings.ToLower(f.PackageID + "\x00" + f.Folder + "\x00" + f.Class)
}

// windowKey is a Mod class across its folders: the window is the Mod's, wherever it was seen.
func windowKey(pkg, class string) string {
	return packageBase(strings.ToLower(pkg)) + "\x00" + strings.ToLower(class)
}

// addSeenFolders adds the folders Archo Monitor saw each package under to folders (per
// package, lower case, without "_steam", as settingsFolders keys them).
func addSeenFolders(folders map[string][]string, files []SeenSettingsFile) {
	for _, f := range files {
		pkg := packageBase(strings.ToLower(f.PackageID))
		for _, id := range settingsIDs(f.Folder, pkg) {
			if !slices.ContainsFunc(folders[pkg], func(o string) bool { return strings.EqualFold(o, id) }) {
				folders[pkg] = append(folders[pkg], id)
			}
		}
	}
}
