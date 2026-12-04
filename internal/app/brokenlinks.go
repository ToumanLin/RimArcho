package app

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/ToumanLin/RimArcho/internal/env"
	"github.com/ToumanLin/RimArcho/internal/oplog"
	"github.com/ToumanLin/RimArcho/internal/source"
)

// MovedLinksDir is the folder, next to the game's Mods/, that a broken link whose owner is
// not proven is moved into before the game starts (09 §3 "Broken links before a start").
const MovedLinksDir = "_ArchoMovedLinks"

// clearedLinks is what clearBrokenLinks did, or would do, to the game's Mods/.
type clearedLinks struct {
	// Warnings say what was taken out (never ignorable: the player must learn where a link
	// went) and which links cannot be read (ignorable, as Can it run's links item).
	Warnings []Warning
	// Out: the broken links taken out (Action "removed" or "moved", MovedTo), and the
	// unreadable ones left in place (Action "keep").
	Out []*GameLink
	// Recovery: an unfinished link operation in RimArcho's ledger; the caller refuses.
	Recovery *GameLink
}

// clearBrokenLinks takes every link in the game's Mods/ whose target is gone out of Mods/
// before a save, launch, pack launch or test run (09 §3 "Broken links before a start").
// RimWorld's ModLister throws DirectoryNotFoundException on such a link, ModsConfig never
// initialises and the game stays on a black screen (1.6 and 1.7, the 1.1.9 VM round), so
// an ignore of Can it run's links item does not keep one there. A link under RimArcho's
// prefix (_Archo_, !ArchoPack_) is RimArcho's own, and is removed through the link ledger
// (the operation-log row keeps its target); the player's own junction, whose ownership is
// unproven, is not deleted but moved into MovedLinksDir, beside Mods/, so it can be put
// back. Each change is an operation-log row. A dry run, or a write while the
// game runs, only says what the start would do. A link that cannot be read stays, with a
// warning.
func (a *App) clearBrokenLinks(ix *Index, dryRun bool) (*clearedLinks, error) {
	out := &clearedLinks{}
	mods := modsDir(ix)
	if mods == "" || ix.Env == nil {
		return out, nil
	}
	links, err := a.CheckGameLinks(mods)
	if err != nil {
		return nil, err
	}
	var unknown []Warning
	var take []*GameLink
	for _, l := range links {
		if a.droppedPackLink(l) {
			take = append(take, l) // the launch's own unused pack link: removed, unsaid
			continue
		}
		switch l.Code {
		case CodeLinkRecovery:
			out.Recovery = l
			return out, nil
		case CodeLinkDangling:
			take = append(take, l)
		default:
			out.Out = append(out.Out, l)
			unknown = append(unknown, a.linkWarning(ix, l, WarnLink))
		}
	}
	take = append(take, playerBrokenLinks(mods)...)
	out.Warnings = a.unignored(ix.Env.ID, unknown)
	if len(take) == 0 {
		return out, nil
	}
	act := !dryRun && a.probe()(ix.Env.GameRoot) == nil
	if act {
		unlock, err := lockGameLinks(realOrAbs(mods))
		if err != nil {
			return nil, err
		}
		defer unlock()
	}
	var said []Warning
	for _, l := range take {
		silent := a.droppedPackLink(l)
		if !act {
			if !silent {
				said = append(said, a.linkWarning(ix, l, WarnLinkOut))
			}
			continue
		}
		if err := a.takeOutLink(ix, l); err != nil {
			return nil, fmt.Errorf("taking the broken link %s out of Mods/ (the game would not start with it): %w", l.Path, err)
		}
		out.Out = append(out.Out, l)
		if silent {
			continue
		}
		if l.MovedTo != "" {
			said = append(said, a.linkWarning(ix, l, WarnLinkMoved))
		} else {
			said = append(said, a.linkWarning(ix, l, WarnLinkRemoved))
		}
	}
	out.Warnings = append(said, out.Warnings...)
	return out, nil
}

