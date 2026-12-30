package view

import (
	"cmp"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/cmds"
	"github.com/ToumanLin/RimArcho/internal/render"
	"github.com/ToumanLin/RimArcho/internal/source"
	"github.com/ToumanLin/RimArcho/internal/steamworks"
	"github.com/ToumanLin/RimArcho/internal/store"
)

// Mod library > All (16 §2.9) for both interfaces: the filter groups, one row per Lineage with
// its Instances, the right column's size · state · used-in, and each Instance's actions as
// data. The filtering itself is app.Library's, shared with `archo library`.

// LibPage is the page.
type LibPage struct {
	Lead   string      `json:"lead"`
	Total  int         `json:"total"` // lineages in the library
	Shown  int         `json:"shown"` // lineages that match
	Size   string      `json:"size"`  // of the matching copies
	Rows   []LibRow    `json:"rows"`
	Groups []LibGroup  `json:"groups"`
	Conds  []LibCond   `json:"conds"` // what is in force, in the order given
	Sort   string      `json:"sort"`
	Sorts  []LibChoice `json:"sorts"`
	// Columns are the table's columns in their default order (16 §2.9); the window keeps
	// the player's order, widths and hidden ones (ui.gui.library.columns).
	Columns []LibColumn `json:"columns"`
	Search  string      `json:"search"`
	// Ops is the op table (labels, keys, menu groups) the rows' codes refer to.
	Ops []Op `json:"opTable"`
	// Complete is the grey text after the search box's last word that tab (or →) takes
	// (16 §3.7): a key ("so" → "urce:") or a value ("state:un" → "used").
	Complete string `json:"complete,omitempty"`
	// Stamp names the library state the page was read from; LibraryValues' answers stay
	// good while it is the same ("" when unknown: keep nothing).
	Stamp string `json:"stamp,omitempty"`
}

// LibGroup is one filter key with its values.
type LibGroup struct {
	Key    string      `json:"key"`
	Title  string      `json:"title"`
	Values []LibChoice `json:"values"`
	// Lazy: Values is left empty; LibraryValues gives them when the search box first
	// completes this key (LibLazyKeys).
	Lazy bool `json:"lazy,omitempty"`
}

// LibLazyKeys are the keys whose values only the search box's completion uses: one per
// Mod or more (5,300 Mods: about 1.6 MB of names and package IDs), so the window's page read
// leaves them out (LeaveLazy) and asks for them once.
var LibLazyKeys = []string{"name", "author", "id"}

// LeaveLazy empties the LibLazyKeys groups and marks them Lazy, for a reply to the window.
func LeaveLazy(groups []LibGroup) {
	for i := range groups {
		if slices.Contains(LibLazyKeys, groups[i].Key) {
			groups[i].Values, groups[i].Lazy = []LibChoice{}, true
		}
	}
}

// LibraryValues is every value of a lazy key, for completion: no counts, none marked.
func LibraryValues(lib *app.Library, key string) []LibChoice {
	out := []LibChoice{}
	if !slices.Contains(LibLazyKeys, key) {
		return out
	}
	for _, v := range lib.FacetValues(key) {
		out = append(out, LibChoice{Filter: key + ":" + v, Label: libValueText(key, v, lib.GameMM)})
	}
	return out
}

// LibChoice is a filter value (or a sort): Filter is "key:value", On 1 included, -1 excluded.
type LibChoice struct {
	Filter string `json:"filter"`
	Label  string `json:"label"`
	Count  int    `json:"count"`
	On     int    `json:"on,omitempty"`
	Cur    bool   `json:"cur,omitempty"` // the current list or game's version (listed first, marked)
}

// LibCond is a filter in force.
type LibCond struct {
	Filter  string `json:"filter"`
	Label   string `json:"label"`
	Exclude bool   `json:"exclude,omitempty"`
}

// LibCells are a row's table cells (16 §2.9): name size state library source used in, and from the
// header's menu update date supported versions author a tag last played. State is only one worth acting on.
type LibCells struct {
	Name    string `json:"name"`
	Size    string `json:"size"`
	Bytes   int64  `json:"bytes,omitempty"` // Size's number: the GUI's in-cell bar (16 §7 principle 9)
	State   string `json:"state,omitempty"`
	Code    string `json:"code,omitempty"` // the state (app.LibStates), for its colour
	Source  string `json:"source"`
	Used    string `json:"used,omitempty"`
	UsedAt  string `json:"usedTitle,omitempty"` // every plan and pack, for the tooltip
	Uses    int    `json:"uses,omitempty"`      // how many: the GUI's dots
	Updated string `json:"updated,omitempty"`
	// Behind: "3 updates behind" when the copy (a Mod row: every copy) misses Workshop
	// updates, from the change notes cache: the GUI tints the update date and says it on
	// hover (GitHub #80). "" when not behind or not known.
	Behind  string `json:"behind,omitempty"`
	Version string `json:"version,omitempty"`
	Author  string `json:"author,omitempty"`
	Tags    string `json:"tags,omitempty"`
	Played  string `json:"played,omitempty"`
	Added   string `json:"added,omitempty"`   // when a scan first found the Mod (Lineage rows)
	Package string `json:"package,omitempty"` // About.xml's packageId as written
	ModVer  string `json:"modver,omitempty"`  // About.xml's modVersion
}

// LibColumns are the table's columns in their default order: key (= the sort), shown by
// default. The default set and order are the user's (2026-12-15): name, supported versions,
// state, update date (tinted when the copy is behind the Workshop, GitHub #80), size, source,
// package id, author. A player who saved column choices keeps them (ui.gui.library.columns
// lists every column); Reset columns brings these back.
var LibColumns = []struct {
	Key   string
	Shown bool
}{{"name", true}, {"version", true}, {"state", true}, {"updated", true}, {"size", true}, {"source", true},
	{"package", true}, {"author", true}, {"modver", false}, {"used", false}, {"added", false}, {"tags", false}, {"played", false}}

// LibColumn is a table column: its key (= its sort), header, shown by default.
type LibColumn struct {
	Key   string `json:"key"`
	Title string `json:"title"`
	Shown bool   `json:"shown"`
}

// LibRow is a Lineage. A Lineage with one copy is that copy's row (Single, Insts[0]).
type LibRow struct {
	ID   string   `json:"id"`
	Ref  string   `json:"ref"`
	Name string   `json:"name"`
	Tags []string `json:"tags,omitempty"`
	LibCells
	OriginalName string `json:"originalName,omitempty"`
	Single       bool   `json:"single,omitempty"`
	New          bool   `json:"new,omitempty"` // a scan first found it lately (app.IsNew)
	// Cat: its category (app.CategoryKeys), CatSet the player's own choice: the glyph before
	// the name, as in the editor's lists (Item.Cat). The copy a list uses says it, else the first.
	Cat    string       `json:"cat,omitempty"`
	CatSet bool         `json:"catSet,omitempty"`
	Insts  []LibInstRow `json:"insts"`
	Copies int          `json:"copies"` // all copies (Insts are the matching ones)
	// PackOf: a translation pack of the Lineage with this ID, the row right above when it is
	// shown (05 §5.8): drawn under it with └; PackMaybe dims it.
	PackOf    string `json:"packOf,omitempty"`
	PackMaybe bool   `json:"packMaybe,omitempty"`
}

