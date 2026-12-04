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
		lines = append(lines, fmt.Sprintf("%s\x00%d", strings.ToLower(de.Name()), entryTime(s.Root, de)))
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

// folderEntriesVersion is stored with each record (the key folderEntriesVersionKey). A
// record of another version counts as none, so the next rescan reads every folder: raise it
// whenever what a scan keeps for an unchanged folder would come out differently, such as
// when scan.ReadDecl or the fingerprint changes (scan.ScanVersion), or the signature below.
var folderEntriesVersion = fmt.Sprintf("%d.%d", scan.ScanVersion, 1)

// folderEntriesVersionKey holds the version in a record; no folder name starts with NUL.
const folderEntriesVersionKey = "\x00version"

// folderEntries is a signature of each direct subfolder of a source (lower-cased name →
// signature, folderSig). Steam rewrites a Workshop item's manifest entry when it updates a
// Mod, so an automatic rescan reads only the folders whose signature differs from the last
// scan's (04 §1.6). A change deep inside a local Mod that leaves the signature alone is not
// seen: R rescans everything.
func folderEntries(s *source.Source) map[string]string {
	des, err := os.ReadDir(s.Root)
	if err != nil {
		return nil
	}
	acf := sourceACF(s)
	out := make(map[string]string, len(des))
	for _, de := range des {
		out[strings.ToLower(de.Name())] = folderSig(s.Root, de, acf)
	}
	return out
}

// sourceACF is a Workshop-type source's Steam manifest (nil for others or when unreadable).
func sourceACF(s *source.Source) *scan.ACF {
	if s.Kind.WorkshopLike() {
		return scan.ReadACF(s.Root)
	}
	return nil
}

// folderSig is one folder's signature: its own time; the size and time of About/About.xml,
// About/PublishedFileId.txt and LoadFolders.xml (the files a Mod's declaration is read
// from, 04 §1.3); and, with a manifest, its item there (size, time updated, manifest,
// subscribed).
func folderSig(root string, de os.DirEntry, acf *scan.ACF) string {
	mt := entryTime(root, de)
	var b strings.Builder
	fmt.Fprintf(&b, "%d", mt)
	for _, rel := range []string{"About/About.xml", "About/PublishedFileId.txt", "LoadFolders.xml"} {
		if fi, err := os.Stat(filepath.Join(root, de.Name(), filepath.FromSlash(rel))); err == nil {
			fmt.Fprintf(&b, "|%d:%d", fi.Size(), fi.ModTime().UnixNano())
		} else {
			b.WriteString("|-")
		}
	}
	if acf != nil {
		if it := acf.Items[de.Name()]; it != nil {
			fmt.Fprintf(&b, "|%s|%d|%d|%v", it.Manifest, it.TimeUpdated, it.Size, it.Subscribed)
		}
	}
	return b.String()
}

// storedFolderEntries is what the last scan recorded for a source (nil: none yet, or a
// record of another folderEntriesVersion).
func (a *App) storedFolderEntries(sourceID string) map[string]string {
	raw := a.Store.Meta(folderEntriesKey(sourceID))
	if raw == "" {
		return nil
	}
	var m map[string]string
	if json.Unmarshal([]byte(raw), &m) != nil || m[folderEntriesVersionKey] != folderEntriesVersion {
		return nil
	}
	delete(m, folderEntriesVersionKey)
	return m
}

// recordFolderEntries stores the folder signatures a scan started from.
func (a *App) recordFolderEntries(entries map[string]map[string]string) {
	for id, m := range entries {
		if m == nil {
			continue
		}
		rec := make(map[string]string, len(m)+1)
		for k, v := range m {
			rec[k] = v
		}
		rec[folderEntriesVersionKey] = folderEntriesVersion
		if b, err := json.Marshal(rec); err == nil {
			a.Store.SetMeta(folderEntriesKey(id), string(b))
		}
	}
}

