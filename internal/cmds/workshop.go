package cmds

import (
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/oplog"
	"github.com/ToumanLin/RimArcho/internal/render"
	"github.com/ToumanLin/RimArcho/internal/steamworks"
)

// Subscribing through the Steam client (16 §2.9, 11 §2).
func init() {
	dry := []Flag{{Name: "dry-run", Help: "show what would happen"}}
	register(&Command{Name: "workshop unsubscribe", Args: "<ref…>", Summary: "unsubscribe in Steam: Steam deletes the Workshop folder (refused while the game runs; plans that use it show it missing)",
		MinArgs: 1, MaxArgs: -1, Flags: dry, Run: func(c *Ctx, a *Args) (*render.Doc, error) { return workshopCmd(c, a, steamworks.Unsubscribe) }})
	register(&Command{Name: "workshop subscribe", Args: "<ref…>", Summary: "subscribe again in Steam to an unsubscribed leftover",
		MinArgs: 1, MaxArgs: -1, Flags: dry, Run: func(c *Ctx, a *Args) (*render.Doc, error) { return workshopCmd(c, a, steamworks.Subscribe) }})
	register(&Command{Name: "workshop resubscribe", Args: "<ref…>", Summary: "resubscribe and wait for Steam to download mods; local edits are lost (refused while the game runs)",
		MinArgs: 1, MaxArgs: -1, Flags: dry, Run: func(c *Ctx, a *Args) (*render.Doc, error) { return workshopCmd(c, a, steamworks.Resubscribe) }})
	register(&Command{Name: "workshop state", Args: "<ref…>", Summary: "ask Steam for item state; without Steam, show local folders with account state unknown",
		MinArgs: 1, MaxArgs: -1, Run: workshopStateCmd})
	register(&Command{Name: "workshop verify", Args: "<id|#ref...>", Summary: "verify installed Workshop revisions without upgrading", MinArgs: 1, MaxArgs: -1, Flags: []Flag{{Name: "repair", Help: "restore differing files of the installed Steam manifest; overwrites local edits"}}, Run: func(c *Ctx, a *Args) (*render.Doc, error) {
		if !playerCommunityAction(c) {
			return nil, fmt.Errorf("only the player can verify Steam Workshop files")
		}
		return subscriptionDoc(c.App.CheckWorkshopCopies(c.Context, a.Pos, a.Bool("repair")))
	}})
	register(&Command{Name: "workshop handoff", Args: "<id>", Summary: "check for a Steam-installed copy; --apply subscribes if needed and switches from SteamCMD", MinArgs: 1, MaxArgs: 1, Flags: []Flag{{Name: "apply", Help: "subscribe if needed and switch lists; Steam may download files and the old copy may be recycled"}}, Run: workshopHandoffCmd})
	register(&Command{Name: "workshop collection", Args: "create <title> <item> | add|remove <collection> <item>", Summary: "create a private Steam collection or edit one item in your own collection (player approval per change)", MinArgs: 3, MaxArgs: 3, Run: workshopCollectionCmd})
	register(&Command{Name: "workshop account-download", Args: "<id|url>", Summary: "approve and download an accessible Workshop Mod to a separate folder (player only)", MinArgs: 1, MaxArgs: 1, Run: workshopAccountCmd})
	register(&Command{Name: "workshop forget-login", Summary: "forget the Steam Connector login on this device (player only)", Run: func(c *Ctx, _ *Args) (*render.Doc, error) {
		if !playerCommunityAction(c) {
			return nil, fmt.Errorf("only the player can forget a Steam login")
		}
		if err := c.App.ForgetWorkshopLogin(); err != nil {
			return nil, err
		}
		d, _ := render.New("Steam Connector login forgotten")
		return d, nil
	}})
	register(&Command{Name: "workshop history", Args: "<id|url>...", Summary: "list recent Workshop changes and Steam manifest IDs (Connector)", MinArgs: 1, MaxArgs: 100, Flags: []Flag{{Name: "offset", Value: "N", Help: "Steam change offset (30 per page)"}, {Name: "refresh", Help: "refresh history; with multiple IDs, build or update each full index in one anonymous batch"}}, Run: workshopHistoryBatchCmd})
	register(&Command{Name: "workshop snapshot", Args: "<ref> [manifest]", Summary: "export a Workshop version by ID or URL; --switch uses a separate backup, --replace changes the selected copy", MinArgs: 1, MaxArgs: 2, Flags: []Flag{
		{Name: "backup", Help: "save to the backup library (ID or exact #ref)"},
		{Name: "switch", Help: "save a separate backup and switch the active plan to it (manifest or latest); keep original files"},
		{Name: "replace", Help: "direct player CLI: exact #ref and numeric manifest; overwrite managed files or switch an enabled Steam entry to an independent copy"},
		{Name: "resume", Help: "direct player CLI: exact #ref only; resume automatic updates without downloading"},
	}, Notes: []string{
		"Choose at most one action. A manifest is required except with --resume.",
		"archo workshop snapshot \"#ref\" <manifest> --replace",
		"archo workshop snapshot \"#ref\" --resume",
	}, Run: workshopVersionsCmd})
	register(&Command{Name: "workshop favorites", Summary: "list your current Steam Workshop favorites (player only)", Run: workshopFavoritesCmd})
	register(&Command{Name: "workshop favorite", Args: "<ref> add|remove", Summary: "add to or remove from your Steam favorites without subscribing (player only)", MinArgs: 2, MaxArgs: 2, Run: workshopFavoriteCmd})
	register(&Command{Name: "workshop vote", Args: "<ref> [up|down]", Summary: "show or cast your vote on a Workshop item with your Steam account (player only: refused under MCP and Archo)",
		MinArgs: 1, MaxArgs: 2, Run: workshopVoteCmd,
		Notes: []string{"without up or down it shows the current vote; Steam has no way to withdraw a vote, only to change it"}})
}

