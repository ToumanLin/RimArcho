package view

import "github.com/ToumanLin/RimArcho/internal/app"

// The key table (16 §3.5): the plan editor and Mod library > All share one, the page's own keys
// come after it, and `?` lists the keys of the page it is pressed on, the same for the GUI
// and the TUI but for the few each writes in 16 §8.5 and §9.1.

// KeyRow is one line of the help: the keys and what they do.
type KeyRow struct {
	Keys string `json:"keys"`
	What string `json:"what"`
}

// KeyHelp is the help of a page (EditorPage, LibraryPage, or any other page's name) for
// the GUI or the TUI.
func KeyHelp(page string, tui bool) []KeyRow {
	k := keyRows{tui}
	var out []KeyRow
	if page == EditorPage || page == LibraryPage {
		out = append(out, k.listKeys(page)...)
	}
	out = append(out, k.formKeys(page)...)
	out = append(out, k.packTaskKeys(page)...)
	out = append(out, k.searchSaveKeys(page)...)
	out = append(out, k.commonKeys(page)...)
	return out
}

// keyRows writes the help's rows for the GUI or the TUI.
type keyRows struct{ tui bool }

// r is one row, its text translated.
func (k keyRows) r(keys, what string) KeyRow { return KeyRow{keys, T(what)} }

// pick is the GUI's or the terminal's text.
func (k keyRows) pick(gui, term string) string {
	if k.tui {
		return term
	}
	return gui
}

