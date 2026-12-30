package view

import (
	"os"
	"sort"
	"strings"
	"time"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/identity"
	"github.com/ToumanLin/RimArcho/internal/order"
	"github.com/ToumanLin/RimArcho/internal/perftrace"
	"github.com/ToumanLin/RimArcho/internal/source"
	"github.com/ToumanLin/RimArcho/internal/store"
)

// The three list columns (16 §2.5, 16 §1): not enabled | enabled | staging.

// Column is a list column.
type Column int

const (
	Inactive Column = iota
	Active
	Staging
)

// Row status, worst first wins (16 §7: one status icon at most).
const (
	StatusNone = iota
	StatusUnloadable
	StatusWarn
	StatusLog
	StatusErr
)

// StatusHint is informational and sorts below warnings without changing existing wire values.
const StatusHint = -1

// StatusVersion marks a row whose only reminder is that it does not declare the game's
// version (version.unsupported, 16 §5): a quieter icon than a warning, below hints.
const StatusVersion = -2

// Item is one row of a column.
type Item struct {
	Lists     []string `json:"-"`
	Lineage   string   `json:"lineage,omitempty"`
	CopyLabel string   `json:"copyLabel,omitempty"`
	CopyCount int      `json:"copyCount,omitempty"`
	// CopyNo: with CopyCount > 1, the copy's place among its Mod's live copies (1, 2 …) in
	// the order ] / [ step through them (GitHub #71): the window's copy strip.
	CopyNo      int               `json:"copyNo,omitempty"`
	Sources     []string          `json:"-"`
	SourceNames map[string]string `json:"-"`
	ID          string            `json:"id"`
	Ref         string            `json:"ref"`
	Name        string            `json:"name"` // the alias when there is one
	Kind        string            `json:"kind"` // official, workshop, local, copy, git (16 §3.7 type:)
	SteamCMD    bool              `json:"steamcmd,omitempty"`
	Pos         int               `json:"pos,omitempty"`     // 1-based load position (enabled column)
	Unsaved     bool              `json:"unsaved,omitempty"` // changed since the last save
	Dim         bool              `json:"dim,omitempty"`     // cannot be loaded
	Cause       string            `json:"cause,omitempty"`   // when Dim: why not (app.Cause*); the badge popover and a refused enable use it
	Why         string            `json:"why,omitempty"`     // when Dim: the cause in words (UnloadableWhy)
	Next        string            `json:"next,omitempty"`    // when Dim: what to do (UnloadableNext)
	Missing     bool              `json:"missing,omitempty"` // a ModsConfig entry with no installed mod
	Gone        bool              `json:"gone,omitempty"`    // its folder is no longer on disk (a tombstone)
	CanUse      bool              `json:"canUse,omitempty"`  // missing, but an installed copy can take its place
	Tags        []string          `json:"tags,omitempty"`
	Alias       bool              `json:"alias,omitempty"`
	HasNote     bool              `json:"hasNote,omitempty"`
	Note        string            `json:"-"`
	Package     string            `json:"-"`
	Workshop    string            `json:"-"`
	Author      string            `json:"-"`
	Versions    []string          `json:"-"` // the game versions it supports ("1.6")
	Location    string            `json:"-"` // the registered source root, including for linked mods

	OriginalName string `json:"originalName,omitempty"` // About.xml name when an alias is set
	LocalUpdated int64  `json:"localUpdated"`           // last observed content update, Unix seconds; 0 unknown

	// Cat is the Mod's category (app.CategoryKeys, 16 §2.5): the row's marker and the
	// category: filter; CatSet when the player chose it.
	Cat    string `json:"cat,omitempty"`
	CatSet bool   `json:"catSet,omitempty"`
	// Auto are the suggested tags shown for the Mod (app.AutoTag ids, 07 §6.1): the auto:
	// filter and has:auto.
	Auto []string `json:"auto,omitempty"`

	// Pack marks a translation pack's row (05 §5.8, 16 §2.5); Lang is its lang: value (own,
	// pack, none; "" for a pack itself or a Mod with nothing to translate); PackOffer: none,
	// and the translation map knows a pack on the Workshop (lang:workshop matches it too).
	Pack      *PackMark `json:"pack,omitempty"`
	Lang      string    `json:"-"`
	PackOffer bool      `json:"-"`

	Lower string `json:"-"` // sort key
	// New: a scan first found the Mod within app.NewFor, after the game's first scan
	// (16 §2.5); added are its added: values.
	New   bool  `json:"new,omitempty"`
	NewAt int64 `json:"newAt,omitempty"` // lineage arrival; an ignored badge must not hide a later arrival
	added []string
	// notUpdated are its notupdated: values, counted from the author's last update.
	notUpdated []string
	sortAt     int64 // the Disabled sort's time for its Mod's lineage (sortDisabled)
	// SortTime is the Mod's own time in the Disabled column's order (disabledTime).
	SortTime int64 `json:"-"`
	// subscribed is the kind of its subscription (git, page, steamcmd): source:git and
	// source:page find it, as in the Mod library.
	subscribed string
	// search fields (16 §3.7), lower case
	names, author, text string
	tagsUp              []string // the parents of its sub-tags it does not carry (InTags)
}

