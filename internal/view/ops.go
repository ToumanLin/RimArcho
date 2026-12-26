package view

import (
	"slices"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/env"
	"github.com/ToumanLin/RimArcho/internal/source"
	"github.com/ToumanLin/RimArcho/internal/store"
)

// What the player can do with a row in the plan editor or Mod library > All
// (16 §3.5, §8.5): one table of operations with their label, key and menu group, and per
// row only the codes that apply. The right-click menu, the hint line, a copy's detail
// buttons, the selection bar and the keys all come from it, and the label table goes to the
// page once (OpTable) while each row carries only codes.

// Op is one operation.
type Op struct {
	Code  string `json:"code"`
	Label string `json:"label"`
	// Short is the details pane's button: a word or two, the Label its hover text and
	// accessible name (16 §4.1); "" when the Label is already short.
	Short string `json:"short,omitempty"`
	// Key runs it ("" only from the menu: the menu key or shift+F10 opens the menu, so the
	// keyboard reaches every op).
	Key   string `json:"key,omitempty"`
	Group int    `json:"group"` // the menu's group: 1 list 2 organise 3 open 4 supported versions 5 disk
	// Confirm: it changes files, so the dry run shows first (LibPreview).
	Confirm bool `json:"confirm,omitempty"`
	Danger  bool `json:"danger,omitempty"` // red, last in the menu
	// Detail: a button in a copy's detail (Mod library).
	Detail bool `json:"detail,omitempty"`
	// One: it acts on one row at a time (the folder, a page, a note, a position).
	One bool `json:"one,omitempty"`
}

// Op codes. The library's LibDo takes the codes of groups 1, 4 and 5.
const (
	OpEnable   = "enable"    // enable (the editor's Not enabled)
	OpAdd      = "add"       // enable (Mod library: into the current list)
	OpUse      = "use"       // use this one in the current list: the current plan uses another copy of the mod
	OpDisable  = "disable"   // disable (the editor's Enabled)
	OpTakeOut  = "take-out"  // disable (Mod library: out of the current list)
	OpPutBack  = "put-back"  // put back (Staging)
	OpEnableAt = "enable-at" // enable at…
	OpMoveTo   = "move-to"   // move to…
	OpStage    = "stage"     // stage
	OpSwap     = "swap"      // switch version…
	// OpRotate is the next copy of each selected Mod in the current list (GitHub #71); [ goes
	// back, a key of the editor's only (keys.go), so the menu has one entry.
	OpRotate      = "rotate"
	OpRemove      = "remove"      // disable in every list
	OpTags        = "tags"        // a tag
	OpNote        = "note"        // a note (Mod library: this copy's note)
	OpSeparate    = "separate"    // do not list as a copy
	OpFolder      = "folder"      // open the folder
	OpOptions     = "mod-options" // its Mod options (GitHub #112)
	OpTools       = "workshop-tools"
	OpSteamSwitch = "steam-switch"
	// OpEnableWorkshop and OpEnableLocal are the editor's for several rows of Disabled, some
	// with more than one copy (GitHub #71, 16 §2.5): the menu adds them (EnableCopies).
	OpEnableWorkshop = "enable-workshop"
	OpEnableLocal    = "enable-local"
	OpLocalTools     = "workshop-local-tools"
	OpWorkshop       = "workshop"   // open the Workshop page
	OpSteam          = "steam"      // Steam client page
	OpPin            = "pin"        // backup this version
	OpPinMods        = "pin-mods"   // backup into a game's Mods folder (07 §5.2): a destination of OpPin, not an op of its own
	OpPinUpdate      = "pin-update" // update to the Workshop version
	OpUnpin          = "unpin"      // stop using this backup
	OpMove           = "move"       // move into the backup library
	OpUnhide         = "unhide"     // unhide
	OpSteamVerify    = "steam-verify"
	OpResub          = "resubscribe"
	OpUnsub          = "unsubscribe"    // unsubscribe, through the Steam client
	OpDelete         = "delete"         // move to the recycle bin
	OpTextures       = "textures"       // optimise textures: the DDS of its PNGs next to them (10 §2)
	OpTexClean       = "textures-clean" // remove the converted textures: the DDS RimArcho wrote go
	OpSubRemove      = "subscription-remove"
	OpSubCheck       = "subscription-check"
	OpSubUpdate      = "subscription-update"
	OpSubPage        = "subscription-page"
	// OpPackSub subscribes to the best Workshop translation pack of each copy that lacks
	// the language (05 §5.8): app.PackOffers' first, through subscribe workshop.
	OpPackSub = "translation-subscribe"
	// OpLinked stands where delete would: the copy is a link another tool made (RimCrow
	// `_Link_`), which RimArcho never deletes (09 §3); it opens the folder holding the link
	// and says whose it is (16 §2.9).
	OpLinked = "linked"
	// OpSuggestName makes each Mod's suggested name its alias (07 §6.1): offered for a Mod
	// with a suggestion and no alias, on one row or a selection; one undo step.
	OpSuggestName = "suggested-name"
)

