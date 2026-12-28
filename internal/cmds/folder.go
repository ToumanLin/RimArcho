package cmds

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/render"
	"github.com/ToumanLin/RimArcho/internal/source"
)

// Mod folders (03 §2): the folders every environment shares. MCP reads them with
// status show=folders; changing them is left to the player, like environments.

func init() {
	register(&Command{Name: "folder check", Summary: "check all managed directories, including games, the lock library and packs", MaxArgs: 0, Run: folderCheck})
	register(&Command{Name: "folder set", Args: "<directory-id> <dir>", Summary: "locate a directory you moved; keep its mods and lists", MinArgs: 2, MaxArgs: 2, Run: folderSet})
	register(&Command{Name: "folder move", Args: "<directory-id>|local <dir>", Summary: "move a managed directory (local: all of RimArcho's local folder) to a new location", MinArgs: 2, MaxArgs: 2, Flags: []Flag{{Name: "dry-run", Help: "preview the move and affected links"}}, Run: folderMove})
	register(&Command{Name: "folder move-to-game-drive", Summary: "move RimArcho's Mod folders an older version kept in its local folder (backup library, packs, Archo Monitor, downloads) to RimArcho\\ on the game's drive", MaxArgs: 0, Flags: []Flag{{Name: "dry-run", Help: "list the folders, their size and the free space"}, {Name: "to", Value: "<dir>", Help: "the folder to move them into (default RimArcho\\ at the root of the game's drive)"}}, Run: folderToGameDrive})
	register(&Command{Name: "folder list", Summary: "list the mod folders every Game Config shares (Workshop, SteamCMD, others)", MaxArgs: 0, Run: folderList})
	register(&Command{Name: "folder add", Args: "workshop|steamcmd|extra <dir>", Summary: "add a shared mod folder (a second Workshop folder replaces the first)",
		MinArgs: 2, MaxArgs: 2, Run: folderAdd})
	register(&Command{Name: "folder remove", Args: "<src:label>", Summary: "forget a shared mod folder (its files stay)", MinArgs: 1, MaxArgs: 1, Run: folderRemove})
}

func folderCheck(c *Ctx, a *Args) (*render.Doc, error) {
	dirs, err := c.App.ManagedDirectories()
	if err != nil {
		return nil, err
	}
	d, root := render.New("managed directories")
	var rows [][]string
	for _, dir := range dirs {
		rows = append(rows, []string{dir.ID, dir.Label, dir.Path, dir.Status})
		if dir.Status != "ok" && dir.Status != "unused" {
			d.AddNext("archo folder set " + quoteArg(dir.ID) + " <new-dir>")
		}
	}
	root.AddColumns(rows)
	return d, nil
}

func folderSet(c *Ctx, a *Args) (*render.Doc, error) {
	// A game folder several Game Configs share moves for all of them: say which (03 §6).
	var configs []string
	if dirs, err := c.App.ManagedDirectories(); err == nil {
		for _, dir := range dirs {
			if dir.ID == a.Pos[0] {
				configs = dir.Configs
			}
		}
	}
	if err := c.App.SetDirectory(a.Pos[0], a.Pos[1]); err != nil {
		return nil, err
	}
	d, root := render.New("directory located: " + a.Pos[1])
	if len(configs) > 1 {
		root.KV("Game Configs moved with it", strings.Join(configs, ", "))
	}
	return d, nil
}

func folderMove(c *Ctx, a *Args) (*render.Doc, error) {
	target := a.Pos[1]
	if _, err := os.Lstat(target); err == nil {
		// A folder that exists is read as the window's "move to…" reads it (16 §2.14): the
		// folder itself when empty, else a folder of the directory's name inside it; the
		// folder holding the directory leaves it where it is, and the data directory takes
		// the save backups back to their default place.
		if target, err = c.App.DirectoryMoveTarget(a.Pos[0], target); err != nil {
			return nil, err
		}
	}
	preview, err := c.App.PlanDirectoryMove(a.Pos[0], target)
	if errors.Is(err, app.ErrMoveInPlace) {
		d, _ := render.New("directory already at " + target + "; nothing moved")
		return d, nil
	}
	if err != nil {
		return nil, err
	}
	if a.Bool("dry-run") {
		d, root := render.New("directory move preview: " + target)
		localMoveLines(c, root, a.Pos[0])
		for _, line := range preview.Lines() {
			root.KV("affected link", line)
		}
		return d, nil
	}
	unmade := c.App.DirectoryUnmade(a.Pos[0])
	copied, err := c.App.MoveDirectory(a.Pos[0], target)
	if err != nil {
		return nil, err
	}
	d, root := render.New("directory moved: " + target)
	localMoveLines(c, root, a.Pos[0])
	switch {
	case unmade:
		// nothing was there to move (1.1.11 VM round V3, nit 9: it said "renamed (same drive)"
		// for a move from C: to D:)
		root.KV("how", "nothing to move: the folder was not made yet; it is made at the new place")
	case copied:
		root.KV("how", "copied and checked (another drive; the old directory is in the recycle bin)")
	default:
		root.KV("how", "renamed (same drive)")
	}
	return d, nil
}

