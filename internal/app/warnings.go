package app

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/ToumanLin/RimArcho/internal/env"
	"github.com/ToumanLin/RimArcho/internal/finding"
	"github.com/ToumanLin/RimArcho/internal/source"
	"github.com/ToumanLin/RimArcho/internal/store"
)

// Warnings, not refusals (09 §2): what a save or a launch goes past instead of stopping
// for. RimArcho is not the player's parent; it refuses only what would lose or corrupt
// data or break RimArcho itself. Each warning rests on a finding Can it run shows, and the
// player's ignore of that finding leaves the warning out (05 §4.2).

// CodeCopyInTheWay: a plain Mods/ folder holds the packageId of a Mod RimArcho would link
// for the list; the write links nothing for it and the game loads that folder (09 §3).
const CodeCopyInTheWay = "mods.copy-in-the-way"

// Warning is one thing a write or a launch went past.
type Warning struct {
	Code    string `json:"code"`
	Key     string `json:"key"`
	Lineage string `json:"-"`
	Snap    int64  `json:"-"`
	Text    string `json:"text"`          // English, for the CLI and MCP
	Fix     string `json:"fix,omitempty"` // the command that resolves it
	// Kind and Args are the text's parts, for the interface to say in its language:
	// WarnInTheWay (folder, Mod), WarnPackInTheWay (folder, Mod, pack), WarnLink, WarnLinkOut
	// and WarnLinkRemoved (link, Mod), WarnLinkMoved (link, Mod, where it went),
	// WarnPackCheck (pack, part, names, pack's game, this game), WarnPackUnloadable (pack, Mod).
	Kind string   `json:"kind"`
	Args []string `json:"-"`
	// SaveCopy: a launch going past this may make a save the player wants back (the game
	// loads another version of a Mod, does not see one, or lacks DLC or the pack's game),
	// so the newest save is copied as the game starts even with saves.launch_copy off
	// (launchRisks, 12 §4.4). The text then says so.
	SaveCopy bool   `json:"save_copy,omitempty"`
	risky    bool   // the kind of warning SaveCopy is for
	inst     string // WarnLink: the Mod behind the link, when known
}

// launchSaveCopy is what a risky warning adds at launch (SaveCopy).
const launchSaveCopy = "RimArcho copies the newest save as the game starts, so a save made now can be undone"

// launchRisks marks the warnings a launch goes past that may cost a save (a broken link
// counts when its Mod is in the list launched, inList), and reports whether any did.
func launchRisks(ws []Warning, inList func(id string) bool) bool {
	any := false
	for i := range ws {
		w := &ws[i]
		if !w.risky || linkKind(w.Kind) && (w.inst == "" || inList == nil || !inList(w.inst)) {
			continue
		}
		w.SaveCopy, any = true, true
		w.Text += "; " + launchSaveCopy
	}
	return any
}

// linkKind: a warning about a broken link (WarnLink…), which may cost a save only when its
// Mod is in the list.
func linkKind(k string) bool {
	return k == WarnLink || k == WarnLinkOut || k == WarnLinkRemoved || k == WarnLinkMoved
}

// Warning kinds (Warning.Kind).
const (
	WarnInTheWay       = "in-the-way"
	WarnPackInTheWay   = "pack-in-the-way"
	WarnLink           = "link"         // a link RimArcho cannot read: it stays
	WarnLinkOut        = "link-out"     // a broken link the start takes out of Mods/ (dry run)
	WarnLinkRemoved    = "link-removed" // a broken link of RimArcho's own, removed before the start
	WarnLinkMoved      = "link-moved"   // a broken link of unproven owner, moved beside Mods/
	WarnGone           = "gone"         // a list Mod's folder went since the last scan
	WarnPackCheck      = "pack-check"
	WarnPackUnloadable = "pack-unloadable"
)

// unignored leaves out the warnings whose finding the player ignored in the environment
// (the same (Lineage, code, key) and snapshot as an ignore of Can it run's item).
func (a *App) unignored(envID string, ws []Warning) []Warning {
	if len(ws) == 0 {
		return nil
	}
	ignores, err := a.Store.Ignores(envID)
	if err != nil {
		return ws
	}
	var out []Warning
	for _, w := range ws {
		gone := false
		for _, g := range ignores {
			if g.LineageID == w.Lineage && g.Code == w.Code && g.Key == w.Key && g.SnapshotID == w.Snap {
				gone = true
				break
			}
		}
		if !gone {
			out = append(out, w)
		}
	}
	return out
}

// inTheWayWarnings: one warning per Mod of the list a Mods/ folder stands in for; fix is
// the write again with --move-duplicates, for a folder that can move.
func inTheWayWarnings(moves []DuplicateMove, fix string) []Warning {
	var out []Warning
	for _, m := range moves {
		if m.Want == nil {
			continue
		}
		w := Warning{Code: CodeCopyInTheWay, Key: strings.ToLower(m.Want.PackageID), Lineage: m.Want.LineageID, Snap: m.Want.SnapID,
			Kind: WarnInTheWay, Args: []string{"Mods/" + m.Copy.Name, m.Want.DisplayName()}, risky: true,
			Text: fmt.Sprintf("Mods/%s holds another copy of %s: RimArcho did not link the list's copy, so the game loads Mods/%s", m.Copy.Name, m.Want.DisplayName(), m.Copy.Name)}
		switch {
		case m.Why != "":
			w.Text += " (" + m.Why + ")"
		default:
			w.Fix = fix
		}
		out = append(out, w)
	}
	return out
}

