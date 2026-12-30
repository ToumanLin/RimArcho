package app

import (
	"cmp"
	"encoding/json"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"sync"

	"github.com/ToumanLin/RimArcho/internal/autotag"
	"github.com/ToumanLin/RimArcho/internal/env"
	"github.com/ToumanLin/RimArcho/internal/source"
	"github.com/ToumanLin/RimArcho/internal/store"
)

// Suggested tags (07 §6.1, 16 §2.5): topic tags from Ember's table for a Mod of the Workshop
// it knows (autotag.Table), else worked out from the Mod's content facts (autotag), apart from
// the player's tags. A suggestion is shown until the player adds it as
// a tag (then the player's tag is what shows), hides it for that Mod, or switches it off
// everywhere; the player may also have it shown under a tag of theirs with the same meaning.

// AutoTag is one suggestion shown for a Mod.
type AutoTag struct {
	ID string `json:"id"`
	// Name is the vocabulary's English name (the translation key), or the player's tag the
	// suggestion is shown under (Mapped).
	Name   string      `json:"name"`
	Mapped bool        `json:"mapped,omitempty"`
	Why    autotag.Why `json:"why"`
}

// indexAutoTags are an index's suggestions by instance ID, shared by its copies. An analysis
// stores new facts without changing the index key: it resets them (resetAutoTags), and the
// next read works them out again.
type indexAutoTags struct {
	mu  sync.Mutex
	cur *autoTagState
}

// autoTagState is one working-out, never changed after it is made.
type autoTagState struct {
	m   map[string][]AutoTag
	all map[string][]autotag.Suggestion // before the player's answers
	ch  store.AutoTagChoices
}

