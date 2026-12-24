package app

import (
	"context"
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strconv"
	"strings"

	"github.com/ToumanLin/RimArcho/internal/env"
	"github.com/ToumanLin/RimArcho/internal/loadout"
	"github.com/ToumanLin/RimArcho/internal/oplog"
	"github.com/ToumanLin/RimArcho/internal/steamworks"
	"github.com/ToumanLin/RimArcho/internal/store"
)

// The operation log (02 §1, 04 §4, 13 §1.3). The App owns one *oplog.Log (Ops); the
// primitives that change the player's files write it, never the surfaces. A nil Ops does
// nothing.

// SetOrigin sets this process's origin (gui, tui, cli, mcp): the surfaces call it once in
// main. An origin inherited from a parent process (oplog.EnvVar) wins, so the scans and
// helpers the window starts write gui rows and Archo's MCP server writes agent rows; the
// variable is then set for this process's own children.
func (a *App) SetOrigin(origin string) {
	origin = oplog.OriginFromEnv(origin)
	a.Ops.SetOrigin(origin)
	os.Setenv(oplog.EnvVar, origin)
}

// PruneOps trims the log to its retention (oplog.MaxAge, oplog.MaxRows). The GUI and TUI
// call it in the background once the first page has drawn.
func (a *App) PruneOps() {
	if n, err := a.Ops.Prune(); err != nil {
		log.Printf("operation log: prune: %v", err)
	} else if n > 0 {
		log.Printf("operation log: pruned %d rows", n)
	}
}

// Operations reads the log for `archo ops` and the lists (13 §1.3).
func (a *App) Operations(q oplog.Query) ([]oplog.Row, error) {
	if a.Ops == nil {
		return nil, errors.New("this RimArcho has no operation log")
	}
	return a.Ops.Recent(q)
}

// opResult is the result a primitive records for err: refused when the action was turned
// down before anything changed, failed otherwise.
func opResult(err error, refused bool) string {
	switch {
	case err == nil:
		return oplog.OK
	case errors.Is(err, errPartial):
		return oplog.Partial
	case refused:
		return oplog.Refused
	}
	return oplog.Failed
}

func errText(err error) string {
	if err == nil {
		return ""
	}
	return err.Error()
}

// opEnv is the current environment's id for a row ("" when there is none).
func (a *App) opEnv() string {
	if a.Ops == nil || a.Store == nil {
		return ""
	}
	if a.EnvName != "" {
		if e, err := a.Store.EnvByName(a.EnvName); err == nil && e != nil {
			return e.ID
		}
		return ""
	}
	if e, err := a.Store.CurrentEnv(); err == nil && e != nil {
		return e.ID
	}
	return ""
}

// trashSubject names what a recycled path held: its folder or file name.
func trashSubject(path string) string { return filepath.Base(filepath.Clean(path)) }

// logTrash records one recycle-bin move.
func (a *App) logTrash(h *oplog.Handle, path string, err error, refused bool) {
	r := oplog.Row{Op: oplog.Trash, Subject: trashSubject(path), Target: path, Result: opResult(err, refused), Detail: errText(err)}
	a.opAdd(h, r)
}

// logDelete records one folder deleted for good (quick delete): its name, path and error.
func (a *App) logDelete(h *oplog.Handle, path string, err error, refused bool) {
	a.opAdd(h, oplog.Row{Op: oplog.Delete, Subject: trashSubject(path), Target: path, Result: opResult(err, refused), Detail: errText(err)})
}

// logUnsubscribe records a Workshop unsubscribe, one row per item: the Steam result from rep,
// or err (refused before Steam was asked, or the call failed). why marks the unsubscribe
// half of a resubscribe.
func (a *App) logUnsubscribe(items []WorkshopItem, rep *steamworks.Report, err error, refused bool, why string) {
	by := map[string]string{}
	if rep != nil {
		for _, x := range rep.Items {
			by[strconv.FormatUint(x.ID, 10)] = x.Result
		}
	}
	env := a.opEnv()
	for _, it := range items {
		r := oplog.Row{Op: oplog.Unsubscribe, EnvID: env, Subject: it.Name, Target: WorkshopActivityTarget(it.WorkshopID, it.ID), Result: opResult(err, refused), Detail: errText(err)}
		if rep != nil {
			switch res, ok := by[it.WorkshopID]; {
			case !ok:
				r.Result, r.Detail = oplog.Failed, "Steam did not answer (timeout)"
			case res != "ok":
				r.Result, r.Detail = oplog.Failed, "Steam: "+res
			}
		}
		r.Detail = joinDetail(why, r.Detail)
		a.Ops.Add(r)
	}
}