// LibInstRow is one copy.
type LibInstRow struct {
	SubscriptionKind string `json:"subscriptionKind,omitempty"`
	ID               string `json:"id"` // the instance ("" for a subscribed item RimArcho never saw)
	Ref              string `json:"ref"`
	OriginalName     string `json:"originalName,omitempty"` // About.xml name when an alias is set
	Label            string `json:"label"`                  // workshop  local  backup version  26/10/21 14:27 …
	// Cells: Name and Source use the abstract copy caption; paths live in fields.
	LibCells
	// Note is the copy's own note (the player's or an agent's); Auto what RimArcho knows
	// about how it made the copy, shown (and offered as a first version) while there is none.
	Note   string `json:"note,omitempty"`
	Auto   string `json:"auto,omitempty"`
	InPlan bool   `json:"inPlan,omitempty"`
	// Path and URL stay on the Go side (the TUI, the field list); the page asks for a
	// copy's fields when it shows it and opens folders and pages by instance (16 §2.9).
	Path string `json:"-"`
	URL  string `json:"-"`
	// Page is the Workshop page of a subscribed item RimArcho never saw (no instance to
	// open it by).
	Page     string   `json:"page,omitempty"`
	States   []string `json:"states,omitempty"` // every state (the detail lists them all)
	UsedIn   []string `json:"usedIn,omitempty"`
	Versions string   `json:"versions,omitempty"`
	Played   string   `json:"played,omitempty"`
	// Ops are the op codes that apply (ops.go, CopyOps); the labels and keys are the page's
	// Ops table, sent once.
	Ops []string `json:"ops,omitempty"`
}

// OpenPages is LibDo's answer when Steam is out of reach (not running, the DLL would not
// load): the interface opens the Workshop pages and says Msg, so the player can do it there.
type OpenPages struct {
	Msg  string
	URLs []string
}

func (e *OpenPages) Error() string { return e.Msg }

// Library action kinds: the op codes (ops.go) that LibDo runs.
const (
	LibEnable    = OpAdd       // addcurrent list
	LibRemove    = OpRemove    // disable in every list
	LibPin       = OpPin       // backup this version
	LibPinMods   = OpPinMods   // backup into a game's Mods folder (PinModsKind)
	LibPinUpdate = OpPinUpdate // update to the Workshop version
	LibUnpin     = OpUnpin     // stop using this backup
	LibUnhide    = OpUnhide    // restore
	LibUnsub     = OpUnsub     // unsubscribe, through the Steam client
	LibDelete    = OpDelete    // delete (to the recycle bin)
	LibResub     = OpResub     // resubscribe, through the Steam client
	LibMove      = OpMove      // move into the backup library
	LibFolder    = OpFolder    // open the folder
	LibWorkshop  = OpWorkshop  // open page
	// LibTrash is the old name of LibDelete.
	LibTrash        = LibDelete
	OpSubRemoveFast = "subscription-remove-fast"
)

func libActionLabel(k string) string { return opLabel(k) }

// rowState is the state a row shows: the most important one (16 §2.9).
func rowState(states []string) string {
	if len(states) == 0 {
		return ""
	}
	return states[0]
}

// LibStateText is a state as the page says it.
func LibStateText(s, mm string) string {
	switch s {
	case app.LibUnloadable:
		return T("Cannot be loaded")
	case app.LibMissing:
		return T("Subscribed · not on disk")
	case app.LibIgnored:
		return T("The game ignores this copy")
	case app.LibResidue:
		return T("Left over after unsubscribing")
	case app.LibHidden:
		return T("Hidden by another manager")
	case app.LibUpdated:
		return T("Newer version out")
	case app.LibSourceUpdate:
		return T("Source update available")
	}
	return s
}

// LibSourceText names a source value.
func LibSourceText(s string) string {
	if game, ok := strings.CutPrefix(s, app.LibLocal+"-"); ok && game != "" { // a game's Mods/
		return T("Local") + "-" + game
	}
	switch s {
	case app.LibGit:
		return "Git"
	case app.LibPage:
		return T("Download page")
	case app.SiteLoversLab:
		return "LoversLab"
	case app.SiteGitHub:
		return "GitHub"
	case app.SiteGitGud:
		return "GitGud"
	case app.LibWorkshop:
		return T("Workshop")
	case app.LibLocal:
		return T("Local")
	case app.LibLocked:
		return T("Backup library")
	case app.LibSteamCMD:
		return "SteamCMD"
	case "other", app.LibExtra:
		return T("Other folder")
	case "official":
		return T("Official")
	case app.LibMonitor:
		return "Archo Monitor"
	case app.LibLooks:
		return T("Looks")
	}
	return s
}

func libKeyTitle(k string) string {
	return map[string]string{"lists": T("Lists"), "content": T("Content"), "has": T("Has"), "name": T("Name"), "author": T("Author"), "id": T("Package"), "tag": T("Tags"), "autotag": T("Suggested tags"), "source": T("Library source"), "location": T("Location"), "version": T("Supported versions"), "state": T("State"), "used": T("Used in"), "updated": T("Update date"), "notupdated": T("Not updated for"), "added": T("Added"), "lang": T("Game language")}[k]
}

func libUseText(v string) string {
	switch {
	case v == "none":
		return T("In no list")
	case strings.HasPrefix(v, "plan:"):
		return v[5:]
	case strings.HasPrefix(v, "pack:"):
		return Tf("%s (pack)", v[5:])
	}
	return v
}

func libValueText(key, v, mm string) string {
	switch key {
	case "source":
		return LibSourceText(v)
	case "state":
		return LibStateText(v, mm)
	case "used":
		return libUseText(v)
	case "updated":
		return map[string]string{"week": T("Within a week"), "month": T("Within a month"), "half-year": T("Within half a year"), "older": T("Earlier")}[v]
	case "notupdated":
		return map[string]string{"half-year": T("Over half a year"), "year": T("Over 1 year"), "two-years": T("Over 2 years")}[v]
	case "added":
		return addedText(v)
	case "autotag":
		return AutoTagLabel(v)
	}
	return v
}

// addedText names an added: value (16 §2.9).
func addedText(v string) string {
	if v == "new" {
		return T("New")
	}
	return libValueText("updated", v, "")
}

// LibSetNote sets a copy's own note from the page (16 §2.9); "" clears it.
func LibSetNote(a *app.App, ref, text string) (string, error) {
	m, err := a.SetCopyNote(ref, text)
	if err != nil {
		return "", err
	}
	if strings.TrimSpace(text) == "" {
		return Tf("Cleared the note of %s", m.DisplayName()), nil
	}
	return Tf("Saved the note of %s", m.DisplayName()), nil
}

// LibColumnTitle is a table column's header.
func LibColumnTitle(k string) string {
	return map[string]string{"name": T("Name"), "size": T("Size"), "state": T("State"), "source": T("Library source"), "used": T("Used in"),
		"updated": T("Update date"), "added": T("Added"), "version": T("Supported versions"), "author": T("Author"), "tags": T("Tags"), "played": T("Last played"),
		"package": T("Package"), "modver": T("Mod version")}[k]
}

// libStamp is a backup version's creation time (16 §2.9), the year only when it is another:
// in the details' narrow column several backups of one Mod were cut to the same words.
func libStamp(t time.Time) string {
	if t = t.Local(); t.Year() == time.Now().Year() {
		return t.Format("01/02 15:04")
	}
	return t.Format("2006/01/02 15:04")
}

