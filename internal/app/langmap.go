package app

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"

	"github.com/ToumanLin/RimArcho/internal/corpus"
	"github.com/ToumanLin/RimArcho/internal/langpack"
	"github.com/ToumanLin/RimArcho/internal/source"
)

// The translation map (05 §5.8, study §6): which Workshop items are translation packs for
// which Mods, per language, built from steamDB (08 §2.3) when it is downloaded. An item is a
// pack for language L when its title carries a word for L (langpack.TitleNamesPack) and one
// of its Workshop required items is the Mod it is named after (the same name match as
// installed packs, langpack.Targets). Nothing is asked of Steam to build it.

// PackMap is the map for all languages.
type PackMap struct {
	// Langs: language key → target Workshop ID → pack Workshop IDs, in steamDB order.
	Langs map[string]map[string][]string `json:"langs"`
	// Titles of the packs, by Workshop ID.
	Titles map[string]string `json:"titles"`
	// SteamDB is the version (a Unix time) of the steamDB the map was built from: which of
	// several copies is newest. 0 when unknown.
	SteamDB int64 `json:"steamdb,omitempty"`
	// Generated is when a published map was built (RFC 3339); "" for a map built here.
	Generated string `json:"generated,omitempty"`
}

// Packs are the Workshop IDs of the packs for language lang of the Mod with Workshop ID ws.
func (m *PackMap) Packs(lang, ws string) []string {
	if m == nil || ws == "" {
		return nil
	}
	return m.Langs[lang][ws]
}

// steamItem is what the map reads of one steamDB entry.
type steamItem struct {
	Name looseString            `json:"steamName"`
	Pkg  looseString            `json:"packageId"`
	Deps map[string]steamDepRaw `json:"dependencies"`
	Tags []struct {
		Tag looseString `json:"tag"`
	} `json:"tags"`
}

// steamDepRaw is a required item: [title, url].
type steamDepRaw []json.RawMessage

func (d steamDepRaw) title() string {
	if len(d) == 0 {
		return ""
	}
	var s string
	json.Unmarshal(d[0], &s)
	return s
}

// mapLanguages are the languages the map is built for: every language langpack has words
// for, English included.
func mapLanguages() []string { return langpack.Languages() }

