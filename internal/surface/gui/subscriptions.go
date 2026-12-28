//go:build windows || cgo

package gui

import (
	"context"
	"errors"
	"fmt"
	"os"
	"time"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/env"
	"github.com/ToumanLin/RimArcho/internal/modchanges"
	"github.com/ToumanLin/RimArcho/internal/perftrace"
	"github.com/ToumanLin/RimArcho/internal/view"
)

func (s *API) SubscriptionsPage(library bool, of string) (*view.SubscriptionsPage, error) {
	return join(&s.flight, fmt.Sprint("SubscriptionsPage|", library, "|", of), func() (*view.SubscriptionsPage, error) { return s.subscriptionsPageRead(library, of) })
}

func (s *API) subscriptionsPageRead(library bool, of string) (*view.SubscriptionsPage, error) {
	return s.SubscriptionsForList(library, of, "")
}

// SubscriptionsForList previews a saved list without opening it for play.
func (s *API) SubscriptionsForList(library bool, of, name string) (*view.SubscriptionsPage, error) {
	w := &s.subRead
	w.mu.Lock()
	defer w.mu.Unlock()
	defer s.retainSubscriptions()
	a, key, err := s.subscriptionSession()
	if err != nil {
		return nil, err
	}
	defer s.free.soon()
	st, err := a.Loadout()
	if err != nil {
		return nil, err
	}
	current := st.Plan.Name
	plans, err := a.Store.Plans()
	if err != nil {
		return nil, err
	}
	var names []string
	found := name == "" || library || of != ""
	for _, plan := range plans {
		names = append(names, plan.Name)
		if !library && of == "" && plan.Name == name {
			found = true
			st, err = a.PlanState(st, plan)
			if err != nil {
				return nil, err
			}
		}
	}
	if !found {
		return nil, errors.New("list no longer exists")
	}
	o := modchanges.Opts{Library: library}
	if of != "" {
		o.Of = view.LineageIDs(st.Ix, of)
		if len(o.Of) == 0 {
			return nil, errors.New(view.T("Mod not found."))
		}
		o.OfName = st.Ix.ByID[of].DisplayName()
	}
	// The full inventory is scope independent; only history is narrowed by o.
	// Loadout may import an external ModsConfig.xml on this reader connection.
	span := perftrace.Span("Subscriptions-key")
	key += "|" + a.Store.ChangeKey() + "|" + a.SubscriptionInventoryKey(st.Ix)
	span()
	if w.lib == nil || w.key != key {
		span := perftrace.Span("Subscriptions-library")
		lib, err := a.Library()
		span()
		if err != nil {
			return nil, err
		}
		w.lib, w.key = lib, key
	}
	defer perftrace.Span("Subscriptions-page")()
	p, err := view.BuildSubscriptionsFromLibrary(a, st, o, w.lib)
	if err != nil {
		return nil, err
	}
	p.Lists, p.CurrentList = names, current
	if !library && of == "" && name != "" && name != current {
		in := map[string]bool{}
		for _, e := range st.List {
			if e.Instance != "" {
				in[e.Instance] = true
			}
		}
		for _, pin := range st.Locked() {
			if in[pin.Copy.ID] {
				in[pin.Upstream.ID] = true
			}
		}
		for i, r := range p.Pending {
			p.Pending[i].InPlan = in[r.ID]
		}
		for i, r := range p.Gone {
			p.Gone[i].InPlan = in[r.ID]
		}
	}
	return p, nil
}

// AddSubscriptionInfo reads the account lines and newest installs without a loadout,
// change history or full inventory.
func (s *API) AddSubscriptionInfo() (*view.AddSubscriptionInfo, error) {
	w := &s.subRead
	w.mu.Lock()
	defer w.mu.Unlock()
	defer s.retainSubscriptions()
	a, _, err := s.subscriptionSession()
	if err != nil {
		return nil, err
	}
	return view.BuildAddSubscriptionInfo(a)
}

