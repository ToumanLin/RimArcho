package app

import (
	"context"
	"fmt"
	"github.com/ToumanLin/RimArcho/internal/oplog"
	"os"
	"strings"

	"github.com/ToumanLin/RimArcho/internal/subscribe"
)

func (a *App) readSubscriptionPage(url string) (*subscribe.PageInfo, error) {
	return subscribe.ReadPage(context.Background(), a.OperationClient("page"), url)
}

// InstallLoversLabFile reuses the existing archive validation and replacement path.
// The caller owns the temporary file and must delete it after this call.
func (a *App) InstallLoversLabFile(page, file, ref string, dryRun bool) (*SubscribeOp, error) {
	if !subscribe.LoversLabPage(page) {
		return nil, fmt.Errorf("Choose a LoversLab file page")
	}
	if ref == "" {
		return a.SubscribePage(page, false, file, dryRun)
	}
	ss, err := a.selectSubscriptions([]string{ref})
	if err != nil {
		return nil, err
	}
	if ss[0].Record.Kind != "page" || ss[0].Record.URL != page {
		return nil, fmt.Errorf("File page doesn't match the subscription. Read it again.")
	}
	return a.UpdateSubscriptionFrom(ref, file, dryRun)
}

func (a *App) SubscribePage(pageURL string, useGit bool, from string, dryRun bool) (_ *SubscribeOp, subscribeErr error) {
	if useGit && from != "" {
		return nil, fmt.Errorf("Choose --git or --from, not both")
	}
	p, err := a.readSubscriptionPage(pageURL)
	if err != nil {
		if !useGit && from != "" && subscribe.LoversLabPage(pageURL) {
			p = &subscribe.PageInfo{Name: strings.Trim(strings.TrimPrefix(pageURL, "https://www.loverslab.com/files/file/"), "/"), Version: "player download"}
		} else {
			return nil, err
		}
	}
	if useGit {
		repo := p.Main
		if repo == "" && len(p.Repos) == 1 {
			repo = p.Repos[0]
		}
		if repo == "" {
			return nil, fmt.Errorf("Can't tell which linked repository is the mod (%d: %s). Subscribe to it with archo subscribe git <repository>.", len(p.Repos), strings.Join(p.Repos, ", "))
		}
		if a.pageRepo != nil {
			repo = a.pageRepo(repo)
		}
		// the page goes into the record before the install, so the row closes after it
		return a.SubscribeGit(repo, "branch", "", dryRun, pageURL)
	}
	op := &SubscribeOp{Action: "page", DryRun: dryRun || from == "", Notes: []string{"Page: " + pageURL, "Version: " + p.Stamp()}}
	for _, repo := range p.Repos {
		op.Notes = append(op.Notes, "Repository: "+repo)
	}
	if from == "" {
		op.Items = []SubscribeItem{{Name: p.Name, To: p.Stamp()}}
		op.Notes = append(op.Notes, "Use --git to subscribe to a linked repository, or download in your browser and use --from <zip|folder>.")
		return op, nil
	}
	if _, err := a.Env(); err != nil {
		return nil, err
	}
	choice := a.chooseSubscribedDir(dryRun)
	defer choice.drop()
	if err := a.subscribedRootReady(); err != nil {
		return nil, err
	}
	ss, err := a.Subscriptions()
	if err != nil {
		return nil, err
	}
	for _, s := range ss {
		if s.Record.Kind == "page" && s.Record.URL == pageURL {
			return nil, fmt.Errorf("Page already subscribed: %s", s.Ref)
		}
	}
	name := subscribe.FolderName(strings.ReplaceAll(p.Name, "/", "-"))
	target, err := subscriptionTarget(a.SubscribedDir(), name)
	if err != nil {
		return nil, err
	}
	op.Items = []SubscribeItem{{Name: p.Name, Folder: target, To: p.Stamp()}}
	if dryRun {
		return op, nil
	}
	h := a.subscribeLog(oplog.SubscriptionAdd, []string{pageURL})
	defer func() {
		failUnsettled(op, subscribeErr)
		a.endSubscribe(h, oplog.SubscriptionAdd, op, subscribeErr)
	}()
	if err := a.subscriptionDirReady(a.SubscribedDir()); err != nil {
		return nil, err
	}
	tmp, err := os.MkdirTemp(a.SubscribedDir(), ".archo-tmp-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(tmp)
	mod, err := subscribe.Import(from, tmp)
	if err != nil {
		return nil, err
	}
	r := &subscribe.Record{Kind: "page", URL: pageURL, Installed: p.Stamp(), InstalledAt: a.Now()}
	if err := subscribe.Write(mod, r); err != nil {
		return nil, err
	}
	if err := subscribe.WritePageText(mod, p.PageText(pageURL, a.Now())); err != nil {
		return nil, err
	}
	if err := os.Rename(mod, target); err != nil {
		return nil, err
	}
	op.Items[0].Record = r
	op.Items[0].Result = "installed" // on disk: an error after this makes the row partial
	if err := a.installedSubscription(op, choice); err != nil {
		return op, err
	}
	return op, a.scanSubscriptionItem(&op.Items[0])
}

func (a *App) scanSubscriptionItem(it *SubscribeItem) error {
	if _, err := a.Scan(false); err != nil {
		return err
	}
	ix, err := a.Index()
	if err != nil {
		return err
	}
	for _, m := range ix.Mods {
		if subscriptionSource(m) && samePath(ix.ModDir(m), it.Folder) {
			it.ID, it.Ref, it.Name = m.ID, ix.Ref(m.ID), m.DisplayName()
			return nil
		}
	}
	return fmt.Errorf("Scan found no subscription at %s", it.Folder)
}

func (a *App) refuseSubscriptionGameRunning() error {
	if run, err := a.RunningGame(); err != nil {
		return err
	} else if run != nil {
		return fmt.Errorf("Game running (pid %d). Close it before updating subscriptions.", run.Run.PID)
	}
	return nil
}

func (a *App) UpdateSubscriptionFrom(ref, from string, dryRun bool) (_ *SubscribeOp, updateErr error) {
	if !dryRun {
		defer a.recordModUpdatesPending()
	}
	ss, err := a.selectSubscriptions([]string{ref})
	if err != nil {
		return nil, err
	}
	s := ss[0]
	if s.Record.Kind != "page" {
		return nil, fmt.Errorf("%s is not a page subscription. --from works only for page subscriptions.", ref)
	}
	if err := a.refuseSubscriptionGameRunning(); err != nil {
		return nil, err
	}
	if err := a.subscribedRootReady(); err != nil {
		return nil, err
	}
	r := s.Record
	stamp := r.Latest
	// the page's text goes with the new files: read again with the page, else kept (16 §4.3)
	text := subscribe.ReadPageText(s.Folder)
	if stamp == "" {
		p, err := a.readSubscriptionPage(r.URL)
		if err == nil {
			if t := p.PageText(r.URL, a.Now()); t != nil {
				text = t
			}
		}
		if err != nil {
			if subscribe.LoversLabPage(r.URL) {
				p = &subscribe.PageInfo{Version: "player download"}
			} else {
				return nil, err
			}
		}
		stamp = p.Stamp()
	}
	op := &SubscribeOp{Action: "update", DryRun: dryRun, Items: []SubscribeItem{subscriptionItem(s)}}
	op.Items[0].To = stamp
	op.Items[0].Links, err = a.PlanIncomingLinks(s.Folder, s.Folder)
	if err != nil {
		return nil, err
	}
	if dryRun {
		return op, nil
	}
	h := a.subscribeLog(oplog.SubscriptionUpdate, []string{ref})
	defer func() {
		failUnsettled(op, updateErr)
		a.endSubscribe(h, oplog.SubscriptionUpdate, op, updateErr)
	}()
	tmp, err := os.MkdirTemp(a.SubscribedDir(), ".archo-tmp-")
	if err != nil {
		return nil, err
	}
	cleanup := true
	defer func() {
		if cleanup {
			os.RemoveAll(tmp)
		}
	}()
	mod, err := subscribe.Import(from, tmp)
	if err != nil {
		return nil, err
	}
	r.Installed, r.Latest, r.InstalledAt, r.CheckError = stamp, stamp, a.Now(), ""
	if err := subscribe.Write(mod, r); err != nil {
		return nil, err
	}
	if err := subscribe.WritePageText(mod, text); err != nil {
		return nil, err
	}
	if err := a.withIncomingLinks(s.Folder, s.Folder, func() error {
		if err := a.recycleTarget(s.Folder); err != nil {
			return err
		}
		if err := os.Rename(mod, s.Folder); err != nil {
			cleanup = false
			return fmt.Errorf("Old folder is in the recycle bin. Replacement remains at %s: %w", mod, err)
		}
		op.Items[0].Result = "updated" // on disk: an error after this makes the row partial
		return a.scanSubscriptionItem(&op.Items[0])
	}); err != nil {
		delete(a.subscriptionCache, s.Folder)
		return op, err
	}
	delete(a.subscriptionCache, s.Folder)
	return op, nil
}