// opTable is every op in menu order (16 §8.5): within a group in this order, and unsubscribe /
// delete last of all.
var opTable = []Op{
	{Code: OpEnable, Key: "space", Group: 1},
	{Code: OpEnableWorkshop, Group: 1},
	{Code: OpEnableLocal, Group: 1},
	{Code: OpAdd, Key: "space", Group: 1},
	{Code: OpUse, Key: "x", Group: 1, One: true},
	{Code: OpDisable, Key: "space", Group: 1},
	{Code: OpTakeOut, Key: "space", Group: 1},
	{Code: OpPutBack, Key: "space", Group: 1},
	{Code: OpEnableAt, Key: "m", Group: 1},
	{Code: OpMoveTo, Key: "m", Group: 1},
	{Code: OpStage, Key: "t", Group: 1},
	{Code: OpSwap, Key: "x", Group: 1, One: true},
	{Code: OpRotate, Key: "]", Group: 1},
	{Code: OpRemove, Group: 1},
	{Code: OpTags, Key: "g", Group: 2},
	{Code: OpNote, Key: "n", Group: 2, One: true},
	{Code: OpSuggestName, Group: 2},
	{Code: OpSeparate, Group: 2, Detail: true, One: true},
	{Code: OpFolder, Key: "ctrl+o", Group: 3, One: true},
	{Code: OpOptions, Group: 3, One: true}, // the details have it as their settings row
	{Code: OpWorkshop, Key: "ctrl+w", Group: 3, One: true},
	{Code: OpSteam, Key: "ctrl+s", Group: 3, One: true},
	{Code: OpTools, Group: 3, One: true},
	{Code: OpLocalTools, Group: 3, One: true},
	{Code: OpSubPage, Group: 3, Detail: true, One: true},
	{Code: OpPin, Group: 4, Confirm: true},
	{Code: OpPinUpdate, Group: 4, Confirm: true},
	{Code: OpUnpin, Group: 4, Confirm: true},
	{Code: OpMove, Group: 4, Confirm: true, Detail: true},
	{Code: OpUnhide, Group: 5, Confirm: true, Detail: true},
	{Code: OpTextures, Group: 5, Confirm: true, Detail: true},
	{Code: OpTexClean, Group: 5, Confirm: true, Detail: true},
	{Code: OpPackSub, Group: 5, Detail: true},
	{Code: OpSteamSwitch, Group: 5, Detail: true},
	{Code: OpSteamVerify, Group: 5, One: true, Detail: true},
	{Code: OpResub, Group: 5, Confirm: true, Detail: true},
	{Code: OpSubCheck, Group: 5, Detail: true},
	{Code: OpSubUpdate, Group: 5, Confirm: true, Detail: true},
	{Code: OpLinked, Group: 5, One: true}, // the details say it on the linked field (FieldLinked)
	{Code: OpSubRemove, Key: "Del", Group: 5, Confirm: true, Danger: true, Detail: true},
	{Code: OpUnsub, Key: "Del", Group: 5, Confirm: true, Danger: true, Detail: true},
	{Code: OpDelete, Key: "Del", Group: 5, Confirm: true, Danger: true, Detail: true},
}

