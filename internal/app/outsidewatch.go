package app

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/ToumanLin/RimArcho/internal/env"
	"github.com/ToumanLin/RimArcho/internal/loadout"
	"github.com/ToumanLin/RimArcho/internal/scan"
)

// The window's watcher (04 §1.6): while it is open it looks every few seconds at a handful
// of timestamps — the Mod folders, Steam's download record, the Saves folder, Player.log and
// ModsConfig.xml — and acts only when one moved. OutsidePaths reads the database once for
// where they are; Stamps only stats them, so a look costs a dozen stats and writes nothing.

// OutsidePaths are the files and folders the watcher stats for one Game Config.
type OutsidePaths struct {
	EnvID string
	// Mods: each Mod source's folder (an added, removed or renamed Mod changes its time),
	// the Steam manifest of Workshop-type sources (Steam rewrites it when it finishes or
	// updates an item) and the game's Version.txt (ModFoldersChanged's game update).
	Mods   []string
	Saves  string
	Log    string
	Config string
}

// OutsideStamps is what OutsidePaths.Stamps read: one text per kind, equal while nothing
// moved.
type OutsideStamps struct {
	Mods, Saves, Log, Config string
}

// OutsideKind is a kind of OutsideStamps; Changed names those that differ.
type OutsideKind uint8

const (
	OutsideMods OutsideKind = 1 << iota
	OutsideSaves
	OutsideLog
	OutsideConfig
)

// Changed names the kinds whose stamps differ from o's.
func (s OutsideStamps) Changed(o OutsideStamps) OutsideKind {
	var k OutsideKind
	if s.Mods != o.Mods {
		k |= OutsideMods
	}
	if s.Saves != o.Saves {
		k |= OutsideSaves
	}
	if s.Log != o.Log {
		k |= OutsideLog
	}
	if s.Config != o.Config {
		k |= OutsideConfig
	}
	return k
}

// OutsidePaths are the current Game Config's watched paths; nil without one.
func (a *App) OutsidePaths() (*OutsidePaths, error) {
	e, err := a.Env()
	if err != nil || e == nil {
		return nil, err
	}
	srcs, err := a.watchedSources(e)
	if err != nil {
		return nil, err
	}
	p := &OutsidePaths{EnvID: e.ID, Saves: a.SavesDir(e), Log: a.DefaultLogPath(e)}
	for _, s := range srcs {
		p.Mods = append(p.Mods, s.Root)
		if s.Kind.WorkshopLike() {
			p.Mods = append(p.Mods, scan.ACFPathFor(s.Root))
		}
	}
	if e.GameRoot != "" {
		p.Mods = append(p.Mods, filepath.Join(e.GameRoot, "Version.txt"))
	}
	if e.UserDataRoot != "" {
		p.Config = env.ModsConfigPath(e.UserDataRoot)
	}
	return p, nil
}

// Stamps stats each path: its size and modification time, "-" when it is missing.
func (p *OutsidePaths) Stamps() OutsideStamps {
	if p == nil {
		return OutsideStamps{}
	}
	var b strings.Builder
	for _, m := range p.Mods {
		b.WriteString(stamp(m))
		b.WriteByte('|')
	}
	return OutsideStamps{Mods: b.String(), Saves: stamp(p.Saves), Log: stamp(p.Log), Config: stamp(p.Config)}
}

func stamp(path string) string {
	if path == "" {
		return ""
	}
	fi, err := os.Stat(path)
	if err != nil {
		return "-"
	}
	return fmt.Sprintf("%d:%d", fi.Size(), fi.ModTime().UnixNano())
}

// ModsConfigOutside says whether the current Game Config's ModsConfig.xml holds something
// RimArcho has neither seen nor written (the game or another tool changed it): the next
// read of the list then takes it in (07 §4.3). RimArcho's own writes are not outside ones.
func (a *App) ModsConfigOutside() bool {
	e, err := a.Env()
	if err != nil || e == nil || e.UserDataRoot == "" {
		return false
	}
	f, err := loadout.ReadModsConfig(env.ModsConfigPath(e.UserDataRoot))
	if err != nil || f == nil {
		return false
	}
	mcs, err := a.Store.ModsConfigStateAt(e.UserDataRoot)
	if err != nil {
		return false
	}
	h := loadout.Hash(f.Raw)
	return !bytes.Equal(h, mcs.Seen) && !bytes.Equal(h, mcs.Written)
}