// Board is the three columns and the counts around them.
type Board struct {
	Lists       *app.ListMembership `json:"-"`
	St          *app.LoadoutState   `json:"-"`
	Cols        [3][]Item           `json:"-"` // the window sends them as places in its Mod table (gui boardwire.go)
	EnvName     string              `json:"env"`
	GameVersion string              `json:"gameVersion"`
	Unsaved     int                 `json:"unsaved"`   // workspace changes since the last save
	Missing     int                 `json:"missing"`   // entries with no installed mod
	Questions   int                 `json:"questions"` // open identity questions
	Changes     int                 `json:"changes"`   // events of the last scan
	LastEvents  map[string]int      `json:"lastEvents,omitempty"`
	Reset       *ResetAsk           `json:"reset,omitempty"` // keep this list or use the game's
	// TagColors is every coloured tag's colour, by lower-cased tag: a row is marked with
	// its first tag's (16 §2.9 Tag manager)
	TagColors map[string]string `json:"tagColors,omitempty"`
	// TagParents is the parent of every sub-tag, by lower-cased tag (07 §6.1).
	TagParents map[string]string `json:"tagParents,omitempty"`
	// Lib is every live Mod's row in the index's order, without what depends on the list
	// (a Disabled row's lineage heading, positions, unsaved marks, a pack's Under): the
	// window's Mod table (16 §2.5). LibAt is a Mod's place in it.
	Lib   []Item         `json:"-"`
	LibAt map[string]int `json:"-"`
	// Groups are the list's groups (07 §2.6).
	Groups *BoardGroups `json:"groups,omitempty"`
}

// BuildBoard builds the columns from the workspace (synced with ModsConfig.xml) and
// staging. On error the board still carries the state when there is one.
func BuildBoard(a *app.App) (*Board, error) {
	staged, st, err := a.Staged()
	b := &Board{St: st}
	if err != nil {
		return b, err
	}
	b.Lists, err = a.ListsFor(st)
	if err != nil {
		return b, err
	}
	b.EnvName, b.GameVersion = st.Ix.Env.Name, st.Ix.Env.GameVersion
	b.Reset = ResetOf(a, st)
	b.Groups = boardGroups(st)
	rowsDone := perftrace.Span("board-rows")
	b.libRows(st)
	inList := b.listRows(a, st)
	isStaged := map[string]bool{}
	for _, s := range staged {
		isStaged[s.Instance] = true
		b.Cols[Staging] = append(b.Cols[Staging], Item{ID: s.Instance})
	}
	rowsDone()
	marksDone := perftrace.Span("board-marks")
	mark := rowMarker(a, st)
	for i := range b.Lib {
		mark(&b.Lib[i])
	}
	b.fillColumns(st, mark, inList, isStaged)
	b.headDisabled()
	marksDone()
	packsDone := perftrace.Span("board-packs")
	markPacks(a, b)
	b.libPacks()
	packsDone()
	sortDone := perftrace.Span("board-sort")
	sortDisabled(b.Cols[Inactive])
	sortDone()
	b.counts(a, st)
	return b, nil
}

// libRows is every live Mod's row once (Lib, the window's Mod table, 16 §2.5): the
// columns copy theirs from it; a row of a Mod that is no longer live is made for its
// column alone.
func (b *Board) libRows(st *app.LoadoutState) {
	b.LibAt = make(map[string]int, len(st.Ix.Mods))
	for _, mod := range st.Ix.Mods {
		if mod.Status != identity.Live {
			continue
		}
		b.LibAt[mod.ID] = len(b.Lib)
		b.Lib = append(b.Lib, ModItem(st, mod))
	}
}