// workshopVoteCmd reads or casts a vote (11 §2.4). A vote is public and in the player's name,
// so it is refused as an MCP call and, typed to archo, in a process whose inherited origin is
// mcp or agent (one Archo or an MCP server started). That variable can be unset, so it keeps
// Archo's own shell out, not every agent. The command panels of the window and the TUI are
// the player's and are never refused, whoever started the window.
func workshopVoteCmd(c *Ctx, a *Args) (*render.Doc, error) {
	if !playerCommunityAction(c) {
		return nil, fmt.Errorf("voting on the Workshop uses the player's Steam account: only the player votes, in RimArcho's window or archo workshop vote")
	}
	dir := ""
	if len(a.Pos) == 2 {
		dir = a.Pos[1]
		if dir != steamworks.Up && dir != steamworks.Down {
			return nil, &UsageError{Msg: "the vote is up or down, not " + dir}
		}
	}
	v, err := c.App.WorkshopVote(a.Pos[0], dir)
	if err != nil {
		return nil, steamErr(err)
	}
	what := map[string]string{steamworks.Up: "voted up", steamworks.Down: "voted down", steamworks.None: "not voted"}[v.Vote]
	head := "your vote: " + what
	if dir != "" {
		head = what
	}
	d, root := render.New(head)
	item := "ws:" + v.WorkshopID
	if v.Name != "" {
		item = v.Name + "  " + item
	}
	root.KV("item", item)
	if dir == "" && v.Vote == steamworks.None {
		d.AddNext("archo workshop vote " + a.Pos[0] + " up")
	}
	return d, nil
}