// BuildPackMap builds the map from steamDB's bytes. One malformed entry is skipped, never
// the whole database (08 §2.3).
func BuildPackMap(b []byte) (*PackMap, error) {
	var v struct {
		Version  looseString                `json:"version"`
		Database map[string]json.RawMessage `json:"database"`
	}
	if err := json.Unmarshal(b, &v); err != nil {
		return nil, err
	}
	pm := &PackMap{Langs: map[string]map[string][]string{}, Titles: map[string]string{}}
	pm.SteamDB, _ = strconv.ParseInt(string(v.Version), 10, 64)
	ids := make([]string, 0, len(v.Database))
	for id := range v.Database {
		ids = append(ids, id)
	}
	slices.Sort(ids) // a stable order: older items first among equals
	langs := mapLanguages()
	type item struct {
		id, title string
		it        steamItem
		tagged    bool
		cands     []langpack.Candidate
	}
	var items []item
	for _, id := range ids {
		var it steamItem
		if json.Unmarshal(v.Database[id], &it) != nil || len(it.Deps) == 0 || it.Name == "" {
			continue
		}
		x := item{id: id, title: string(it.Name), it: it}
		x.tagged = slices.ContainsFunc(it.Tags, func(t struct {
			Tag looseString `json:"tag"`
		}) bool {
			return strings.EqualFold(string(t.Tag), "translation")
		})
		for dep, d := range it.Deps {
			if dep != id && isDigits(dep) {
				x.cands = append(x.cands, langpack.Candidate{PackageID: dep, Names: []string{d.title()}})
			}
		}
		slices.SortFunc(x.cands, func(a, b langpack.Candidate) int { return strings.Compare(a.PackageID, b.PackageID) })
		items = append(items, x)
	}
	// packLike: items that are themselves packs for a language (the title names it and a
	// required item is the Mod it is named after). A required item that is one is not what
	// a pack translates (a pack for an add-on requires the original's pack); a Mod whose
	// own name says the language ("Erin's Japanese Cuisine") is no pack and stays a target
	// (study §7.3), unless it also says translation ("<name> <language> translation" whose own
	// required items name no Mod). A required item steamDB does not hold is judged by its
	// title alone.
	packLike := map[string]map[string]bool{}
	for _, x := range items {
		pack := langpack.Mod{PackageID: strings.ToLower(string(x.it.Pkg)), Names: []string{x.title}}
		for _, l := range langs {
			if langpack.TitleNamesPack(x.title, x.tagged, l) {
				if t, _ := langpack.Targets(pack, x.cands); len(t) > 0 {
					if packLike[l] == nil {
						packLike[l] = map[string]bool{}
					}
					packLike[l][x.id] = true
				}
			}
		}
	}
	for _, x := range items {
		id, it, title, tagged, cands := x.id, x.it, x.title, x.tagged, x.cands
		pack := langpack.Mod{PackageID: strings.ToLower(string(it.Pkg)), Names: []string{title}}
		for _, l := range langs {
			if !langpack.TitleNamesPack(title, tagged, l) {
				continue
			}
			own := slices.DeleteFunc(slices.Clone(cands), func(c langpack.Candidate) bool {
				if _, ok := v.Database[c.PackageID]; ok {
					return packLike[l][c.PackageID] || langpack.TitleNamesPack(c.Names[0], false, l) && langpack.NamesTranslation(c.Names[0])
				}
				return langpack.TitleNamesPack(c.Names[0], false, l)
			})
			targets, _ := langpack.Targets(pack, own)
			for _, t := range targets {
				// the language word must not come from the original's own name
				name := it.Deps[t].title()
				if !langpack.TitleNamesPack(langpack.Without(title, name), tagged, l) {
					continue
				}
				m := pm.Langs[l]
				if m == nil {
					m = map[string][]string{}
					pm.Langs[l] = m
				}
				m[t] = append(m[t], id)
				pm.Titles[id] = title
			}
		}
	}
	return pm, nil
}

// packMapURL is the published translation map (ToumanLin/rimarcho-translationmap): the
// same map, built every week from RimSort's steamDB by scripts/translationmap.
var packMapURL = "https://raw.githubusercontent.com/ToumanLin/rimarcho-translationmap/main/translationmap.json"

// publishedPackMap downloads the published map for a community data update whose steamDB
// comes from steamSrc. nil when steamSrc is not RimSort's (the map would describe another
// database), or the download fails or is not a version 1 map: the caller builds its own.
func (a *App) publishedPackMap(steamSrc string) []byte {
	if steamSrc != Datasets[1].URL {
		return nil
	}
	return a.publishedFile(packMapURL, validPackMap)
}

// publishedFile downloads one of RimArcho's own published data files; nil when that fails or
// the file is not valid.
func (a *App) publishedFile(url string, valid func([]byte) bool) []byte {
	req, err := http.NewRequestWithContext(a.subscriptionContext(), "GET", url, nil)
	if err != nil {
		return nil
	}
	req.Header.Set("User-Agent", UserAgent)
	resp, err := a.steadyDo(req)
	if err != nil {
		return nil
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil
	}
	b, err := io.ReadAll(io.LimitReader(resp.Body, 64<<20))
	if err != nil || !valid(b) {
		return nil
	}
	return b
}

// validPackMap: a version 1 map with at least one language, Workshop IDs only.
func validPackMap(b []byte) bool {
	var f struct {
		Version int                            `json:"version"`
		Langs   map[string]map[string][]string `json:"langs"`
	}
	if json.Unmarshal(b, &f) != nil || f.Version != 1 || len(f.Langs) == 0 {
		return false
	}
	for _, m := range f.Langs {
		for t, packs := range m {
			if !isDigits(t) || len(packs) == 0 {
				return false
			}
			for _, p := range packs {
				if !isDigits(p) {
					return false
				}
			}
		}
	}
	return true
}

// packMapPath is the map's file beside steamDB's compact index.
func (a *App) packMapPath() string {
	return filepath.Join(a.Home, "cache", "steamDB.translations.json")
}