// logCommunity writes votes and changes to Steam favorites (11 §2.4): ok, refused when Steam
// was out of reach before the call, failed when Steam answered with an error or not at all.
func (a *App) logCommunity(v *WorkshopVote, op, dir string, err error) {
	subject := v.Name
	if subject == "" {
		subject = "Workshop " + v.WorkshopID
	}
	r := oplog.Row{Op: op, EnvID: a.opEnv(), Subject: subject, Target: "workshop:" + v.WorkshopID, Result: oplog.OK, Detail: dir}
	var u *SteamUnavailable
	switch {
	case errors.As(err, &u) && u.Kind() != "unfinished":
		r.Result, r.Detail = oplog.Refused, joinDetail(dir, u.Why)
	case err != nil:
		r.Result, r.Detail = oplog.Failed, joinDetail(dir, err.Error())
	}
	a.Ops.Add(r)
}

// subscribeLog opens the row of a subscribe or an update of subscriptions (13 §1.3): op is
// oplog.SubscriptionAdd or oplog.SubscriptionUpdate, refs what was asked for (Workshop IDs,
// a repository, a page, Mod references). endSubscribe closes it with the outcome. A nil Ops
// records nothing.
func (a *App) subscribeLog(op string, refs []string) *oplog.Handle {
	if a.Ops == nil {
		return nil
	}
	r := oplog.Row{Op: op, EnvID: a.opEnv(), Subject: plural(len(refs), "mod")}
	if len(refs) == 1 {
		r.Subject, r.Target = refs[0], refs[0]
		if _, err := strconv.ParseUint(refs[0], 10, 64); err == nil {
			r.Subject, r.Target = "Workshop "+refs[0], "workshop:"+refs[0]
		}
	}
	return a.Ops.Begin(r)
}

// subscribeOutcome sorts an item's Result: ok (subscribed, downloaded, installed, updated),
// failed, or neither (skipped, untouched after a stop, nothing to do).
func subscribeOutcome(result string) (ok, failed bool) {
	switch {
	case result == "ok" || managedWorkshopDownload(result) || result == "installed" || result == "updated":
		return true, false
	case strings.HasPrefix(result, "failed") || result == "timeout":
		return false, true
	}
	return false, false
}

// subscribeRoute names how an item came: Steam, SteamCMD, Git or a download page.
func subscribeRoute(it SubscribeItem) string {
	if it.Result == connectorDownloaded {
		return "RimArcho Connector"
	}
	if it.Result == "ok" {
		return "Steam"
	}
	if it.Record != nil {
		switch it.Record.Kind {
		case "steamcmd":
			return "SteamCMD"
		case "git":
			return "Git"
		case "page":
			return "download page"
		}
	}
	return ""
}