// copyInTheWayFindings are Can it run's side of inTheWayWarnings: for the current list,
// each Mod RimArcho would link whose packageId a plain Mods/ folder holds, a warning whose
// first suggestion moves the folder into the lock library when it can. A pair already in
// Mods/ (RimArcho's link beside the folder) is pkg.duplicate-mods instead.
func (a *App) copyInTheWayFindings(st *LoadoutState, copies []ModsCopy) []*finding.Finding {
	dups := deployDuplicates(st, deployWant(st), copies)
	if len(dups) == 0 {
		return nil
	}
	// RimArcho's link for another Mod of that packageId: the duplicate item says it. Its link
	// for the very Mod the folder stands in for is what the next start removes, so the
	// folder standing in is the one item (standIns).
	linked := map[string]bool{}
	for _, c := range copies {
		if c.By == CopyDeploy && c.Mod != nil {
			linked[c.PackageID+"|"+c.Mod.ID] = true
			linked[c.PackageID] = true
		}
	}
	var out []*finding.Finding
	seen := map[string]bool{}
	for _, m := range a.planMoves(st, copies, dups) {
		pkg := strings.ToLower(m.Want.PackageID)
		if linked[pkg] && !linked[pkg+"|"+m.Want.ID] || seen[pkg+"|"+m.Copy.Name] {
			continue
		}
		seen[pkg+"|"+m.Copy.Name] = true
		f := &finding.Finding{Code: CodeCopyInTheWay, Severity: finding.Warning, Key: pkg, Layer: "decl", Confidence: finding.Certain,
			Subjects: []string{finding.Inst(m.Want.ID)},
			Claim:    fmt.Sprintf("Mods/%s holds another copy of %s: RimArcho does not link the list's copy, and the game loads Mods/%s", m.Copy.Name, m.Want.DisplayName(), m.Copy.Name),
			Evidence: []finding.Evidence{{Source: finding.Inferred, Text: "Mods/" + m.Copy.Name + " (a folder)"}}}
		if m.Copy.Mod != nil {
			f.Subjects = append(f.Subjects, finding.Inst(m.Copy.Mod.ID))
		}
		if m.Why == "" && m.Copy.Mod != nil {
			f.Suggestions = []string{"archo library move-to-locked " + finding.Inst(m.Copy.Mod.ID)}
		} else if m.Why != "" {
			f.Evidence = append(f.Evidence, finding.Evidence{Source: finding.Inferred, Text: "it stays: " + m.Why})
		}
		out = append(out, f)
	}
	return out
}

// CodeMonitorOther: an Archo Monitor link in Mods/ that the list does not use (an older
// version, another home's). The game loads it instead of the list's Monitor; the next save
// or launch removes it (planLinks), so Can it run warns while it is there (VM 2026-12-14).
const CodeMonitorOther = "mods.monitor-other"

// staleMonitorLinks are the Archo Monitor links in Mods/ the list's next write removes:
// every link to an Archo Monitor copy other than the list's own (otherMonitorLink), when the list has a Monitor.
func staleMonitorLinks(st *LoadoutState) []string {
	mods := modsDir(st.Ix)
	if mods == "" || !st.listHasMonitor() {
		return nil
	}
	want := deployWant(st)
	ents, _ := os.ReadDir(mods)
	var out []string
	for _, d := range ents {
		name := d.Name()
		p := filepath.Join(mods, name)
		if !source.IsLink(p) || !st.otherMonitorLink(mods, name) {
			continue
		}
		if m := want[strings.ToLower(name)]; m != nil && (sameDir(p, m.RealPath) || linkedSameFiles(p, m.RealPath)) {
			continue
		}
		out = append(out, p)
	}
	return out
}

// monitorOtherFindings warn about staleMonitorLinks, one each, ignorable as every warning.
func monitorOtherFindings(st *LoadoutState) []*finding.Finding {
	var listed *store.Mod
	for _, e := range st.List {
		if m := st.Ix.ByID[e.Instance]; IsMonitor(m) {
			listed = m
			break
		}
	}
	var out []*finding.Finding
	for _, p := range staleMonitorLinks(st) {
		name := filepath.Base(p)
		f := &finding.Finding{Code: CodeMonitorOther, Severity: finding.Warning, Key: strings.ToLower(name), Layer: "decl", Confidence: finding.Certain,
			Subjects:    []string{finding.Inst(listed.ID)},
			Claim:       fmt.Sprintf("Mods/%s is an Archo Monitor link this list does not use: the game loads it instead of the list's %s; the next save or launch removes it", name, listed.DisplayName()),
			Suggestions: []string{"archo save"}}
		tgt, _ := source.RealPath(p)
		f.Evidence = []finding.Evidence{{Source: finding.Inferred, Ref: p, Text: "Mods/" + name + " → " + tgt}}
		out = append(out, f)
	}
	return out
}