func workshopCmd(c *Ctx, a *Args, action string) (*render.Doc, error) {
	last := map[int]int{}
	b := app.BatchCalls{
		Stopped: func() bool { return c.Context != nil && c.Context.Err() != nil },
		Progress: func(i int, got, total int64) {
			if Progress == nil {
				return
			}
			bucket := 0
			if total > 0 {
				bucket = min(int(float64(got)*10/float64(total)), 10)
			}
			old, seen := last[i]
			if !seen || bucket != old {
				last[i] = bucket
				if total > 0 {
					Progress(fmt.Sprintf("progress: %s downloading %d%% (%d / %d bytes)", a.Pos[i], bucket*10, got, total))
				} else {
					Progress("progress: " + a.Pos[i] + " waiting for Steam")
				}
			}
		},
		Done: func(i int, err error) {
			if Progress == nil {
				return
			}
			if err == nil {
				Progress("progress: " + a.Pos[i] + " downloaded")
			} else {
				Progress("progress: " + a.Pos[i] + " " + err.Error())
			}
		},
	}
	op, err := c.App.Workshop(action, a.Pos, a.Bool("dry-run"), b)
	if err != nil && op == nil {
		return nil, steamErr(err)
	}
	ix, ierr := c.App.Index()
	if ierr != nil {
		return nil, ierr
	}
	verb := map[string]string{steamworks.Subscribe: "subscribed", steamworks.Unsubscribe: "unsubscribed", steamworks.Resubscribe: "resubscribed"}[action]
	items := fmt.Sprintf("%d Workshop items", len(op.Items))
	if len(op.Items) == 1 {
		items = "1 Workshop item"
	}
	head := verb + " " + items
	if op.DryRun {
		head = "dry run, nothing changed: would " + action + " " + items
	}
	d, root := render.New(head)
	for _, it := range op.Items {
		n := root.Add(fmt.Sprintf("%s %s  ws:%s", ix.Ref(it.ID), it.Name, it.WorkshopID))
		if it.Folder != "" {
			what := "Steam deletes"
			if op.DryRun {
				what = "Steam would delete"
			}
			if action == steamworks.Resubscribe {
				what = "RimArcho moves to the recycle bin before Steam re-downloads; local edits are lost:"
				if op.DryRun {
					what = "RimArcho would move to the recycle bin before Steam re-downloads; local edits are lost:"
				}
			}
			n.KV("folder", what+" "+it.Folder)
		}
		if len(it.UsedBy) > 0 {
			n.KV("warning", usedByWarning(it.UsedBy))
		}
		for _, line := range it.Links.Lines() {
			n.KV("affected link", line)
		}
		if it.Reason != "" {
			n.KV("not resubscribed", it.Reason)
		} else if it.Result != "" {
			n.KV("steam", it.Result+" · "+steamworks.StateText(it.State))
		}
	}
	switch {
	case op.DryRun:
		d.AddNext("archo workshop " + action + " " + strings.Join(a.Pos, " "))
	case action == steamworks.Resubscribe && err == nil:
		root.KV("note", "Steam downloads have finished; the next scan sees the downloaded folders")
	case action == steamworks.Resubscribe:
		root.KV("note", "some downloads did not finish; check Steam and the item results")
	case action == steamworks.Subscribe:
		root.KV("note", "Steam downloads it in the background; the next scan sees it subscribed")
	default:
		root.KV("note", "the next scan sees the folders gone")
	}
	return d, err
}

func workshopStateCmd(c *Ctx, a *Args) (*render.Doc, error) {
	op, err := c.App.WorkshopState(a.Pos)
	if err != nil {
		return nil, steamErr(err)
	}
	ix, err := c.App.Index()
	if err != nil {
		return nil, err
	}
	head := fmt.Sprintf("Steam state of %d Workshop items", len(op.Items))
	if op.Local {
		head = fmt.Sprintf("Local state of %d Workshop items (Steam account state unknown)", len(op.Items))
	}
	d, root := render.New(head)
	if op.Local {
		root.KV("note", op.Note+"; showing local folders only; subscription and update state unknown")
	}
	for _, it := range op.Items {
		state := steamworks.StateText(it.State)
		if op.Local {
			state = "no local folder found"
			if it.Installed {
				state = "local folder present"
			}
		}
		n := root.Add(fmt.Sprintf("%s %s  ws:%s  %s", ix.Ref(it.ID), it.Name, it.WorkshopID, state))
		if op.Local {
			n.KV("folder", it.Folder)
		}
	}
	return d, nil
}

// steamErr: when Steam is out of reach, say where to do it by hand.
func steamErr(err error) error {
	var u *app.SteamUnavailable
	if errors.As(err, &u) && len(u.URLs) > 0 {
		return fmt.Errorf("%w; do it on the Workshop page: %s", err, strings.Join(u.URLs, " "))
	}
	return err
}

func playerCommunityAction(c *Ctx) bool {
	origin := os.Getenv(oplog.EnvVar)
	return !IsMCP(c.Context) && !(IsShell(c.Context) && (origin == oplog.Agent || origin == oplog.MCP))
}