func (s *API) CheckSubscriptionSource(kind string) (string, error) {
	switch kind {
	case "workshop", "steamcmd", "git", "page", "local":
	default:
		return "", errors.New("unknown subscription source")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return settingQueued(s.queueSettingTaskLocked(view.TaskSourceCheck, []string{"source-check", kind}, "")), nil
}

// SubscriptionUpdatePreview is the one confirmation of update / update all (16 §2.9),
// built on one session however many copies are listed.
func (s *API) SubscriptionUpdatePreview(refs []string) (*view.Preview, error) {
	a, err := s.detachedReader()
	if err != nil {
		return nil, err
	}
	defer a.Close()
	return view.SubscriptionUpdatePreview(a, refs)
}

func (s *API) SubscriptionUpdateAllPreview(refs []string) (*view.Preview, error) {
	a, err := s.detachedReader()
	if err != nil {
		return nil, err
	}
	defer a.Close()
	return view.SubscriptionUpdateAllPreview(a, refs)
}

// WorkshopUpdate queues one task that asks Steam to download every listed Workshop copy.
func (s *API) WorkshopUpdate(refs []string) (string, error) {
	if len(refs) == 0 {
		return "", errors.New(view.T("Nothing selected"))
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.a.UpdateWorkshopClients(refs, true); err != nil {
		return "", err
	}
	return settingQueued(s.queueSettingTaskLocked(view.TaskWorkshopUpdate, append([]string{"workshop-update"}, refs...), "")), nil
}

// OpenSubscriptionSource opens what open the source page shows for a pending update (16 §2.9): the
// Workshop change notes, the compare view of two commits on GitHub / GitLab, or the
// repository or download page. The page passes only the reference.
func (s *API) OpenSubscriptionSource(ref string) (string, error) {
	a, err := s.detachedReader()
	if err != nil {
		return "", err
	}
	defer a.Close()
	subs, err := a.Subscriptions()
	if err != nil {
		return "", err
	}
	for _, sub := range subs {
		if sub.Ref != ref || sub.Record == nil || sub.Record.Kind == "steamcmd" {
			continue
		}
		u := view.SubscriptionSourceURL(sub.Record)
		if u == "" {
			break
		}
		if err := s.open(u); err != nil {
			return "", err
		}
		return view.T("Source page opened"), nil
	}
	ix, err := a.Index()
	if err != nil {
		return "", err
	}
	m, err := ix.ResolveOne(ref)
	if err != nil {
		return "", err
	}
	return s.OpenChangeNotes(m.WorkshopID())
}

// OpenModsFolder shows the game's Mods folder, where local mods are copied (add a subscription).
func (s *API) OpenModsFolder() error {
	s.mu.Lock()
	ix, err := s.a.Index()
	s.mu.Unlock()
	if err != nil {
		return err
	}
	dir := env.ModsDir(ix.Env.GameRoot)
	if ix.Env.GameRoot != "" {
		if err := app.EnsureModsDir(dir); err != nil { // 1.7 ships no Mods/ (09 §3)
			return errors.New(view.Tf("Couldn't create the game's Mods folder: %s", view.ErrorText(err.Error())))
		}
	}
	if fi, err := os.Stat(dir); err != nil || !fi.IsDir() {
		return errors.New(view.T("Folder not found"))
	}
	if s.openDir != nil {
		return s.openDir(dir)
	}
	return openDir(dir)
}

// RefreshSubscriptionHistories only updates the anonymous Workshop history cache.
// Keep the page reader and the main API lock free throughout the batch.
func (s *API) RefreshSubscriptionHistories(ids []string) (SubscriptionHistoryResult, error) {
	var out SubscriptionHistoryResult
	if len(ids) == 0 {
		return out, nil
	}
	a, err := s.detachedReader()
	if err != nil {
		return out, err
	}
	defer a.Close()
	if !a.WorkshopFetch() {
		return out, errors.New(view.T("Workshop fetch disabled"))
	}
	if issue := a.ConnectorIssue(); issue != nil {
		return out, errors.New(view.T(issue.Error()))
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
	defer cancel()
	results, err := a.RefreshWorkshopHistories(ctx, ids)
	return subscriptionHistoryResult(results, err), nil
}

type SubscriptionHistoryResult struct {
	Updated int    `json:"updated"`
	Failed  int    `json:"failed"`
	Problem string `json:"problem,omitempty"`
}

func subscriptionHistoryResult(results []app.HistoryRefresh, err error) SubscriptionHistoryResult {
	var out SubscriptionHistoryResult
	for _, r := range results {
		if r.Err == nil {
			out.Updated++
			continue
		}
		out.Failed++
		if out.Problem == "" {
			out.Problem = r.Item + ": " + view.ErrorText(r.Err.Error())
		}
	}
	if err != nil {
		out.Problem = view.ErrorText(err.Error())
	}
	return out
}
