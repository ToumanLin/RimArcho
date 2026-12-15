package app

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/ToumanLin/RimArcho/internal/env"
	"github.com/ToumanLin/RimArcho/internal/l10ndata"
	"github.com/ToumanLin/RimArcho/internal/store"
)

// Suggested names and summaries (07 §6.1, research docs/research/2026-12-11_mod-text-translation.md
// §7, §8): a machine translation of a Workshop Mod's title, an explanatory name where the
// title says nothing in the player's language, and a short summary of its description, in
// the language of RimArcho's interface. They are shown beside the Mod's own text and never replace it: a
// suggested name becomes the Mod's alias only when the player adopts it (one click, or "use
// suggested name" on a selection), an alias the player has always wins, and nothing is
// adopted by itself. Off by default (ModTextSetting); shown only when the interface's language
// is one the data serves (ModTextLangs), whatever the game's language (maintainer,
// 2026-12-14: an English window shows no Chinese names, a Chinese one shows them for an
// English game too). Where a Chinese translation pack names the Mod, that
// community name is the suggested name, credited to its pack (research §10, 2026-12-14); the
// machine name stays a second name search finds.
//
// The data lives in the repository (data/modtext/<lang>.json, built weekly by
// scripts/modtext). Archo Monitor carries every language in its Corpus/ folder
// (ModTextMonitorFile), through Steam, where GitHub may be out of reach (maintainer,
// 2026-12-15). With the setting on, the newest copy is read; the language's file is downloaded
// like the translation map, when the setting is turned on and then with the weekly community
// data update, into <home>/cache/modtext.<lang>.json, unless a Monitor copy is fresh.
// ModTextFileSetting names a local file instead (no download, no Monitor copy).

// ModTextSetting turns suggested names and summaries on ("on"); anything else is off.
const ModTextSetting = "modtext.show"

// ModTextFileSetting is a local file read instead of the downloaded one.
const ModTextFileSetting = "modtext.file"

// ModTextURL is where a language's file is downloaded from (%s: the language code).
var ModTextURL = "https://raw.githubusercontent.com/ToumanLin/RimArcho/master/data/modtext/%s.json"

// modTextFresh is how long a downloaded file is kept before the data update fetches it again.
const modTextFresh = 6 * 24 * time.Hour

// ModTextLangs map the interface's locale (l10ndata.ResolveLang) to the data's language
// codes. Japanese, Korean and Russian players mostly call Mods by their English names
// (research §10), so their suggested name keeps the English title after the translation
// (research §12; maintainer, 2026-12-15).
var ModTextLangs = map[string]string{
	"zh":    "zh",
	"zh-TW": "zh-TW",
	"ja":    "ja",
	"ko":    "ko",
	"ru":    "ru",
}

// ModText is one Mod's suggestion in one language.
type ModText struct {
	// Name is the suggested name: the explanatory name when the data has one, else the
	// translated title.
	Name string `json:"name"`
	// Literal is the translated title when Name is an explanatory or community name.
	Literal string `json:"literal,omitempty"`
	Summary string `json:"summary,omitempty"`
	Lang    string `json:"lang"`  // the data's code: zh or zh-TW
	Model   string `json:"model"` // what translated it
	WS      string `json:"ws"`    // the Workshop ID it is for
	// Source is where Name comes from: "community" (a translation pack's name for the Mod)
	// or "machine".
	Source string `json:"source"`
	// Group and Pack credit a community name: the translation group ("" when the pack
	// names none) and the pack's Workshop ID.
	Group string `json:"group,omitempty"`
	Pack  string `json:"pack,omitempty"`
}

// ModTextFile is one data file (research §8 point 2): Workshop IDs with their names and
// summaries, the model and the date; no description text. A published file holds one
// language (Lang, each entry's n, s and x); a local file may hold several (each entry's T).
type ModTextFile struct {
	Version int                         `json:"version"`
	Lang    string                      `json:"lang,omitempty"`
	Model   string                      `json:"model"`
	Date    string                      `json:"date"`
	Mods    map[string]ModTextFileEntry `json:"mods"`
}

// ModTextFileEntry is one Workshop item: its text in the file's language, or by language
// code (T); Src, the hash of the title and description it was made from.
type ModTextFileEntry struct {
	ModTextFileText
	Src string                     `json:"src,omitempty"`
	T   map[string]ModTextFileText `json:"t,omitempty"`
}

// ModTextFileText is a translated name, a summary and an explanatory name, and the
// community name with the group and pack that gave it.
type ModTextFileText struct {
	Name      string `json:"n,omitempty"`
	Summary   string `json:"s,omitempty"`
	Explain   string `json:"x,omitempty"`
	Community string `json:"c,omitempty"`
	Group     string `json:"cg,omitempty"`
	Pack      string `json:"cp,omitempty"`
}

