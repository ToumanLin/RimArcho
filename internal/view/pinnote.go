package view

import (
	"slices"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/cmds"
	"github.com/ToumanLin/RimArcho/internal/source"
)

// What backing up a version, and no longer using a backup, does to the current list: one
// line said before the player confirms (16 §2.9). It reads the action's own dry run, so it
// cannot differ from what happens.

// pinSwitches: the current list will use the copy.
func pinSwitches(r *app.PinResult) bool { return r.Replaced != nil && r.Blocked == "" }

// pinAsks: backing up r asks whether the current list should switch to the copy (the
// dialog's "after a backup, use the backup"; GitHub #71): the list uses the original.
func pinAsks(r *app.PinResult) bool { return r.Replaced != nil || r.Kept != nil }

// pinUpdates are the updates the source of r gets, which do not reach the copy.
const (
	noUpdates = iota // a Mod of the player's own
	otherUpdates
	workshopUpdates
)

func pinUpdates(a *app.App, r *app.PinResult) int {
	switch {
	case r.From.Kind == source.Workshop:
		return workshopUpdates
	case a.SubscriptionOf(r.From) != nil:
		return otherUpdates
	}
	return noUpdates
}

// PinNote says what backing up these versions does; rs are the dry runs of pin.
func PinNote(a *app.App, rs []*app.PinResult) string {
	if len(rs) == 0 {
		return ""
	}
	if len(rs) == 1 {
		r := rs[0]
		updates := pinUpdates(a, r)
		switch {
		case r.Blocked != "":
			return pinOutcome(r)
		case pinSwitches(r):
			return pinTail(pinOutcome(r), updates, "Workshop updates do not change it", "Later updates do not change it")
		case r.IntoMods:
			return pinTail(pinOutcome(r), updates, "Workshop updates do not change the copy", "Later updates do not change the copy")
		}
		return pinTail(pinOutcome(r), updates, "Workshop updates do not change the backup", "Later updates do not change the backup")
	}
	n, updates := 0, workshopUpdates
	for _, r := range rs {
		if pinSwitches(r) {
			n++
		}
		updates = min(updates, pinUpdates(a, r))
	}
	head := T("The current list stays as it is")
	if slices.ContainsFunc(rs, func(r *app.PinResult) bool { return r.Kept != nil }) {
		head = T("The current list keeps the versions it uses")
	}
	switch {
	case n == len(rs):
		head = Tf("The current list will use the %d new backups", n)
	case n > 0:
		head = Tf("The current list will use %d of the %d new backups", n, len(rs))
	}
	return pinTail(head, updates, "Workshop updates do not change the backups", "Later updates do not change the backups")
}

// pinOutcome is what happens to the list for one copy.
func pinOutcome(r *app.PinResult) string {
	switch {
	case r.Game != "":
		return Tf("The lists of %s stay as they are. Enable the copy there", r.Game)
	case pinSwitches(r) && r.IntoMods:
		return T("The current list will use the copy in the game's Mods folder")
	case pinSwitches(r):
		return T("The current list will use the new backup")
	case r.Blocked != "":
		return T("The current list stays as it is, because the game would not load the new backup")
	case r.Kept != nil:
		return T("The current list keeps the version it uses")
	}
	return T("The current list stays as it is")
}

func pinTail(head string, updates int, workshop, other string) string {
	switch updates {
	case workshopUpdates:
		return Tf("%s. %s.", head, T(workshop))
	case otherUpdates:
		return Tf("%s. %s.", head, T(other))
	}
	return head
}

// PinNoteFor is PinNote of one copy, for an action that has no preview (the TUI's p p).
func PinNoteFor(a *app.App, ref string) (string, error) {
	r, err := a.Pin(ref, "", false, true)
	if err != nil {
		return "", err
	}
	return PinNote(a, []*app.PinResult{r}), nil
}

// pinLines is each copy's part of the preview; the list outcome is added to it only when
// the copies' differ.
func pinLines(st *app.LoadoutState, r *app.PinResult, mixed bool) []string {
	lines := cliLines(st, st.Ix.Ref(r.From.ID), cmds.PinFiles(st.Ix, r))
	if mixed {
		lines = append(lines, Tf("%s: %s", r.From.DisplayName(), pinOutcome(r)))
	}
	return lines
}

// unpinLines is the preview of no longer using a backup: what the list uses then, and
// that the backup stays.
func unpinLines(op *app.FileOp, name string) []string {
	if op.Locked == nil { // another manager hid the Workshop copy: it is unhidden (09 §5)
		if op.InPlan {
			return []string{Tf("RimArcho unhides the Workshop copy of %s and uses it instead of the backup version. The backup version stays on disk.", name)}
		}
		return []string{Tf("RimArcho unhides the Workshop copy of %s. The current list stays as it is", name)}
	}
	stays := Tf("Backup version: %s", op.Path)
	if !op.InPlan {
		return []string{T("The current list does not use this backup, so nothing changes. The backup stays"), stays}
	}
	return []string{Tf("The current list will use %s instead. The backup stays", libCopySource(op.Locked)), stays, Tf("Copy used instead: %s", op.To)}
}

// libCopySource names the copy a backup was made from: the mod and where it is from.
func libCopySource(l *app.Locked) string {
	if l.Upstream.Origin != "" { // itself a backup
		return Tf("%s (%s)", l.Upstream.DisplayName(), T("backup version"))
	}
	return Tf("%s (%s)", l.Upstream.DisplayName(), SourceText(l.Upstream))
}
