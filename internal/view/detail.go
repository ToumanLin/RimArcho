package view

import (
	"fmt"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/bbcode"
	"github.com/ToumanLin/RimArcho/internal/cmds"
	"github.com/ToumanLin/RimArcho/internal/env"
	"github.com/ToumanLin/RimArcho/internal/identity"
	"github.com/ToumanLin/RimArcho/internal/order"
	"github.com/ToumanLin/RimArcho/internal/scan"
	"github.com/ToumanLin/RimArcho/internal/source"
	"github.com/ToumanLin/RimArcho/internal/store"
)

// Details (16 §4): who the mod is, its problems, the facts a player uses (package id,
// version, Workshop page, tags, alias, note, dependencies), the description, its history,
// and the full detail's sub-sections (16 §4.2). Each interface lays these out itself.

// DetailData is what the detail shows for one mod beyond its row, loaded off the input path.
type DetailData struct {
	ID       string
	Decl     scan.Decl
	Desc     *app.Description
	About    []bbcode.Block
	Workshop []bbcode.Block
	// Page: a subscription's page text (Desc.Page), laid out
	Page      []bbcode.Block
	Events    []*store.Event // the mod's change events, oldest first
	PackFetch bool           // window should update pack metadata after cursor rest
	Fetching  bool           // the Workshop page is being fetched
	Version   *Reason
	// Packs are the Workshop translation packs for a Mod that lacks the language, best
	// first (05 §5.8); read with the network when the details may fetch.
	Packs []app.PackOffer
	// Behind is "3 updates behind" for a copy that misses Workshop updates (GitHub #80;
	// BehindText), "" when it does not or the count is unknown; the TUI's detail shows it
	// (the window asks for it apart, with its change notes).
	Behind string
}

func descriptionBlocks(src string) []bbcode.Block {
	return bbcode.ParseWithCellImage(src, "["+T("image")+"]")
}

// LoadDetail reads the declaration, About.xml and the cached Workshop text; fetch allows
// the network (16 §4.3 item 3), refresh ignores the cache.
func LoadDetail(a *app.App, ix *app.Index, mod *store.Mod, fetch, refresh bool) *DetailData {
	return loadDetail(a, ix, mod, fetch, refresh, false)
}

// LoadWindowDetail uses the existing post-rest Detail promise as the refresh
// notification. Keep the cache-only first paint visible until both revisions
// (default and localized) and the pack ranking are ready. The window guards
// that reply by selection and environment and reads Behind independently.
func LoadWindowDetail(a *app.App, ix *app.Index, mod *store.Mod, fetch, refresh bool) *DetailData {
	return loadDetail(a, ix, mod, fetch, refresh, true)
}

func loadDetail(a *app.App, ix *app.Index, mod *store.Mod, fetch, refresh, window bool) *DetailData {
	d := &DetailData{ID: mod.ID, Decl: mod.Decl()}
	if st, err := a.Loadout(); err == nil {
		d.Version, _ = VersionReason(a, st, mod)
	}
	if window {
		d.Desc = a.DescribeOnce(ix, mod, fetch, refresh)
		d.Packs, d.PackFetch = a.WindowPackOffers(ix, mod, fetch)
	} else {
		d.Desc = a.Describe(ix, mod, fetch, refresh)
		d.Packs, _ = a.PackOffers(ix, mod, fetch)
		if b, err := a.BehindOf(mod.ID, fetch); err == nil && b.Shown() {
			d.Behind = BehindText(b)
		}
	}
	d.About, d.Workshop = descriptionBlocks(d.Desc.About), descriptionBlocks(d.Desc.Workshop)
	if d.Desc.Page != "" {
		d.Page = descriptionBlocks(d.Desc.Page)
	}
	d.Events, _ = a.Store.Events(store.EventFilter{EnvID: ix.Env.GameID, InstanceIDs: []string{mod.ID}})
	return d
}

// PageTitle heads a subscription's page text (16 §4.3): whose page it is.
func PageTitle(from string) string {
	switch from {
	case "loverslab":
		return T("Description / LoversLab page")
	case "readme":
		return T("Description / README")
	}
	return T("Description / Mod page")
}

