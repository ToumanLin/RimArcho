package cmds

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/oplog"
	"github.com/ToumanLin/RimArcho/internal/render"
)

// connectorStatus evaluates local policy only. It does not read login files,
// resolve a helper executable, contact Steam or imply that a transfer will work.
func connectorStatus(c *Ctx) *render.Doc {
	d, root := render.New("Workshop engine (local prerequisites only)")
	preference := "SteamCMD"
	if c.App.ConnectorPreferred() {
		preference = "RSC"
	}
	root.KV("preference", preference)
	if issue := c.App.ConnectorIssue(); issue != nil {
		root.KV("RSC unavailable", issue.Error())
	} else {
		root.KV("RSC", "eligible; connection not tested")
	}
	return d
}

// These views never ask the Connector for missing data. Resolve the selected
// instance first; a sibling's manifest is not evidence for this copy.
func modTimeline(c *Ctx, a *Args, ix *app.Index, id string) (*render.Doc, error) {
	view := a.Str("view")
	if a.Bool("diff") || (view != "versions" && view != "activity") {
		return nil, &UsageError{Msg: "choose --view versions or --view activity without --diff"}
	}
	search := strings.TrimSpace(a.Str("search"))
	if a.Bool("search") && (view != "versions" || search == "" || len(search) > 256) {
		return nil, &UsageError{Msg: "--search needs --view versions and 1 to 256 bytes of text"}
	}
	var offset uint64
	if a.Bool("offset") {
		n, err := strconv.ParseUint(a.Str("offset"), 10, 31)
		if err != nil {
			return nil, &UsageError{Msg: "give a nonnegative row offset"}
		}
		offset = n
	}
	ref := ix.Ref(id)
	if view == "activity" {
		return modActivity(c, ix, id, int(offset))
	}
	item, pin := c.App.WorkshopBase(ix, id)
	if item == "" {
		return nil, fmt.Errorf("%s: no Workshop item recorded for this copy", ref)
	}
	if pin == "" {
		pin = "unknown"
	}
	d, root := render.New(fmt.Sprintf("%s Workshop %s (offline)", ref, item))
	root.KV("installed manifest", pin)
	var p app.WorkshopHistoryPage
	var ok bool
	if search == "" {
		p, ok = c.App.CachedWorkshopHistory(item, uint32(offset))
	} else {
		p, ok = c.App.SearchCachedWorkshopHistory(item, search, uint32(offset))
	}
	if !ok {
		root.Add("No saved page at this offset. Check the first page or refresh Workshop history in the window.")
		return d, nil
	}
	root.KV("cached latest", p.Current)
	root.KV("index", fmt.Sprintf("%s; stale=%t; offset=%d; total=%d", p.Fetched.UTC().Format(time.RFC3339), p.Stale, p.Offset, p.Total))
	if _, page, i := p.OffPageRevision(pin); page != 0 {
		root.KV("installed change offset", strconv.Itoa(int(page)+i))
	}
	for _, row := range p.Rows {
		manifest := row.Manifest
		if manifest == "" {
			manifest = "unknown"
		}
		line := row.Updated.UTC().Format(time.RFC3339) + "  " + manifest
		if row.Notes != "" {
			line += "  " + timelineQuote(row.Notes)
		}
		root.Add(line)
	}
	if p.Next != 0 && search != "" {
		root.KV("next", fmt.Sprintf("repeat this search with offset=%d", p.Next))
	} else if p.Next != 0 {
		d.AddNext(fmt.Sprintf("archo mod %s --view versions --offset %d", ref, p.Next))
	}
	return d, nil
}

// Limit untrusted text before quoting; keep each record on one line.
func timelineQuote(s string) string {
	return strconv.Quote(trimRunes(strings.ToValidUTF8(s[:min(len(s), 256)], " "), 64))
}

func modActivity(c *Ctx, ix *app.Index, id string, offset int) (*render.Doc, error) {
	targets := map[string]string{}
	for _, other := range lineageIDs(ix, id) {
		ws, _ := c.App.WorkshopBase(ix, other)
		if ws != "" {
			targets[app.WorkshopActivityTarget(ws, "")] = "shared"
			targets[app.WorkshopActivityTarget(ws, id)] = "copy"
		}
	}
	rows, err := c.App.Operations(oplog.Query{Op: "workshop"})
	if err != nil {
		return nil, err
	}
	ref := ix.Ref(id)
	d, root := render.New(ref + " Workshop activity (local, newest first)")
	count := 0
	for _, row := range rows {
		scope := targets[row.Target]
		if scope == "" || (row.EnvID != "" && row.EnvID != ix.Env.ID) {
			continue
		}
		count++
		if count <= offset {
			continue
		}
		if count-offset > OpsDefault {
			d.AddNext(fmt.Sprintf("archo mod %s --view activity --offset %d", ref, offset+OpsDefault))
			break
		}
		root.Add(fmt.Sprintf("%s  %s  %s  %s  %s", row.At.UTC().Format(time.RFC3339), scope, row.Op, row.Result, timelineQuote(row.Detail)))
	}
	if count <= offset {
		root.Add("No recorded Workshop activity at this offset.")
	}
	return d, nil
}
