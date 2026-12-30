package view

import (
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/identity"
	"github.com/ToumanLin/RimArcho/internal/langpack"
	"github.com/ToumanLin/RimArcho/internal/render"
	"github.com/ToumanLin/RimArcho/internal/store"
	"github.com/ToumanLin/RimArcho/internal/subscribe"
)

// The detail's one field list (16 §4.1, §2.9): the plan editor's detail and a copy's
// detail on Mod library show the same list, one row per field. In the window a value copies
// itself when clicked ("copied"); Act is the row's own button.

// Field kinds.
const (
	FieldID        = "id"
	FieldPackage   = "package"
	FieldPath      = "path"
	FieldWorkshop  = "workshop"
	FieldTags      = "tags"
	FieldAlias     = "alias"
	FieldNote      = "note"
	FieldState     = "state"
	FieldUsed      = "used"
	FieldSize      = "size"
	FieldVersions  = "versions"
	FieldUpdated   = "updated"
	FieldPlayed    = "played"
	FieldTextures  = "textures" // Texture optimisation: the DDS RimArcho wrote (Mod library)
	FieldLanguages = "languages"
	FieldDeps      = "deps"
	FieldConflicts = "conflicts"
	FieldSettings  = "settings" // the Mod's settings files; the act opens Mod library › Mod settings
	// FieldLinked is another manager's link that brings the Mod into the game (RimCrow
	// `_Link_<id>`): not a copy, so a line of the Mod's details (04 §5, 16 §2.9)
	FieldLinked = "linked"
	// FieldTranslation is a Mod's translation facts for the game's language (05 §5.8): the
	// Mods a pack translates, or where a Mod's language comes from; FieldTranslationNote a
	// line about it
	FieldTranslation     = "translation"
	FieldTranslationNote = "translation-note"
)

// Field acts: what the row's button does.
const (
	ActFolder = "folder" // open the location
	ActURL    = "url"    // open the page
	ActSteam  = "steam"  // Steam client page
	ActTags   = "tags"   // edit (the tag bar)
	ActLinked = "linked" // open the folder holding Target's link and say whose it is (OpLinked)
	// ActSettings opens Mod library › Mod settings at Target's files (16 §2.9)
	ActSettings = "settings"
	// Translation packs (05 §5.8): Target is the Mod. Yes: it is a pack of Arg (a
	// translates rule); no: it is not one (an ignore rule); undo: remove rule Arg; point:
	// choose the Mod it translates (the rule form; Arg is the Mod's name).
	ActPackYes   = "pack-yes"
	ActPackNo    = "pack-no"
	ActPackUndo  = "pack-undo"
	ActPackPoint = "pack-point"
)

// Field is one row of the field list.
type Field struct {
	Kind  string `json:"kind"`
	Label string `json:"label"`
	// Value is what the row shows and what a click copies; List the parts of a list value
	// (tags, languages), Items the mods of deps / conflicts with their state.
	Value   string        `json:"value"`
	List    []string      `json:"list,omitempty"`
	Items   []Dep         `json:"items,omitempty"`
	Act     string        `json:"act,omitempty"`
	ActAt   string        `json:"actLabel,omitempty"`
	URL     string        `json:"url,omitempty"`
	Extra   string        `json:"extra,omitempty"`  // the alias's original name
	Target  string        `json:"target,omitempty"` // the instance ActSettings opens; the tags' Mod (its ref)
	Actions []FieldAction `json:"actions,omitempty"`
	// Auto are the tags row's suggested tags (07 §6.1), after the player's tags.
	Auto []AutoTagView `json:"auto,omitempty"`
}

// tagsField is a Mod's tags row: its tags, then its suggested tags.
func tagsField(st *app.LoadoutState, mod *store.Mod) Field {
	f := Field{Kind: FieldTags, Label: T("Tags"), Value: strings.Join(mod.Tags, "  "), List: mod.Tags, Act: ActTags, ActAt: T("Edit")}
	if st != nil && st.Ix != nil {
		f.Target = st.Ix.Ref(mod.ID)
		f.Auto = AutoTagViews(st.Ix, st.Ix.AutoTagsFor(mod.ID))
	}
	return f
}

// FieldAction is an additional button beside a field's primary action.
type FieldAction struct {
	Act   string `json:"act"`
	Label string `json:"label"`
	Arg   string `json:"arg,omitempty"`
}

func workshopField(id string) Field {
	return Field{Kind: FieldWorkshop, Label: T("Workshop"), Value: id,
		Act: ActURL, ActAt: T("Web page"), URL: WorkshopURL(id),
		Actions: []FieldAction{{Act: ActSteam, Label: T("Steam page")}}}
}

