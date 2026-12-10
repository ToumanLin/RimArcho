package app

import (
	"fmt"
	"io/fs"
	"path/filepath"
	"slices"
	"strings"
	"sync"

	"github.com/ToumanLin/RimArcho/internal/content"
	"github.com/ToumanLin/RimArcho/internal/env"
	"github.com/ToumanLin/RimArcho/internal/finding"
	"github.com/ToumanLin/RimArcho/internal/identity"
	"github.com/ToumanLin/RimArcho/internal/langpack"
	"github.com/ToumanLin/RimArcho/internal/order"
	"github.com/ToumanLin/RimArcho/internal/store"
)

// Translation packs (05 §5.8): which installed Mod ships the player's language, which is a
// translation pack for it and which Mods each pack translates. Worked out from the stored
// file lists and declarations once per index and language; the player's word (user rules
// `translates` and `ignore translation:`, 08 §2.1) is laid over it on every read.

// LangSetting is the setting naming the language folder packs are recognised for; empty
// follows the game's own language (its Prefs.xml).
const LangSetting = "lang.target"

// TransLang is the language translation packs are recognised for.
type TransLang struct {
	Key      string // langpack.Key of Folder
	Folder   string // the language folder's name ("ChineseSimplified (...)" as the game names it)
	FromGame bool   // the game's own language, not the setting
}

// TranslationLanguage is the language for environment e: the setting, else the game's.
func (a *App) TranslationLanguage(e *env.Environment) TransLang {
	if v := strings.TrimSpace(a.Store.Meta("cfg:" + LangSetting)); v != "" {
		return TransLang{Key: langpack.Key(v), Folder: v}
	}
	f := "English"
	if e != nil {
		f = gameLanguage(e.UserDataRoot)
	}
	return TransLang{Key: langpack.Key(f), Folder: f, FromGame: true}
}

// LangFacts are one Mod copy's translation facts for the language.
type LangFacts struct {
	Own   bool          // ships the language in a loaded folder (05 §5.8)
	Text  bool          // has something a pack could translate: Defs, a DLL or any language folder
	Code  bool          // has Defs or a DLL: content of its own, not only languages
	Langs []string      // the language folders of its loaded folders, as named on disk
	Auto  langpack.Tier // what the rules say it is
	Tier  langpack.Tier // what it is after the player's word
	// Player is "yes" when the player said it is a pack (or pointed it at a Mod), "no" when
	// they said it is not.
	Player  string
	Targets []string // packageIds it translates
	Also    []string // packageIds of the other Mods it links
}

// IsPack reports whether the copy counts as a pack: sure, or confirmed by the player.
func (f *LangFacts) IsPack() bool { return f != nil && f.Tier == langpack.Sure }

// Ordinary reports whether the copy is a Mod of its own for translations: no pack, or a maybe
// pack that translates no Mod (05 §5.8: a pack with no target is an ordinary Mod). Such a
// Mod gets a lang: value and Workshop packs ("Erin's Japanese Cuisine" names Japanese, has
// Defs and translates nothing: study §7.3).
func (f *LangFacts) Ordinary() bool {
	return f != nil && (f.Tier == langpack.None || f.Tier == langpack.Maybe && len(f.Targets) == 0 && f.Player == "")
}

// Translations are an index's translation facts for one language.
type Translations struct {
	Lang     TransLang
	ByID     map[string]*LangFacts // by instance ID, every live Mod copy with a snapshot
	byTarget map[string][]string   // target packageId → pack instance IDs (sure or maybe)
}

// Of is a copy's facts (nil when unknown).
func (t *Translations) Of(id string) *LangFacts {
	if t == nil {
		return nil
	}
	return t.ByID[id]
}

// PacksFor are the instance IDs of the packs (sure or maybe) that translate package pkg.
func (t *Translations) PacksFor(pkg string) []string {
	if t == nil {
		return nil
	}
	return t.byTarget[dependencyPackage(pkg)]
}

// indexTranslations is an index's facts by language key, before the player's word; copies
// of the index share them.
type indexTranslations struct {
	mu sync.Mutex
	m  map[string]*Translations
}