// HeaderFacts: the source, the supported versions and where the mod is (number N, staged,
// not enabled), for the line under the name.
func HeaderFacts(mod *store.Mod, pos int, staged bool) []string {
	facts := []string{SourceText(mod)}
	if mod.Kind != source.Official {
		if v := strings.Fields(mod.SupportedVersions); len(v) > 0 {
			facts = append(facts, T("Supports")+" "+strings.Join(v, " "))
		}
	}
	switch {
	case pos > 0:
		// enabled: the list shows where (16 §2.5); the number was a word to decode
	case staged:
		facts = append(facts, T("Staged"))
	default:
		facts = append(facts, T("Not enabled"))
	}
	return facts
}

// UnloadableWhy says why the game cannot load a mod, one cause each (GitHub #59): a pinned
// workshop copy names the copy the game uses instead (09 §5), a losing duplicate the copy
// that wins.
func UnloadableWhy(st *app.LoadoutState, mod *store.Mod) string {
	cause, winner := unloadableCause(st, mod)
	switch cause {
	case app.CauseGone:
		return T("Its folder is gone")
	case app.CauseAboutRenamed:
		if st != nil {
			if h := st.HiddenOf(mod.ID); h != nil && h.Kind == app.HiddenPinned {
				return Tf("Backup version: the game uses %s", h.Copy.DisplayName())
			}
		}
		return T("About.xml is renamed")
	case app.CauseUnsubscribed:
		return T("No longer subscribed")
	case app.CauseNotInSubscriptions:
		return T("Not in Steam's subscription list")
	case app.CauseNotRead:
		return T("The game does not read this folder")
	case app.CauseDuplicate:
		if w := st.Ix.ByID[winner]; w != nil {
			return Tf("%s loads instead (same package id)", w.DisplayName())
		}
		return T("Another copy loads instead (same package id)")
	}
	return T("The game can't load it")
}

// unloadableFragment is UnloadableWhy after ": " (Fragment), keeping the name of the copy
// that loads instead.
func unloadableFragment(st *app.LoadoutState, mod *store.Mod) string {
	if c, _ := unloadableCause(st, mod); c == app.CauseDuplicate {
		return UnloadableWhy(st, mod)
	}
	return Fragment(UnloadableWhy(st, mod))
}

// unloadableCause is app.UnloadableCause, or without a loadout state the causes the mod
// itself records.
func unloadableCause(st *app.LoadoutState, mod *store.Mod) (cause, winner string) {
	if st != nil && st.Reg != nil {
		return app.UnloadableCause(st, mod)
	}
	switch {
	case mod.Status != identity.Live:
		return app.CauseGone, ""
	case mod.Unloadable != "":
		return app.CauseAboutRenamed, ""
	case mod.Residue && mod.ResidueUnconfirmed:
		return app.CauseNotInSubscriptions, ""
	case mod.Residue:
		return app.CauseUnsubscribed, ""
	}
	return "", ""
}

// UnloadableNext is what the player can do about a Mod the game cannot load, one short step
// by its cause ("" when there is none). A Workshop folder Steam's manifest does not list yet
// is most often a fresh subscription Steam has not finished (the dimmed "new" rows of a
// 1.1.11 report): resubscribing changes nothing, the download and a rescan do.
func UnloadableNext(st *app.LoadoutState, mod *store.Mod) string {
	cause, winner := unloadableCause(st, mod)
	switch cause {
	case app.CauseGone:
		return T("Rescan to update the list")
	case app.CauseAboutRenamed:
		if st != nil {
			if h := st.HiddenOf(mod.ID); h != nil && h.Kind == app.HiddenPinned {
				return T("To use this copy, switch back to the Workshop version in the mod library")
			}
		}
		return T("Unhide it in the mod library to load it")
	case app.CauseUnsubscribed:
		return T("Just subscribed? Steam may still be downloading it. Let the download finish, then rescan.")
	case app.CauseNotInSubscriptions:
		return T("Steam may still be downloading it. Start Steam, let the download finish, then rescan.")
	case app.CauseNotRead:
		return T("Link or copy it into Mods/ first")
	case app.CauseDuplicate:
		// another Workshop Mod with this package ID: the game loads it, enabled or not (05 §4.3)
		if w := st.Ix.ByID[winner]; w != nil && w.LineageID != mod.LineageID && IsNumber(w.WorkshopID()) && w.Kind.WorkshopLike() {
			return Tf("Unsubscribe from %s", ModWhere(w))
		}
		return T("Disable the other copy first, or use this copy in its place")
	}
	return ""
}