func folderToGameDrive(c *Ctx, a *Args) (*render.Doc, error) {
	if a.Bool("dry-run") {
		p, err := c.App.GameDriveMovePlanTo(true, a.Str("to"))
		if err != nil {
			return nil, err
		}
		if p == nil {
			d, _ := render.New("nothing to move: RimArcho's linked folders are on the game's drive, or the game is on the local folder's drive")
			return d, nil
		}
		d, root := render.New("move to the game's drive (preview): " + p.Root)
		for _, f := range p.Folders {
			root.KV(f.ID, fmt.Sprintf("%s → %s (%s)", f.From, f.To, render.Size(f.Bytes)))
		}
		root.KV("total", render.Size(p.Bytes))
		if p.Free >= 0 {
			root.KV("free there", render.Size(p.Free))
		}
		if !p.OnGameDrive {
			root.KV("note", "not on the game's drive "+p.Drive)
		}
		return d, nil
	}
	last, say := "", c.progressCtx()
	ctx := c.Context
	if ctx == nil {
		ctx = context.Background()
	}
	moved, err := c.App.MoveToGameDrive(ctx, a.Str("to"), func(p app.DriveMoveProgress) {
		if p.Folder != "" && p.Folder != last && say != nil {
			last = p.Folder
			say(fmt.Sprintf("progress: moving %s (%d of %d)", p.Folder, p.I, p.N))
		}
	})
	if moved != nil && len(moved.Folders) > 0 {
		d, root := render.New("moved to the game's drive: " + moved.Root)
		for _, f := range moved.Folders {
			root.KV(f.ID, f.From+" → "+f.To)
		}
		if err != nil {
			root.KV("stopped", err.Error()+"; run it again to move the rest")
		}
		return d, nil
	}
	if err != nil {
		return nil, err
	}
	d, _ := render.New("nothing moved")
	return d, nil
}

// localMoveLines lists, for a move of RimArcho's local folder (folder move local), the
// folders that move with it and those the player moved elsewhere, which stay.
func localMoveLines(c *Ctx, root *render.Node, id string) {
	if id != app.LocalRootID {
		return
	}
	moves, stay, err := c.App.LocalMoveFolders()
	if err != nil {
		return
	}
	for _, d := range moves {
		root.KV("moves with it", d.ID+"  "+d.Path)
	}
	for _, d := range stay {
		root.KV("stays", d.ID+"  "+d.Path)
	}
}

func folderList(c *Ctx, a *Args) (*render.Doc, error) {
	fs, err := c.App.Folders()
	if err != nil {
		return nil, err
	}
	counts, err := c.App.Store.LiveCounts()
	if err != nil {
		return nil, err
	}
	d, root := render.New(fmt.Sprintf("mod folders: %d (every Game Config)", len(fs)))
	var rows [][]string
	hasWS := false
	for _, s := range fs {
		st := fmt.Sprintf("%d mods", counts[s.ID])
		switch s.Status {
		case source.StatusOK:
		case source.StatusRebindPending:
			st += "  [rebind-pending → " + s.PendingRoot + "]"
		default:
			st += "  [" + s.Status + "]"
		}
		kind := string(s.Kind)
		if app.OwnFolder(s) {
			kind += ", RimArcho's"
		}
		if s.Kind == source.Workshop && s.Status != source.StatusRetired {
			hasWS = true
		}
		rows = append(rows, []string{s.Ref(), kind, s.Root, st})
	}
	root.AddColumns(rows)
	if !hasWS {
		if ws := c.App.DetectWorkshop(); ws != "" {
			root.KV("steam", "Workshop folder found: "+ws)
			d.AddNext("archo folder add workshop " + quoteArg(ws))
		}
	}
	d.AddNext("archo folder add steamcmd|extra <dir>")
	return d, nil
}

func folderAdd(c *Ctx, a *Args) (*render.Doc, error) {
	kind, err := source.ParseKind(a.Pos[0])
	if err != nil {
		return nil, &UsageError{Msg: err.Error()}
	}
	ch, err := c.App.FolderAdd(kind, a.Pos[1])
	if err != nil {
		return nil, err
	}
	return folderDoc(ch), nil
}

func folderRemove(c *Ctx, a *Args) (*render.Doc, error) {
	ch, err := c.App.FolderRemove(a.Pos[0])
	if err != nil {
		return nil, err
	}
	return folderDoc(ch), nil
}

func folderDoc(ch app.SourceChange) *render.Doc {
	s := ch.Source
	d, root := render.New(fmt.Sprintf("%s  %s", s.Ref(), ch.Action))
	switch ch.Action {
	case "removed":
		root.KV("folder", s.Root+" (its files stay; its mods become tombstones on the next scan)")
	case "rebind-pending":
		root.KV("folder", s.PendingRoot)
		root.KV("from", ch.OldRoot)
		d.AddNext("archo env rebind " + s.Ref() + " yes|no")
	default:
		root.KV("folder", s.Root)
		if ch.OldRoot != "" {
			root.KV("from", ch.OldRoot)
		}
		if s.Status == source.StatusMissing {
			root.KV("status", "missing (not scanned until it is there)")
		}
	}
	if r := ch.Rebind; r != nil {
		root.KV("sample", rebindSample(r))
	}
	d.AddNext("archo scan")
	return d
}

// rebindSample is how many of the sampled mods the new folder still has.
func rebindSample(r *source.RebindResult) string {
	if len(r.Samples) == 0 {
		return "no mods in the new folder to compare"
	}
	return fmt.Sprintf("%d/%d matched (%.0f%%, need %.0f%%)", r.Matched, len(r.Samples), r.Rate*100, source.RebindRate*100)
}