// packMapData builds the map's file from a steamDB file.
func packMapData(steamDB string) ([]byte, error) {
	b, err := readDataFile(steamDB)
	if err != nil {
		return nil, err
	}
	pm, err := BuildPackMap(b)
	if err != nil {
		return nil, err
	}
	return json.Marshal(pm)
}

// PackMapFile is a translation map's file inside a Monitor Mod folder (05 §5.8): beside the
// corpus bundle, in the folder the game never loads.
const PackMapFile = "translationmap.json.gz"

// packMapCache keeps the map read last, by the files it was chosen from.
var packMapCache struct {
	mu   sync.Mutex
	key  string
	m    *PackMap
	miss bool
}

// packMapFiles are the copies of the map RimArcho can read: the cache (downloaded with
// community data, or built here) first, then every version folder of RimArcho's own
// Monitor directory, then each Workshop-subscribed Monitor.
func (a *App) packMapFiles() []string {
	return append([]string{a.packMapPath()}, a.monitorCorpusFiles(PackMapFile)...)
}

// monitorCorpusFiles are the paths of a Corpus/ file in every version folder of RimArcho's own
// Monitor directory, then in each Workshop-subscribed Monitor (whether or not they exist).
func (a *App) monitorCorpusFiles(name string) []string {
	var out []string
	dir := a.MonitorDir()
	for _, v := range installedMonitors(dir) {
		out = append(out, filepath.Join(dir, monitorFolder+v, corpus.Dir, name))
	}
	rows, err := a.Store.DB.Query(`SELECT i.real_path FROM instance i JOIN source s ON s.id = i.source_id
		LEFT JOIN snapshot n ON n.id = i.current_snapshot_id
		WHERE s.kind = ? AND i.status = 'live' AND lower(coalesce(n.package_id, '')) IN (?, ?)`,
		string(source.Workshop), MonitorPackage, MonitorPackage+"_steam")
	if err == nil {
		defer rows.Close()
		for rows.Next() {
			var p string
			if rows.Scan(&p) == nil && p != "" {
				out = append(out, filepath.Join(p, corpus.Dir, name))
			}
		}
	}
	return out
}

// newerPackMap: m is a better copy than best. The newer steamDB wins; from the same one, a
// published map (it may carry corrections) beats one built here, and a later build wins.
func newerPackMap(m, best *PackMap) bool {
	if best == nil || m.SteamDB != best.SteamDB {
		return best == nil || m.SteamDB > best.SteamDB
	}
	return m.Generated > best.Generated // "" (built here) sorts first
}

// TranslationMap is the newest of the map's copies (packMapFiles, newerPackMap), read again
// only when one of them changed. With steamDB downloaded before the map existed, the cache's
// copy is built from it once (written like the compact index). nil without any.
func (a *App) TranslationMap() *PackMap {
	files := a.packMapFiles()
	if _, err := os.Stat(files[0]); errors.Is(err, os.ErrNotExist) {
		if src := a.dataPath(Datasets[1]); fileExists(src) {
			if b, err := packMapData(src); err == nil && os.MkdirAll(filepath.Dir(files[0]), 0o755) == nil {
				tmp := files[0] + ".tmp"
				if os.WriteFile(tmp, b, 0o644) == nil {
					os.Rename(tmp, files[0])
				}
			}
		}
	}
	var key strings.Builder
	var found []string
	for _, f := range files {
		if st, err := os.Stat(f); err == nil && !st.IsDir() {
			found = append(found, f)
			fmt.Fprintf(&key, "%s|%d|%d\n", f, st.Size(), st.ModTime().UnixNano())
		}
	}
	c := &packMapCache
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.key == key.String() && (c.m != nil || c.miss) {
		return c.m
	}
	c.key, c.m, c.miss = key.String(), nil, false
	for _, f := range found {
		b, err := readDataFile(f) // a Monitor copy is gzip
		// a Monitor copy is a published map; the cache's may be one built here (no version)
		if err != nil || filepath.Base(f) == PackMapFile && !validPackMap(b) {
			continue
		}
		var pm PackMap
		if json.Unmarshal(b, &pm) != nil {
			continue
		}
		if newerPackMap(&pm, c.m) {
			c.m = &pm
		}
	}
	c.miss = c.m == nil
	return c.m
}