// linkWarning words broken link l for a save, launch or test run (Warning kinds WarnLink,
// WarnLinkOut, WarnLinkRemoved, WarnLinkMoved). It may cost a save when the Mod behind it
// is in the list launched (launchRisks).
func (a *App) linkWarning(ix *Index, l *GameLink, kind string) Warning {
	what := "the Mod behind it"
	if m := ix.ByID[l.Instance]; m != nil {
		what = m.DisplayName()
	}
	why := l.ShortReason()
	w := Warning{Code: l.Code, Key: env.PathKey(l.Path), Kind: kind, Args: []string{l.Path, what}, risky: true, inst: l.Instance}
	if w.Code == "" {
		w.Code = CodeLinkDangling
	}
	switch kind {
	case WarnLinkOut:
		w.Text = fmt.Sprintf("%s: %s; the game would not start with it, so the start takes it out of Mods/ first; the game does not see %s", l.Path, why, what)
	case WarnLinkRemoved:
		w.Text = fmt.Sprintf("removed the broken link %s (%s): the game would not start with it; the game does not see %s", l.Path, why, what)
	case WarnLinkMoved:
		w.Args = append(w.Args, l.MovedTo)
		w.Text = fmt.Sprintf("moved the broken link %s to %s (%s): the game would not start with it; move it back once its target is there; the game does not see %s", l.Path, l.MovedTo, why, what)
	default:
		w.Fix = "archo links repair --dry-run"
		w.Text = fmt.Sprintf("%s: %s; RimArcho cannot read it and leaves it; if the game does not start, move it out of Mods/; the game may not see %s", l.Path, why, what)
	}
	return w
}

// playerBrokenLinks are the links in Mods/ without a RimArcho prefix whose target is gone:
// the player's own, or another tool's. The game stops on them as on RimArcho's.
func playerBrokenLinks(mods string) []*GameLink {
	entries, err := os.ReadDir(mods)
	if err != nil {
		return nil
	}
	real := realOrAbs(mods)
	var out []*GameLink
	var reader source.LinkReader
	for _, de := range entries {
		name := de.Name()
		if managedLink(name) || packLink(name) || de.Type()&(fs.ModeSymlink|fs.ModeIrregular) == 0 {
			continue
		}
		path := filepath.Join(real, name)
		info, err := reader.Read(path)
		if err != nil || (info.Kind != "junction" && info.Kind != "symlink") || info.State != source.TargetMissing {
			continue
		}
		out = append(out, &GameLink{Game: filepath.Dir(real), Mods: real, Path: path, Target: info.RawTarget, Kind: info.Kind,
			State: info.State, Code: CodeLinkDangling, Reason: info.Reason, Evidence: "no RimArcho prefix; the player's own", snapshot: info})
	}
	return out
}

// takeOutLink removes broken link l when it has RimArcho's prefix (through the ledger, as a
// repair does), and otherwise moves it beside Mods/ (MovedLinksDir); one log row either way.
func (a *App) takeOutLink(ix *Index, l *GameLink) error {
	if l.snapshot == nil {
		return fmt.Errorf("the link was not read")
	}
	if err := verifyBrokenLink(l); err != nil {
		return err
	}
	if name := filepath.Base(l.Path); managedLink(name) || packLink(name) {
		plan := &LinkRepairPlan{}
		if err := a.removeRepairLink(plan, l); err != nil {
			return err
		}
		l.Action = "removed"
		a.logTakenOut(ix, l, "removed before the game started")
		return nil
	}
	dir := filepath.Join(filepath.Dir(l.Mods), MovedLinksDir)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	dest := filepath.Join(dir, freeName(dir, filepath.Base(l.Path)))
	if err := os.Rename(l.Path, dest); err != nil {
		return err
	}
	l.Action, l.MovedTo = "moved", dest
	a.logTakenOut(ix, l, "moved to "+dest+" before the game started; move it back once its target is there")
	return nil
}

// verifyBrokenLink checks that l is still the dangling link that was read.
func verifyBrokenLink(l *GameLink) error {
	fresh, err := source.ReadLink(l.Path)
	if err != nil {
		return err
	}
	if fresh.Kind != l.snapshot.Kind || fresh.RawTarget != l.snapshot.RawTarget || fresh.State != source.TargetMissing {
		return fmt.Errorf("the link changed since it was read")
	}
	return source.VerifyLink(l.snapshot)
}

func (a *App) logTakenOut(ix *Index, l *GameLink, what string) {
	if a.Ops == nil {
		return
	}
	a.Ops.Add(oplog.Row{Op: oplog.LinkRemove, EnvID: ix.Env.ID, Subject: filepath.Base(l.Path), Target: l.Path,
		Detail: "broken link (" + strings.TrimSpace(l.Reason) + "; target " + l.Target + "): the game would not start with it; " + what})
}
