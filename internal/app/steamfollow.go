package app

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/ToumanLin/RimArcho/internal/env"
	"github.com/ToumanLin/RimArcho/internal/source"
	"github.com/ToumanLin/RimArcho/internal/store"
)

// Following Steam (03 §3.2 item 4). A player who uninstalls RimWorld and installs it again
// may get it in another Steam library (Steam offers its default one), and its Workshop
// folder goes with it: the recorded game folder is gone, and the recorded Workshop folder
// is gone or left empty while Steam downloads the subscriptions into the new library.
// Locating the game by hand moved its Data/ and Mods/ but not the Workshop folder, so an
// empty old Workshop folder turned every Workshop Mod into a tombstone ("Not installed")
// and nothing brought them back (Tieba, 2026-12-06). Steam's library config says where
// the game and its Workshop folder are now; RimArcho follows it when that is unambiguous.

// steamMove is one folder Steam moved: a Game Config's game folder (dir game:<env>) or
// the Workshop folder (dir "workshop").
type steamMove struct {
	dir, from, to string
	env           *env.Environment // the game folder's Game Config
	ws            *source.Source   // the Workshop folder's source
	layout        *source.Source   // Data/ or Mods/, moved within the game folder by an update
}

// steamMoves lists what Steam moved, without writing anything. A game folder follows only
// when exactly one installation's folder was a Steam game folder that is gone, and exactly
// one Steam library holds a RimWorld no Game Config uses. The Workshop folder follows when
// the registered one holds no Mod (gone or emptied) and a Steam library's Workshop folder
// does, the game's library first. Data/ and Mods/ follow when a game update moved them
// within the game folder (layoutMoves).
func (a *App) steamMoves() ([]steamMove, error) {
	es, err := a.Store.Envs()
	if err != nil {
		return nil, err
	}
	out, err := a.layoutMoves(es)
	if err != nil {
		return nil, err
	}
	used := map[string]bool{}
	gone := map[string]*env.Environment{} // by installation
	for _, e := range es {
		used[env.PathKey(e.GameRoot)] = true
		if env.WorkshopRootFor(e.GameRoot) != "" && !env.LooksLikeGameRoot(e.GameRoot) && gone[e.GameID] == nil {
			gone[e.GameID] = e
		}
	}
	if len(gone) == 1 {
		var found []string
		for _, g := range env.SteamGameFolders(a.Detect) {
			if !used[env.PathKey(g)] {
				found = append(found, g)
			}
		}
		if len(found) == 1 {
			for _, e := range gone {
				out = append(out, steamMove{dir: "game:" + e.ID, from: e.GameRoot, to: found[0], env: e})
			}
		}
	}
	ws, err := a.workshopFolder()
	if err != nil || ws == nil || ws.Status == source.StatusRebindPending || folderHasMods(ws.Root) {
		return out, err
	}
	// Steam keeps the Workshop items in the library that holds the game: a registered
	// folder next to a game that is there is Steam's, even empty (no subscriptions yet),
	// and another library's folder is only a leftover.
	for _, e := range es {
		if w := env.WorkshopRootFor(e.GameRoot); w != "" && env.PathKey(w) == env.PathKey(ws.Root) && env.LooksLikeGameRoot(e.GameRoot) {
			return out, nil
		}
	}
	for _, c := range env.WorkshopFolders(a.Detect) {
		if env.PathKey(c) == env.PathKey(ws.Root) || !folderHasMods(c) || a.checkRoots(c) != nil {
			continue
		}
		if o, err := a.overlapping(c, func(s *source.Source) bool { return s.ID == ws.ID }); err != nil {
			return out, err
		} else if o != nil {
			continue
		}
		out = append(out, steamMove{dir: "workshop", from: ws.Root, to: c, ws: ws})
		break
	}
	return out, nil
}

// layoutMoves lists the Data/ and Mods/ sources of games that now keep them elsewhere in the
// same folder: 1.7.5041 for macOS moved them from beside RimWorld.app into it
// (env.ContentDir). Nothing moves while Data/Core is missing, as in the middle of an update.
func (a *App) layoutMoves(es []*env.Environment) ([]steamMove, error) {
	var out []steamMove
	seen := map[string]bool{}
	for _, e := range es {
		if e.GameRoot == "" || seen[e.GameID] || !dirExists(filepath.Join(env.DataDir(e.GameRoot), "Core")) {
			continue
		}
		seen[e.GameID] = true
		srcs, err := a.Store.Sources(e.GameID)
		if err != nil {
			return nil, err
		}
		for _, s := range srcs {
			if s.EnvID != e.GameID || s.Status == source.StatusRetired {
				continue
			}
			name, to := "Data", env.DataDir(e.GameRoot)
			switch s.Kind {
			case source.Official:
			case source.Local:
				name, to = "Mods", env.ModsDir(e.GameRoot)
			default:
				continue
			}
			if env.PathKey(s.Root) != env.PathKey(to) && env.InGameLayout(s.Root, e.GameRoot, name) {
				out = append(out, steamMove{from: s.Root, to: to, layout: s})
			}
		}
	}
	return out, nil
}