// listRows starts Enabled: an entry with no installed Mod gets its row here, the others
// their position and unsaved mark (fillColumns gives them their row). It returns the
// list's instances.
func (b *Board) listRows(a *app.App, st *app.LoadoutState) map[string]bool {
	chs := a.Unwritten(st)
	b.Unsaved = len(chs)
	unsaved := map[string]bool{}
	for _, c := range chs {
		unsaved[c.Entry.Key()] = true
	}
	inList := map[string]bool{}
	var missingRows map[string]app.MissingMod
	for i, e := range st.List {
		if e.Instance == "" {
			b.Missing++
			// Show the mod's name (import, earlier copy, steamDB), not only its packageId.
			if missingRows == nil {
				missingRows = a.MissingByToken(st)
			}
			m := missingRows[e.Missing]
			name := m.Name
			if name == "" {
				name = e.Missing
			}
			b.Cols[Active] = append(b.Cols[Active], Item{Pos: i + 1, Ref: "pkg:" + e.Missing, Name: name, Lower: strings.ToLower(name + " " + e.Missing), Missing: true, CanUse: m.CanEnable, Unsaved: unsaved[e.Key()]})
			continue
		}
		inList[e.Instance] = true
		if mod := st.Ix.ByID[e.Instance]; mod != nil {
			b.Cols[Active] = append(b.Cols[Active], Item{ID: mod.ID, Pos: i + 1, Unsaved: unsaved[e.Key()]})
		}
	}
	return inList
}

// rowMarker fills a row's library facts: new, category, copies, copy label, directory
// values and its Disabled order time.
func rowMarker(a *app.App, st *app.LoadoutState) func(*Item) {
	counts := map[string]int{}
	for _, m := range st.Ix.Mods {
		if m.Status == identity.Live {
			counts[m.LineageID]++
		}
	}
	// a copy's place among its Mod's live copies, in the order ] steps through them and the
	// Mod library lists them (app.CopyOrder): the window's copy switch (GitHub #71)
	copyNo, order := map[string]int{}, a.CopyOrder(st.Ix)
	for _, ms := range st.Ix.ByLineage {
		if len(ms) < 2 {
			continue
		}
		n := 0
		for _, m := range order(ms) {
			if m.Status == identity.Live && counts[m.LineageID] > 1 {
				n++
				copyNo[m.ID] = n
			}
		}
	}
	added, newSince, now := app.Added(st), a.NewSince(st.Ix.Env.GameID), a.Now()
	cats := st.Ix.Categories()
	autos := st.Ix.AutoTagsAll()
	// a directory's role and filter values are the same for each of its Mods, and the local
	// value reads its Game Config: once per directory, not twice per row (18 §2 "Common
	// operations": 1,354 queries a redraw)
	type dirFacts struct {
		role   string
		values []string
	}
	dirs := map[string]dirFacts{}
	dirOf := func(s *source.Source) dirFacts {
		if s == nil {
			return dirFacts{}
		}
		d, ok := dirs[s.ID]
		if !ok {
			d = dirFacts{a.DirectoryRole(s), a.DirectoryValues(s)}
			dirs[s.ID] = d
		}
		return d
	}
	by := a.Store.Meta(DisabledSortKey)
	subs := a.SubscriptionsOf(st.Ix.Mods)
	dates := a.AuthorDates(st.Ix)
	updates, _ := a.Store.LocalUpdateTimes(st.Ix.Env.GameID)
	return func(it *Item) {
		m := st.Ix.ByID[it.ID]
		if m == nil {
			return
		}
		it.New = app.IsNew(added[m.LineageID], newSince)
		if it.New {
			it.NewAt = added[m.LineageID].UnixMilli()
		}
		it.LocalUpdated = updates[m.ID]
		c := cats[m.ID]
		it.Cat, it.CatSet = c.Key, c.Player
		it.Auto = autoIDs(autos[m.ID])
		it.added = app.AddedValues(added[m.LineageID], it.New, now)
		it.notUpdated = app.NotUpdatedValues(dates.Of(m, subs[m.ID]), now)
		it.CopyCount, it.CopyNo = counts[m.LineageID], copyNo[m.ID]
		s := st.Ix.Source(m.SourceID)
		d := dirOf(s)
		it.CopyLabel = copyCaption(a, m, s, d.role, d.values, subs[m.ID]) // only live Mods have one
		it.Sources = app.SourceValues(d.values, subs[m.ID])
		if r := subs[m.ID]; r != nil {
			it.subscribed = r.Kind
		}
		it.SourceNames = map[string]string{}
		if s != nil && d.role == "other" {
			it.SourceNames[app.DirectoryAlias(s)] = app.DirectoryName(s)
		}
		it.SortTime = disabledTime(st, m, added, by)
	}
}

