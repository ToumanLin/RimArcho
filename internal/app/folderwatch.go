package app

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/ToumanLin/RimArcho/internal/env"
	"github.com/ToumanLin/RimArcho/internal/scan"
	"github.com/ToumanLin/RimArcho/internal/source"
)

// Outside changes of the mod folders (04 §1.6). Steam, another manager or the player add,
// remove and update mod folders while RimArcho is not looking; a list then names mods the
// library does not have yet (GitHub #10: "(not installed)" right after subscribing). Each
// scan records a cheap print of every folder it read; the GUI compares it now and then and
// rescans when it differs.

func folderPrintKey(sourceID string) string { return "folderprint:" + sourceID }

// folderPrint is a digest of a source's direct subfolders (name and modification time) and,
// for Workshop-type sources, of the Steam manifest's size and time. A folder added, removed
// or renamed changes its parent's listing; Steam rewrites the manifest when it finishes or
// updates an item. Changes deep inside a mod folder are not seen (rescan by hand: R).
func folderPrint(s *source.Source) string {
	des, err := os.ReadDir(s.Root)
	if err != nil {
		return "missing"
	}
	lines := make([]string, 0, len(des)+1)
	for _, de := range des {
		var mt int64
		if fi, err := de.Info(); err == nil {
			mt = fi.ModTime().UnixNano()
		}
		lines = append(lines, fmt.Sprintf("%s\x00%d", strings.ToLower(de.Name()), mt))
	}
	sort.Strings(lines)
	if s.Kind.WorkshopLike() {
		if fi, err := os.Stat(scan.ACFPathFor(s.Root)); err == nil {
			lines = append(lines, fmt.Sprintf("\x01acf\x00%d\x00%d", fi.Size(), fi.ModTime().UnixNano()))
		}
	}
	h := sha256.Sum256([]byte(strings.Join(lines, "\n")))
	return hex.EncodeToString(h[:12])
}

// watchedSources are the sources a full scan of the current environment reads.
func (a *App) watchedSources(e *env.Environment) ([]*source.Source, error) {
	srcs, err := a.Store.Sources(e.GameID)
	if err != nil {
		return nil, err
	}
	var out []*source.Source
	for _, s := range srcs {
		if s.Status == source.StatusRetired || s.Status == source.StatusRebindPending {
			continue
		}
		out = append(out, s)
	}
	return out, nil
}

// recordFolderPrints stores the prints a scan started from; a change while it ran is seen
// by the next check.
func (a *App) recordFolderPrints(prints map[string]string) {
	for id, p := range prints {
		a.Store.SetMeta(folderPrintKey(id), p)
	}
}

// ModFoldersChanged says whether a mod folder of the current environment changed since the
// last scan read it (04 §1.6): a folder added, removed or renamed, the Steam manifest
// rewritten, or the game updated (its Version.txt names another version than the scan
// recorded). False before the first scan (the first-run guide scans). It reads one folder
// listing per source and stats one file: a few milliseconds for a thousand mods.
func (a *App) ModFoldersChanged() (bool, error) {
	e, err := a.Env()
	if err != nil || e == nil {
		return false, err
	}
	if sc, _, err := a.LastScan(e.GameID); err != nil || sc == nil {
		return false, err
	}
	if v := env.ReadGameVersion(e.GameRoot); v != "" && e.GameVersion != "" && v != e.GameVersion {
		return true, nil
	}
	srcs, err := a.watchedSources(e)
	if err != nil {
		return false, err
	}
	for _, s := range srcs {
		if a.Store.Meta(folderPrintKey(s.ID)) != folderPrint(s) {
			return true, nil
		}
	}
	return false, nil
}

// WorkshopPending lists the Workshop items Steam has subscribed, or is downloading, that are
// not on disk yet: the ID is in the manifest or in Steam's downloads folder
// (steamapps/workshop/downloads/294100/<id>), and the content folder has no About/About.xml.
// Only the Steam client's Workshop folders count; SteamCMD downloads are RimArcho's own
// tasks (11 §1).
func (a *App) WorkshopPending() map[string]bool {
	e, err := a.Env()
	if err != nil || e == nil {
		return nil
	}
	srcs, err := a.watchedSources(e)
	if err != nil {
		return nil
	}
	out := map[string]bool{}
	for _, s := range srcs {
		if s.Kind != source.Workshop {
			continue
		}
		var ids []string
		if acf := scan.ReadACF(s.Root); acf != nil {
			for id, it := range acf.Items {
				if it.Subscribed {
					ids = append(ids, id)
				}
			}
		}
		if des, err := os.ReadDir(workshopDownloads(s.Root)); err == nil {
			for _, de := range des {
				if de.IsDir() {
					ids = append(ids, de.Name())
				}
			}
		}
		for _, id := range ids {
			if numericWorkshopID(id) == "" || out[id] {
				continue
			}
			if source.AboutState(filepath.Join(s.Root, id)) == source.AboutPresent {
				continue
			}
			out[id] = true
		}
	}
	return out
}