func libLabel(i *app.LibInstance) string {
	if i.Subscription != nil && (i.Source == app.LibGit || i.Source == app.LibPage) {
		return LibSourceText(i.Source)
	}
	locked, created := false, i.Created
	if i.Mod != nil {
		locked, created = copyCreated(i.Mod, created)
	}
	if i.Source == app.LibLocked || i.Locked != nil || locked {
		if created.IsZero() {
			return T("Backup version")
		}
		return T("Backup version") + "  " + libStamp(created)
	}
	if i.Mod != nil && SourceKind(i.Mod) == "git" {
		return "Git"
	}

	// RimArcho's own folders go by what they hold, not by the folder's name ("monitor")
	if i.Source == app.LibMonitor || i.Source == app.LibLooks {
		return LibSourceText(i.Source)
	}
	if len(i.DirectoryValues) > 0 && i.DirectoryValues[0] == "other" && i.DirectoryName != "" {
		return i.DirectoryName
	}
	if len(i.DirectoryValues) > 0 {
		return LibSourceText(i.DirectoryValues[0])
	}
	return LibSourceText(i.Source)
}

func libSize(n int64, ok bool) string {
	if !ok {
		return "—"
	}
	return render.Size(n)
}

func libUsed(us []app.LibUse) (short, all string) {
	if len(us) == 0 {
		return "", ""
	}
	names := make([]string, len(us))
	for i, u := range us {
		names[i] = libUseText(u.Value())
	}
	all = strings.Join(names, "\n")
	if len(us) == 1 {
		return names[0], all
	}
	return Tf("%s +%d", names[0], len(us)-1), all
}

// LibQueryOf is the page's query: search text, filters (a leading "-" excludes) and sort.
func LibQueryOf(search string, filters []string, sort string) app.LibQuery {
	q := app.LibQuery{Search: search, Sort: sort}
	for _, f := range filters {
		if x, ok := strings.CutPrefix(f, "-"); ok {
			q.Exclude = append(q.Exclude, x)
		} else {
			q.Include = append(q.Include, f)
		}
	}
	return q
}

// LibSplitQuery splits what was typed into the search box into words and filters: a word
// "key:value" (one of app.LibKeys) keeps, "-key:value" leaves out, like a click and a
// right click in the filter column.
func LibSplitQuery(text string) (words string, filters []string) {
	var ws []string
	for _, w := range queryTokens(text) {
		if k, v, ok := strings.Cut(strings.TrimPrefix(w, "-"), ":"); ok && v == "" && (slices.Contains(app.LibKeys, k) || k == "tags") {
			continue
		}
		if _, _, err := app.ParseLibFilter(strings.TrimPrefix(w, "-")); err == nil {
			filters = append(filters, w)
		} else {
			ws = append(ws, w)
		}
	}
	return strings.Join(ws, " "), filters
}

// CompleteLibrary is the search box's completion (the plan's CompleteQuery with the
// library's keys): keys from the second letter, then tag words, sources, versions, states
// and the plans and packs in use.
func CompleteLibrary(text string, lib *app.Library) string {
	completion := completeWith(text, app.LibKeys, func(k string) []string {
		switch k {
		case "source":
			return app.LibSources
		case "state":
			return app.LibStates
		}
		var tags, out []string
		seen := map[string]bool{}
		for _, l := range lib.Lineages {
			tags = append(tags, l.InTags()...)
			for _, i := range l.Instances {
				var vs []string
				switch k {
				case "version":
					vs = i.Versions
				case "used":
					for _, u := range i.UsedIn {
						vs = append(vs, u.Value())
					}
				}
				for _, v := range vs {
					if !seen[v] {
						seen[v] = true
						out = append(out, v)
					}
				}
			}
		}
		switch k {
		case "tag":
			return tagWords(tags)
		case "version":
			slices.SortFunc(out, func(a, b string) int { return -strings.Compare(a, b) })
		case "used":
			slices.Sort(out)
			out = append([]string{"none"}, out...)
		}
		return out
	})
	if lib.Lists != nil {
		return completeLists(text, lib.Lists.Names, completion, "")
	}
	return completion
}

// libCategory is a Lineage's category: its copy's a list uses, else its first Mod copy's.
func libCategory(lib *app.Library, m *app.LibMatch) (string, bool) {
	id := ""
	for _, i := range m.Instances {
		if i.Mod == nil {
			continue
		}
		if id == "" || i.InPlan {
			id = i.Mod.ID
		}
		if i.InPlan {
			break
		}
	}
	if id == "" || lib.St == nil {
		return "", false
	}
	c := lib.St.Ix.CategoryFor(id)
	return c.Key, c.Player
}

// BuildLibrary builds the page for a query. filters are "key:value", "-key:value" to exclude;
// search may hold such words too (LibSplitQuery).
func BuildLibrary(lib *app.Library, search string, filters []string, sort string) (*LibPage, error) {
	return buildLibrary(lib, search, filters, sort, false)
}

// BuildLibraryLazy is BuildLibrary for the window: the LibLazyKeys groups are left empty and
// marked Lazy (LeaveLazy), and their values are neither gathered nor counted.
func BuildLibraryLazy(lib *app.Library, search string, filters []string, sort string) (*LibPage, error) {
	p, err := buildLibrary(lib, search, filters, sort, true)
	if err == nil {
		LeaveLazy(p.Groups)
	}
	return p, err
}

func buildLibrary(lib *app.Library, search string, filters []string, sort string, lazy bool) (*LibPage, error) {
	words, typed := LibSplitQuery(search)
	q := LibQueryOf(words, append(append([]string(nil), filters...), typed...), sort)
	if lazy {
		q.NoValues = LibLazyKeys
	}
	res, err := lib.Filter(q)
	if err != nil {
		return nil, err
	}
	if sort == "" {
		sort = "name"
	}
	p := &LibPage{Total: res.Total, Shown: len(res.Matches), Sort: sort, Search: search, Complete: CompleteLibrary(search, lib), Ops: OpTable()}
	var bytes int64
	for _, m := range res.Matches {
		r := LibRow{ID: m.ID, Ref: m.Ref, Name: m.Name, OriginalName: m.OriginalName, Tags: m.Tags, Copies: len(m.Instances), Single: len(m.Instances) == 1, New: m.New,
			PackOf: m.PackOf, PackMaybe: m.PackMaybe}
		r.Added = libDate(m.Added)
		r.Cat, r.CatSet = libCategory(lib, m)
		if m.Instances[0].Mod == nil {
			r.Name = Tf("Workshop item %s", m.Instances[0].WorkshopID)
		}
		r.LibCells.Name = r.Name
		n, ok := m.Bytes()
		r.Size = libSize(n, ok)
		if ok {
			r.Bytes = n
		}
		us := m.UsedIn()
		r.Used, r.UsedAt = libUsed(us)
		r.Uses = len(us)
		if len(us) > 1 {
			r.Used = Tf("In %d lists", len(us))
		}
		var srcs []string
		best := len(app.LibStates)
		var updated, played time.Time
		for _, i := range m.Instances {
			if l := LibSourceText(i.Source); !slices.Contains(srcs, l) {
				srcs = append(srcs, l)
			}
			if s := rowState(i.States); s != "" {
				best = min(best, slices.Index(app.LibStates, s))
			}
			if i.Updated.After(updated) {
				updated = i.Updated
			}
			if i.Played.After(played) {
				played = i.Played
			}
		}
		r.Source = strings.Join(srcs, "  ")
		if best < len(app.LibStates) {
			r.Code = app.LibStates[best]
			r.State = LibStateText(r.Code, lib.GameMM)
		}
		r.Updated, r.Played = libDate(updated), libDate(played)
		r.Behind = lineageBehind(m.Instances)
		r.Version, r.Author, r.LibCells.Tags = lineageVersion(m.LibLineage), lineageAuthor(m.LibLineage), strings.Join(m.Tags, "  ")
		r.Package, r.ModVer = m.LibLineage.PackageID(), lineageModVersion(m.LibLineage)
		for _, i := range m.Shown {
			if i.Sized {
				bytes += i.Bytes
			}
			r.Insts = append(r.Insts, libInst(lib, m.LibLineage, i))
		}
		if r.Single {
			r.Source = r.Insts[0].Label
		}
		p.Rows = append(p.Rows, r)
	}
	p.Size = render.Size(bytes)
	p.Lead = ""
	p.Groups = libraryGroups(lib, res)
	for _, f := range filters {
		ex := strings.HasPrefix(f, "-")
		k, v, err := app.ParseLibFilter(strings.TrimPrefix(f, "-"))
		if err != nil {
			continue
		}
		p.Conds = append(p.Conds, LibCond{Filter: f, Label: libKeyTitle(k) + " " + libValueText(k, v, lib.GameMM), Exclude: ex})
	}
	p.Columns = LibraryColumns()
	for _, s := range app.LibSorts {
		p.Sorts = append(p.Sorts, LibChoice{Filter: s, Label: map[string]string{"name": T("Name"), "size": T("Size"), "changed": T("Last changed"), "played": T("Last played")}[s]})
	}
	return p, nil
}