// ModFields: Archo ID, package, location [open], Workshop [open], tags [edit], alias and
// note when set, languages, dependencies, conflicts (16 §4.1).
func ModFields(a *app.App, st *app.LoadoutState, mod *store.Mod, d *DetailData) []Field {
	fs := headFields(st, mod)
	var sub *subscribe.Record
	if a != nil {
		sub = a.SubscriptionOf(mod)
	}
	fs = appendSubscriptionFields(fs, sub, copyModVersion(mod, d))
	// The size of the files the last scan read, as on Mod library's detail (same rule as app.Library).
	if mod.SnapID != 0 && (mod.FileCount > 0 || mod.TotalSize > 0) {
		fs = append(fs, Field{Kind: FieldSize, Label: T("Size"), Value: render.Size(mod.TotalSize)})
	}
	if f := securityField(a, st, mod); f != nil {
		fs = append(fs, *f) // what its code can do (05 §5.7)
	}
	fs = append(fs, tagsField(st, mod))
	if mod.Alias != "" {
		fs = append(fs, AliasField(mod))
	}
	if mod.Note != "" {
		fs = append(fs, Field{Kind: FieldNote, Label: T("Note"), Value: mod.Note})
	}
	return append(fs, tailFields(a, st, mod, d)...)
}

// Use only this copy's About.xml, never its lineage or supported game versions.
func copyModVersion(mod *store.Mod, d *DetailData) string {
	if mod == nil {
		return ""
	}
	if d != nil && d.ID == mod.ID && d.ID != "" {
		return strings.TrimSpace(d.Decl.ModVersion)
	}
	return strings.TrimSpace(mod.Decl().ModVersion)
}

// AliasField is the saved alias and About.xml name in Mod details (16 §4.1).
func AliasField(mod *store.Mod) Field {
	return Field{Kind: FieldAlias, Label: T("Alias"), Value: mod.Alias, Extra: mod.Name}
}

func headFields(st *app.LoadoutState, mod *store.Mod) []Field {
	ref := mod.ID
	if st != nil {
		ref = st.Ix.Ref(mod.ID)
	}
	fs := []Field{{Kind: FieldID, Label: T("Archo ID"), Value: ref}}
	if mod.PackageID != "" {
		fs = append(fs, Field{Kind: FieldPackage, Label: T("Package"), Value: mod.PackageID})
	}
	if st != nil && mod.Status == identity.Live {
		if p := st.Ix.ModDir(mod); p != "" {
			fs = append(fs, Field{Kind: FieldPath, Label: T("Path"), Value: p, Act: ActFolder, ActAt: T("Location")})
		}
	}
	if ws := mod.WorkshopID(); IsNumber(ws) {
		fs = append(fs, workshopField(ws))
	}
	return fs
}

// tailFields: settings files, languages, dependencies, conflicts.
func tailFields(a *app.App, st *app.LoadoutState, mod *store.Mod, d *DetailData) []Field {
	var fs []Field
	if st != nil {
		if n, ok := app.StoredSettingsOf(st, mod); ok {
			fs = append(fs, Field{Kind: FieldSettings, Label: T("Mod options"), Value: Tf("%d stored values", n),
				Act: ActSettings, ActAt: T("Open"), Target: mod.ID})
		}
	}
	if a != nil && mod.SnapID != 0 {
		if ls, err := a.Store.Languages(mod.SnapID); err == nil && len(ls) > 0 {
			ls = languageNames(ls)
			fs = append(fs, Field{Kind: FieldLanguages, Label: T("Languages"), Value: strings.Join(ls, "  "), List: ls})
		}
	}
	if a != nil && st != nil {
		fs = append(fs, TranslationFields(a, st, mod, d)...)
	}
	if deps := Deps(a, st, d); len(deps) > 0 {
		fs = append(fs, Field{Kind: FieldDeps, Label: T("Requires"), Value: depNames(deps), Items: deps})
	}
	if cs := Conflicts(a, st, mod, d); len(cs) > 0 {
		fs = append(fs, Field{Kind: FieldConflicts, Label: T("Conflicts with"), Value: depNames(cs), Items: cs})
	}
	return fs
}

func depNames(ds []Dep) string {
	names := make([]string, len(ds))
	for i, x := range ds {
		names[i] = x.Name
	}
	return strings.Join(names, "  ")
}

// Conflicts: the declared incompatibilities (plus the current version's), each once, with
// the state of the mod named: enabled (a clash), installed but not enabled, or not here.
func Conflicts(a *app.App, st *app.LoadoutState, mod *store.Mod, d *DetailData) []Dep {
	if d == nil || st == nil {
		return nil
	}
	seen := map[string]bool{}
	var out []Dep
	for _, p := range d.Decl.IncompatibleFor(st.GameMM()) {
		p = strings.ToLower(strings.TrimSpace(p))
		if p == "" || seen[p] {
			continue
		}
		seen[p] = true
		x := Dep{Name: p, State: DepMissing}
		var on *store.Mod
		for _, m := range st.Ix.Mods {
			if m.PackageID != p || m.Status != identity.Live {
				continue
			}
			if x.State == DepMissing {
				x = Dep{Name: m.DisplayName(), State: DepDisabled}
			}
			if st.List.Index(m.ID) >= 0 {
				x, on = Dep{Name: m.DisplayName(), State: DepEnabled}, m
			}
		}
		// both enabled: a third enabled Mod may make them work together (05 §4.3)
		if on != nil && a != nil && mod != nil && st.List.Index(mod.ID) >= 0 {
			if bs, err := a.IncompatBridges(st, mod, on); err == nil && len(bs) > 0 {
				x.By = bs[0].Mod.DisplayName()
			}
		}
		out = append(out, x)
	}
	return out
}