// modTextCache keeps the files read last, by path, size and time.
var modTextCache struct {
	mu sync.Mutex
	m  map[string]modTextCached
}

type modTextCached struct {
	key string
	f   *ModTextFile
}

// ModTextMonitorFile is a language's data in a Monitor folder's Corpus/ (%s: the code).
const ModTextMonitorFile = "modtext.%s.json.gz"

// ModTextPath is the file suggested names in lang are downloaded to (or the local file named).
func (a *App) ModTextPath(lang string) string {
	if a.Store != nil {
		if v := strings.TrimSpace(a.Store.Meta("cfg:" + ModTextFileSetting)); v != "" {
			return v
		}
	}
	return filepath.Join(a.Home, "cache", "modtext."+lang+".json")
}

// ModTextLang is the data's language, or "" when suggested names are off or the interface's
// language is not one the data serves. e is not read: the game's language plays no part.
func (a *App) ModTextLang(e *env.Environment) string {
	if a.Store == nil || strings.TrimSpace(a.Store.Meta("cfg:"+ModTextSetting)) != "on" {
		return ""
	}
	return a.modTextUILang()
}

// ModTextServes reports whether the data serves the interface's language (ui.lang, or the
// system's language under auto), the setting aside.
func (a *App) ModTextServes(e *env.Environment) bool { return a.modTextUILang() != "" }

func (a *App) modTextUILang() string {
	ui := ""
	if a.Store != nil {
		ui = a.Store.Meta("cfg:ui.lang")
	}
	return ModTextLangs[l10ndata.ResolveLang(ui)]
}

// modTextFile reads a file, once per change; nil when it is missing or unreadable.
func modTextFile(p string) *ModTextFile {
	st, err := os.Stat(p)
	if err != nil {
		return nil
	}
	key := fmt.Sprint(st.ModTime().Format(time.RFC3339Nano), "|", st.Size())
	modTextCache.mu.Lock()
	defer modTextCache.mu.Unlock()
	if c, ok := modTextCache.m[p]; ok && c.key == key {
		return c.f
	}
	if modTextCache.m == nil {
		modTextCache.m = map[string]modTextCached{}
	}
	var f ModTextFile
	b, err := readDataFile(p) // a Monitor copy is gzip
	if err != nil || json.Unmarshal(b, &f) != nil || f.Version != 1 {
		modTextCache.m[p] = modTextCached{key: key}
		return nil
	}
	modTextCache.m[p] = modTextCached{key: key, f: &f}
	return &f
}

// RefreshModText downloads the data file of the interface's language when suggested names are on,
// no local file is named, and the copy is missing or older than modTextFresh (force: any
// age). It does nothing otherwise. A failed download keeps the copy there is.
func (a *App) RefreshModText(force bool) error {
	e, err := a.Env()
	if err != nil {
		return nil
	}
	lang := a.ModTextLang(e)
	if lang == "" || strings.TrimSpace(a.Store.Meta("cfg:"+ModTextFileSetting)) != "" {
		return nil
	}
	p := a.ModTextPath(lang)
	if st, err := os.Stat(p); err == nil && !force && time.Since(st.ModTime()) < modTextFresh {
		return nil
	}
	if !force {
		for _, m := range a.monitorCorpusFiles(fmt.Sprintf(ModTextMonitorFile, lang)) {
			if f := modTextFile(m); f != nil && f.Lang == lang && modTextFreshDate(f.Date) {
				return nil // Archo Monitor brought a fresh copy through Steam
			}
		}
	}
	ctx, cancel := context.WithTimeout(a.subscriptionContext(), 5*time.Minute)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, "GET", fmt.Sprintf(ModTextURL, lang), nil)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", UserAgent)
	client := *a.httpClient()
	client.Timeout = 5 * time.Minute
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("suggested names: %s", resp.Status)
	}
	b, err := io.ReadAll(io.LimitReader(resp.Body, 64<<20))
	if err != nil {
		return err
	}
	if !validModText(b, lang) {
		return fmt.Errorf("suggested names: not a %s data file", lang)
	}
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return err
	}
	tmp := p + ".tmp"
	if err := os.WriteFile(tmp, b, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, p)
}

// modTextFreshDate: a file dated (YYYY-MM-DD) within modTextFresh of now, a day's grace.
func modTextFreshDate(d string) bool {
	t, err := time.Parse("2006-01-02", d)
	return err == nil && time.Since(t) < modTextFresh+24*time.Hour
}

// validModText: a version 1 file of lang with at least one entry, Workshop IDs only.
func validModText(b []byte, lang string) bool {
	var f ModTextFile
	if json.Unmarshal(b, &f) != nil || f.Version != 1 || f.Lang != lang || len(f.Mods) == 0 {
		return false
	}
	for id := range f.Mods {
		if !isDigits(id) {
			return false
		}
	}
	return true
}

// modTexts are one environment's suggestions: by Workshop ID, in its language.
type modTexts struct {
	lang string
	f    *ModTextFile
}