// LibraryColumns are the table's columns with their headers, in the default order.
func LibraryColumns() []LibColumn {
	var out []LibColumn
	for _, c := range LibColumns {
		out = append(out, LibColumn{Key: c.Key, Title: LibColumnTitle(c.Key), Shown: c.Shown})
	}
	return out
}

// CopyCells are single copies' table cells by instance ID, and the largest Mod's size the size
// bars are drawn against: what the editor's Disabled shows when it is wide enough for the
// Mod library's columns (16 §2.5).
type CopyCells struct {
	Most  int64               `json:"most"`
	Cells map[string]LibCells `json:"cells"`
}

// CopyCellsOf is the cells of the copies ids. The library leaves official content out: a
// DLC's cells are what its About.xml says.
func CopyCellsOf(lib *app.Library, ids []string) CopyCells {
	out := CopyCells{Cells: map[string]LibCells{}}
	want := map[string]bool{}
	for _, id := range ids {
		want[id] = true
	}
	for _, l := range lib.Lineages {
		if n, ok := l.Bytes(); ok {
			out.Most = max(out.Most, n)
		}
		for _, i := range l.Instances {
			if i.Mod == nil || !want[i.Mod.ID] {
				continue
			}
			c := libInst(lib, l, i).LibCells
			c.Added = libDate(l.Added)
			out.Cells[i.Mod.ID] = c
		}
	}
	for _, id := range ids {
		m := lib.St.Ix.ByID[id]
		if _, ok := out.Cells[id]; ok || m == nil {
			continue
		}
		out.Cells[id] = LibCells{Source: SourceText(m), Version: newest(strings.Fields(m.SupportedVersions)), Author: strings.TrimSpace(m.Authors),
			Package: cmp.Or(m.PackageIDRaw, m.PackageID), Tags: strings.Join(m.Tags, "  ")}
	}
	return out
}

// libraryGroups shares filter labels and counts without constructing copy actions.
func libraryGroups(lib *app.Library, res *app.LibResult) []LibGroup {
	var groups []LibGroup
	for _, f := range res.Facets {
		if unhinted[f.Key] {
			continue
		}
		g := LibGroup{Key: f.Key, Title: libKeyTitle(f.Key)}
		for _, v := range f.Values {
			label := libValueText(f.Key, v.Value, lib.GameMM)
			if f.Key == "content" || f.Key == "has" || f.Key == "lang" {
				label = barValueText(f.Key, v.Value)
			}
			if f.Key == "source" {
				for _, l := range lib.Lineages {
					for _, i := range l.Instances {
						if len(i.DirectoryValues) > 1 && i.DirectoryValues[1] == v.Value {
							label = i.DirectoryName
						}
					}
				}
			}
			c := LibChoice{Filter: f.Key + ":" + v.Value, Label: label, Count: v.Count, On: v.On}
			if f.Key == "lists" && lib.Lists != nil && strings.EqualFold(v.Value, lib.Lists.Current) {
				c.Cur = true
			}
			if f.Key == "version" && v.Value == lib.GameMM {
				// the game's own version first, marked (16 §2.9)
				c.Cur = true
				g.Values = append([]LibChoice{c}, g.Values...)
				continue
			}
			g.Values = append(g.Values, c)
		}
		groups = append(groups, g)
	}
	return moveNoTag(groups)
}

func libInst(lib *app.Library, l *app.LibLineage, i *app.LibInstance) LibInstRow {
	r := LibInstRow{Ref: i.Ref, Label: libLabel(i), InPlan: i.InPlan, Path: i.Path}
	if i.Subscription != nil {
		r.SubscriptionKind = i.Subscription.Kind
	}
	r.Size, r.Source = libSize(i.Bytes, i.Sized), r.Label
	if i.Sized {
		r.Bytes = i.Bytes
	}
	if i.Mod != nil {
		r.ID = i.Mod.ID
		if i.Mod.Alias != "" {
			r.OriginalName = i.Mod.Name
		}
		r.LibCells.Name = r.Label // player-facing copy name; raw folder remains in fields
	}
	if s := rowState(i.States); s != "" {
		r.State, r.Code = LibStateText(s, lib.GameMM), s
	}
	r.Updated, r.Version, r.Author = libDate(i.Updated), newest(i.Versions), i.Authors
	r.ModVer = i.ModVersion
	if i.Mod != nil {
		r.Package = cmp.Or(i.Mod.PackageIDRaw, i.Mod.PackageID)
	}
	if i.Behind.Shown() {
		r.Behind = BehindText(i.Behind)
	}
	r.LibCells.Tags = strings.Join(l.Tags, "  ")
	if i.Note != nil {
		r.Note = i.Note.Text
	}
	r.Auto = CopyNoteAuto(i)
	for _, s := range i.States {
		r.States = append(r.States, LibStateText(s, lib.GameMM))
	}
	r.Used, r.UsedAt = libUsed(i.UsedIn)
	r.Uses = len(i.UsedIn)
	for _, u := range i.UsedIn {
		r.UsedIn = append(r.UsedIn, libUseText(u.Value()))
	}
	r.Versions = strings.Join(i.Versions, " ")
	r.Played = libDate(i.Played)
	if IsNumber(i.WorkshopID) {
		r.URL = WorkshopURL(i.WorkshopID)
		if r.ID == "" {
			r.Page = r.URL
		}
	}
	r.Ops = CopyOps(lib, l, i, LibraryPage)
	return r
}

// lineageBehind is a Mod row's mark: behind only when every copy is, by the fewest (a Mod
// with one current copy is not behind; an old backup beside it says so on its own row).
func lineageBehind(is []*app.LibInstance) string {
	var least *app.Behind
	for _, i := range is {
		if !i.Behind.Shown() {
			return ""
		}
		if least == nil || !i.Behind.More && (least.More || i.Behind.N < least.N) {
			least = i.Behind
		}
	}
	if least == nil {
		return ""
	}
	return BehindText(least)
}

// libDate is a table date: 26/10/21 (as the backup version's stamp), "" when unknown.
func libDate(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	return t.Local().Format("06/01/02")
}