// endSubscribe closes h, a code row, with op's outcome: ok when every item went, partial
// when some did, refused when nothing was done (stopped first, nothing to update), failed
// otherwise. The detail is the route, the counts and, after "ok:", the names that went; a
// failed item is a step of its own with its reason.
func (a *App) endSubscribe(h *oplog.Handle, code string, op *SubscribeOp, err error) {
	if h == nil {
		return
	}
	var went, failed, other int
	var names, routes []string
	if op != nil {
		if len(op.Items) == 1 && op.Items[0].Name != "" {
			h.SetSubject(op.Items[0].Name)
		}
		for _, it := range op.Items {
			ok, bad := subscribeOutcome(it.Result)
			if r := subscribeRoute(it); r != "" && (ok || bad) && !slices.Contains(routes, r) {
				routes = append(routes, r)
			}
			switch {
			case ok:
				went++
				names = append(names, it.Name)
			case bad:
				failed++
				target := it.Folder
				if it.Record != nil && it.Record.WorkshopID != "" {
					target = "workshop:" + it.Record.WorkshopID
				}
				h.Child(oplog.Row{Op: code, Subject: it.Name, Target: target, Result: oplog.Failed, Detail: strings.TrimPrefix(strings.TrimPrefix(it.Result, "failed:"), " ")})
			default:
				other++
			}
		}
	}
	result := oplog.OK
	switch {
	case went > 0 && (failed > 0 || other > 0 || err != nil && !errors.Is(err, context.Canceled)):
		// every item went, but something after them failed (relinking, the rescan, adding
		// them to the plan): partial, with the error. After a stop, the error is the stop's.
		result = oplog.Partial
	case went == 0 && failed == 0 && other > 0 && (err == nil || errors.Is(err, context.Canceled)):
		result = oplog.Refused // nothing to do, or stopped before any item went
	case went == 0 && (failed > 0 || err != nil):
		result = oplog.Failed
	}
	counts := []string{fmt.Sprintf("%d ok", went)}
	if failed > 0 {
		counts = append(counts, fmt.Sprintf("%d failed", failed))
	}
	if other > 0 {
		counts = append(counts, fmt.Sprintf("%d not done", other))
	}
	detail := strings.Join(counts, ", ")
	if len(routes) > 0 {
		detail = strings.Join(routes, ", ") + ": " + detail
	}
	if len(names) > 0 {
		detail += "; ok: " + strings.Join(names, ", ")
	}
	if result != oplog.OK && err != nil && failed == 0 {
		detail = joinDetail(detail, err.Error())
	}
	h.End(result, detail)
}

// joinDetail joins the non-empty parts with "; ".
func joinDetail(parts ...string) string {
	var out []string
	for _, p := range parts {
		// a batch's errors already hold its first error: say it once
		if p = strings.TrimSpace(p); p != "" && !strings.Contains(strings.Join(out, "; "), p) {
			out = append(out, p)
		}
	}
	return strings.Join(out, "; ")
}

// opAdd writes r as a child of h, or as a row of its own when h is nil.
func (a *App) opAdd(h *oplog.Handle, r oplog.Row) int64 {
	if h != nil {
		return h.Child(r)
	}
	return a.Ops.Add(r)
}

// opRun is one action's row while it runs (launch, uninstall, update): refused until it
// began changing something, then failed or ok. A nil opRun (a dry run) records nothing.
type opRun struct {
	a     *App
	opRow oplog.Row // written only here and through note: o may be nil
	h     *oplog.Handle
	began bool
	done  bool
}

// opStart starts the row of an action; dry runs are not logged (02 §1: a preview writes
// nothing).
func (a *App) opStart(dryRun bool, row func() oplog.Row) *opRun {
	if dryRun || a.Ops == nil {
		return nil
	}
	return &opRun{a: a, opRow: row()}
}

// parent writes the row now (result started), so the steps can hang under it.
func (o *opRun) parent() *oplog.Handle {
	if o == nil {
		return nil
	}
	if o.h == nil {
		o.h = o.a.Ops.Begin(o.opRow)
	}
	return o.h
}

// begin marks the point after which a failure is "failed", not "refused".
// note changes the row before it is written; a nil run (no operation log, a dry run) skips
// it. Nothing outside this file touches opRow (TestArchOpRowNilSafe): 1.1.0's window update
// panicked on o.row.Target with no log.
func (o *opRun) note(f func(r *oplog.Row)) {
	if o != nil {
		f(&o.opRow)
	}
}

func (o *opRun) begin() {
	if o != nil {
		o.began = true
	}
}

// end records the outcome; the first end wins.
func (o *opRun) end(err error, detail string) {
	if o == nil || o.done {
		return
	}
	o.done = true
	result := opResult(err, !o.began)
	if !errors.Is(err, errPartial) {
		detail = joinDetail(detail, errText(err))
	}
	if o.h != nil {
		o.h.End(result, detail)
	} else {
		o.opRow.Result, o.opRow.Detail = result, detail
		o.a.Ops.Add(o.opRow)
	}
}