func (ix *Index) autoTags() *autoTagState {
	a := ix.autos
	if a == nil {
		return &autoTagState{}
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.cur == nil {
		a.cur = ix.loadAutoTags()
	}
	return a.cur
}

// resetAutoTags drops the worked-out suggestions (new facts were stored).
func (ix *Index) resetAutoTags() {
	if a := ix.autos; a != nil {
		a.mu.Lock()
		a.cur = nil
		a.mu.Unlock()
	}
}

// AutoTagsAll are the suggestions shown for every Mod of the index, by instance ID.
func (ix *Index) AutoTagsAll() map[string][]AutoTag { return ix.autoTags().m }

// AutoTagsFor is one Mod's suggestions as shown.
func (ix *Index) AutoTagsFor(id string) []AutoTag { return ix.autoTags().m[id] }

// AutoTagChoices are the player's answers the index was built with.
func (ix *Index) AutoTagChoices() store.AutoTagChoices { return ix.autoTags().ch }

// AutoTagsRaw are one Mod's suggestions before the player's answers (CLI: hidden ones).
func (ix *Index) AutoTagsRaw(id string) []autotag.Suggestion { return ix.autoTags().all[id] }

// autoTagCache is what a set pair's rules gave, kept in auto_tag_cache.
type autoTagCache struct {
	S    []autotag.Suggestion `json:"s,omitempty"`
	Defs int                  `json:"d,omitempty"`
}

func (ix *Index) loadAutoTags() *autoTagState {
	a := &autoTagState{m: map[string][]AutoTag{}, all: map[string][]autotag.Suggestion{}}
	if ix.store == nil {
		return a
	}
	ch, err := ix.store.AutoTagChoices()
	if err != nil {
		return a
	}
	a.ch = ch
	var insts []string
	for _, m := range ix.Mods {
		if m.Kind != source.Official && m.SnapID != 0 {
			insts = append(insts, m.ID)
		}
	}
	// the game version the list reads (Store.MM), else the environment's: a command that
	// never loads the list (archo list, tag suggested) has not set it
	mm := ix.store.MM
	if mm == "" && ix.Env != nil {
		mm = env.MajorMinor(ix.Env.GameVersion)
	}
	sets, err := ix.store.AutoTagSets(mm, insts)
	if err != nil {
		return a
	}
	pairs := make([][2]int64, 0, len(sets))
	for _, p := range sets {
		pairs = append(pairs, p)
	}
	cached, err := ix.store.CachedAutoTags(pairs)
	if err != nil {
		return a
	}
	ember := autotag.EmberTable(ix.emberFile)
	cats := ix.Categories()
	var ids []int64
	for _, m := range ix.Mods {
		ids = append(ids, m.SnapID)
	}
	content := snapContent(ix.store, ids)
	fresh := map[[2]int64]string{}
	for _, m := range ix.Mods {
		if m.Kind != source.Official {
			if s := ember.Suggest(m.WorkshopID()); s != nil {
				a.all[m.ID] = s
				a.m[m.ID] = shownAutoTags(s, m, ch)
				continue
			}
		}
		p, ok := sets[m.ID]
		if !ok {
			continue
		}
		c := content[m.SnapID]
		if c == nil {
			continue
		}
		data, ok := cached[p]
		if !ok {
			data, ok = fresh[p]
		}
		if !ok {
			f, err := ix.store.AutoTagFacts(p[0], p[1])
			if err != nil {
				continue
			}
			f.DLL, f.DefsPatch = c.Kinds&store.HasDLL != 0, c.Kinds&store.HasDefsPatch != 0
			f.Languages, f.Textures = c.Kinds&store.HasLanguages != 0, c.Kinds&store.HasPNG != 0
			ndefs := 0
			for _, n := range f.DefTypes {
				ndefs += n
			}
			b, _ := json.Marshal(autoTagCache{S: autotag.Suggest(f), Defs: ndefs})
			data = string(b)
			fresh[p] = data
		}
		var got autoTagCache
		if json.Unmarshal([]byte(data), &got) != nil {
			continue
		}
		s := got.S
		dll := c.Kinds&store.HasDLL != 0
		if fw, ok := autotag.Framework(m.Name, m.PackageID, dll, cats[m.ID].Why.Dependents, got.Defs); ok {
			s = append([]autotag.Suggestion{fw}, s...)
			if len(s) > autotag.MaxTags {
				s = s[:autotag.MaxTags]
			}
		}
		a.all[m.ID] = s
		a.m[m.ID] = shownAutoTags(s, m, ch)
	}
	ix.store.SaveAutoTags(fresh) // a cache: a failed write only means working them out again
	return a
}

// shownAutoTags are the suggestions the player has not answered: not switched off, not hidden
// for this Mod, and not already the Mod's tag (adopted, or the tag it is shown under). Off or
// hidden on a top-level id covers its sub-tags.
func shownAutoTags(s []autotag.Suggestion, m *store.Mod, ch store.AutoTagChoices) []AutoTag {
	var out []AutoTag
	for _, x := range s {
		top := autotag.Top(x.ID)
		if ch.Off[x.ID] || ch.Off[top] || ch.Hidden[m.LineageID][x.ID] || ch.Hidden[m.LineageID][top] {
			continue
		}
		t := AutoTag{ID: x.ID, Name: autotag.Names[x.ID], Why: x.Why}
		if mt := ch.Mapped[x.ID]; mt != "" {
			t.Name, t.Mapped = mt, true
		}
		if slices.ContainsFunc(m.InTags(), func(tg string) bool { return AutoTagMatches(x.ID, tg, ch) }) {
			continue
		}
		out = append(out, t)
	}
	return out
}

// AutoTagMatches: the player's tag tg means suggestion id: the tag it is shown under, its
// English name or its name in any interface language.
func AutoTagMatches(id, tg string, ch store.AutoTagChoices) bool {
	tg = strings.TrimSpace(tg)
	if mt := ch.Mapped[id]; mt != "" && strings.EqualFold(mt, tg) {
		return true
	}
	if strings.EqualFold(autotag.Names[id], tg) || strings.EqualFold(id, tg) {
		return true
	}
	if AutoTagLocalName != nil {
		for _, n := range AutoTagLocalName(autotag.Names[id]) {
			if strings.EqualFold(n, tg) {
				return true
			}
		}
	}
	return false
}

// AutoTagLocalName gives an English vocabulary name in every interface language (set by the
// interface layer, which holds the translations).
var AutoTagLocalName func(en string) []string

// AutoTagWhy words a suggestion's reason with f (fmt.Sprintf, or the interface's Tf), so
// every surface says the same.
func AutoTagWhy(w autotag.Why, f func(string, ...any) string) string {
	kinds := strings.Join(w.Kinds, ", ")
	switch w.From {
	case "defs":
		return f("%d Defs: %s", w.N, kinds)
	case "code":
		return f("patches the game's code: %s", kinds)
	case "patches":
		return f("changes %d Defs of the game or other Mods: %s", w.N, kinds)
	case "files":
		if kinds == "Languages" {
			return f("Only translations: Languages, no Defs, patches or DLL")
		}
		return f("Only textures: no Defs, patches, DLL or Languages")
	case "ember":
		return f("A topic of its Workshop page")
	case "requires":
		return f("%d installed mods require it · ships a DLL", w.N)
	}
	return ""
}

// autoTagID resolves a vocabulary id from an id, English name or the player's mapped tag.
func (a *App) autoTagID(s string) (string, error) {
	s = strings.TrimSpace(s)
	if autotag.Valid(strings.ToLower(s)) {
		return strings.ToLower(s), nil
	}
	ch, _ := a.Store.AutoTagChoices()
	for _, id := range autotag.IDs {
		if AutoTagMatches(id, s, ch) {
			return id, nil
		}
	}
	return "", fmt.Errorf("unknown suggested tag %q: use one of %s", s, strings.Join(autotag.IDs, ", "))
}

// AdoptName is the tag adopting suggestion id gives a Mod: the tag it is shown under, else
// name (the interface passes it in the player's language), else its English name.
func (ix *Index) AdoptName(id, name string) string {
	return cmp.Or(ix.AutoTagChoices().Mapped[id], strings.TrimSpace(name), autotag.Names[id])
}

// AdoptUnder gives the tag that adopting suggestion id as tag would put it under, so that a
// suggested sub-tag keeps its place (07 §6.1): the player's tag that means its top-level tag,
// else a new one named top. "" when it is a top-level suggestion, or a tag the player has
// already: that one stays where they put it. The function reads the player's tags once.
func (ix *Index) AdoptUnder() func(id, tag, top string) string {
	ch, have := ix.AutoTagChoices(), map[string]string{}
	for _, m := range ix.Mods {
		for _, t := range m.InTags() {
			have[strings.ToLower(t)] = t
		}
	}
	return func(id, tag, top string) string {
		up := autotag.Parent(id)
		if up == "" || top == "" || have[strings.ToLower(tag)] != "" {
			return ""
		}
		under := ""
		for _, t := range have {
			if AutoTagMatches(up, t, ch) && (under == "" || t < under) {
				under = t
			}
		}
		under = cmp.Or(under, ch.Mapped[up], top)
		if strings.EqualFold(under, tag) || ix.TagParents[strings.ToLower(under)] != "" {
			return "" // it is a sub-tag itself: two levels only
		}
		return under
	}
}

// AdoptAutoTag adds a suggestion to a Mod as the player's tag (AdoptName), a sub-tag under
// its top-level one (AdoptUnder; top "": on its own). From then on it is the player's tag and
// never changes.
func (a *App) AdoptAutoTag(ref, id, name, top string) (*store.Mod, string, error) {
	id, err := a.autoTagID(id)
	if err != nil {
		return nil, "", err
	}
	ix, err := a.Index()
	if err != nil {
		return nil, "", err
	}
	m, err := ix.ResolveOne(ref)
	if err != nil {
		return nil, "", err
	}
	tag := ix.AdoptName(id, name)
	under := ix.AdoptUnder()(id, tag, top)
	if _, err = a.Store.AddTag(ix.Env.ID, m.LineageID, tag); err != nil {
		return m, tag, err
	}
	// the first adoption names the suggestion in the player's words: other Mods' suggestion
	// shows as that tag from then on, and the tag counts as the suggestion in any language
	if ix.AutoTagChoices().Mapped[id] == "" {
		err = a.Store.SetAutoTagMap(id, tag)
	}
	if err == nil && under != "" {
		err = a.Store.SetTagParents(map[string]string{tag: under})
	}
	return m, tag, err
}

// AdoptAutoTagMany adds suggestion id as the player's tag to every Mod of refs it is shown
// for (id or, for a top-level id, one of its sub-tags), as AdoptAutoTag does for one; other
// Mods are left as they are. nil refs: every Mod (the Tag manager's "Add this tag to these
// mods"). It returns the tag and how many Mods (lineages) got it.
func (a *App) AdoptAutoTagMany(refs []string, id, name, top string) (string, int, error) {
	id, err := a.autoTagID(id)
	if err != nil {
		return "", 0, err
	}
	ix, err := a.Index()
	if err != nil {
		return "", 0, err
	}
	if refs == nil {
		for _, m := range ix.Mods {
			refs = append(refs, m.ID)
		}
	}
	var keep []string
	seen := map[string]bool{}
	for _, r := range refs {
		m, err := ix.ResolveOne(r)
		if err != nil {
			return "", 0, err
		}
		if seen[m.LineageID] || !slices.ContainsFunc(ix.AutoTagsFor(m.ID), func(t AutoTag) bool { return autotag.Under(t.ID, id) }) {
			continue
		}
		seen[m.LineageID] = true
		keep = append(keep, r)
	}
	tag := ix.AdoptName(id, name)
	under := ix.AdoptUnder()(id, tag, top)
	if len(keep) == 0 {
		return tag, 0, nil
	}
	n, err := a.SetTags(keep, []string{tag}, false)
	if err == nil && ix.AutoTagChoices().Mapped[id] == "" {
		err = a.Store.SetAutoTagMap(id, tag)
	}
	if err == nil && under != "" {
		err = a.Store.SetTagParents(map[string]string{tag: under})
	}
	return tag, n, err
}

// HideAutoTag hides (or shows again) a suggestion for one Mod.
func (a *App) HideAutoTag(ref, id string, hide bool) (*store.Mod, error) {
	id, err := a.autoTagID(id)
	if err != nil {
		return nil, err
	}
	ix, err := a.Index()
	if err != nil {
		return nil, err
	}
	m, err := ix.ResolveOne(ref)
	if err != nil {
		return nil, err
	}
	return m, a.Store.HideAutoTag(m.LineageID, id, hide)
}

// SetAutoTagOff switches a suggestion off everywhere (or on again); it returns the id.
func (a *App) SetAutoTagOff(id string, off bool) (string, error) {
	id, err := a.autoTagID(id)
	if err != nil {
		return "", err
	}
	return id, a.Store.SetAutoTagOff(id, off)
}

// MapAutoTag shows a suggestion under the player's tag ("": under its own name again).
func (a *App) MapAutoTag(id, tag string) (string, error) {
	id, err := a.autoTagID(id)
	if err != nil {
		return "", err
	}
	return id, a.Store.SetAutoTagMap(id, tag)
}

// AutoTagCount is how many Mods of the index each suggestion is shown for; a top-level id
// counts the Mods shown it or one of its sub-tags.
func (ix *Index) AutoTagCount() map[string]int {
	out := map[string]int{}
	seen := map[string]bool{}
	for _, m := range ix.Mods {
		for _, t := range ix.AutoTagsFor(m.ID) {
			for _, id := range []string{t.ID, autotag.Parent(t.ID)} {
				if k := m.LineageID + "\x00" + id; id != "" && !seen[k] {
					seen[k] = true
					out[id]++
				}
			}
		}
	}
	return out
}

// emberFile is the path of a newer Ember table in the home's cache ("" without a home).
func (a *App) emberFile() string {
	if a.Home == "" {
		return ""
	}
	return filepath.Join(a.Home, "cache", autotag.EmberFile)
}
