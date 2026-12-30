package view

import (
	"slices"
	"strings"

	"github.com/ToumanLin/RimArcho/internal/l10ndata"
)

// Places (16 §3.5): what the window's search finds besides commands, lists and Mods: every
// page of the sidebar, every group, section and row of Settings, and the sections of other
// pages that have a fixed place. Pages come from Nav and settings from SettingsPage, the data
// the window draws, so a new one is found without registering it.

// PageSection is a place on a page: the page's element with data-place "<Page>#<ID>".
type PageSection struct {
	Page, ID string
	Name     string // an interface text key
}

// PageSections are the fixed sections. The window's area() takes the same ids
// (gui.TestRule16SearchSections keeps both sides equal).
var PageSections = []PageSection{
	{PageNeeds, "updates", "Mod updates"},
	{PageNeeds, "save", "Your last save"},
	{PageNeeds, "memory", "Memory"},
	{PageNeeds, "lag", "What slows your game"},
	{PageTextures, "encoder", "Encoder"},
	{PageTextures, "now", "What is there"},
	{PageTextures, "convert", "What converting does"},
	{PageTextures, "game17", "Textures on RimWorld 1.7"},
	{PageTextures, "cache", "Game texture cache"},
	{PageEnv, "games", "Game installations"},
	{PageEnv, "configs", "Game configs"},
	{PageEnv, "details", "Details"},
	{PageReview, "colonies", "Colonies"},
	{PageReview, "mods", "Mods"},
	{PageReview, "details", "Details"},
	{PageReview, "saves", "In the saves"},
}

// commandPages: the page a command opens, when opening it is all the command does. The
// search shows such a command as the page: its name and where it is.
var commandPages = map[string]string{
	"needs": PageNeeds, "changes": PageChanges, "library": PageLibrary, "subscribe": PageSubscribe, "log": PageLog,
	"packs": PagePacks, "settings": PageSettings, "feedback": PageFeedback, "textures": PageTextures,
	"search-files": PageSearch, "mod-settings": PageModSettings, "tasks": PageTasks, "import": PageImport,
}

// PageFeedback is the Feedback page's ID.
const PageFeedback = "feedback"

// placeSep joins the levels of where a place is.
const placeSep = " › "

// PagePlaces are the pages: the sidebar's entries and sub-entries, then its foot.
func PagePlaces() []PalEntry {
	var out []PalEntry
	add := func(it NavItem, in string) {
		e := PalEntry{Kind: PalPlace, ID: it.ID, Name: it.Label, Where: in, Page: it.ID, Words: words(it.ID)}
		if in != "" {
			e.Words = append(e.Words, in)
		}
		out = append(out, e)
	}
	for _, g := range Nav(0, nil, nil) {
		for _, it := range g.Items {
			// an entry whose first sub-entry is its own page is that sub-entry
			if !slices.ContainsFunc(it.Kids, func(k NavItem) bool { return k.ID == it.ID }) {
				add(it, "")
			}
			for _, k := range it.Kids {
				add(k, it.Label)
			}
		}
	}
	for _, it := range []NavItem{{ID: PageFeedback, Label: T("Feedback")}, {ID: PageTasks, Label: T("Background tasks")}, {ID: PageSettings, Label: T("Settings")}} {
		add(it, "")
	}
	return out
}

// SectionPlaces are PageSections, each under its page.
func SectionPlaces() []PalEntry {
	pages := map[string]PalEntry{}
	for _, p := range PagePlaces() {
		pages[p.ID] = p
	}
	var out []PalEntry
	for _, s := range PageSections {
		p, id := pages[s.Page], s.Page+"#"+s.ID
		out = append(out, PalEntry{Kind: PalPlace, ID: id, Name: T(s.Name), Where: under(p.Where, p.Name), Page: s.Page, Words: words(id)})
	}
	return out
}

// SettingPlaces are the groups, sections and rows of Settings. A row's ID is what the page
// writes on it (data-setting-row).
func SettingPlaces(groups []SettingGroup) []PalEntry {
	root := T("Settings")
	var out []PalEntry
	add := func(id, name, in, key string) {
		out = append(out, PalEntry{Kind: PalPlace, ID: PageSettings + id, Name: name, Where: in, Page: PageSettings, Words: words(PageSettings + "/" + key)})
	}
	for _, g := range groups {
		in := under(root, g.Title)
		add("#"+g.Key, g.Title, root, g.Key)
		for _, s := range g.Sections {
			if s.Title != g.Title {
				add("#"+g.Key+"/"+s.Key, s.Title, in, s.Key)
			}
		}
		if g.Key == GroupIgnored {
			continue // its rows are the player's Mods, not settings
		}
		for _, s := range SettingSections([]SettingGroup{g}) {
			for _, it := range s.Items {
				if it.Label == "" {
					continue
				}
				row := it.Label
				if key := settingKey(it); slices.Contains(rowLook, key) {
					row = T("List appearance") // the four are one block (16 §2.14), found by its name too
					if key == rowLook[0] {
						add("@"+s.Title+"/"+row, row, in, "ui.rowlook")
					}
				}
				add("@"+s.Title+"/"+row, it.Label, in, settingKey(it))
			}
		}
	}
	return out
}

// rowLook are the settings the window draws as the List appearance block (screens.js
// ROW_LOOK_KEYS).
var rowLook = []string{"ui.tagrows", "ui.thumbs", "ui.rowpos", "ui.rowicons"}

// settingKey names a row whatever the language: its setting, its key, or its command.
func settingKey(it SettingItem) string {
	switch {
	case len(it.Argv) > 2 && it.Argv[0] == "config":
		return it.Argv[2]
	case it.Key != "":
		return it.Key
	case it.Directory != "":
		return it.Directory
	case len(it.Argv) > 0:
		return strings.TrimSuffix(strings.Join(it.Argv, " "), " {}")
	case len(it.Actions) > 0:
		return strings.Join(it.Actions[0].Argv, " ")
	}
	return it.Label
}

// words are the other words of a place: the interface language's, then English.
func words(key string) []string {
	out := slices.Clone(l10ndata.SearchWords(Lang())[key])
	if Lang() != "en" {
		out = append(out, l10ndata.SearchWords("en")[key]...)
	}
	return out
}

func under(in, name string) string {
	if in == "" {
		return name
	}
	return in + placeSep + name
}

// SearchEntries are the commands and the places as one list: a command that only opens a
// page is that page (its names, and words, still find it), the other pages, the sections
// and the settings follow.
func SearchEntries(settings []PalEntry) []PalEntry {
	pages := PagePlaces()
	out := CommandEntries()
	for i := range out {
		id := commandPages[out[i].ID]
		n := slices.IndexFunc(pages, func(p PalEntry) bool { return p.ID == id })
		if n < 0 {
			continue
		}
		p := pages[n]
		out[i].Words = append(p.Words, out[i].Name)
		out[i].Name, out[i].Where, out[i].Page = p.Name, p.Where, p.Page
		pages = slices.Delete(pages, n, n+1)
	}
	out = append(out, pages...)
	out = append(out, SectionPlaces()...)
	return append(out, settings...)
}

// CapMods keeps the first n Mods of a ranked list (16 §3.5): the last row takes the word to
// the Mod library, which shows them all.
func CapMods(list []PalEntry, n int) []PalEntry {
	return slices.DeleteFunc(list, func(e PalEntry) bool {
		if e.Kind == PalMod {
			n--
		}
		return e.Kind == PalMod && n < 0
	})
}