// changedFolders lists the folder names whose signature differs between two records:
// added, removed or changed, sorted. RimArcho's own links (`_Archo_`, `!ArchoPack_`) are
// left out: they are not Mods (09 §3).
func changedFolders(before, now map[string]string) []string {
	var out []string
	add := func(k string) {
		if !ownLinkName(k) {
			out = append(out, k)
		}
	}
	for k, v := range now {
		if b, ok := before[k]; !ok || b != v {
			add(k)
		}
	}
	for k := range before {
		if _, ok := now[k]; !ok {
			add(k)
		}
	}
	sort.Strings(out)
	return out
}

// ownLinkName reports whether a (lower-cased) folder name is one of RimArcho's links.
func ownLinkName(name string) bool {
	return strings.HasPrefix(name, strings.ToLower(source.DeployLinkPrefix)) || strings.HasPrefix(name, strings.ToLower(source.PackLinkPrefix))
}

// entryTime is a direct entry's modification time, read from the entry itself (Lstat): on
// Windows the time a folder listing reports comes from the parent's index, which NTFS
// updates lazily, so a folder whose files changed showed a new time only after something
// opened it, such as the scan reading it, and the next check saw a change again.
func entryTime(root string, de os.DirEntry) int64 {
	if fi, err := os.Lstat(filepath.Join(root, de.Name())); err == nil {
		return fi.ModTime().UnixNano()
	}
	if fi, err := de.Info(); err == nil {
		return fi.ModTime().UnixNano()
	}
	return 0
}

// listing is a folder's direct entries: lower-cased name → modification time.
func listing(dir string) map[string]int64 {
	des, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	out := make(map[string]int64, len(des))
	for _, de := range des {
		out[strings.ToLower(de.Name())] = entryTime(dir, de)
	}
	return out
}

// ownWrite is called before RimArcho itself adds or removes the folders names in dir (its
// `_Archo_` links in a game's Mods, 09 §3); the function it returns is called after. When
// dir is a Mod folder of the current environment that matched the last scan before the
// write, and the write changed nothing in it but those names, the folder's new print is
// recorded, and of its signatures only those of names: RimArcho's own write is not an outside
// change, and the window does not rescan for it (04 §1.6). Anything else keeps the old record
// (an outside change before the write, another tool's folder added meanwhile), so its rescan
// still comes, and every other folder keeps the signature the last scan read it with.
func (a *App) ownWrite(dir string, names []string) func() {
	if a.Store == nil || len(names) == 0 {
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
	touched := map[string]bool{}
	for _, n := range names {
		touched[strings.ToLower(n)] = true
	}
	type mine struct {
		s      *source.Source
		before map[string]int64
	}
	var ms []mine
	for _, s := range srcs {
		if samePath(s.Root, dir) && a.Store.Meta(folderPrintKey(s.ID)) == folderPrint(s) {
			ms = append(ms, mine{s, listing(s.Root)})
		}
	}
	return func() {
		for _, m := range ms {
			after := listing(m.s.Root)
			if !onlyNames(m.before, after, touched) {
				continue // something else changed too: the rescan reads it
			}
			a.Store.SetMeta(folderPrintKey(m.s.ID), folderPrint(m.s))
			stored := a.storedFolderEntries(m.s.ID)
			if stored == nil {
				continue
			}
			des, _ := os.ReadDir(m.s.Root)
			acf := sourceACF(m.s)
			for n := range touched {
				delete(stored, n)
			}
			for _, de := range des {
				if n := strings.ToLower(de.Name()); touched[n] {
					stored[n] = folderSig(m.s.Root, de, acf)
				}
			}
			a.recordFolderEntries(map[string]map[string]string{m.s.ID: stored})
		}
	}
}

// onlyNames reports whether two listings differ only in the names of touched.
func onlyNames(before, after map[string]int64, touched map[string]bool) bool {
	for n, t := range after {
		if bt, ok := before[n]; (!ok || bt != t) && !touched[n] {
			return false
		}
	}
	for n := range before {
		if _, ok := after[n]; !ok && !touched[n] {
			return false
		}
	}
	return true
}