func (a *App) modTextsFor(e *env.Environment) *modTexts {
	lang := a.ModTextLang(e)
	if lang == "" {
		return nil
	}
	if local := strings.TrimSpace(a.Store.Meta("cfg:" + ModTextFileSetting)); local != "" {
		if f := modTextFile(local); f != nil {
			return &modTexts{lang: lang, f: f}
		}
		return nil
	}
	// the newest copy of the language: the download, or a Monitor's (a later date wins; on the
	// same date the download)
	var best *ModTextFile
	for _, p := range append([]string{a.ModTextPath(lang)}, a.monitorCorpusFiles(fmt.Sprintf(ModTextMonitorFile, lang))...) {
		if f := modTextFile(p); f != nil && f.Lang == lang && (best == nil || f.Date > best.Date) {
			best = f
		}
	}
	if best == nil {
		return nil
	}
	return &modTexts{lang: lang, f: best}
}

func (t *modTexts) of(ws string) *ModText {
	if t == nil || ws == "" {
		return nil
	}
	e, ok := t.f.Mods[ws]
	if !ok {
		return nil
	}
	x := e.ModTextFileText
	if e.T != nil {
		x = e.T[t.lang]
	} else if t.f.Lang != t.lang {
		return nil
	}
	n, xp := strings.TrimSpace(x.Name), strings.TrimSpace(x.Explain)
	if n == "" {
		return nil
	}
	out := &ModText{Name: n, Summary: strings.TrimSpace(x.Summary), Lang: t.lang, Model: t.f.Model, WS: ws, Source: "machine"}
	if xp != "" && xp != n {
		out.Name, out.Literal = xp, n
	}
	if c := strings.TrimSpace(x.Community); c != "" && isDigits(x.Pack) {
		if c != out.Name {
			out.Literal = out.Name
		}
		out.Name, out.Source, out.Group, out.Pack = c, "community", strings.TrimSpace(x.Group), x.Pack
	}
	return out
}

// indexModTexts are an index's suggestions, shared by its copies. The setting, the
// interface's language and the file are looked at again after ModTextRecheck, so turning the
// setting on or changing the interface's language needs no new scan.
type indexModTexts struct {
	mu sync.Mutex
	at time.Time
	t  *modTexts
}

// ModTextRecheck is how long an index keeps what it read of the setting and the file.
var ModTextRecheck = time.Second

// ModText is m's suggested name and summary, or nil: the setting is off, the game's
// language is not served, or the file has nothing for its Workshop ID. The name stays even
// when m has an alias (search still finds it); SuggestedName leaves it out then.
func (ix *Index) ModText(m *store.Mod) *ModText {
	if ix == nil || m == nil || ix.modtext == nil {
		return nil
	}
	c := ix.modtext
	c.mu.Lock()
	if c.at.IsZero() || time.Since(c.at) >= ModTextRecheck {
		c.t, c.at = nil, time.Now()
		if ix.modtextLoad != nil {
			c.t = ix.modtextLoad()
		}
	}
	t := c.t
	c.mu.Unlock()
	return t.of(m.WorkshopID())
}

// SuggestedName is the name offered for m to adopt: "" when there is none, when it equals
// the name m already has, or when the player gave m an alias (theirs wins).
func (ix *Index) SuggestedName(m *store.Mod) string {
	if m == nil || m.Alias != "" {
		return ""
	}
	t := ix.ModText(m)
	if t == nil || strings.EqualFold(t.Name, strings.TrimSpace(m.Name)) {
		return ""
	}
	return t.Name
}

// AdoptSuggestedNames makes each Mod's suggested name its alias, by lineage reference or
// instance ID, skipping those with an alias or with no suggestion. It returns the Mods'
// instance IDs it changed (the undo clears exactly those).
func (a *App) AdoptSuggestedNames(ids []string) ([]string, error) {
	ix, err := a.Index()
	if err != nil {
		return nil, err
	}
	var done []string
	seen := map[string]bool{}
	for _, id := range ids {
		m := ix.ByID[id]
		if m == nil || seen[m.LineageID] {
			continue
		}
		seen[m.LineageID] = true
		name := ix.SuggestedName(m)
		if name == "" {
			continue
		}
		if err := a.Store.SetAlias(ix.Env.ID, m.LineageID, name); err != nil {
			return done, err
		}
		done = append(done, m.ID)
	}
	return done, nil
}

// ClearAliases removes the aliases of the Mods with these instance IDs (the undo of
// AdoptSuggestedNames).
func (a *App) ClearAliases(ids []string) error {
	ix, err := a.Index()
	if err != nil {
		return err
	}
	for _, id := range ids {
		if m := ix.ByID[id]; m != nil {
			if err := a.Store.SetAlias(ix.Env.ID, m.LineageID, ""); err != nil {
				return err
			}
		}
	}
	return nil
}