func opLabel(code string) string {
	return map[string]string{
		OpSubRemove: T("Remove subscription"), OpSubCheck: T("Check for updates"), OpSubUpdate: T("Update subscription"), OpSubPage: T("Open download page"),
		OpEnableWorkshop: T("Enable Workshop copies"), OpEnableLocal: T("Enable local copies"),
		OpEnable: T("Enable"), OpAdd: T("Enable"), OpUse: T("Use in current list"),
		OpDisable: T("Disable"), OpTakeOut: T("Disable"), OpPutBack: T("Put back"),
		OpEnableAt: T("Enable at…"), OpMoveTo: T("Move to…"), OpStage: T("Stage"), OpSwap: T("Switch version…"), OpRotate: T("Next copy"),
		OpRemove: T("Disable in every list"), OpTags: T("Tags"), OpNote: T("Note"),
		OpSuggestName: T("Use suggested name"),
		OpSeparate:    T("Don't list as a copy"),
		OpFolder:      T("Open the folder"), OpOptions: T("Mod options"), OpWorkshop: T("Open the Workshop page"),
		OpSteamSwitch: T("Switch to Steam…"), OpSteam: T("Steam page"), OpTools: T("Workshop tools"), OpLocalTools: T("Workshop tools"),
		OpPin: T("Backup this version"), OpPinMods: T("Back up into a game's Mods folder"), OpPinUpdate: T("Update to Workshop version"), OpUnpin: T("Stop using this backup"),
		OpMove: T("Move into the backup library"), OpUnhide: T("Unhide"), OpResub: T("Resubscribe"), OpSteamVerify: T("Verify files"),
		OpUnsub: T("Unsubscribe"), OpDelete: T("Move to the recycle bin"), OpLinked: T("Link, not a folder: show where it is"),
		OpPackSub:  T("Subscribe translation pack"),
		OpTextures: T("Convert textures to DDS"), OpTexClean: T("Remove the converted textures"),
	}[code]
}

// opShort is the details pane's word for an op whose label is a phrase (Op.Short): the
// pane shows the word, the phrase is its hover text (16 §4.1).
func opShort(code string) string {
	return map[string]string{
		OpSeparate: T("Split"), OpPin: T("Backup"), OpPinUpdate: T("Update"), OpUnpin: T("Stop using"),
		OpMove: T("To library"), OpTextures: T("Optimise"), OpTexClean: T("Remove DDS"), OpPackSub: T("Translation"),
		OpSubCheck: T("Check"), OpSubUpdate: T("Update"), OpSubRemove: T("Remove"), OpDelete: T("Delete"), OpSubPage: T("Download page"), OpSteamSwitch: T("To Steam"),
	}[code]
}

// OpTable is every op with its label in the interface language (sent to the page once).
func OpTable() []Op {
	out := make([]Op, len(opTable))
	for i, o := range opTable {
		o.Label, o.Short = opLabel(o.Code), opShort(o.Code)
		out[i] = o
	}
	return out
}

// OpOf is one op ("" Code: no such op).
func OpOf(code string) Op {
	for _, o := range opTable {
		if o.Code == code {
			o.Label, o.Short = opLabel(o.Code), opShort(o.Code)
			return o
		}
	}
	return Op{}
}

// sortOps puts codes in menu order and drops duplicates.
func sortOps(codes []string) []string {
	var out []string
	for _, o := range opTable {
		if slices.Contains(codes, o.Code) {
			out = append(out, o.Code)
		}
	}
	return out
}

// Where a copy is in the current plan.
type Where int