func newest(vs []string) string {
	best := ""
	for _, v := range vs {
		if best == "" || versionNewer(v, best) {
			best = v
		}
	}
	return best
}

// versionNewer: "1.10" is newer than "1.9".
func versionNewer(a, b string) bool {
	pa, pb := strings.Split(a, "."), strings.Split(b, ".")
	for i := 0; i < len(pa) && i < len(pb); i++ {
		x, e1 := strconv.Atoi(pa[i])
		y, e2 := strconv.Atoi(pb[i])
		if e1 == nil && e2 == nil && x != y {
			return x > y
		}
		if (e1 != nil || e2 != nil) && pa[i] != pb[i] {
			return pa[i] > pb[i]
		}
	}
	return len(pa) > len(pb)
}

// lineageModVersion is a Mod row's Mod version: its copies' one, or each different one.
func lineageModVersion(l *app.LibLineage) string {
	var vs []string
	for _, i := range l.Instances {
		if i.ModVersion != "" && !slices.Contains(vs, i.ModVersion) {
			vs = append(vs, i.ModVersion)
		}
	}
	return strings.Join(vs, "  ")
}

func lineageVersion(l *app.LibLineage) string {
	var all []string
	for _, i := range l.Instances {
		all = append(all, i.Versions...)
	}
	return newest(all)
}

func lineageAuthor(l *app.LibLineage) string {
	for _, i := range l.Instances {
		if i.Authors != "" {
			return i.Authors
		}
	}
	return ""
}

// CopyNoteAuto is RimArcho's first version of a copy's note (16 §2.9): "backup version made on Oct
// 21 for list Test; two newer versions since; reason: …" ("" when it knows nothing). The
// player's note replaces it; editing starts from it.
func CopyNoteAuto(i *app.LibInstance) string {
	var parts []string
	var made *store.Made
	if i.Note != nil {
		made = i.Note.Made
	}
	plans := func() string {
		if made == nil || len(made.Plans) == 0 {
			return ""
		}
		q := make([]string, len(made.Plans))
		for j, p := range made.Plans {
			q[j] = Tf("“%s”", p)
		}
		return Tf(", for list %s", strings.Join(q, T(", ")))
	}
	switch {
	case made != nil && made.Kind == "move":
		parts = append(parts, Tf("Moved into the backup library on %s", ShortDate(made.At))+plans())
	case made != nil && made.Kind == "pin-update":
		parts = append(parts, Tf("New backup version made on %s", ShortDate(made.At))+plans())
	case made != nil && made.Kind == app.MadeIntoMods:
		parts = append(parts, Tf("Copied into the game's Mods folder on %s", ShortDate(made.At))+plans())
	case made != nil:
		parts = append(parts, Tf("Backup version made on %s", ShortDate(made.At))+plans())
	case i.Locked != nil && !i.Created.IsZero():
		parts = append(parts, Tf("Backup version made on %s", ShortDate(i.Created)))
	case i.Locked != nil || i.Missing():
	default:
		// a copy RimArcho did not make: where it came from and when RimArcho first saw it
		from := map[string]string{
			app.LibWorkshop: T("Subscribed on the Workshop"),
			app.LibLocal:    T("In the game's Mods folder"),
			app.LibLocked:   T("In the backup library"),
			app.LibSteamCMD: T("Downloaded with SteamCMD"),
			app.LibExtra:    T("In an extra mod folder"),
			app.LibMonitor:  T("RimArcho's own companion mod"),
			app.LibLooks:    T("Generated by RimArcho from the looks choices"),
		}[i.Source]
		if slices.Contains(i.States, app.LibResidue) {
			from = T("Unsubscribed · Steam left the folder")
		}
		if from != "" {
			if !i.Created.IsZero() && i.Source != app.LibMonitor && !app.IsMonitor(i.Mod) && !app.IsGenerated(i.Mod) {
				from += Tf(", first seen on %s", ShortDate(i.Created))
			}
			parts = append(parts, from)
		}
	}
	// One count with "N updates behind" (user decision 2026-12-15): the Workshop's change
	// notes when they are read (i.Behind; its "30+" counts as 30 here), else the updates
	// RimArcho's scans saw.
	n := i.UpstreamUpdates
	if b := i.Behind; b != nil && b.Known && b.Sync != app.SyncSteam {
		n = b.N
	}
	switch {
	case i.Locked != nil && n > 0:
		parts = append(parts, Tf("%d updates came out since", n))
	case i.Locked != nil && i.Locked.Upstream != nil && len(parts) > 0:
		parts = append(parts, T("no update since"))
	case i.UpstreamWorkshop && n > 0:
		parts = append(parts, Tf("the Workshop copy has updated %d times since", n))
	}
	if made != nil && made.Reason != "" {
		if version, ok := strings.CutPrefix(made.Reason, "Workshop manifest "); ok {
			parts = append(parts, Tf("Version: %s", version))
		} else {
			parts = append(parts, Tf("reason: %s", made.Reason))
		}
	}
	return strings.Join(parts, T("; "))
}

// libConfirm: the actions that change files (a dry run first); the plan edits are undone with u.
var libConfirm = map[string]bool{LibPin: true, LibPinMods: true, LibPinUpdate: true, LibUnpin: true, LibUnhide: true, LibMove: true, LibDelete: true, LibUnsub: true, LibResub: true,
	OpTextures: true, OpTexClean: true, OpSubRemove: true, OpSubUpdate: true}

// texArgv is the textures command for copies (all of them in one run).
func texArgv(kind string, refs []string) []string {
	if kind == OpTexClean {
		return append([]string{"textures", "clean"}, refs...)
	}
	return append([]string{"textures", "optimize"}, refs...)
}

// libArgv is an action's archo command (its dry run with --dry-run).
func libArgv(kind string, refs []string) []string {
	kind, game := splitKind(kind)
	switch kind {
	case OpSubRemove:
		return append([]string{"subscribe", "remove"}, refs...)
	case OpSubUpdate:
		return append([]string{"subscribe", "update"}, refs...)
	case LibPin:
		return []string{"pin", refs[0]}
	case LibPinMods:
		if game != "" {
			return []string{"pin", refs[0], "--into-mods", "--game", game}
		}
		return []string{"pin", refs[0], "--into-mods"}
	case LibUnpin:
		return []string{"unpin", refs[0]}
	case LibUnhide:
		return []string{"unhide", refs[0]}
	case LibMove:
		return []string{"library", "move-to-locked", refs[0]}
	case LibTrash:
		return []string{"trash", refs[0]}
	case LibResub:
		return []string{"workshop", "resubscribe", refs[0]}
	case LibUnsub:
		return []string{"workshop", "unsubscribe", refs[0]}
	}
	return nil
}

