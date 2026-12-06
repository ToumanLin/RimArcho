package app

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/ToumanLin/RimArcho/internal/langpack"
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
		Database map[string]json.RawMessage `json:"database"`
	}
	if err := json.Unmarshal(b, &v); err != nil {
		return nil, err
	}
	pm := &PackMap{Langs: map[string]map[string][]string{}, Titles: map[string]string{}}
	ids := make([]string, 0, len(v.Database))
	for id := range v.Database {
		ids = append(ids, id)
	}
	slices.Sort(ids) // a stable order: older items first among equals
	langs := mapLanguages()
	for _, id := range ids {
		var it steamItem
		if json.Unmarshal(v.Database[id], &it) != nil || len(it.Deps) == 0 || it.Name == "" {
			continue
		}
		title := string(it.Name)
		tagged := slices.ContainsFunc(it.Tags, func(t struct {
			Tag looseString `json:"tag"`
		}) bool {
			return strings.EqualFold(string(t.Tag), "translation")
		})
		var cands []langpack.Candidate
		for dep, d := range it.Deps {
			if dep != id && isDigits(dep) {
				cands = append(cands, langpack.Candidate{PackageID: dep, Names: []string{d.title()}})
			}
		}
		slices.SortFunc(cands, func(a, b langpack.Candidate) int { return strings.Compare(a.PackageID, b.PackageID) })
		pack := langpack.Mod{PackageID: strings.ToLower(string(it.Pkg)), Names: []string{title}}
		for _, l := range langs {
			if !langpack.TitleNamesPack(title, tagged, l) {
				continue
			}
			// a required item that is itself a pack for l is not what this one translates
			// (a pack for an add-on requires the original's pack)
			own := slices.DeleteFunc(slices.Clone(cands), func(c langpack.Candidate) bool {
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
	ctx, cancel := context.WithTimeout(a.subscriptionContext(), 2*time.Minute)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, "GET", packMapURL, nil)
	if err != nil {
		return nil
	}
	req.Header.Set("User-Agent", UserAgent)
	client := *a.httpClient()
	client.Timeout = 2 * time.Minute
	resp, err := client.Do(req)
	if err != nil {
		return nil
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil
	}
	b, err := io.ReadAll(io.LimitReader(resp.Body, 64<<20))
	if err != nil || !validPackMap(b) {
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

// packMapCache keeps the map read last, by file and community data generation.
var packMapCache struct {
	mu   sync.Mutex
	key  string
	m    *PackMap
	miss bool
}

// TranslationMap is the translation map, read once per community data generation. With
// steamDB downloaded before the map existed, it is built from it once (written to the
// cache like the compact index). nil without steamDB.
func (a *App) TranslationMap() *PackMap {
	key := a.packMapPath() + "|" + a.Store.Meta("community:generation")
	c := &packMapCache
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.key == key && (c.m != nil || c.miss) {
		return c.m
	}
	c.key, c.m, c.miss = key, nil, false
	b, err := os.ReadFile(a.packMapPath())
	if errors.Is(err, os.ErrNotExist) {
		if src := a.dataPath(Datasets[1]); fileExists(src) {
			if b, err = packMapData(src); err == nil {
				if os.MkdirAll(filepath.Dir(a.packMapPath()), 0o755) == nil {
					tmp := a.packMapPath() + ".tmp"
					if os.WriteFile(tmp, b, 0o644) == nil {
						os.Rename(tmp, a.packMapPath())
					}
				}
			}
		}
	}
	var pm PackMap
	if err != nil || json.Unmarshal(b, &pm) != nil {
		c.miss = true
		return nil
	}
	c.m = &pm
	return c.m
}