// EnableRefusal is what enabling a Mod the game cannot load says (the status line, the TUI,
// a batch's left-out line): the Mod, why, and what to do, in the player's language; "" when
// the game can load it.
func EnableRefusal(st *app.LoadoutState, mod *store.Mod) string {
	if c, _ := unloadableCause(st, mod); c == "" {
		return ""
	}
	s := Tf("Can't enable %s: %s", mod.DisplayName(), unloadableFragment(st, mod))
	if next := UnloadableNext(st, mod); next != "" {
		s += "  " + next
	}
	return s
}

// Fact kinds the interfaces decorate (a key hint, a button).
const (
	FactPackage  = "package"
	FactVersion  = "version"
	FactWorkshop = "workshop"
	FactTags     = "tags" // Value empty: no tags
	FactAlias    = "alias"
	FactNote     = "note"
)

// Fact is one labelled fact of the detail.
type Fact struct {
	Kind  string   `json:"kind"`
	Label string   `json:"label"`
	Value string   `json:"value"`
	Extra string   `json:"extra,omitempty"` // the alias's original name
	List  []string `json:"list,omitempty"`  // tags
}

// Facts: package, version, Workshop id, tags, alias, note (16 §4.1).
func Facts(mod *store.Mod, d *DetailData) []Fact {
	fs := []Fact{{Kind: FactPackage, Label: T("Package"), Value: mod.PackageID}}
	if d != nil && d.Decl.ModVersion != "" {
		fs = append(fs, Fact{Kind: FactVersion, Label: T("Version"), Value: d.Decl.ModVersion})
	}
	if ws := mod.WorkshopID(); IsNumber(ws) {
		fs = append(fs, Fact{Kind: FactWorkshop, Label: T("Workshop"), Value: ws})
	}
	fs = append(fs, Fact{Kind: FactTags, Label: T("Tags"), Value: strings.Join(mod.Tags, "  "), List: mod.Tags})
	if mod.Alias != "" {
		fs = append(fs, Fact{Kind: FactAlias, Label: T("Alias"), Value: mod.Alias, Extra: mod.Name})
	}
	if mod.Note != "" {
		fs = append(fs, Fact{Kind: FactNote, Label: T("Note"), Value: mod.Note})
	}
	return fs
}

// WorkshopURL is the Workshop page of an item id.
func WorkshopURL(id string) string {
	return "https://steamcommunity.com/sharedfiles/filedetails/?id=" + id
}

// WorkshopSteamURL opens the item inside the Steam client, as RimCrow does.
func WorkshopSteamURL(id string) string {
	return "steam://url/CommunityFilePage/" + id
}

// IsNumber: s is a non-empty string of digits.
func IsNumber(s string) bool {
	for _, r := range s {
		if r < '0' || r > '9' {
			return false
		}
	}
	return s != ""
}

// Dependency states.
const (
	DepEnabled  = "enabled"
	DepDisabled = "disabled" // installed, not enabled
	DepMissing  = "missing"  // not installed
	// DepAvailable: a translation pack on the Workshop, not installed (05 §5.8)
	DepAvailable = "available"
)

// Dep is one declared dependency with its state. For is set when another enabled mod meets
// the dependency in its place (Name): the declared name.
type Dep struct {
	Name  string `json:"name"`
	State string `json:"state"`
	For   string `json:"for,omitempty"`
	// By: an enabled conflict that this enabled Mod makes work together (it names both in
	// its About.xml, 05 §4.3 incompat.bridged); the row is fine, not a problem.
	By string `json:"by,omitempty"`
	// Count: a Workshop translation pack's subscribers (DepAvailable, 05 §5.8); 0 unknown.
	Count int `json:"count,omitempty"`
}