// workshopDownloads is where the Steam client puts items it is still downloading
// (…/workshop/content/294100 → …/workshop/downloads/294100).
func workshopDownloads(contentRoot string) string {
	root := filepath.Clean(contentRoot)
	return filepath.Join(filepath.Dir(filepath.Dir(root)), "downloads", filepath.Base(root))
}

func folderEntriesKey(sourceID string) string { return "folderentries:" + sourceID }

// folderEntries is a signature of each direct subfolder of a source (lower-cased name →
// signature): the folder's own time, its About/About.xml's size and time and, for
// Workshop-type sources, its item in the Steam manifest (size, time updated, manifest). Steam
// rewrites the item when it updates a Mod, so an automatic rescan reads only the folders
// whose signature differs from the last scan's (04 §1.6). A change deep inside a local Mod
// that leaves all three alone is not seen: R rescans everything.
func folderEntries(s *source.Source) map[string]string {
	des, err := os.ReadDir(s.Root)
	if err != nil {
		return nil
	}
	var acf *scan.ACF
	if s.Kind.WorkshopLike() {
		acf = scan.ReadACF(s.Root)
	}
	out := make(map[string]string, len(des))
	for _, de := range des {
		var mt int64
		if fi, err := de.Info(); err == nil {
			mt = fi.ModTime().UnixNano()
		}
		var asz, amt int64 = -1, 0
		if fi, err := os.Stat(filepath.Join(s.Root, de.Name(), "About", "About.xml")); err == nil {
			asz, amt = fi.Size(), fi.ModTime().UnixNano()
		}
		sig := fmt.Sprintf("%d|%d|%d", mt, asz, amt)
		if acf != nil {
			if it := acf.Items[de.Name()]; it != nil {
				sig += fmt.Sprintf("|%s|%d|%d|%v", it.Manifest, it.TimeUpdated, it.Size, it.Subscribed)
			}
		}
		out[strings.ToLower(de.Name())] = sig
	}
	return out
}

// storedFolderEntries is what the last scan recorded for a source (nil: none yet).
func (a *App) storedFolderEntries(sourceID string) map[string]string {
	raw := a.Store.Meta(folderEntriesKey(sourceID))
	if raw == "" {
		return nil
	}
	var m map[string]string
	if json.Unmarshal([]byte(raw), &m) != nil {
		return nil
	}
	return m
}

// recordFolderEntries stores the folder signatures a scan started from.
func (a *App) recordFolderEntries(entries map[string]map[string]string) {
	for id, m := range entries {
		if m == nil {
			continue
		}
		if b, err := json.Marshal(m); err == nil {
			a.Store.SetMeta(folderEntriesKey(id), string(b))
		}
	}
}

// changedFolders lists the folder names whose signature differs between two records:
// added, removed or changed, sorted.
func changedFolders(before, now map[string]string) []string {
	var out []string
	for k, v := range now {
		if b, ok := before[k]; !ok || b != v {
			out = append(out, k)
		}
	}
	for k := range before {
		if _, ok := now[k]; !ok {
			out = append(out, k)
		}
	}
	sort.Strings(out)
	return out
}

// ownWrite is called before RimArcho itself adds or removes a folder in dir (an `_Archo_`
// link in a game's Mods, 09 §3); the function it returns is called after. When dir is a Mod
// folder of the current environment that matched the last scan before the write, the folder's
// new print and signatures are recorded, so the window does not take RimArcho's own write for
// an outside change and rescan (04 §1.6). A folder that had changed outside already keeps the
// old record: its rescan still comes.
func (a *App) ownWrite(dir string) func() {
	if a.Store == nil {
		return func() {}
	}
	e, err := a.Env()
	if err != nil || e == nil {
		return func() {}
	}
	srcs, err := a.watchedSources(e)
	if err != nil {
		return func() {}
	}
	var mine []*source.Source
	for _, s := range srcs {
		if samePath(s.Root, dir) && a.Store.Meta(folderPrintKey(s.ID)) == folderPrint(s) {
			mine = append(mine, s)
		}
	}
	return func() {
		for _, s := range mine {
			a.Store.SetMeta(folderPrintKey(s.ID), folderPrint(s))
			if a.storedFolderEntries(s.ID) != nil {
				a.recordFolderEntries(map[string]map[string]string{s.ID: folderEntries(s)})
			}
		}
	}
}