// Translations are the index's translation facts for the environment's language, with the
// player's rules applied.
func (a *App) Translations(ix *Index) (*Translations, error) {
	lang := a.TranslationLanguage(ix.Env)
	raw := ix.rawTranslations(lang, func(pkg string) string {
		if e, ok := a.WorkshopFor(pkg); ok {
			return e.Name
		}
		return ""
	})
	rules, err := a.Store.Rules(ix.Env.ID)
	if err != nil {
		return nil, err
	}
	return ix.withPlayerWord(raw, rules), nil
}

func (ix *Index) rawTranslations(lang TransLang, steamName func(string) string) *Translations {
	if ix.trans == nil {
		return ix.loadTranslations(lang, steamName)
	}
	ix.trans.mu.Lock()
	defer ix.trans.mu.Unlock()
	if t := ix.trans.m[lang.Key]; t != nil {
		if t.Lang != lang { // a cached value is shared and read unlocked: replace it, never write to it
			c := *t
			c.Lang = lang
			t = &c
			ix.trans.m[lang.Key] = t
		}
		return t
	}
	t := ix.loadTranslations(lang, steamName)
	if ix.trans.m == nil {
		ix.trans.m = map[string]*Translations{}
	}
	ix.trans.m[lang.Key] = t
	return t
}

// liveMods are the index's copies that load: live, not residue, with a snapshot.
func (ix *Index) liveMods() []*store.Mod {
	var out []*store.Mod
	for _, m := range ix.Mods {
		if m.Status == identity.Live && !m.Residue && m.SnapID != 0 && m.TombstoneAt.IsZero() {
			out = append(out, m)
		}
	}
	return out
}

func (ix *Index) loadTranslations(lang TransLang, steamName func(string) string) *Translations {
	mods := ix.liveMods()
	ids := make([]int64, len(mods))
	for i, m := range mods {
		ids[i] = m.SnapID
	}
	return buildTranslations(mods, snapLayouts(ix.store, ids), env.MajorMinor(ix.Env.GameVersion), lang, steamName)
}

// MeasureTranslations is buildTranslations for the per-language measurement over a Mods
// folder (the translation-pack research, GitHub #46): the same facts the product
// works out, before the player's word.
func MeasureTranslations(mods []*store.Mod, layouts map[int64]*store.SnapLayout, mm string, lang TransLang, steamName func(string) string) *Translations {
	return buildTranslations(mods, layouts, mm, lang, steamName)
}

// buildTranslations works out the facts of live Mod copies for one language.
func buildTranslations(mods []*store.Mod, layouts map[int64]*store.SnapLayout, mm string, lang TransLang, steamName func(string) string) *Translations {
	t := &Translations{Lang: lang, ByID: map[string]*LangFacts{}}
	in := make(map[string]langpack.Mod, len(mods))
	byPkg := map[string]*store.Mod{}
	installed := map[string]bool{}
	for _, m := range mods {
		installed[dependencyPackage(m.PackageID)] = true
	}
	for _, m := range mods {
		lm, all := packInput(m, layouts[m.SnapID], mm, func(p string) bool { return installed[p] || langpack.Ignored(p) })
		in[m.ID] = lm
		f := &LangFacts{Langs: all, Own: slices.Contains(lm.Langs, lang.Key), Text: lm.Defs || lm.DLL || len(all) > 0, Code: lm.Defs || lm.DLL}
		switch {
		case langpack.Ignored(lm.PackageID):
			// official content: the game ships its languages as archives, and no pack is
			// wanted (05 §5.8)
			f.Own, f.Text = true, true
		case lang.Key == langpack.English && f.Text:
			// English is the language Defs are written in; only a sure English pack for
			// the Mod says otherwise (below). A Mod's name in another script is right only
			// about half the time (study §9)
			f.Own = true
		}
		f.Auto = langpack.Classify(lm, lang.Key)
		f.Tier = f.Auto
		t.ByID[m.ID] = f
		if _, ok := byPkg[lm.PackageID]; !ok && lm.PackageID != "" {
			byPkg[lm.PackageID] = m
		}
	}
	for _, m := range mods {
		f := t.ByID[m.ID]
		if f.Auto == langpack.None {
			continue
		}
		var cands []langpack.Candidate
		for _, p := range langpack.Links(in[m.ID]) {
			c := langpack.Candidate{PackageID: p}
			if o := byPkg[p]; o != nil {
				if t.ByID[o.ID].Auto == langpack.Sure {
					continue // another pack, not a Mod it translates
				}
				c.Names = []string{o.Name}
			} else if n := steamName(p); n != "" {
				c.Names = []string{n}
			}
			cands = append(cands, c)
		}
		f.Targets, f.Also = langpack.Targets(in[m.ID], cands)
	}
	if lang.Key == langpack.English {
		// a Mod a sure English pack translates is not in English, unless it ships
		// Languages/English (then the pack completes it and loads after it)
		for _, m := range mods {
			if f := t.ByID[m.ID]; f.Auto == langpack.Sure {
				for _, p := range f.Targets {
					if o := byPkg[p]; o != nil && !slices.Contains(in[o.ID].Langs, langpack.English) {
						t.ByID[o.ID].Own = false
					}
				}
			}
		}
	}
	return t
}