// Deps: the declared dependencies (plus the current version's), each once, with their
// state (16 §4.1). A dependency met by an alternative or a replacement shows that mod, enabled.
func Deps(a *app.App, st *app.LoadoutState, d *DetailData) []Dep {
	if d == nil || st == nil {
		return nil
	}
	seen := map[string]bool{}
	var pkgs []scan.Dependency
	for _, x := range d.Decl.DependenciesFor(st.GameMM()) {
		p := strings.ToLower(x.PackageID)
		if p == "" || seen[p] {
			continue
		}
		seen[p] = true
		pkgs = append(pkgs, x)
	}
	var out []Dep
	for _, x := range pkgs {
		p := strings.ToLower(x.PackageID)
		var inst []*store.Mod
		for _, mod := range st.Ix.Mods {
			if mod.PackageID == p && mod.Status == identity.Live {
				inst = append(inst, mod)
			}
		}
		name := x.DisplayName
		if name == "" {
			name = p
		}
		enabled := false
		for _, mod := range inst {
			if st.List.Index(mod.ID) >= 0 {
				enabled, name = true, mod.DisplayName()
			}
		}
		var standIn *store.Mod
		if !enabled && a != nil {
			standIn, _ = a.DependencyStandIn(st, x)
		}
		switch {
		case enabled:
			out = append(out, Dep{Name: name, State: DepEnabled})
		case standIn != nil:
			if len(inst) > 0 {
				name = inst[0].DisplayName()
			}
			out = append(out, Dep{Name: standIn.DisplayName(), State: DepEnabled, For: name})
		case len(inst) > 0:
			out = append(out, Dep{Name: inst[0].DisplayName(), State: DepDisabled})
		default:
			out = append(out, Dep{Name: name, State: DepMissing})
		}
	}
	return out
}

// WantsFetch: the details lack the Workshop page or its translation into the interface's
// language, which the windows fetch once the cursor has rested (16 §4.3 items 3, 7).
func WantsFetch(d *DetailData) bool {
	st := d.Desc.WorkshopState
	return st == "not cached" || st == app.TranslationNotCached
}

// DescNote is the faint note after the description heading: the Workshop page's state.
func DescNote(d *DetailData) string {
	switch st := d.Desc.WorkshopState; {
	case d.Fetching && WantsFetch(d):
		return T("Fetching the Workshop page…")
	case WantsFetch(d):
		return T("Workshop page loads in a moment")
	case st == "offline":
		return T("Offline (workshop.fetch)")
	case st != "" && st != "fetched" && st != "cached":
		return T("Workshop page: ") + steamText(st)
	case d.Desc.WorkshopLangState != "":
		return T("Workshop page: ") + steamText(d.Desc.WorkshopLangState)
	}
	return ""
}

// EventText is a change event in words.
func EventText(kind string) string {
	switch kind {
	case identity.EvDiscovered:
		return T("first seen")
	case identity.EvUpdated:
		return T("updated")
	case identity.EvMoved:
		return T("moved")
	case identity.EvCopied:
		return T("Copied")
	case identity.EvDisappeared:
		return T("gone")
	case identity.EvReappeared:
		return T("reappeared")
	case identity.EvPackageIDChanged:
		return T("package id changed")
	case identity.EvRenamed:
		return T("renamed")
	case identity.EvAuthorChanged:
		return T("author changed")
	case identity.EvVersionSupport:
		return T("Supported versions changed")
	case identity.EvDependencies:
		return T("dependencies changed")
	case identity.EvLoadRules:
		return T("load order rules changed")
	}
	return kind
}

// HistoryLine: the one-line history, the three newest events (16 §4.1).
func HistoryLine(evs []*store.Event) string {
	var parts []string
	for i := len(evs) - 1; i >= 0 && len(parts) < 3; i-- {
		parts = append(parts, ShortDate(evs[i].ScanTime)+" "+EventText(evs[i].Kind))
	}
	return strings.Join(parts, "  ")
}

// HasUpdate: the events hold an update (its change notes can exist, 16 §2.9).
func HasUpdate(evs []*store.Event) bool {
	for _, e := range evs {
		if e.Kind == "updated" {
			return true
		}
	}
	return false
}

// ---- the full detail's sub-sections (16 §4.2) ----

// PathText keeps the displayed relative name separate from the full copy target.
type PathText struct {
	Text string `json:"text"`
	Path string `json:"path"`
}