const (
	Nowhere  Where = iota // another environment's, a missing item, a copy that cannot be loaded
	Disabled              // installed here, not enabled (Not enabled)
	Enabled               // in the load order (Enabled)
	Staged                // in staging (Staging)
)

// WhereOf is where the copy is in the current plan.
func WhereOf(lib *app.Library, i *app.LibInstance) Where {
	switch {
	case i.Mod == nil || i.Missing():
		return Nowhere
	case i.InPlan:
		return Enabled
	case i.Staged:
		return Staged
	case lib != nil && lib.St != nil && lib.St.Ix.ByID[i.Mod.ID] != nil:
		return Disabled
	}
	return Nowhere
}

// EditorPage and LibraryPage name the page asking; only the editor offers plan ops.
const (
	EditorPage  = "plan"
	LibraryPage = "library"
	ChangesPage = "changes"
	// SubscribePage is Mod library › add a subscription (16 §2.9).
	SubscribePage = "subscribe"
	PackPages     = "packs" // the packs, and each pack's page
	BuildPageID   = "build" // Create a pack
	RulesPage     = "rules" // the TUI's Load-order rules screen (16 §9.1)
)

// CopyOps are the codes that apply to a copy now, in menu order (16 §8.5): the plan ops by
// where it is, a tag and a note, open, the version ops and the disk ops (16 §2.9 actions).
func CopyOps(lib *app.Library, l *app.LibLineage, i *app.LibInstance, page string) []string {
	f := newCopyFacts(lib, l, i, page)
	ks := f.placeOps()
	ks = f.copyOps(ks)
	ks = f.diskOps(ks)
	if f.live && i.PackOffer {
		ks = append(ks, OpPackSub) // a translation pack on the Workshop (05 §5.8)
	}
	return sortOps(ks)
}

// copyFacts is what CopyOps reads of a copy to choose its ops.
type copyFacts struct {
	lib  *app.Library
	l    *app.LibLineage
	i    *app.LibInstance
	m    *store.Mod
	page string

	plans, live, workshop, own, linked, loadable, url bool
	// another manager's link into the game (RimCrow `_Link_`) is not a copy: no copy
	// actions (separate, backup this version, textures), whatever the page (04 §1.3)
	foreign bool
	// a Mod RimArcho generates (app.IsGenerated): no action on its folder or identity, which
	// the app refuses (16 §2.9 "Generated Mods"); the plan ops, tags, a note and open stay
	generated bool
	others    int // the other loadable copies
}

// convertsTextures: texture optimisation is offered for a copy with PNG textures (not
// RimArcho's own mod), not on 1.7, whose game encodes them itself (10 §2); taking RimArcho's
// DDS back (OpTexClean) stays everywhere.
func (f copyFacts) convertsTextures() bool {
	i := f.i
	return f.page != LibraryPage && !f.game17() && f.live && !f.foreign && i.PNG && i.Path != "" && !app.IsMonitor(f.m) && !f.generated && !f.has(app.LibHidden) && !f.has(app.LibResidue)
}

// game17: the Game Config's game encodes PNG textures itself (1.7, 10 §2).
func (f copyFacts) game17() bool { return f.lib != nil && env.WaylithVersion(f.lib.GameMM) }

// newCopyFacts reads the copy's facts.
func newCopyFacts(lib *app.Library, l *app.LibLineage, i *app.LibInstance, page string) copyFacts {
	f := copyFacts{lib: lib, l: l, i: i, m: i.Mod, page: page}
	m := i.Mod
	f.plans = slices.ContainsFunc(i.UsedIn, func(u app.LibUse) bool { return u.Kind == "plan" })
	f.live = m != nil && !i.Missing()
	f.workshop = i.Source == app.LibWorkshop || i.Source == app.LibSteamCMD
	f.own = m != nil && m.Kind.Managed()
	switch {
	case m != nil && i.ThroughRead: // the library build looked once (app.LibInstance.Through)
		f.linked = i.Through != ""
	case m != nil && f.ix() != nil:
		f.linked = lib.St.Ix.ModIsLink(m)
	default:
		f.linked = source.IsLink(i.Path)
	}
	f.loadable = f.live && !f.has(app.LibUnloadable) && !f.has(app.LibHidden) && !f.has(app.LibResidue)
	f.foreign = i.Link != ""
	f.generated = app.IsGenerated(m)
	if l != nil {
		copies := l.Instances
		if page != LibraryPage {
			copies = l.All() // the editor swaps between whatever the game can load
		}
		for _, o := range copies {
			if o != i && o.Mod != nil && !o.Missing() {
				f.others++
			}
		}
	}
	f.url = IsNumber(i.WorkshopID)
	return f
}