// packInput is what the rules read about m: its languages, Defs and DLLs in the folders the
// game loads for version mm (05 §1), a conditional folder counting as loaded when the Mods it
// names are installed (official content always), and its links: declared, and the Mods those folders name (a pack that
// translates many Mods often keeps each in a folder loaded only with that Mod). all are the
// language folders as named on disk.
func packInput(m *store.Mod, l *store.SnapLayout, mm string, installed content.Active) (lm langpack.Mod, all []string) {
	lm = langpack.Mod{PackageID: dependencyPackage(m.PackageID)}
	if m.Name != "" {
		lm.Names = []string{m.Name}
	}
	if l == nil {
		return lm, nil
	}
	lm.Links = slices.Clip(l.Links)
	if l.Dirs == nil {
		lm.Defs, lm.DLL = l.Kinds&store.HasDefsPatch != 0, l.Kinds&store.HasDLL != 0
		return lm, nil
	}
	top := l.Top
	readDir := func(dir string) ([]fs.DirEntry, error) {
		if dir != "" {
			return nil, nil
		}
		out := make([]fs.DirEntry, len(top))
		for i, n := range top {
			out[i] = dirEntry(n)
		}
		return out, nil
	}
	r := content.ResolveFS("", l.LoadFolders, mm, installed, readDir)
	for _, f := range r.Folders {
		key := strings.ToLower(strings.Trim(filepath.ToSlash(filepath.Clean(f)), "/"))
		if key == "." {
			key = ""
		}
		d := l.Dirs[key]
		var named []string // the Mods (not official content) the folder's condition names
		for _, p := range r.Requires[f] {
			if p = dependencyPackage(p); !slices.Contains(lm.Links, p) {
				lm.Links = append(lm.Links, p)
			}
			if !langpack.Ignored(p) {
				named = append(named, p)
			}
		}
		// a folder loaded with one Mod translates that Mod; one loaded with two is a
		// compatibility part ("Fortifications with Combat Extended")
		if d != nil && len(d.Langs) > 0 && len(named) == 1 && !slices.Contains(lm.Cond, named[0]) {
			lm.Cond = append(lm.Cond, named[0])
		}
		if d == nil {
			continue
		}
		lm.Defs, lm.DLL = lm.Defs || d.Defs, lm.DLL || d.DLL
		for _, n := range d.Langs {
			if k := langpack.Key(n); !slices.Contains(lm.Langs, k) {
				lm.Langs = append(lm.Langs, k)
				all = append(all, n)
			}
		}
	}
	return lm, all
}

// dirEntry is a folder name standing in for a directory entry.
type dirEntry string

func (d dirEntry) Name() string               { return string(d) }
func (d dirEntry) IsDir() bool                { return true }
func (d dirEntry) Type() fs.FileMode          { return fs.ModeDir }
func (d dirEntry) Info() (fs.FileInfo, error) { return nil, fs.ErrNotExist }