// LibPreview is the dry run of a file-changing action for each copy (16 §6: preview, then
// confirm). Each copy's dry run is the CLI's text with names for #refs.
func LibPreview(a *app.App, kind string, refs []string) (*Preview, error) {
	kind, game := splitKind(kind)
	if !libConfirm[kind] || len(refs) == 0 {
		return nil, fmt.Errorf("%s has no preview", kind)
	}
	st, err := a.Loadout()
	if err != nil {
		return nil, err
	}
	p := &Preview{What: kind, Title: libActionLabel(kind), Apply: true}
	if kind == OpTextures || kind == OpTexClean {
		out, code := cmds.Execute(a, append(texArgv(kind, refs), "--dry-run"))
		for _, l := range strings.Split(strings.TrimRight(out, "\n"), "\n") {
			if strings.HasPrefix(l, "next:") {
				break
			}
			p.Lines = append(p.Lines, Humanize(st, l))
		}
		p.Apply = code == 0 && !strings.Contains(out, "convert: 0 PNGs") && !strings.Contains(out, "would delete 0 DDS")
		return p, nil
	}
	if kind == OpSubUpdate && len(refs) > 1 {
		if p := subUpdatePreview(a, st, refs); p != nil {
			return p, nil
		}
	}
	var ok []int
	var pins []*app.PinResult
	for k, ref := range refs {
		if kind == LibPin || kind == LibPinMods {
			r, err := a.PinWith(ref, app.PinOpts{DryRun: true, IntoMods: kind == LibPinMods, Game: game})
			if err != nil {
				p.Lines = append(p.Lines, previewFailure(st, ref, err.Error()))
				continue
			}
			ok, pins = append(ok, k), append(pins, r)
			continue
		}
		if kind == LibUnpin {
			op, err := a.Unpin(ref, true)
			if err == nil {
				err = op.Refused
			}
			if err != nil {
				p.Lines = append(p.Lines, previewFailure(st, ref, err.Error()))
				continue
			}
			ok = append(ok, k)
			name := ref
			if m, err := st.Ix.ResolveOne(ref); err == nil {
				name = m.DisplayName()
			}
			p.Lines = append(p.Lines, unpinLines(op, name)...)
			continue
		}
		if kind == LibPinUpdate {
			r, err := a.UpdateToWorkshop(ref, true)
			if err != nil {
				p.Lines = append(p.Lines, previewFailure(st, ref, err.Error()))
				continue
			}
			ok = append(ok, k)
			p.Lines = append(p.Lines,
				T("Changes made in this copy will be overwritten and lost. The old folder goes to the recycle bin."),
				Tf("Copy from: %s", r.From),
				replaceAt(r.Target, r.Copy.Files, SizeText(r.Copy.Bytes)),
				T("The copy keeps its location and identity in every list."))
			for _, skipped := range r.Copy.Skipped {
				p.Lines = append(p.Lines, Tf("Skip link: %s", skipped))
			}
			p.Lines = append(p.Lines, Lines(r.Links.Lines())...)
			continue
		}
		if kind == OpSubUpdate {
			if m, err := st.Ix.ResolveOne(ref); err == nil {
				if r := a.SubscriptionOf(m); r != nil && r.Kind == "page" {
					p.Lines = append(p.Lines, m.DisplayName()+": "+Fragment(T("Page items skipped. Choose downloaded files to update them.")))
					ok = append(ok, k)
					continue
				}
			}
		}
		lines, can := cliPreview(a, st, kind, ref, len(refs) > 1)
		p.Lines = append(p.Lines, lines...)
		if can {
			ok = append(ok, k)
		}
	}
	if len(pins) > 0 {
		lines, switches := []string{PinNote(a, pins)}, 0
		for _, r := range pins {
			if pinSwitches(r) {
				switches++
			}
			if pinAsks(r) {
				p.Swap = cmds.Setting(a, app.BackupSwapSetting)
			}
		}
		for _, r := range pins {
			lines = append(lines, pinLines(st, r, switches > 0 && switches < len(pins))...)
		}
		p.Lines = append(lines, p.Lines...)
	}
	// One copy that cannot go does not hold back the others (VM run B2: a moved folder
	// blocked eleven deletions); the confirm says which are left out.
	switch {
	case len(ok) == 0:
		p.Apply = false
	case len(ok) < len(refs):
		p.Ok = ok
		p.Lines = append(p.Lines, Tf("%d of %d cannot be done now · left out", len(refs)-len(ok), len(refs)))
	}
	return p, nil
}

// cliPreview is one copy's dry run through the CLI, and whether it can go ahead.
func cliPreview(a *app.App, st *app.LoadoutState, kind, ref string, batch bool) ([]string, bool) {
	out, code := cmds.Execute(a, append(libArgv(kind, []string{ref}), "--dry-run"))
	if code != 0 {
		return []string{previewFailure(st, ref, out)}, false
	}
	if why, refused := resubscribeRefused(kind, out); refused {
		return []string{previewFailure(st, ref, why)}, false
	}
	var p []string
	if kind == LibMove { // a move, not a copy: the folder leaves Mods/
		if m, err := st.Ix.ResolveOne(ref); err == nil {
			p = append(p, Tf("The folder of %s leaves Mods/ for the backup library. Lists that use it keep it through a link.", m.DisplayName()))
		}
	}
	if kind == OpSubUpdate {
		out = updatePreviewText(out)
	}
	lines := cliLines(st, ref, out)
	if batch && kind == LibDelete && len(lines) > 1 {
		// The title says where the folders go. Keep affected links and warnings.
		if m, err := st.Ix.ResolveOne(ref); err == nil {
			lines = lines[1:]
			for i, line := range lines {
				if path, ok := strings.CutPrefix(line, T("folder")+T(": ")); ok {
					lines[i] = m.DisplayName() + T(": ") + path
				}
			}
		}
	}
	if (kind == LibResub || kind == LibUnsub) && len(lines) > 0 && strings.HasPrefix(out, "dry run, nothing changed:") {
		lines = lines[1:] // each copy's "would resubscribe 1 Workshop item": the title says it once
	}
	p = append(p, lines...)
	if kind == LibResub {
		if m, err := st.Ix.ResolveOne(ref); err == nil && !m.Residue {
			p = append(p, T("RimArcho moves the folder to the recycle bin before Steam re-downloads it. Local edits are lost"))
		}
	}
	return append(p, usedWarning(a, st, kind, ref)...), true
}

// resubscribeRefused: a resubscribe dry run that leaves the copy alone (Steam denied its last
// download: 11 §2.3), and why; the preview leaves it out rather than promise it.
func resubscribeRefused(kind, out string) (string, bool) {
	if kind != LibResub {
		return "", false
	}
	for _, l := range strings.Split(out, "\n") {
		if why, ok := strings.CutPrefix(strings.TrimSpace(l), "not resubscribed: "); ok {
			return why, true
		}
	}
	return "", false
}

// cliLines is a copy's dry run for the preview: names for #refs, without the next: hints.
func cliLines(st *app.LoadoutState, ref, out string) []string {
	var lines []string
	for _, l := range strings.Split(strings.TrimRight(out, "\n"), "\n") {
		if strings.HasPrefix(l, "next:") {
			break
		}
		if strings.HasPrefix(strings.TrimSpace(l), "warning: used by ") {
			continue // said below, in the interface language
		}
		l = CLILine(st, l)
		// "#ref Name" became "Name Name"
		if m, err := st.Ix.ResolveOne(ref); err == nil {
			n := m.DisplayName()
			l = strings.ReplaceAll(l, n+" "+n, n)
		}
		lines = append(lines, l)
	}
	return lines
}

// The title already says Update. The actual download tool is chosen when the task runs.
func updatePreviewText(out string) string {
	lines := strings.Split(out, "\n")
	if strings.HasPrefix(out, "dry run, nothing changed: update:") {
		lines = lines[1:]
	}
	for i, line := range lines {
		if item, ok := strings.CutPrefix(strings.TrimSpace(line), "result: would download Workshop "); ok {
			if id, ok := strings.CutSuffix(item, " with SteamCMD"); ok {
				lines[i] = Tf("Workshop item %s", id)
			}
		}
	}
	return strings.Join(lines, "\n")
}