func workshopHandoffCmd(c *Ctx, a *Args) (*render.Doc, error) {
	if !playerCommunityAction(c) {
		return nil, fmt.Errorf("only the player can transfer a Workshop copy")
	}
	status, err := c.App.WorkshopHandoff(c.Context, a.Pos[0], a.Bool("apply"))
	if err != nil {
		return nil, steamErr(err)
	}
	d, root := render.New("Steam Workshop")
	root.KV("ws:"+a.Pos[0], status)
	return d, nil
}

func workshopFavoriteCmd(c *Ctx, a *Args) (*render.Doc, error) {
	if !playerCommunityAction(c) {
		return nil, fmt.Errorf("only the player can change Steam favorites")
	}
	add := a.Pos[1] == "add"
	if !add && a.Pos[1] != "remove" {
		return nil, &UsageError{Msg: "use add or remove for Steam favorites"}
	}
	id, err := c.App.WorkshopFavorite(a.Pos[0], add)
	if err != nil {
		return nil, steamErr(err)
	}
	title := "removed from Steam favorites"
	if add {
		title = "added to Steam favorites"
	}
	d, root := render.New(title)
	root.KV("item", "ws:"+id)
	return d, nil
}

func workshopFavoritesCmd(c *Ctx, _ *Args) (*render.Doc, error) {
	if !playerCommunityAction(c) {
		return nil, fmt.Errorf("only the player can read Steam favorites")
	}
	items, err := c.App.WorkshopFavorites()
	if err != nil {
		return nil, err
	}
	d, root := render.New(fmt.Sprintf("Steam favorites: %d", len(items)))
	for _, item := range items {
		root.KV("ws:"+item.ID, item.Title)
	}
	return d, nil
}

func workshopVersionsCmd(c *Ctx, a *Args) (*render.Doc, error) {
	if !playerCommunityAction(c) {
		return nil, fmt.Errorf("only the player can request Workshop versions")
	}
	if len(a.flags) > 1 {
		return nil, &UsageError{Msg: "choose only one of --backup, --switch, --replace or --resume"}
	}
	if a.Bool("replace") || a.Bool("resume") {
		return workshopCopyAction(c, a)
	}
	if len(a.Pos) != 2 || a.Pos[1] == "" {
		return nil, &UsageError{Msg: "give a manifest from workshop history"}
	}
	manifest := a.Pos[1]
	if a.Bool("backup") || a.Bool("switch") {
		r, err := c.App.SaveWorkshopVersion(c.Context, a.Pos[0], manifest, a.Bool("switch"))
		if r == nil || r.Copy == nil {
			return nil, err
		}
		d, root := render.New("Workshop version backup")
		root.KV("folder", r.Copy.Dir)
		root.KV("manifest", manifest)
		if r.Swap != nil {
			root.KV("active plan", "switched")
		}
		return d, err
	}
	_, path, err := c.App.WorkshopVersions(a.Pos[0], manifest)
	if err != nil {
		return nil, err
	}
	if path != "" {
		d, root := render.New("Workshop snapshot (not installed)")
		root.KV("folder", path)
		return d, nil
	}
	return nil, fmt.Errorf("no snapshot exported")
}

func workshopCopyAction(c *Ctx, a *Args) (*render.Doc, error) {
	origin := os.Getenv(oplog.EnvVar)
	if !IsShell(c.Context) || (origin != "" && origin != oplog.CLI) {
		return nil, fmt.Errorf("only the player can change a Workshop copy directly from the CLI")
	}
	ref := a.Pos[0]
	if !strings.HasPrefix(ref, "#") || len(ref) == 1 {
		return nil, &UsageError{Msg: "select an exact Workshop copy by #ref"}
	}
	if a.Bool("resume") {
		if len(a.Pos) != 1 {
			return nil, &UsageError{Msg: "--resume takes only an exact #ref, without a manifest"}
		}
		if err := c.App.ResumeWorkshopUpdates(ref); err != nil {
			return nil, err
		}
		d, root := render.New("Workshop updates resumed (no download)")
		root.KV("copy", ref)
		return d, nil
	}
	manifest := ""
	if len(a.Pos) == 2 {
		manifest = a.Pos[1]
	}
	n, err := strconv.ParseUint(manifest, 10, 64)
	if err != nil || n == 0 || n == ^uint64(0) || strconv.FormatUint(n, 10) != manifest {
		return nil, &UsageError{Msg: "--replace requires an exact numeric manifest from workshop history"}
	}
	r, err := c.App.ReplaceWorkshopVersion(c.Context, ref, manifest)
	if err != nil {
		return nil, err
	}
	title := "Workshop version replaced"
	if r.OnlyPaused {
		title = "Workshop version kept (no download)"
	}
	d, root := render.New(title)
	root.KV("selected copy", ref)
	root.KV("manifest", manifest)
	if r.Swap != nil {
		root.KV("active plan", "switched to an independent copy; Steam files unchanged")
	}
	if r.CopyMod != nil && c.App.WorkshopUpdatesPaused(r.CopyMod.ID) {
		root.KV("automatic updates", "paused for the installed copy")
	}
	return d, nil
}