// withPlayerWord lays the player's rules over raw facts: `translates A B` makes A a pack
// translating B (08 §2.1), `ignore translation:<A>` says A is not a pack. raw is not changed.
func (ix *Index) withPlayerWord(raw *Translations, rules []*store.UserRule) *Translations {
	t := &Translations{Lang: raw.Lang, ByID: make(map[string]*LangFacts, len(raw.ByID))}
	for id, f := range raw.ByID {
		t.ByID[id] = f
	}
	edit := func(lin string, fn func(*LangFacts)) {
		for _, m := range ix.ByLineage[lin] {
			if f := t.ByID[m.ID]; f != nil {
				c := *f
				c.Targets, c.Also = slices.Clip(c.Targets), slices.Clip(c.Also)
				fn(&c)
				t.ByID[m.ID] = &c
			}
		}
	}
	for _, r := range rules {
		switch {
		case r.Kind == order.RuleTranslates:
			pkg := ix.lineagePackage(r.B)
			edit(r.A, func(f *LangFacts) {
				f.Tier, f.Player = langpack.Sure, "yes"
				if pkg != "" && !slices.Contains(f.Targets, pkg) {
					f.Targets = append(f.Targets, pkg)
					f.Also = slices.DeleteFunc(f.Also, func(p string) bool { return p == pkg })
				}
			})
		case r.Kind == order.RuleIgnore && strings.HasPrefix(r.Target, TranslationRefPrefix):
			edit(strings.TrimPrefix(r.Target, TranslationRefPrefix), func(f *LangFacts) { f.Tier, f.Player = langpack.None, "no" })
		}
	}
	t.byTarget = map[string][]string{}
	for _, m := range ix.Mods {
		f := t.ByID[m.ID]
		if f == nil || f.Tier == langpack.None {
			continue
		}
		for _, p := range f.Targets {
			t.byTarget[p] = append(t.byTarget[p], m.ID)
		}
	}
	return t
}

// TranslationRefPrefix starts the ignore reference that says a Mod is not a translation pack
// (08 §2.2): translation:<Lineage>.
const TranslationRefPrefix = "translation:"

// lineagePackage is the packageId of a Lineage's first copy ("" if none is installed).
func (ix *Index) lineagePackage(lin string) string {
	for _, m := range ix.ByLineage[lin] {
		if m.PackageID != "" {
			return dependencyPackage(m.PackageID)
		}
	}
	return ""
}

// snapLayoutCache keeps the layouts of the snapshots last asked for, by database, as
// snapContentCache does.
var snapLayoutCache struct {
	mu sync.Mutex
	db string
	m  map[int64]*store.SnapLayout
}

func snapLayouts(s *store.Store, ids []int64) map[int64]*store.SnapLayout {
	if s == nil {
		return nil
	}
	if s.Path == "" {
		got, _ := s.SnapshotLayouts(ids)
		return got
	}
	c := &snapLayoutCache
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.db != s.Path {
		c.db, c.m = s.Path, nil
	}
	out := make(map[int64]*store.SnapLayout, len(ids))
	var todo []int64
	for _, id := range ids {
		if v := c.m[id]; v != nil {
			out[id] = v
		} else {
			todo = append(todo, id)
		}
	}
	if len(todo) > 0 {
		got, err := s.SnapshotLayouts(todo)
		if err != nil {
			return out
		}
		for id, v := range got {
			out[id] = v
		}
	}
	c.m = out
	return out
}

// PackInputForMeasure is packInput for the same per-language measurement over a Mods folder.
func PackInputForMeasure(m *store.Mod, l *store.SnapLayout, mm string, installed func(string) bool) (langpack.Mod, []string) {
	return packInput(m, l, mm, installed)
}

// sortTranslations: for each enabled translation pack (sure or confirmed), the nodes of the
// Mods it translates and links (order.Input.Translations, 08 §1.7).
func (a *App) sortTranslations(st *LoadoutState, nodes []order.Node) (map[int][]int, error) {
	t, err := a.Translations(st.Ix)
	if err != nil {
		return nil, err
	}
	byPkg := map[string][]int{}
	for i, nd := range nodes {
		if nd.PackageID != "" {
			byPkg[dependencyPackage(nd.PackageID)] = append(byPkg[dependencyPackage(nd.PackageID)], i)
		}
	}
	out := map[int][]int{}
	for i, nd := range nodes {
		f := t.Of(nd.Instance)
		if !f.IsPack() {
			continue
		}
		for _, p := range slices.Concat(f.Targets, f.Also) {
			out[i] = append(out[i], byPkg[p]...)
		}
	}
	return out, nil
}