// folderHasMods reports whether root has a Mod folder (a subfolder with About/About.xml).
func folderHasMods(root string) bool {
	des, err := os.ReadDir(root)
	if err != nil {
		return false
	}
	for _, de := range des {
		if (de.IsDir() || de.Type()&os.ModeSymlink != 0) && source.HasAbout(filepath.Join(root, de.Name())) {
			return true
		}
	}
	return false
}

// FollowSteam moves the records of the folders Steam moved (steamMoves) and says what it
// did, one line each. The game folder moves as "locate" does (SetDirectory: every Game
// Config of the installation, its Data/ and Mods/); the Workshop folder is re-bound
// (03 §4.2): at once when most of its Mod folders are Workshop items RimArcho knew there,
// otherwise by the sample check, which may leave it waiting for the player's answer.
func (a *App) FollowSteam() ([]string, error) {
	moves, err := a.steamMoves()
	if err != nil || len(moves) == 0 {
		return nil, err
	}
	var notes []string
	for _, m := range moves {
		if m.layout != nil {
			if err := a.Store.MoveRecords(nil, []store.SourceMove{{Src: m.layout, Rebind: m.to}}, nil); err != nil {
				return notes, err
			}
			notes = append(notes, fmt.Sprintf("RimWorld now keeps %s at %s; src:%s follows it (was %s)", filepath.Base(m.to), m.to, m.layout.Label, m.from))
			continue
		}
		if m.env == nil {
			continue
		}
		if err := a.SetDirectory(m.dir, m.to); err != nil {
			notes = append(notes, fmt.Sprintf("Steam has RimWorld at %s; locating env:%s's game folder there failed: %v", m.to, m.env.Name, err))
			continue
		}
		notes = append(notes, fmt.Sprintf("Steam moved RimWorld to %s; env:%s follows it (was %s)", m.to, m.env.Name, m.from))
	}
	// The game's move may change which Workshop folder comes first: ask again.
	if moves, err = a.steamMoves(); err != nil {
		return notes, err
	}
	for _, m := range moves {
		if m.ws == nil {
			continue
		}
		ch, err := a.followWorkshop(m.ws, m.to)
		if err != nil {
			return notes, err
		}
		switch ch.Action {
		case "rebound":
			notes = append(notes, fmt.Sprintf("Steam's Workshop folder is now %s; src:%s follows it (was %s)", m.to, m.ws.Label, m.from))
		case "rebind-pending":
			notes = append(notes, fmt.Sprintf("Steam's Workshop folder is now %s, but few of its Mods match the ones RimArcho knew; answer: archo env rebind src:%s yes|no", m.to, m.ws.Label))
		}
	}
	a.ixCache, a.stCache, a.prCache = nil, nil, nil
	return notes, nil
}

// followWorkshop re-binds the Workshop folder ws to root. A Workshop folder's subfolders are
// named by Workshop ID, which is the item's identity: when at least RebindRate of root's
// Mod folders are IDs ws had an Instance for (tombstones included: an emptied folder
// turned them into tombstones), it is the same set of subscriptions, re-downloaded and
// maybe updated since, and binds at once. Otherwise the sample check decides (03 §4.2).
func (a *App) followWorkshop(ws *source.Source, root string) (SourceChange, error) {
	old, err := a.Store.SourceSemantics(ws.ID)
	if err != nil {
		return SourceChange{}, err
	}
	des, err := os.ReadDir(root)
	if err != nil {
		return SourceChange{}, err
	}
	mods, known := 0, 0
	for _, de := range des {
		if !source.HasAbout(filepath.Join(root, de.Name())) {
			continue
		}
		mods++
		if _, ok := old[strings.ToLower(de.Name())]; ok {
			known++
		}
	}
	if len(old) > 0 && mods > 0 && float64(known)/float64(mods) >= source.RebindRate {
		ch := SourceChange{Source: ws, OldRoot: ws.Root, Action: "rebound"}
		return ch, a.Store.MoveRecords(nil, []store.SourceMove{{Src: ws, Rebind: root}}, nil)
	}
	return a.rebind(ws, root)
}