// logModsConfig records a ModsConfig.xml write (07 §4) with the version it made or kept, so
// the row points to the plan's history.
func (a *App) logModsConfig(st *LoadoutState, r *SaveResult, err error, credit bool) {
	if st == nil || st.op == nil {
		return
	}
	row := oplog.Row{Op: oplog.ModsConfigWrite, Target: st.FilePath, Result: opResult(err, !st.op.wrote), Detail: errText(err)}
	if st.Ix != nil && st.Ix.Env != nil {
		row.EnvID = st.Ix.Env.ID
	}
	if st.Plan != nil {
		row.Subject = st.Plan.Name
	}
	if r != nil && err == nil {
		n, how := r.Version, r.Source
		if r.Unchanged && st.Latest != nil {
			n, how = st.Latest.N, "unchanged list"
		}
		if credit {
			how = "credit handoff"
		}
		row.Detail = fmt.Sprintf("v%d, %d mods, %s", n, len(st.List), how)
	}
	a.opAdd(st.op.h, row)
}

// applyLinks journals deployment links (09 §3); applyLinksIn is applyLinks whose rows
// belong to the parent row h. The log gets counts: one link.remove and one link.create row
// for what was done, and a failed row of its own for the link that failed.
func (a *App) applyLinksIn(h *oplog.Handle, mods string, changes []LinkChange) error {
	names := make([]string, len(changes))
	for i, c := range changes {
		names[i] = c.Name
	}
	defer a.ownWrite(mods, names)() // RimArcho's own links are not an outside change (04 §1.6)
	done := map[string]int{}
	err := a.applyLinkChanges(mods, changes, func(c LinkChange, err error) {
		op := oplog.LinkCreate
		if c.Op == "remove" {
			op = oplog.LinkRemove
		}
		if err == nil {
			done[op]++
			return
		}
		a.opAdd(h, oplog.Row{Op: op, Subject: c.Name, Target: filepath.Join(mods, c.Name), Result: oplog.Failed, Detail: err.Error()})
	})
	game := filepath.Base(env.BundleGameRoot(filepath.Dir(mods)))
	for _, op := range []string{oplog.LinkRemove, oplog.LinkCreate} {
		if n := done[op]; n > 0 {
			a.opAdd(h, oplog.Row{Op: op, Subject: game, Target: mods, Detail: fmt.Sprintf("%d links", n)})
		}
	}
	return err
}

// launchDetail is a started launch's method (09 §2).
func launchDetail(r *SaveResult) string {
	if r == nil || r.Launch == nil {
		return ""
	}
	d := "method " + r.Launch.Method
	if len(r.StoppedSessions) > 0 {
		d += fmt.Sprintf("; stopped %d resident test session(s) first", len(r.StoppedSessions))
	}
	return d
}

// saveTo is a renamed or copied save's new file, for the detail.
func saveTo(to string) string {
	if to == "" {
		return ""
	}
	return "to " + filepath.Base(to)
}

// batchErr is a batch of saves' outcome: nil when every save went, an error when some or
// none did (opRun.end turns "some" into partial through its detail).
func batchErr(r *SaveFilesResult, n int) error {
	if r == nil || len(r.Errs) == 0 {
		return nil
	}
	if len(r.Saves) > 0 && len(r.Saves) < n {
		return errPartial
	}
	return errors.New(r.Errs[0])
}

// errPartial marks a batch where some items went and some did not.
var errPartial = errors.New("partly done")

// logRollback records putting the old program files back after a new release did not start
// (17 §5.1): ok when they are back, failed when the next start has to try again.
func (a *App) logRollback(program, back, failed string, why, err error) {
	subject := "RimArcho " + back
	if back == "" {
		subject = "RimArcho"
	}
	a.Ops.Add(oplog.Row{Op: oplog.UpdateRollback, Subject: subject, Target: program, Result: opResult(err, false),
		Detail: joinDetail("RimArcho "+failed+" did not start", errText(why), errText(err))})
}