// LibFields is a copy's field list on Mod library: the editor's fields with the library's in
// between (state, used in, size, versions, update date, last played). The note is above
// the list (CopyNote), not a row.
func LibFields(a *app.App, lib *app.Library, i *app.LibInstance, d *DetailData) []Field {
	st := lib.St
	var fs []Field
	if i.Mod != nil {
		fs = headFields(st, i.Mod)
		fs = append(fs, tagsField(st, i.Mod))
	} else if IsNumber(i.WorkshopID) {
		fs = append(fs, workshopField(i.WorkshopID))
	}
	var states []string
	version := strings.TrimSpace(i.ModVersion)
	if version == "" {
		version = copyModVersion(i.Mod, d)
	}
	fs = appendSubscriptionFields(fs, i.Subscription, version)
	for _, s := range i.States {
		states = append(states, LibStateText(s, lib.GameMM))
	}
	add := func(kind, label, v string, list []string) {
		if v != "" {
			fs = append(fs, Field{Kind: kind, Label: label, Value: v, List: list})
		}
	}
	add(FieldState, T("State"), strings.Join(states, "  "), states)
	var uses []string
	for _, u := range i.UsedIn {
		uses = append(uses, libUseText(u.Value()))
	}
	add(FieldUsed, T("Used in"), strings.Join(uses, "  "), uses)
	if i.Sized {
		add(FieldSize, T("Size"), render.Size(i.Bytes), nil)
	}
	if i.Mod != nil {
		if f := securityField(a, st, i.Mod); f != nil {
			fs = append(fs, *f) // what its code can do, and the report (05 §5.7, 16 §4.5)
		}
	}
	add(FieldVersions, T("Supported versions"), strings.Join(i.Versions, " "), nil)
	if !i.Updated.IsZero() {
		add(FieldUpdated, T("Update date"), LongDate(i.Updated), nil)
	}
	if !i.Played.IsZero() {
		add(FieldPlayed, T("Last played"), LongDate(i.Played), nil)
	}
	add(FieldTextures, T("Textures"), TextureField(i), nil)
	fs = append(fs, LinkedFields(lib, i)...)
	if i.Mod != nil {
		fs = append(fs, tailFields(a, st, i.Mod, d)...)
	}
	return fs
}

// LinkedFields are the other managers' links that bring i's Mod into the game: the ones
// folded out of its copies (LibLineage.Linked) and i itself when it is one. Each says who
// made it and offers to show where it is; RimArcho never removes it (09 §3).
func LinkedFields(lib *app.Library, i *app.LibInstance) []Field {
	var links []*app.LibInstance
	if i.Link != "" {
		links = append(links, i)
	}
	if i.Mod != nil {
		for _, l := range lib.Lineages {
			if slices.Contains(l.All(), i) {
				for _, x := range l.Linked {
					if x != i {
						links = append(links, x)
					}
				}
				break
			}
		}
	}
	var fs []Field
	for _, x := range links {
		if x.Mod == nil {
			continue
		}
		who := x.LinkedBy
		if who == "" {
			who = T("Another tool")
		}
		// the lists load the link, not the copy beside it: say where it is used
		v := who + "  " + filepath.Base(x.Link)
		if x != i && len(x.UsedIn) > 0 {
			var uses []string
			for _, u := range x.UsedIn {
				uses = append(uses, libUseText(u.Value()))
			}
			v += "  " + T("Used in") + " " + strings.Join(uses, "  ")
		}
		fs = append(fs, Field{Kind: FieldLinked, Label: T("Linked into the game"), Value: v,
			Extra: "→ " + x.Path, Act: ActLinked, ActAt: T("Show location"), Target: x.Mod.ID})
	}
	return fs
}

// LongDate is a localized date with the year, such as Oct 21, 2026.
func LongDate(t time.Time) string {
	t = t.Local()
	if layout, ok := localeFormat("@date.long"); ok {
		return t.Format(layout)
	}
	return t.Format("Jan 2, 2006")
}

// languageNames shows language folders as their languages in the interface language
// ("ChineseSimplified" → "Chinese (Simplified)"), each once; a folder that is none of the
// game's languages keeps its name.
func languageNames(folders []string) []string {
	var out []string
	for _, f := range folders {
		n := f
		if en := langpack.Name(f); en != "" {
			n = T(en)
		}
		if !slices.Contains(out, n) {
			out = append(out, n)
		}
	}
	return out
}