// listKeys are the keys the plan editor and Mod library > All share, then each one's own.
func (k keyRows) listKeys(page string) []KeyRow {
	r := k.r
	var out []KeyRow
	lib := page == LibraryPage
	out = append(out,
		r("↑↓ / j k", "Move the cursor (in the details: scroll)"),
		r("PgUp PgDn / Home End", "Move the cursor a page / to the top or the bottom"),
		r(k.pick("shift+↑↓ / shift+click", "shift+↑↓"), "Select a range"),
		r(k.pick("ctrl+space / ctrl+click", "ctrl+space / v"), "Select or unselect one"),
		r("ctrl+a", "Select all shown"),
		r("enter", "Open / close details"),
		r("esc", "Back one level: details, selection, search and filters"),
		r("/  ctrl+f", "Search"),
		r(`\`, "Open / close the filter bar (in it, ctrl+↑↓ moves its lower edge)"),
		r("g", "Tags"),
		r("n", "Note"),
		r("ctrl+o / ctrl+w", "Open the folder or Workshop page"),
		r("ctrl+s", "Steam page"),
		r("Del", "Unsubscribe / move to the recycle bin (asks first)"),
		r(k.pick("menu / shift+F10 / right click", "menu / shift+F10"), "Row menu: every action"),
	)
	if lib {
		out = append(out,
			r("→ ←", "Open / close a mod's copies (→ on a copy opens its details)"),
			r("s", "Sort and columns (header menu)"),
			r("C", "This mod's changes"),
			r("R", "Rescan"),
		)
		if !k.tui { // the Tags view is the window's (16 §2.9)
			out = append(out,
				r("v", "Every mod / group by tag"),
				r("F2 / n / M / Del", "On a tag's group row: rename, note, merge or delete the tag"),
			)
		}
	} else {
		out = append(out,
			r("space", "Enable / disable · in staging, put back in the list"),
			r("m", "Enable at… / move to…"),
			r("t", "Stage / put back"),
			r("x", "Switch version…"),
			r("u / ctrl+z", "Undo"),
			r(k.pick("ctrl+y / ctrl+shift+z / ctrl+r", "ctrl+y / ctrl+r"), "redo"),
			r(k.pick("← → / 1–4", "← → / 1–4 / h l"), "Go to an area"),
			r("J K / alt+J K", "Move down / up 1 (10) · with a filter, past the rows shown"),
			r("T", "Put everything back from staging (elsewhere: stage everything enabled)"),
			r("S / w / L", "Sort, save, go to the launch page (the palette previews them)"),
			r(k.pick("i / e", "e"), k.pick("Import or export the mod list", "Export the mod list")),
			r("R / A", "Rescan and check the files again"),
			r("P / E", "Lists, game configs"),
			r(":", "Run an archo command"),
			r("H", k.pick("History and compare", "History: steps and versions")),
			r("C", "This mod's changes"),
			r("< > =", "Column width (= resets)"),
			r("r", "Add a rule"),
		)
		if k.tui {
			out = append(out,
				r("i", "Technical info in details"),
				r("z", "Wrap names"),
				r("[ ]", "Switch area (narrow window)"),
			)
		} else {
			out = append(out, r(T("drag"), "Between areas: enable, disable, stage · within Enabled: reorder"))
			// which lists the search filters: shared, 1 Disabled, 2 Enabled (ui.gui.search, GitHub #81)
			out = append(out, r("alt+/", "Which lists the search filters: shared, 1 Disabled, 2 Enabled, in turn"))
			// a Mod's copies in turn (GitHub #71); the terminal's [ ] switch areas
			out = append(out, r("[ ]", "Enabled: previous / next copy of the selected mods"))
			// a list's own groups (07 §2.6)
			out = append(out,
				r("ctrl+g", "Put the selected mods in a new group"),
				r("← → / F2 / space / J K", "On a group's header in Enabled: fold, rename, disable whole, move"),
			)
			// the Disabled column's tag groups are the window's (16 §2.5)
			out = append(out,
				r("v", "Disabled: one row per mod / grouped by tag"),
				r("← → / enter / click", "On a tag group's header in Disabled: collapse / expand"),
				r("← →", "On a mod with several copies in Disabled: hide / show its copies"),
				r("J K / drag", "On a tag group's header in Disabled: move the group down / up"),
				r("F2 / n / M / Del", "On a tag group's header in Disabled: rename, note, merge, delete the tag"),
			)
		}
	}
	return out
}

// formKeys are the keys of management and its forms, Mod changes and adding a subscription.
func (k keyRows) formKeys(page string) []KeyRow {
	r := k.r
	var out []KeyRow
	// Management and its forms use native tab focus; esc closes the form (16 §2.17).
	if page == PagePlans {
		out = append(out, r("↑↓", "Pick a list"), r("enter", "Edit"), r("n", "New / import"), r("i", "Import"), r("F2", "Rename"), r("D", "Duplicate"), r("Delete", "Delete…"), r("e", "Export"), r("B", "Create a pack"), r("esc", "Close"), r("tab", "Next field or button"))
	}
	if page == "plan-import" {
		out = append(out, r("tab", "Next field or button"), r("enter", "Import"), r("esc", "Cancel"))
	}
	if page == "plan-export" {
		out = append(out, r("↑↓", "Format"), r("ctrl+s", "Save as a file…"), r("ctrl+c", "Copy"), r("esc", "Cancel"))
	}
	if page == ChangesPage {
		if !k.tui {
			out = append(out, r("+", "Add a subscription"), r("K", "Check for updates"), r("U", "Update all"), r("u", "Update"), r("1 / 2", "List / details"))
		} else {
			// 16 §9.1: the subscription actions, each a background task (16 §2.16)
			out = append(out,
				r("+ / paste", "Add a subscription"),
				r("K", "Check every source for updates (enter on a source: only that one)"),
				r("u / U", "Update this one / all shown (dry run first)"),
				r("Del", "Remove the subscription (dry run first)"),
			)
			out = append(out, r("1 / 2 / 3", "Sources, updates waiting, already updated"))
		}
		out = append(out,
			r("l", "Show in the mod library"),
			r("↑↓ / PgUp PgDn", "Move"),
			r("enter", "Open or close a mod's changes"),
			r("i", "Raw file list"),
			r("a", "Current list / whole library"),
			r("ctrl+w", "The Workshop change notes"),
			r("ctrl+o", "Open the location"),
			r("D", "See dependencies (Diagnostics)"),
			r("S", "Sort the list"),
			r("p", "Backup this version (dry run first)"),
			r("esc", "Show every mod"),
		)
	}
	if page == SubscribePage && k.tui { // the window's form is buttons and native fields
		out = append(out,
			r("Type / paste", "Address: a Git repository, a download page, Workshop links or IDs"),
			r("↑↓", "Choose what the card asks"),
			r("tab", "Branch, tag or commit name"),
			r("enter", "Subscribe after the dry run"),
			r("ctrl+u", "Clear the box"),
			r("esc", "Clear, then back to updates"),
		)
	}
	return out
}

// packTaskKeys are the keys of the packs, Create a pack, Tasks and Load-order rules.
func (k keyRows) packTaskKeys(page string) []KeyRow {
	r := k.r
	var out []KeyRow
	if page == PackPages {
		out = append(out, r("↑↓ / enter", "the packs: move, open one"))
		if k.tui {
			out = append(out, r("tab / shift+tab", "the next / previous pack"))
		}
		out = append(out,
			r("L", "play the pack"),
			r("e", "export the pack to a file"),
			r("E", "Export only its list, each mod with its version"),
			r("Del", "move the pack to the recycle bin (asks first)"),
			r("B", "build a pack from the current plan"),
		)
	}
	if page == BuildPageID {
		out = append(out,
			r("n  /", "type the name"),
			r("D", "Textures: next choice"),
			r("B / enter in the name", "build"),
			r("V", "See the list first, write nothing"),
			r("tab", "Next field or button"),
			r("esc", "Close preview / back to list"),
		)
	}
	if page == PageTasks {
		out = append(out,
			r("↑↓ / PgUp PgDn / Home End", "Move the cursor a page / to the top or the bottom"),
			r("enter / →", "The task's items"),
			r("←", "Back to tasks"),
			r("x", "Stop the rest / cancel the wait"),
			r("r", "Retry failed / do the rest"),
			r("J K", "Move a queued task later / sooner"),
			r("o", "Go to the page it changed"),
			r("ctrl+o", "Open the folder"),
			r("Del / ctrl+z", "Remove from history, put back"),
			r("C", "Clear finished"),
			r("s / < > =", "Item headers: sort and columns, sorted column's width"),
			r("shift+↑↓ / ctrl+space / ctrl+a", "Select tasks"),
			r("menu / shift+F10 / right click", "Row menu: every action"),
		)
	}
	if page == RulesPage { // the TUI's Load-order rules screen (16 §9.1); the window's card has buttons
		out = append(out,
			r("↑↓ / PgUp PgDn / Home End", "Move the cursor"),
			r("a", "Only the current list / all load-order rules"),
			r("r", "Add a rule for the mod at the editor cursor"),
			r("enter", "Change the rule"),
			r("Del / u", "Remove the rule (u right after restores it)"),
			r("o", "Show its mod in the list"),
			r("tab / shift+tab", "In the form: the next / previous field"),
			r("← →", "In the form: the kind"),
			r("esc", "Close the form and return to the editor"),
		)
	}
	return out
}

// searchSaveKeys are the keys of Search files, Mod settings and the Saves pages.
func (k keyRows) searchSaveKeys(page string) []KeyRow {
	r := k.r
	var out []KeyRow
	if page == PageSearch { // Search files (16 §2.9)
		out = append(out,
			r("/  ctrl+f", "Search"),
			r("alt+c / alt+r", "Case, regex"),
			r("tab", "Complete"),
		)
		if k.tui {
			out = append(out, r("enter", "In the box: search · on a result: open its folder"), r("↑↓", "fields"))
		} else {
			out = append(out, r("enter", "In a field: search · on a result: open the file"), r("\\", "Filter"), r("n / N", "Next / previous match"), r("alt+z", "Wrap lines"))
		}
		out = append(out,
			r("↑↓ / j k / PgUp PgDn / Home End", "Move the cursor"),
			r("← →", "Collapse / expand"),
			r("ctrl+o", "Open the folder"),
		)
		if !k.tui { // the terminal selects text itself (16 §3.1 rule 12)
			out = append(out, r("ctrl+c", "Copy path"))
		}
		out = append(out, r("esc", "Stop the search (in the box: leave it)"))
	}
	if page == PageModSettings && !k.tui { // Mod settings (16 §2.9); the TUI's is a panel
		out = append(out,
			r("↑↓ / j k / PgUp PgDn / Home End", "Move the cursor · values show its file"),
			r("1 / 2", "Focus table / values"),
			r("ctrl+o", "Open the Config folder"),
		)
	}
	if page == PageSaves && !k.tui { // Saves (16 §2.11); the TUI has the saves commands
		out = append(out,
			r("/", "Search colonies and saves · esc clears"),
			r("↑↓", "Previous / next save in the tree"),
			r("← →", "Fold / unfold colony"),
			r("enter", "Quick fix: launch, recycle or make a list (and analyse it when the save's mods are not)"),
			r("F2", "Rename save"),
			r("R", "Rescan"),
		)
	}
	if page == PageReview && !k.tui { // Saves › Play review (16 §2.11)
		out = append(out,
			r("/", "Find a colony"),
			r("↑↓", "Colony"),
			r("←→↑↓ / Home End", "Mod on the map"),
			r("Del", "Unsubscribe / move to the recycle bin (asks first)"),
			r("enter", "Fold a category"),
		)
	}
	return out
}

// commonKeys are the area, tab and global keys every page ends with.
func (k keyRows) commonKeys(page string) []KeyRow {
	r := k.r
	var out []KeyRow
	if !k.tui && (page == LibraryPage || page == "packs" || page == "textures" || page == PageModSettings) {
		out = append(out, r("s / < > =", "Headers: sort and columns · < > = change or reset the sorted column's width"))
	}
	if page == "home" && !k.tui {
		// The launch page has three numbered columns (16 §2.3).
		out = append(out, r("1–3", "Focus page areas (the numbers in their headings)"),
			r("←→ / ↑↓", "Previous or next column / the game in 01, the list or pack in 02"),
			r("w", "Save the current list's edits to the game without launching (when there are any)"))
	} else if page == "home" {
		// The terminal's is one column: the current list and its launch key (16 §9.1).
		out = append(out, r("L / enter", "Launch the game"),
			r("w", "Save the current list's edits to the game without launching (when there are any)"),
			r("P", "Lists"), r("esc", "Back"))
	} else if page == PageReview && !k.tui {
		out = append(out, r("1–4", "Focus page areas (the numbers in their headings)"))
	} else if page != EditorPage && page != RulesPage { // Load-order rules is one list
		out = append(out, r("1–9", "Focus page areas (the numbers in their headings)"))
	}
	// The GUI's tab moves the focus on every page (it reaches the address copy buttons); the
	// terminal's goes to the next sub-page (16 §3.5).
	tabText := "Next / previous page under the same sidebar entry"
	if !k.tui {
		tabText = "Next field or button"
	}
	if page != RulesPage { // its tab is the form's (above)
		out = append(out, r("tab / shift+tab", tabText))
	}
	out = append(out, r("shift+1–8", "Go to a sidebar page"))
	if !k.tui {
		out = append(out, r("alt+← / alt+→", "Page back / forward"), r("ctrl+b", "Navigation at the side / at the top"), r("ctrl+j", "Background tasks (again: go back)"), r("q", "Archo's quick buttons"), r("ctrl+\\", "Reference numbers on every control, text and image"),
			r("ctrl+wheel, ctrl+= / ctrl+- / ctrl+0", "Interface size: larger / smaller / 100%"))
	}
	out = append(out,
		r(k.pick("c / l", "c"), k.pick("Updates, game log", "Updates")),
		r("ctrl+k", "Command palette"),
		r("?", "This help"),
	)
	if k.tui {
		out = append(out, r("q", "quit"))
	}
	return out
}

// OpKeyed reports whether op code has a key of its own or is reachable from the row menu
// (every op is: the menu lists the row's ops, 16 §3.1 rule 6).
func OpKeyed(code string) bool {
	o := OpOf(code)
	return o.Code != "" && (o.Key != "" || o.Group > 0)
}

// LibOpsOf is CopyOps of the copy ref in the library (nil: not there).
func LibOpsOf(lib *app.Library, ref string, page string) []string {
	for _, l := range lib.Lineages {
		for _, i := range l.All() {
			if i.Ref == ref {
				return CopyOps(lib, l, i, page)
			}
		}
	}
	return nil
}