func workshopHistoryBatchCmd(c *Ctx, a *Args) (*render.Doc, error) {
	if !playerCommunityAction(c) {
		return nil, fmt.Errorf("only the player can request Workshop versions")
	}
	if len(a.Pos) == 1 {
		return workshopHistoryCmd(c, a)
	}
	if !a.Bool("refresh") || a.Bool("offset") {
		return nil, &UsageError{Msg: "multiple Workshop IDs require --refresh without --offset"}
	}
	results, err := c.App.RefreshWorkshopHistories(c.Context, a.Pos)
	if len(results) == 0 {
		return nil, err
	}
	if err != nil {
		return nil, err
	}
	d, failed := historyBatchDoc(results)
	if failed > 0 {
		c.ExitCode = ExitError // the failed items are named among the others
	}
	return d, nil
}

func historyBatchDoc(results []app.HistoryRefresh) (*render.Doc, int) {
	d, root := render.New("Workshop history indexes")
	var failed int
	for _, r := range results {
		if r.Err != nil {
			failed++
			root.KV(r.Item, "failed: "+r.Err.Error())
			continue
		}
		root.KV(r.Item, fmt.Sprintf("%d changes saved", r.Total))
	}
	return d, failed
}

func workshopHistoryCmd(c *Ctx, a *Args) (*render.Doc, error) {
	var offset uint64
	if a.Bool("offset") {
		v, err := strconv.ParseUint(a.Str("offset"), 10, 32)
		if err != nil {
			return nil, &UsageError{Msg: "give a nonnegative change offset"}
		}
		offset = v
	}
	page, err := c.App.WorkshopHistory(c.Context, a.Pos[0], uint32(offset), a.Bool("refresh"))
	if err != nil {
		return nil, err
	}
	d, root := render.New(fmt.Sprintf("Workshop history (%d changes)", page.Total))
	if page.Indexed && page.Stale {
		root.KV("offline index", page.Fetched.Format(time.RFC3339))
	}
	if page.Next != 0 {
		d.AddNext(fmt.Sprintf("archo workshop history %s --offset %d", page.Item, page.Next))
	}
	for _, row := range page.Rows {
		label := row.Updated.Format("2006-01-02 15:04:05 UTC")
		if row.Current {
			label += " (current)"
		}
		value := row.Manifest
		if value == "" {
			value = "no manifest provided"
		}
		root.KV(label, value)
		if row.Notes != "" {
			root.KV("change notes", row.Notes)
		}
	}
	return d, nil
}

func workshopAccountCmd(c *Ctx, a *Args) (*render.Doc, error) {
	if !playerCommunityAction(c) {
		return nil, fmt.Errorf("only the player can sign in to Steam")
	}
	path, err := c.App.WorkshopAccountDownload(a.Pos[0])
	if err != nil {
		return nil, err
	}
	d, root := render.New("Workshop download (not installed)")
	root.KV("folder", path)
	return d, nil
}

func workshopCollectionCmd(c *Ctx, a *Args) (*render.Doc, error) {
	if !playerCommunityAction(c) {
		return nil, fmt.Errorf("only the player can change Steam collections")
	}
	link, changed, err := c.App.ChangeWorkshopCollection(c.Context, a.Pos[0], a.Pos[1], a.Pos[2])
	if err != nil {
		return nil, err
	}
	title := "Steam collection unchanged"
	if changed {
		title = "Steam collection updated"
	}
	d, root := render.New(title)
	root.KV("collection", link)
	return d, nil
}