// subUpdatePreview is update all's dry run as one command for every copy (each in turn
// re-checked the running game and read the subscriptions again: seconds for many copies).
// nil when it fails: the caller then runs one per copy to say which cannot go.
func subUpdatePreview(a *app.App, st *app.LoadoutState, refs []string) *Preview {
	p := &Preview{What: OpSubUpdate, Title: libActionLabel(OpSubUpdate), Apply: true}
	var run []string
	var names []string
	for _, ref := range refs {
		m, err := st.Ix.ResolveOne(ref)
		if err != nil {
			return nil
		}
		if r := a.SubscriptionOf(m); r != nil && r.Kind == "page" {
			p.Lines = append(p.Lines, m.DisplayName()+": "+Fragment(T("Page items skipped. Choose downloaded files to update them.")))
			continue
		}
		run, names = append(run, ref), append(names, m.DisplayName())
	}
	if len(run) == 0 {
		return p
	}
	out, code := cmds.Execute(a, append(libArgv(OpSubUpdate, run), "--dry-run"))
	if code != 0 {
		return nil
	}
	for _, l := range strings.Split(strings.TrimRight(updatePreviewText(out), "\n"), "\n") {
		if strings.HasPrefix(l, "next:") {
			break
		}
		l = CLILine(st, l)
		// "#ref Name" became "Name Name"
		for _, n := range names {
			l = strings.ReplaceAll(l, n+" "+n, n)
		}
		p.Lines = append(p.Lines, l)
	}
	return p
}

// previewFailure is a copy's dry run that failed, as one line with its name; a folder that
// is not there any more says so instead of the system's message.
func previewFailure(st *app.LoadoutState, ref, out string) string {
	name := ref
	if m, err := st.Ix.ResolveOne(ref); err == nil {
		name = m.DisplayName()
	}
	var why []string
	for _, l := range strings.Split(strings.TrimSpace(out), "\n") {
		if l = strings.TrimSpace(l); l != "" && !strings.HasPrefix(l, "next:") {
			why = append(why, Humanize(st, l))
		}
	}
	msg := strings.Join(why, " ")
	if low := strings.ToLower(msg); strings.Contains(low, "cannot find the") || strings.Contains(low, "no such file") || strings.Contains(low, "no longer on disk") {
		msg = T("Its folder is gone. Rescan.")
	}
	return Tf("✗ %s: cannot be done now: %s", name, msg)
}

// usedWarning: deleting or unsubscribing a copy the lists use only warns; the player's word
// goes, and lists without another copy show it as missing (16 §2.9); a pack that reuses a Mods/ copy links
// its own instead (10 §3). None when nothing uses it.
func usedWarning(a *app.App, st *app.LoadoutState, kind, ref string) []string {
	if kind != LibDelete && kind != LibUnsub && kind != OpSubRemove {
		return nil
	}
	m, err := st.Ix.ResolveOne(ref)
	if err != nil {
		return nil
	}
	var out []string
	if ps, err := a.PlansUsing(st, m.ID); err == nil && len(ps) > 0 {
		q := make([]string, len(ps))
		for j, p := range ps {
			q[j] = Tf("“%s”", libUseText(p))
		}
		out = append(out, Tf("⚠ %s is in list %s. Without another copy, it will be missing.", m.DisplayName(), strings.Join(q, T(", "))))
	}
	if kind == LibDelete {
		if ps, err := a.PacksUsing(st, m.ID); err == nil && len(ps) > 0 {
			q := make([]string, len(ps))
			for j, p := range ps {
				q[j] = Tf("“%s”", p)
			}
			out = append(out, Tf("⚠ pack %s uses this copy: it still goes, and the pack launches with its own copy", strings.Join(q, T(", "))))
		}
	}
	return out
}

// LibDo runs an action on copies and says what it did.
func LibDo(a *app.App, kind string, refs []string) (string, error) {
	return libDo(a, kind, refs, false)
}

// LibDoQueued is LibDo for one copy whose action waited in a queue; wasUsed: the current list
// used it when the player confirmed (app.PinOpts.WasUsed).
func LibDoQueued(a *app.App, kind, ref string, wasUsed bool) (string, error) {
	return libDo(a, kind, []string{ref}, wasUsed)
}

func libDo(a *app.App, kind string, refs []string, wasUsed bool) (string, error) {
	kind, game := splitKind(kind)
	if len(refs) == 0 {
		return "", errors.New("Nothing selected")
	}
	st, err := a.Loadout()
	if err != nil {
		return "", err
	}
	what := Named(st, idsOfRefs(st, refs))
	switch kind {
	case OpSubRemove, OpSubRemoveFast, OpSubCheck, OpSubUpdate:
		var op *app.SubscribeOp
		var err error
		switch kind {
		case OpSubRemove, OpSubRemoveFast:
			op, err = a.RemoveSubscriptionsWith(refs, app.RemoveSubscriptionOptions{Permanent: kind == OpSubRemoveFast}, app.BatchCalls{})
		case OpSubCheck:
			op, err = a.CheckSubscriptions(refs)
		case OpSubUpdate:
			op, err = a.UpdateSubscriptions(refs, false)
		}
		return SubscriptionResult(op), err
	case TaskSyncUpdate:
		for _, ref := range refs {
			if _, err := a.SyncUpdate(ref, false); err != nil {
				return "", err
			}
		}
		return T("Sync update") + ": " + what, nil
	case OpSubPage:
		m, err := st.Ix.ResolveOne(refs[0])
		if err != nil {
			return "", err
		}
		r := a.SubscriptionOf(m)
		if r == nil || r.URL == "" {
			return "", errors.New("no subscription page")
		}
		return "", &OpenPages{URLs: []string{r.URL}, Msg: T("Open download page")}
	case OpSeparate:
		if len(refs) != 1 {
			return "", errors.New(T("Choose one copy to list independently"))
		}
		m, err := st.Ix.ResolveOne(refs[0])
		if err != nil {
			return "", err
		}
		if !st.Ix.CanSeparate(m) {
			return "", errors.New(T("This copy is already listed separately or no longer available."))
		}
		if _, err := a.SplitLineage(st.Ix, m); err != nil {
			return "", err
		}
		return Tf("%s is now listed independently", m.DisplayName()), nil
	case LibUnsub, LibResub:
		return libSteam(a, kind, refs, what)
	case OpPackSub: // the window queues it as a subscribe task instead (API.LibraryDo)
		out, code := cmds.Execute(a, append([]string{"translations", "subscribe"}, refs...))
		if code != 0 {
			return "", errors.New(strings.TrimSpace(out))
		}
		return Tf("Subscribing to translation packs for %s", what), nil
	case OpAdd, OpEnable, OpTakeOut, OpDisable, OpPutBack, OpStage, OpUse, OpSwap:
		r, err := LibPlan(a, kind, refs)
		if err != nil {
			return "", err
		}
		return r.Text, nil
	case OpTextures:
		r, err := a.OptimizeTextures(app.TextureRun{Refs: refs})
		if err != nil {
			return "", err
		}
		return TextureRunText(r), nil
	case OpTexClean:
		c, err := a.CleanTextures(refs, app.TexRefs, false)
		if err != nil {
			return "", err
		}
		return Tf("Deleted %d DDS RimArcho wrote into %s (%s) · the game uses the PNGs again", c.Files, what, SizeText(c.Bytes)), nil
	case LibRemove:
		rs, err := a.RemoveFromPlans(refs)
		if err != nil {
			return "", err
		}
		if len(rs) == 0 {
			return Tf("No list uses %s", what), nil
		}
		return Tf("Disabled %s in %d lists · u in each list undoes it", what, len(rs)), nil
	}
	if !libConfirm[kind] {
		return "", fmt.Errorf("unknown action %s", kind)
	}
	return libFileOps(a, kind, game, refs, what, wasUsed)
}