// Finding codes of translation packs (05 §4.3, §5.8): information, never counted.
const (
	// CodeTranslationOrphan: an enabled pack translates Mods none of which is enabled.
	CodeTranslationOrphan = "translation.orphan"
	// CodeTranslationAvailable: an enabled Mod lacks the language, and a sure pack for it is
	// installed but not enabled.
	CodeTranslationAvailable = "translation.available"
	// CodeTranslationWorkshop: an enabled Mod lacks the language, no pack for it is
	// installed, and the translation map knows one on the Workshop.
	CodeTranslationWorkshop = "translation.workshop"
)

// translationFindings reports enabled packs whose Mods are all off, and installed packs that
// are off while the Mod they translate is on. Nothing is enabled or disabled here: each
// suggests the edit, which the player makes.
func (d *declRun) translationFindings() error {
	t, err := d.a.Translations(d.st.Ix)
	if err != nil {
		return err
	}
	for _, m := range d.active {
		if f := t.Of(m.ID); f.IsPack() && len(f.Targets) > 0 {
			d.orphanPack(m, f)
		}
	}
	for _, m := range d.active {
		if f := t.Of(m.ID); f != nil && !f.Own && !f.IsPack() && f.Text {
			d.packAvailable(t, m)
		}
	}
	d.packsOnWorkshop(t)
	return nil
}

// packsOnWorkshop reports each enabled Mod the translation map knows a Workshop pack for
// that is not installed (offerTarget's Mods: no language of its own, no pack installed).
// Read from the map only, never the network; Can it run folds them into one hint whose
// action subscribes to each Mod's best pack (05 §5.8).
func (d *declRun) packsOnWorkshop(t *Translations) {
	pm := d.a.TranslationMap()
	if pm == nil {
		return
	}
	installed := installedWorkshop(d.st.Ix)
	inst := finding.Inst
	for _, m := range d.active {
		packs := d.a.MapPacks(d.st.Ix, t, m, installed, pm)
		if len(packs) == 0 {
			continue
		}
		subj := []string{inst(m.ID)}
		for _, id := range packs {
			subj = append(subj, "ws:"+id)
		}
		d.add(&finding.Finding{Code: CodeTranslationWorkshop, Severity: finding.Info, Key: dependencyPackage(m.PackageID), Subjects: subj,
			Claim:       fmt.Sprintf("%s has no %s of its own; the Workshop has %d translation pack(s) for it", inst(m.ID), t.Lang.Folder, len(packs)),
			Evidence:    []finding.Evidence{{Source: finding.Community, Ref: PackMapFile, Text: "translation map: Workshop items whose title names the language and that require this Mod (05 §5.8)"}},
			Suggestions: []string{"archo translations subscribe " + inst(m.ID)}})
	}
}

func (d *declRun) orphanPack(m *store.Mod, f *LangFacts) {
	inst := finding.Inst
	var names, sug []string
	subj := []string{inst(m.ID)}
	for _, p := range f.Targets {
		if len(d.activeByPkg[p]) > 0 {
			return
		}
		if cs := d.installed[p]; len(cs) > 0 {
			subj, names = append(subj, inst(cs[0].ID)), append(names, inst(cs[0].ID))
			sug = append(sug, "archo enable "+inst(cs[0].ID))
		} else {
			subj, names = append(subj, "pkg:"+p), append(names, "pkg:"+p)
		}
	}
	d.add(&finding.Finding{Code: CodeTranslationOrphan, Severity: finding.Info, Key: dependencyPackage(m.PackageID), Subjects: subj,
		Claim:       fmt.Sprintf("%s translates %s, which is not enabled", inst(m.ID), strings.Join(names, ", ")),
		Evidence:    []finding.Evidence{{Source: finding.Inferred, Ref: inst(m.ID), Text: "a translation pack (05 §5.8); the game loads it but it has nothing to translate"}},
		Suggestions: sug})
}