// fillColumns gives Enabled's and Staging's Mods their rows (the library's, or one of
// their own for a Mod no longer live) and makes Not enabled: the live Mods in neither.
func (b *Board) fillColumns(st *app.LoadoutState, mark func(*Item), inList, isStaged map[string]bool) {
	for _, k := range []Column{Active, Staging} {
		for i := range b.Cols[k] {
			it := &b.Cols[k][i]
			if it.Missing {
				continue
			}
			pos, unsaved := it.Pos, it.Unsaved
			if at, ok := b.LibAt[it.ID]; ok {
				*it = b.Lib[at]
			} else {
				*it = ModItem(st, st.Ix.ByID[it.ID])
				mark(it)
			}
			it.Pos, it.Unsaved = pos, unsaved
		}
	}
	for _, mod := range st.Ix.Mods {
		if inList[mod.ID] || isStaged[mod.ID] || mod.Status != identity.Live {
			continue
		}
		b.Cols[Inactive] = append(b.Cols[Inactive], b.Lib[b.LibAt[mod.ID]])
	}
}

// headDisabled names Not enabled's rows: different releases can have different About.xml
// names, so one heading per lineage, preferring the name already used in the enabled
// list. It also gives every row its lists.
func (b *Board) headDisabled() {
	names := map[string]string{}
	for _, k := range []Column{Active, Staging, Inactive} {
		for _, it := range b.Cols[k] {
			if it.Lineage != "" && names[it.Lineage] == "" {
				names[it.Lineage] = it.Name
			}
		}
	}
	for k := range b.Cols {
		for i := range b.Cols[k] {
			it := &b.Cols[k][i]
			it.Lists = b.Lists.ByInstance[it.ID]
			if k == int(Inactive) {
				it.Name = names[it.Lineage]
				it.Lower = strings.ToLower(it.Name)
				it.names += " " + it.Lower
				it.text += " " + it.Lower
			}
		}
	}
}

// libPacks gives the table its pack marks: each live Mod's row is in one column; Under is
// the list's.
func (b *Board) libPacks() {
	for k := range b.Cols {
		for _, it := range b.Cols[k] {
			if i, ok := b.LibAt[it.ID]; ok && !it.Missing && it.Pack != nil {
				p := *it.Pack
				p.Under = false
				b.Lib[i].Pack = &p
			}
		}
	}
}

// counts are the board's numbers around the columns: tag colours, open questions and the
// last scan's events.
func (b *Board) counts(a *app.App, st *app.LoadoutState) {
	b.TagParents = st.Ix.TagParents
	if c, err := a.Store.TagColors(); err == nil && len(c) > 0 {
		// a sub-tag without a colour has its parent's (07 §6.1)
		for t, p := range st.Ix.TagParents {
			if c[t] == "" && c[strings.ToLower(p)] != "" {
				c[t] = c[strings.ToLower(p)]
			}
		}
		b.TagColors = c
	}
	if qs, err := a.Store.Questions(st.Ix.Env.GameID, false); err == nil {
		b.Questions = len(qs)
	}
	if sc, ss, _ := a.LastScan(st.Ix.Env.GameID); sc != nil && ss != nil {
		b.LastEvents = ss.Events
		for _, n := range ss.Events {
			b.Changes += n
		}
	}
}

// InTags are the tags the row counts as having, the parents of its sub-tags too (07 §6.1).
func (it *Item) InTags() []string {
	return (&store.Mod{Tags: it.Tags, TagsUp: it.tagsUp}).InTags()
}