// standIns are the list's Mods that one Mods/ folder stands in for (09 §3, a folder in the
// way), by instance ID, with that folder's name. The game loads the folder: the Mod is not
// "enabled but not loadable", and RimArcho's own link for it beside the folder, which the
// next start removes, is not a second copy to choose from (Can it run shows one item).
func standIns(st *LoadoutState, copies []ModsCopy) map[string]string {
	out := map[string]string{}
	n := map[string]int{}
	for _, m := range deployDuplicates(st, deployWant(st), copies) {
		n[m.Want.ID]++
		out[m.Want.ID] = m.Copy.Name
	}
	for id, k := range n {
		if k > 1 {
			delete(out, id)
		}
	}
	return out
}

// standInGroup: duplicate group d is one folder standing in for a list Mod and, at most,
// RimArcho's own link for that Mod.
func standInGroup(d ModsDuplicate, stand map[string]string) bool {
	want := ""
	for id, name := range stand {
		for _, c := range d.Copies {
			if c.By == CopyPlayer && strings.EqualFold(c.Name, name) {
				want = id
			}
		}
	}
	if want == "" {
		return false
	}
	players := 0
	for _, c := range d.Copies {
		switch {
		case c.By == CopyPlayer:
			players++
		case c.By != CopyDeploy || c.Mod == nil || c.Mod.ID != want:
			return false
		}
	}
	return players == 1
}

// IgnoredLinks are the game link findings the player ignored in the current Game Config,
// by code|path key: Can it run leaves them out of its links item.
func (a *App) IgnoredLinks() map[string]bool {
	out := map[string]bool{}
	e, err := a.Env()
	if err != nil || e == nil {
		return out
	}
	ignores, err := a.Store.Ignores(e.ID)
	if err != nil {
		return out
	}
	for _, g := range ignores {
		if strings.HasPrefix(g.Code, "mods.link-") && g.LineageID == "" {
			out[g.Code+"|"+g.Key] = true
		}
	}
	return out
}

// brokenLinkWarnings are the broken _Archo_env_ links and the gone list Mods a write went
// past (planLinks), as the link check words and keys them, so Can it run's ignore of one
// silences it here too.
func (a *App) brokenLinkWarnings(st *LoadoutState) []Warning {
	if len(st.envBroken) == 0 && len(st.gone) == 0 {
		return nil
	}
	broken := map[string]bool{}
	for _, l := range st.envBroken {
		broken[strings.ToLower(filepath.Base(l.Path))] = true
	}
	for _, m := range st.gone {
		broken[strings.ToLower(DeployName(m))] = true
	}
	var out []Warning
	ws, err := a.unhealthyLinkWarnings(st.Ix)
	said := map[string]bool{}
	for _, w := range ws {
		if len(w.Args) > 0 && broken[strings.ToLower(filepath.Base(w.Args[0]))] {
			out = append(out, w)
			said[strings.ToLower(filepath.Base(w.Args[0]))] = true
		}
	}
	// a gone Mod with no broken link to say it: its own warning
	var own []Warning
	for _, m := range st.gone {
		if said[strings.ToLower(DeployName(m))] {
			continue
		}
		own = append(own, Warning{Code: CodeLinkDangling, Key: env.PathKey(filepath.Join(modsDir(st.Ix), DeployName(m))), Fix: "archo scan",
			Kind: WarnGone, Args: []string{m.RealPath, m.DisplayName()}, risky: true, inst: m.ID,
			Text: fmt.Sprintf("%s is gone: RimArcho links nothing for %s, and the game does not see it", m.RealPath, m.DisplayName())})
	}
	out = append(out, a.unignored(st.Ix.Env.ID, own)...)
	if err == nil {
		return out
	}
	for _, l := range st.envBroken { // the check failed: say it as planLinks saw it
		what := "the Mod behind it"
		if m := st.Ix.ByID[strings.TrimPrefix(strings.ToLower(filepath.Base(l.Path)), strings.ToLower(envLinkPrefix))]; m != nil {
			what = m.DisplayName()
		}
		out = append(out, Warning{Code: l.Code, Key: env.PathKey(l.Path), Fix: "archo links repair --dry-run", Kind: WarnLink, Args: []string{l.Path, what}, risky: true, inst: l.Instance,
			Text: fmt.Sprintf("%s: %s; the game does not see %s", l.Path, l.Reason, what)})
	}
	return a.unignored(st.Ix.Env.ID, out)
}

// sameWarnings drops a warning whose code and key an earlier one has.
func sameWarnings(ws []Warning) []Warning {
	seen := map[string]bool{}
	out := ws[:0:0]
	for _, w := range ws {
		k := w.Code + "|" + w.Key
		if seen[k] {
			continue
		}
		seen[k] = true
		out = append(out, w)
	}
	return out
}