// logLinkRepair records a confirmed link repair (09 §3): the count of links removed, and the
// error that stopped it (refused when nothing was removed yet).
func (a *App) logLinkRepair(plan *LinkRepairPlan, err error) {
	if n := len(plan.Removed); n > 0 {
		a.Ops.Add(oplog.Row{Op: oplog.LinkRemove, Subject: "link repair", Detail: fmt.Sprintf("%d links", n)})
	}
	if err != nil {
		a.Ops.Add(oplog.Row{Op: oplog.LinkRemove, Subject: "link repair", Result: opResult(err, len(plan.Removed) == 0), Detail: err.Error()})
	}
}

// logLaunchCopy records a copy or a failure as a save.backup row of its own.
func (a *App) logLaunchCopy(r *LaunchCopyResult, envID, name string) {
	if a.Ops == nil {
		return
	}
	detail := "automatic, before launch"
	if r.Pruned > 0 {
		detail += fmt.Sprintf("; deleted %s", plural(r.Pruned, "older automatic copy"))
	}
	a.Ops.Add(oplog.Row{Op: oplog.SaveBackup, EnvID: envID, Subject: name, Target: r.Dir,
		Result: opResult(r.Err, false), Detail: joinDetail(detail, errText(r.Err))})
}

// logSync records catching a plan up with a followed collection (07 §7.6): the plan, the
// collection, and what was enabled, disabled and moved. A catch-up that changes nothing
// still writes its row, so "I caught up and nothing happened" is on the record too. The
// plan's history holds the edit itself (one undo).
func (a *App) logSync(r *SyncResult, err error) {
	names := func(ms []*store.Mod) string {
		out := make([]string, 0, len(ms))
		for _, m := range ms {
			out = append(out, m.DisplayName())
		}
		return strings.Join(out, ", ")
	}
	counts := fmt.Sprintf("%d enabled, %d disabled, %d moved", len(r.Enabled), len(r.Disabled), movedCount(r.Before, r.After))
	if n := len(r.NotInstalled); n > 0 {
		counts += fmt.Sprintf(", %d not installed", n)
	}
	detail := joinDetail(r.Collection.Title+": "+counts, errText(err))
	if len(r.Enabled) > 0 {
		detail += "; enabled: " + names(r.Enabled)
	}
	if len(r.Disabled) > 0 {
		detail += "; disabled: " + names(r.Disabled)
	}
	a.Ops.Add(oplog.Row{Op: oplog.PlanSync, EnvID: a.opEnv(), Subject: r.Plan.Name, Target: "workshop:" + r.Collection.WorkshopID, Result: opResult(err, false), Detail: detail})
}

// movedCount is how many entries in both lists changed their order relative to the others:
// those outside the longest run kept in order.
func movedCount(before, after loadout.List) int {
	at := map[string]int{}
	for i, e := range before {
		if e.Instance != "" {
			at[e.Instance] = i
		}
	}
	var seq []int
	for _, e := range after {
		if i, ok := at[e.Instance]; ok && e.Instance != "" {
			seq = append(seq, i)
		}
	}
	// longest increasing subsequence, patience sorting
	var tails []int
	for _, v := range seq {
		k := sort.SearchInts(tails, v)
		if k == len(tails) {
			tails = append(tails, v)
		} else {
			tails[k] = v
		}
	}
	return len(seq) - len(tails)
}

// logStyle records a style entry added or removed (13 §1.3); entries apply to all plans.
func (a *App) logStyle(st *LoadoutState, e *StyleEntryState, detail string) {
	a.Ops.Add(oplog.Row{Op: oplog.LooksStyle, EnvID: st.Ix.Env.ID, Subject: e.Look, Target: "all plans", Result: oplog.OK, Detail: detail})
}

// logLooksChoice records an apply or an undo (13 §1.3).
func (a *App) logLooksChoice(st *LoadoutState, r *LooksResult, detail string) {
	target := "plan:" + st.Plan.Name
	if r.Scope == LooksAll {
		target = "all plans"
	}
	a.Ops.Add(oplog.Row{Op: oplog.LooksChoice, EnvID: st.Ix.Env.ID, Subject: r.Look, Target: target, Result: oplog.OK, Detail: detail})
}