// libFileOps runs a version or disk op of Mod library on each copy in turn, stopping at the
// first failure; game is a backup's Game Config (PinModsKind).
func libFileOps(a *app.App, kind, game string, refs []string, what string, wasUsed bool) (string, error) {
	done, other := 0, ""
	for _, ref := range refs {
		var err error
		switch kind {
		case LibPin:
			_, err = a.PinWith(ref, app.PinOpts{WasUsed: wasUsed})
		case LibPinMods:
			var r *app.PinResult
			if r, err = a.PinWith(ref, app.PinOpts{IntoMods: true, Game: game, WasUsed: wasUsed}); err == nil {
				other = r.Game
			}
		case LibPinUpdate:
			_, err = a.UpdateToWorkshop(ref, false)
		case LibUnpin:
			_, err = a.Unpin(ref, false)
		case LibUnhide:
			_, err = a.Unhide(ref, false)
		case LibMove:
			_, err = a.MoveToLocked(ref, false)
		case LibTrash:
			_, err = a.Trash(ref, false)
		}
		if err != nil {
			if done > 0 {
				return "", fmt.Errorf("%d done, then: %w", done, err)
			}
			return "", err
		}
		done++
	}
	if other != "" { // another game's lists do not change (07 §5.2): say so
		return Tf("Copied %s into the Mods folder of %s · its lists unchanged", what, other), nil
	}
	return Tf("%s: %s", libActionLabel(kind), what), nil
}

// LibPlan runs a plan op of Mod library on copies (16 §2.9): space adds and enables, or takes
// out of the current plan, or puts back from staging; t stages; x uses this copy (the plan
// had another) or swaps for another. Each is the editor's verb, one undo step.
func LibPlan(a *app.App, kind string, refs []string) (*Result, error) {
	st, err := a.Loadout()
	if err != nil {
		return nil, err
	}
	ids := idsOfRefs(st, refs)
	if len(ids) == 0 {
		return nil, errors.New(T("RimArcho has not seen this copy"))
	}
	o := ObjectOf(st, ids)
	switch kind {
	case OpAdd, OpEnable:
		return Toggle(a, Inactive, o)
	case OpTakeOut, OpDisable:
		return Toggle(a, Active, o)
	case OpPutBack:
		return Toggle(a, Staging, o)
	case OpStage:
		return Stage(a, Inactive, o) // enabled ones leave the list and remember their place
	case OpSwap:
		t, err := Swap(a, st, ids[0])
		return &Result{Text: t}, err
	case OpUse:
		// the copy the plan uses now, of the same mod
		mod := st.Ix.ByID[ids[0]]
		for _, e := range st.List {
			if other := st.Ix.ByID[e.Instance]; other != nil && other.ID != mod.ID && other.LineageID == mod.LineageID {
				if _, err := a.Swap(st.Ix.Ref(other.ID), o.Refs[0]); err != nil {
					return nil, err
				}
				return &Result{Text: Tf("The current list now uses %s", libCopyName(st, mod)), Placed: ids[:1]}, nil
			}
		}
		return Toggle(a, Inactive, o)
	}
	return nil, fmt.Errorf("unknown action %s", kind)
}

// libCopyName: the mod's name and which copy ("Harmony (backup version)").
func libCopyName(st *app.LoadoutState, m *store.Mod) string {
	from := SourceText(m)
	if m.Kind == source.SteamCMD { // the same Mod's Steam copy is "Workshop"
		from = "SteamCMD"
	}
	return Tf("%s (%s)", m.DisplayName(), from)
}

// libSteam unsubscribes or subscribes again through the Steam client (16 §2.9); when Steam
// is out of reach the answer is OpenPages.
func libSteam(a *app.App, kind string, refs []string, what string) (string, error) {
	action := SteamAction(kind)
	_, err := a.Workshop(action, refs, false)
	switch {
	case SteamPages(kind, err) != nil:
		return "", SteamPages(kind, err)
	case err != nil:
		return "", err
	case kind == LibResub:
		return Tf("Resubscribed to %s · Steam is downloading it", what), nil
	}
	return Tf("Unsubscribed from %s · Steam deletes the folder", what), nil
}

// SteamPages is the answer when Steam is out of reach (16 §2.9): the Workshop pages to open
// and what to say; nil for any other error.
func SteamPages(kind string, err error) *OpenPages {
	var u *app.SteamUnavailable
	if !errors.As(err, &u) {
		return nil
	}
	msg := Tf("Couldn't reach Steam (%s). The Workshop page is open: unsubscribe there", u.Why)
	if kind == LibResub {
		msg = Tf("Couldn't reach Steam (%s). The Workshop page is open: resubscribe there", u.Why)
	}
	return &OpenPages{Msg: msg, URLs: u.URLs}
}

// SteamAction is the Steam client's action for a Mod library op.
func SteamAction(kind string) string {
	if kind == LibResub {
		return steamworks.Resubscribe
	}
	return steamworks.Unsubscribe
}

func idsOfRefs(st *app.LoadoutState, refs []string) []string {
	var out []string
	for _, r := range refs {
		if m, err := st.Ix.ResolveOne(r); err == nil {
			out = append(out, m.ID)
		}
	}
	return out
}

// SetModNote sets a mod's own note (`n` in the editor, 16 §3.5; the note on the Lineage,
// `archo note <ref>`); "" clears it.
func SetModNote(a *app.App, ref, text string) (string, error) {
	ix, err := a.Index()
	if err != nil {
		return "", err
	}
	m, err := ix.ResolveOne(ref)
	if err != nil {
		return "", err
	}
	if err := a.SetNote(ref, text); err != nil {
		return "", err
	}
	name := m.DisplayName()
	if strings.TrimSpace(text) == "" {
		return Tf("Cleared the note of %s", name), nil
	}
	return Tf("Saved the note of %s", name), nil
}

// LibDoes reports whether LibDo runs op kind (the plan ops, disable in every list, the version and
// disk ops); the rest are the interface's own (a page, a folder, a note, a position).
func LibDoes(kind string) bool {
	kind, _ = splitKind(kind)
	switch kind {
	case OpSubCheck, OpSubPage, OpSeparate, LibUnsub, LibResub, OpPackSub, LibRemove, OpAdd, OpEnable, OpTakeOut, OpDisable, OpPutBack, OpStage, OpUse, OpSwap:
		return true
	}
	return libConfirm[kind]
}

// LibCopy is one copy's row (its note and ops, as Mod library shows them), found by instance
// id or ref: the plan editor's details draw it like Mod library's (16 §2.9, §4.1). nil when
// the library does not have it.
func LibCopy(lib *app.Library, ref string) *LibInstRow {
	for _, l := range lib.Lineages {
		for _, i := range l.All() {
			if i.Ref == ref || i.Mod != nil && i.Mod.ID == ref {
				r := libInst(lib, l, i)
				return &r
			}
		}
	}
	return nil
}

// replaceAt is the replace line of a copy refresh: the target, its file count and size.
func replaceAt(target string, files int, size string) string {
	if files == 1 {
		return Tf("Replace at: %s (%d file, %s)", target, files, size)
	}
	return Tf("Replace at: %s (%d files, %s)", target, files, size)
}