// Section is one sub-section of the full detail.
type Section struct {
	Title string     `json:"title"`
	Count int        `json:"count"` // -1: no count
	Lines []string   `json:"lines"` // indented text lines
	Paths []PathText `json:"paths,omitempty"`
	// Note says where muted lines come from: a Mod outside the list shows its earlier
	// analysis (16 §4.1), "from an earlier analysis in Raid night".
	Note  string `json:"note,omitempty"`
	Muted bool   `json:"muted,omitempty"`
}

var sectionFileRe = regexp.MustCompile(`^([^:\n]+\.xml):[0-9]+`)
var sectionFactsRe = regexp.MustCompile(` {2,}`)

var countRe = regexp.MustCompile(`(?:defs|harmony|patches): (\d+)`)

// Sections: Defs, patches, Harmony (the read-only command text), rules and the full
// history of a mod.
func Sections(a *app.App, ix *app.Index, mod *store.Mod) []Section {
	ref := ix.Ref(mod.ID)
	var out []Section
	run := func(title string, argv ...string) {
		text, _ := cmds.Execute(a, argv)
		ls := strings.Split(strings.TrimRight(text, "\n"), "\n")
		sec := Section{Title: title, Count: -1}
		seenPaths := map[string]bool{}
		if len(ls) > 0 {
			if mt := countRe.FindStringSubmatch(ls[0]); mt != nil {
				fmt.Sscan(mt[1], &sec.Count)
			}
			if strings.HasPrefix(ls[0], "#") { // "#ref Name  defs: N": the title says it
				ls = ls[1:]
			}
		}
		for i, l := range ls {
			t := strings.TrimSpace(l)
			if t == "list:" || t == "next:" || strings.HasPrefix(t, "archo ") {
				continue
			}
			if strings.HasSuffix(t, ":") && (i+1 == len(ls) || indentOf(ls[i+1]) <= indentOf(l)) {
				continue // a heading with nothing under it
			}
			sec.Lines = append(sec.Lines, l)
			// These command rows render XML filenames followed by a line number.
			// They are relative to the mod, unlike the path field in its overview.
			for _, fact := range sectionFactsRe.Split(l, -1) {
				match := sectionFileRe.FindStringSubmatch(strings.TrimSpace(fact))
				if match == nil || seenPaths[match[1]] {
					continue
				}
				file := match[1]
				seenPaths[file] = true
				full := file
				if !filepath.IsAbs(file) {
					full = filepath.Join(ix.ModDir(mod), filepath.FromSlash(file))
				}
				sec.Paths = append(sec.Paths, PathText{Text: file, Path: full})
			}
		}
		if title == "Harmony" {
			asms, _ := a.Store.Assemblies(mod.ID)
			for _, asm := range asms {
				if asm.File != "" {
					sec.Paths = append(sec.Paths, PathText{Text: asm.File, Path: filepath.Join(ix.ModDir(mod), filepath.FromSlash(asm.File))})
				}
			}
		}
		out = append(out, sec)
	}
	run(T("Defs"), "def", "--mod", ref)
	run(T("patches"), "patches", "--mod", ref)
	run("Harmony", "harmony", "--mod", ref, "--list-only")
	earlierAnalysis(a, mod, &out[len(out)-1])
	out = append(out, rulesSection(a, ix, mod), historySection(a, ix, mod.ID))
	return out
}

// earlierAnalysis marks the Harmony section of a Mod outside the list that shows the stored
// facts of an earlier analysis (harmony --list-only, never a DLL read): muted, without a
// count, its scope line replaced by a short note naming the lists that have the Mod.
func earlierAnalysis(a *app.App, mod *store.Mod, sec *Section) {
	scope := -1
	for i, l := range sec.Lines {
		if strings.HasPrefix(strings.TrimSpace(l), "scope: not in the current list: from an earlier analysis") {
			scope = i
			break
		}
	}
	if scope < 0 {
		return
	}
	sec.Lines = append(sec.Lines[:scope:scope], sec.Lines[scope+1:]...)
	sec.Count, sec.Muted = -1, true
	sec.Note = T("From an earlier analysis")
	if st, err := a.Loadout(); err == nil {
		if refs, _ := a.PlansUsing(st, mod.ID); len(refs) > 0 {
			names := make([]string, 0, 2)
			for _, r := range refs[:min(len(refs), 2)] {
				names = append(names, strings.TrimPrefix(r, "plan:"))
			}
			if len(refs) > 2 {
				names = append(names, "…")
			}
			sec.Note = Tf("From an earlier analysis in %s", strings.Join(names, ", "))
		}
	}
}