// ModItem is the row of one installed mod.
func ModItem(st *app.LoadoutState, mod *store.Mod) Item {
	it := Item{Lineage: mod.LineageID, ID: mod.ID, Ref: st.Ix.Ref(mod.ID), Name: mod.DisplayName()}
	it.Lower = strings.ToLower(it.Name)
	it.names = strings.ToLower(it.Name + " " + mod.Name)
	if t := st.Ix.ModText(mod); t != nil {
		it.names += " " + strings.ToLower(t.Name+" "+t.Literal) // the suggested name finds it too (07 §6.1)
	}
	it.Author, it.author = mod.Authors, strings.ToLower(mod.Authors)
	it.text = it.names + " " + it.author
	it.Package, it.Workshop = mod.PackageID, mod.WorkshopID()
	it.Tags, it.Note, it.Alias = mod.Tags, mod.Note, mod.Alias != ""
	it.tagsUp = mod.TagsUp
	it.HasNote = mod.Note != ""
	if it.Alias {
		it.OriginalName = mod.Name
	}
	it.Versions = strings.Fields(mod.SupportedVersions)
	it.Kind, it.SteamCMD = SourceKind(mod), mod.Kind == source.SteamCMD
	if s := st.Ix.Source(mod.SourceID); s != nil {
		it.Location = s.Root
	}
	it.Gone = mod.Status != identity.Live
	it.Dim = mod.Unloadable != "" || mod.Residue || (!st.Reg.Known(mod.ID) && !st.Deployable(mod)) || (st.Reg.Known(mod.ID) && !st.Reg.Loadable(mod.ID))
	if it.Dim {
		it.Cause, _ = app.UnloadableCause(st, mod)
		it.Why, it.Next = UnloadableWhy(st, mod), UnloadableNext(st, mod)
	}
	return it
}

// RowStatus is the row's status icon: problems from the last analysis (status, by
// instance), missing entries, unloadable mods.
func RowStatus(it *Item, status map[string]int) int {
	s := status[it.ID]
	if it.Missing {
		s = StatusErr
	}
	if s == StatusNone && it.Dim {
		s = StatusUnloadable
	}
	return s
}

// SourceKind is the type: value of a mod's source (16 §3.7).
func SourceKind(m *store.Mod) string {
	switch {
	case m.Kind == source.Official:
		return "official"
	case m.Kind.WorkshopLike():
		return "workshop"
	case m.GitHead != "":
		return "git"
	case m.Origin != "":
		return "copy"
	}
	return "local"
}

// SourceText names the source in the detail.
func SourceText(m *store.Mod) string {
	switch SourceKind(m) {
	case "official":
		return T("Official")
	case "workshop":
		return T("Workshop")
	case "git":
		return "Git"
	case "copy":
		return T("Local copy")
	}
	return T("Local")
}

// DisabledSortKey keeps the Disabled column's order (16 §2.5): "" or "name", "updated"
// (the Workshop's update time), "modified" (the folder's modification time) or "added"
// (when a scan first found the Mod).
const DisabledSortKey = "ui.gui.plan.disabledsort"

// DisabledSorts are the Disabled column's orders, the default first.
var DisabledSorts = []string{"name", "updated", "modified", "added"}

// disabledTime is a Mod's own time in the Disabled column's order by (16 §2.5): the
// Workshop's update time, its folder's modification time (one stat) or when a scan first
// found it; 0 for the name order and when it has none.
func disabledTime(st *app.LoadoutState, m *store.Mod, added map[string]time.Time, by string) int64 {
	switch by {
	case "updated":
		return m.ACFTimeUpdated
	case "modified":
		if fi, err := os.Stat(st.Ix.ModDir(m)); err == nil {
			return fi.ModTime().Unix()
		}
	case "added":
		if f := added[m.LineageID]; !f.IsZero() {
			return f.Unix()
		}
	}
	return 0
}

// sortDisabled orders Not enabled (16 §2.5): new Mods first in every order, then by the
// chosen time, newest first (a Mod's newest disabled copy counts, so its copies stay
// together; Mods without the time follow), then the official ones, by name and by copy.
// The window's page orders the column the same way from its Mod table (lists.js
// disabledOrder): a change here changes it there.
func sortDisabled(ina []Item) {
	at := map[string]int64{}
	for i := range ina {
		if t := ina[i].SortTime; t > at[ina[i].Lineage] {
			at[ina[i].Lineage] = t
		}
	}
	for i := range ina {
		ina[i].sortAt = at[ina[i].Lineage]
	}
	sort.SliceStable(ina, func(i, j int) bool {
		if ina[i].New != ina[j].New {
			return ina[i].New
		}
		if ina[i].sortAt != ina[j].sortAt {
			return ina[i].sortAt > ina[j].sortAt
		}
		if c := order.CompareOfficial(ina[i].Package, ina[j].Package); c != 0 {
			return c < 0
		}
		if ina[i].Lower != ina[j].Lower {
			return ina[i].Lower < ina[j].Lower
		}
		if ina[i].Lineage != ina[j].Lineage {
			return ina[i].Lineage < ina[j].Lineage
		}
		return ina[i].CopyLabel < ina[j].CopyLabel
	})
}
