package view

import "strings"

// Row marks (16 §7): the kind of problem a row's reason is, drawn as the shape of its mark
// at the right of the row; the colour is its status. The GUI maps each kind to an icon
// RimArcho already has (js/rowmarks.js); a reason with no kind keeps its status's icon.
const (
	MarkMissing    = "missing"    // a list entry that is not installed
	MarkUnloadable = "unloadable" // the game cannot load the Mod
	MarkDep        = "dep"        // a dependency is missing or not enabled
	MarkConflict   = "conflict"   // incompatible, or errors together in shared logs
	MarkOrder      = "order"      // the load order is wrong
	MarkDuplicate  = "duplicate"  // enabled twice
	MarkReplaced   = "replaced"   // a maintained replacement exists
	MarkLog        = "log"        // the last run (or this run) logged errors for it
	MarkHidden     = "hidden"     // hidden from the game, left over, stale textures
	MarkVersion    = "version"    // does not declare the game's version
)

// markOf is the kind of problem an item is, for its rows' marks: its Can it run group says
// most of it (missing dependencies, conflicts, last run, hidden mods); in "this list" the
// problem code tells order, duplicates, replacements, missing entries, unloadable Mods and
// versions apart. Questions, memory, security and the rest have no kind ("").
func markOf(n *Need) string {
	switch n.code {
	case "entry.missing":
		return MarkMissing
	case "mod.unloadable":
		return MarkUnloadable
	case "version.unsupported":
		return MarkVersion
	case "pkg.duplicate-active":
		return MarkDuplicate
	case "mod.replaced":
		return MarkReplaced
	case "official.order", "dll.api-order":
		return MarkOrder
	case "mod.known-error": // the Mod's own problem, not a conflict with another
		return ""
	}
	if strings.HasPrefix(n.code, "order.") {
		return MarkOrder
	}
	switch n.Group {
	case GroupDeps:
		return MarkDep
	case GroupConflict:
		return MarkConflict
	case GroupLastRun, GroupThisRun:
		return MarkLog
	case GroupHidden:
		return MarkHidden
	}
	if n.Status == StatusLog || n.Section == SectionRun {
		return MarkLog
	}
	return ""
}