// has reports whether the copy has the library state s.
func (f copyFacts) has(s string) bool { return slices.Contains(f.i.States, s) }

// ix is the library's index, nil when it has none.
func (f copyFacts) ix() *app.Index {
	if f.lib != nil && f.lib.St != nil && f.lib.St.Ix != nil {
		return f.lib.St.Ix
	}
	return nil
}

// placeOps are the plan ops by where the copy is; none on the Mod library page.
func (f copyFacts) placeOps() []string {
	var ks []string
	if f.page == LibraryPage {
		return ks
	}
	page := f.page
	switch WhereOf(f.lib, f.i) {
	case Disabled:
		inPlan := f.l != nil && f.l.InPlan()
		switch {
		case page == EditorPage:
			ks = append(ks, OpEnable, OpEnableAt, OpStage)
		case inPlan && f.loadable:
			ks = append(ks, OpUse) // the plan uses another copy of it
		case f.loadable && !f.has(app.LibIgnored):
			ks = append(ks, OpAdd, OpEnableAt, OpStage)
		}
	case Enabled:
		off := OpTakeOut
		if page == EditorPage {
			off = OpDisable
		}
		ks = append(ks, off, OpMoveTo, OpStage)
		if f.others > 0 {
			ks = append(ks, OpSwap, OpRotate)
		}
	case Staged:
		ks = append(ks, OpPutBack, OpEnableAt)
	}
	if f.plans && f.m != nil {
		ks = append(ks, OpRemove)
	}
	return ks
}

// copyOps appends a tag and a note, open, and the version ops.
func (f copyFacts) copyOps(ks []string) []string {
	i, m, live := f.i, f.m, f.live
	if m != nil {
		ks = append(ks, OpTags, OpNote) // the editor: the mod's note; Mod library: this copy's
		if f.ix().SuggestedName(m) != "" {
			ks = append(ks, OpSuggestName)
		}
	}
	if live && f.others > 0 && !f.foreign && !f.generated {
		ks = append(ks, OpSeparate)
	}
	if live && i.Path != "" {
		ks = append(ks, OpFolder)
	}
	if live && i.Settings { // none recorded: no entry
		ks = append(ks, OpOptions)
	}
	if f.url {
		ks = append(ks, OpWorkshop, OpSteam)
		if live && i.Source == app.LibSteamCMD && !f.linked && !f.foreign && !f.generated && i.Locked == nil && !f.has(app.LibHidden) && !f.has(app.LibResidue) {
			ks = append(ks, OpLocalTools, OpSteamSwitch)
		} else if live {
			ks = append(ks, OpTools)
		}
	}
	if f.loadable && (f.workshop || f.own) && !f.foreign && !f.generated {
		ks = append(ks, OpPin)
	}
	if live && f.own && !f.workshop && !f.linked && !f.generated && f.ix() != nil && f.ix().WorkshopUpdateSource(m) != nil {
		ks = append(ks, OpPinUpdate)
	}
	if i.Locked != nil {
		ks = append(ks, OpUnpin)
	}
	if live && i.Spare && !f.generated {
		ks = append(ks, OpMove)
	}
	if live && f.has(app.LibHidden) {
		ks = append(ks, OpUnhide)
	}
	return ks
}