func (d *declRun) packAvailable(t *Translations, m *store.Mod) {
	inst := finding.Inst
	var off []*store.Mod
	seen := map[string]bool{}
	for _, id := range t.PacksFor(m.PackageID) {
		pm := d.st.Ix.ByID[id]
		if pm == nil || !t.Of(id).IsPack() || pm.Status != identity.Live || pm.Residue {
			continue
		}
		if len(d.activeByPkg[dependencyPackage(pm.PackageID)]) > 0 {
			return // one is on
		}
		if !seen[pm.LineageID] {
			seen[pm.LineageID] = true
			off = append(off, pm)
		}
	}
	if len(off) == 0 {
		return
	}
	subj := []string{inst(m.ID)}
	var sug, names []string
	for _, pm := range off {
		subj, names = append(subj, inst(pm.ID)), append(names, inst(pm.ID))
		sug = append(sug, "archo enable "+inst(pm.ID))
	}
	d.add(&finding.Finding{Code: CodeTranslationAvailable, Severity: finding.Info, Key: dependencyPackage(m.PackageID), Subjects: subj,
		Claim:       fmt.Sprintf("%s has no %s of its own; installed translation packs for it are off: %s", inst(m.ID), t.Lang.Folder, strings.Join(names, ", ")),
		Evidence:    []finding.Evidence{{Source: finding.Inferred, Ref: inst(m.ID), Text: "translation packs (05 §5.8)"}},
		Suggestions: sug})
}

// PackageKey is a packageId as translation facts name it: lower case, without _steam.
func PackageKey(pkg string) string { return dependencyPackage(pkg) }

// OwnOrAny is the live, loadable copy of a package: this game's own Mods/ copy, else the first.
func (ix *Index) OwnOrAny(pkg string) *store.Mod {
	if m := ix.OwnCopy(pkg); m != nil {
		return m
	}
	for _, m := range ix.Mods {
		if m.Status == identity.Live && !m.Residue && dependencyPackage(m.PackageID) == pkg {
			return m
		}
	}
	return nil
}

// markPacks gives the library's lineages their pack marks and copies their lang: values.
// lang:pack in the library is an installed sure pack, enabled or not (16 §2.9).
func (b *libBuild) markPacks() {
	t, err := b.a.Translations(b.ix)
	if err != nil {
		return
	}
	installed, pm := installedWorkshop(b.ix), b.a.TranslationMap()
	offer := func(i *LibInstance) {
		if len(b.a.MapPacks(b.ix, t, i.Mod, installed, pm)) > 0 {
			i.PackOffer = true
			if i.Lang == "own" { // English: a pack on the Workshop says it is not in English
				i.Lang = "none"
			}
		}
	}
	defer func() {
		for _, l := range b.lib.Lineages {
			for _, i := range l.Instances {
				if i.Mod != nil && (i.Lang == "none" || i.Lang == "own" && t.Lang.Key == langpack.English) {
					offer(i)
				}
			}
		}
	}()
	for _, l := range b.lib.Lineages {
		for _, i := range l.Instances {
			if i.Mod == nil {
				continue
			}
			f := t.Of(i.Mod.ID)
			switch {
			case f == nil:
			case !f.Ordinary():
				if l.PackOf == "" {
					for _, p := range f.Targets {
						if o := b.ix.OwnOrAny(p); o != nil && o.LineageID != l.ID {
							l.PackOf, l.PackMaybe = o.LineageID, !f.IsPack()
							break
						}
					}
				}
			case !f.Text:
			case f.Own:
				i.Lang = "own"
			case slices.ContainsFunc(t.PacksFor(i.Mod.PackageID), func(id string) bool { return t.Of(id).IsPack() }):
				i.Lang = "pack"
			default:
				i.Lang = "none"
			}
		}
	}
}

// packsUnder moves each pack's match right after its original's (and the original's other
// packs), when both are shown; the rest keep their order (16 §2.9).
func packsUnder(ms []*LibMatch) []*LibMatch {
	shown := map[string]bool{}
	for _, m := range ms {
		shown[m.ID] = true
	}
	under := map[string][]*LibMatch{}
	var out []*LibMatch
	for _, m := range ms {
		if m.PackOf != "" && shown[m.PackOf] && m.PackOf != m.ID {
			under[m.PackOf] = append(under[m.PackOf], m)
			continue
		}
		out = append(out, m)
	}
	if len(under) == 0 {
		return ms
	}
	res := make([]*LibMatch, 0, len(ms))
	done := map[string]bool{}
	var emit func(m *LibMatch)
	emit = func(m *LibMatch) {
		if done[m.ID] {
			return
		}
		done[m.ID] = true
		res = append(res, m)
		for _, p := range under[m.ID] {
			emit(p)
		}
	}
	for _, m := range out {
		emit(m)
	}
	for _, m := range ms { // a pack whose original hangs in a loop of packs: still shown
		emit(m)
	}
	return res
}