func indentOf(s string) int { return len(s) - len(strings.TrimLeft(s, " ")) }

// rulesSection: the order the mod declares in About.xml for the game's version and the
// player's rules that name it.
func rulesSection(a *app.App, ix *app.Index, mod *store.Mod) Section {
	sec := Section{Title: T("Rules"), Count: -1}
	d := mod.Decl()
	mm := env.MajorMinor(ix.Env.GameVersion)
	name := func(pkg string) string {
		for _, x := range ix.Mods {
			if x.PackageID == strings.ToLower(pkg) && x.Status == identity.Live {
				return x.DisplayName()
			}
		}
		return pkg
	}
	for _, g := range []struct {
		f    string
		pkgs []string
	}{
		{"Loads after %s (About.xml)", slices.Concat(d.LoadAfterFor(mm), d.ForceLoadAfter)},
		{"Loads before %s (About.xml)", slices.Concat(d.LoadBeforeFor(mm), d.ForceLoadBefore)},
		{"Incompatible with %s (About.xml)", d.IncompatibleFor(mm)},
	} {
		for _, p := range g.pkgs {
			sec.Lines = append(sec.Lines, "  "+Tf(g.f, name(p)))
		}
	}
	lin := func(l string) string {
		if p := ix.Lineages[l]; p != nil && ix.ByID[p.PrimaryID] != nil {
			return ix.ByID[p.PrimaryID].DisplayName()
		}
		if ms := ix.ByLineage[l]; len(ms) > 0 {
			return ms[0].DisplayName()
		}
		return "?"
	}
	rs, _ := a.Store.Rules(ix.Env.ID)
	for _, r := range rs {
		replaced := r.Kind == order.RuleReplaces && r.Target == strings.TrimSuffix(strings.ToLower(mod.PackageID), "_steam")
		if r.A != mod.LineageID && r.B != mod.LineageID && !replaced {
			continue
		}
		var l string
		switch r.Kind {
		case order.RuleReplaces:
			l = Tf("%s stands in for %s (your rule)", lin(r.A), PackageName(a, ix, r.Target))
		case order.RuleAfter:
			l = Tf("%s loads after %s (your rule)", lin(r.A), lin(r.B))
		case order.RuleBefore:
			l = Tf("%s loads before %s (your rule)", lin(r.A), lin(r.B))
		case order.RuleIncompatible:
			l = Tf("%s is incompatible with %s (your rule)", lin(r.A), lin(r.B))
		case order.RuleAttach:
			l = Tf("%s follows %s (user rule)", lin(r.A), lin(r.B))
		case order.RuleTranslates:
			l = Tf("%s translates %s (your rule)", lin(r.A), lin(r.B))
		case order.RuleTop:
			l = Tf("%s loads as early as it can (your rule)", lin(r.A))
		case order.RuleBottom:
			l = Tf("%s loads as late as it can (your rule)", lin(r.A))
		default:
			continue
		}
		if r.Note != "" {
			l += "  " + RuleNote(r.Note)
		}
		sec.Lines = append(sec.Lines, "  "+l)
	}
	if len(sec.Lines) == 0 {
		sec.Lines = []string{"  " + T("None")}
	}
	return sec
}

// historySection: every change event of the mod, newest first.
func historySection(a *app.App, ix *app.Index, id string) Section {
	sec := Section{Title: T("Full history"), Count: -1}
	evs, _ := a.Store.Events(store.EventFilter{EnvID: ix.Env.GameID, InstanceIDs: []string{id}})
	for i := len(evs) - 1; i >= 0; i-- {
		e := evs[i]
		l := "  " + e.ScanTime.Local().Format("2006-01-02 15:04") + "  " + EventText(e.Kind)
		if d := strings.TrimSpace(e.Detail); d != "" && e.Kind != identity.EvDiscovered {
			l += "  " + d
		}
		sec.Lines = append(sec.Lines, l)
	}
	sec.Count = len(evs)
	if len(evs) == 0 {
		sec.Lines = []string{"  " + T("None")}
	}
	return sec
}