// diskOps appends the texture, subscription and disk ops.
func (f copyFacts) diskOps(ks []string) []string {
	i, m, live, linked, url := f.i, f.m, f.live, f.linked, f.url
	if f.convertsTextures() {
		ks = append(ks, OpTextures)
	}
	if i.Textures != nil && i.Textures.Files > 0 {
		ks = append(ks, OpTexClean)
	}
	resub := m != nil && i.Source == app.LibWorkshop && url && i.Locked == nil && m.Origin == "" && !linked
	if resub && f.lib != nil && f.lib.St != nil {
		resub = f.lib.St.Ix.CanResubscribe(m)
	}
	if resub && f.lib != nil && f.lib.SteamVerify && live && !f.foreign && !f.has(app.LibResidue) && !f.has(app.LibHidden) {
		ks = append(ks, OpSteamVerify)
	} else if resub {
		ks = append(ks, OpResub)
	}
	if live && i.Source == app.LibWorkshop && !f.has(app.LibResidue) && url {
		ks = append(ks, OpUnsub)
	}
	// a copy the lists use may go too: the confirm warns, and the lists show it missing
	if live && i.Subscription != nil {
		if !linked {
			ks = append(ks, OpSubRemove)
		}
		if i.Subscription.Kind != "steamcmd" {
			ks = append(ks, OpSubCheck)
		}
		if i.Subscription.HasUpdate() {
			ks = append(ks, OpSubUpdate)
		}
		if i.Subscription.Kind == "page" {
			ks = append(ks, OpSubPage)
		}
	} else if live && (f.own || f.workshop && (f.has(app.LibResidue) || f.has(app.LibHidden))) && !linked && !f.generated {
		ks = append(ks, OpDelete)
	}
	// a link cannot go to the recycle bin (02 §3), and another tool's is not RimArcho's to
	// remove: the menu says why and opens where it is, never a menu with no way out
	if live && linked {
		ks = append(ks, OpLinked)
	}
	return ks
}

// LinkedText says whose link a linked copy is and how to remove it (OpLinked; the same
// reason archo trash gives).
func LinkedText(ix *app.Index, m *store.Mod) string {
	link := ix.LinkEntry(m)
	if link == "" {
		link = ix.ModDir(m)
	}
	switch who := app.LinkMaker(link); who {
	case "":
		return Tf("%s is a link another tool made. Delete the link there or in this folder. Its target stays.", link)
	default:
		return Tf("%s is a link %s made. Remove it in %s or delete the link in this folder. Its target stays.", link, who, who)
	}
}

// RowOps are the ops of the editor's row: its copy's ops when the library knows it (the
// version and disk ops need it), else the plan's own for the column.
func RowOps(lib *app.Library, id string, col Column) []string {
	if lib != nil {
		for _, l := range lib.Lineages {
			for _, i := range l.All() {
				if i.Mod != nil && i.Mod.ID == id {
					ops := CopyOps(lib, l, i, EditorPage)
					// the column the player sees decides space (the library reads the plan
					// as written; the board may be newer by a step)
					return fixColumn(ops, col)
				}
			}
		}
	}
	return fixColumn([]string{OpTags, OpNote}, col)
}

// fixColumn keeps the plan ops of the row's column.
func fixColumn(ops []string, col Column) []string {
	plan := map[Column][]string{Inactive: {OpEnable, OpEnableAt, OpStage}, Active: {OpDisable, OpMoveTo, OpStage}, Staging: {OpPutBack, OpEnableAt}}[col]
	out := slices.DeleteFunc(slices.Clone(ops), func(c string) bool {
		return slices.Contains([]string{OpEnable, OpAdd, OpUse, OpDisable, OpTakeOut, OpPutBack, OpEnableAt, OpMoveTo, OpStage}, c) ||
			(c == OpSwap || c == OpRotate) && col != Active
	})
	return sortOps(append(out, plan...))
}
