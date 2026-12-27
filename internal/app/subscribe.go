package app

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/ToumanLin/RimArcho/internal/env"
	"github.com/ToumanLin/RimArcho/internal/identity"
	"github.com/ToumanLin/RimArcho/internal/netcfg"
	"github.com/ToumanLin/RimArcho/internal/oplog"
	"github.com/ToumanLin/RimArcho/internal/scan"
	"github.com/ToumanLin/RimArcho/internal/source"
	"github.com/ToumanLin/RimArcho/internal/store"
	"github.com/ToumanLin/RimArcho/internal/subscribe"
)

const SubscribedLabel = "subscribed"

type Subscription struct {
	Mod    *store.Mod
	Ref    string
	Folder string
	Record *subscribe.Record
}

type SubscribeOp struct {
	Action string
	DryRun bool
	Items  []SubscribeItem
	Notes  []string
	// AddedTo and Added: the plan the installed items were added to (WorkshopCalls.AddTo)
	// and the Mods that went in.
	AddedTo string
	Added   []*store.Mod
}

type WorkshopCheck struct {
	Manifest              string
	Files                 int
	Damaged, MissingBytes int64
}

type SubscribeItem struct {
	WorkshopCheck         *WorkshopCheck
	ID, Ref, Name, Folder string
	From, To, Result      string
	Record                *subscribe.Record
	UsedBy                []string
	Links                 *LinkLifecyclePlan
	FailureKind           string
	Permanent             bool
}

type subscriptionCacheEntry struct {
	mtime  time.Time
	size   int64
	record *subscribe.Record
}

func subscriptionSource(m *store.Mod) bool {
	return m != nil && m.Status == identity.Live && (m.Kind == source.SteamCMD || m.Kind == source.Extra && m.SourceLabel == SubscribedLabel)
}

func (a *App) subscriptionRecord(m *store.Mod, dir string) (*subscribe.Record, error) {
	if !subscriptionSource(m) {
		return nil, nil
	}
	st, err := os.Stat(filepath.Join(dir, subscribe.File))
	return a.subscriptionRecordAt(m, dir, st, err)
}

// subscriptionRecordAt is subscriptionRecord with dir's record file already looked at.
func (a *App) subscriptionRecordAt(m *store.Mod, dir string, st os.FileInfo, err error) (*subscribe.Record, error) {
	if r, done, err := a.subscriptionCached(m, dir, st, err); done {
		return r, err
	}
	r, err := subscribe.Read(dir)
	return a.subscriptionRead(m, dir, st, r, err)
}

// subscriptionCached answers from the record file's look and the cache (done), or leaves
// the file to be read.
func (a *App) subscriptionCached(m *store.Mod, dir string, st os.FileInfo, err error) (*subscribe.Record, bool, error) {
	if errors.Is(err, os.ErrNotExist) {
		delete(a.subscriptionCache, dir)
		if m.Kind == source.SteamCMD {
			return &subscribe.Record{Kind: "steamcmd", WorkshopID: filepath.Base(dir)}, true, nil
		}
		return nil, true, nil
	}
	if err != nil {
		return nil, true, err
	}
	if c, ok := a.subscriptionCache[dir]; ok && c.mtime.Equal(st.ModTime()) && c.size == st.Size() {
		r := *c.record
		return &r, true, nil
	}
	return nil, false, nil
}

// subscriptionRead keeps a record file just read (r, err) in the cache.
func (a *App) subscriptionRead(m *store.Mod, dir string, st os.FileInfo, r *subscribe.Record, err error) (*subscribe.Record, error) {
	if err != nil {
		return nil, fmt.Errorf("Subscription %s: %w", dir, err)
	}
	// Workshop uploads can include the author's Git subscription provenance too.
	if m.Kind == source.SteamCMD && r.Kind != "steamcmd" {
		r = &subscribe.Record{Kind: "steamcmd", WorkshopID: filepath.Base(dir)}
	}
	if a.subscriptionCache == nil {
		a.subscriptionCache = map[string]subscriptionCacheEntry{}
	}
	if len(a.subscriptionCache) >= subscriptionCacheSize {
		clear(a.subscriptionCache)
	}
	a.subscriptionCache[dir] = subscriptionCacheEntry{st.ModTime(), st.Size(), r}
	copy := *r
	return &copy, nil
}

// SubscriptionsOf is SubscriptionOf of each of mods, by ID: the record files are looked at
// and read up to 8 at a time (a board of 5,300 Mods looked at about 2,000, 20 ms one at a
// time, 18 §2 "List switch"; reading 420 records one at a time was most of the Mod
// library's first open, 18 §2 "Mod library, first open").
func (a *App) SubscriptionsOf(mods []*store.Mod) map[string]*subscribe.Record {
	var subs []*store.Mod
	for _, m := range mods {
		if subscriptionSource(m) {
			subs = append(subs, m)
		}
	}
	type look struct {
		fi   os.FileInfo
		err  error
		r    *subscribe.Record
		done bool
	}
	looks := make([]look, len(subs))
	parallelEach(len(subs), func(i int) {
		looks[i].fi, looks[i].err = os.Stat(filepath.Join(subs[i].RealPath, subscribe.File))
	})
	var read []int
	for i, m := range subs {
		l := &looks[i]
		if l.r, l.done, _ = a.subscriptionCached(m, m.RealPath, l.fi, l.err); !l.done {
			read = append(read, i)
		}
	}
	parallelEach(len(read), func(k int) {
		l := &looks[read[k]]
		l.r, l.err = subscribe.Read(subs[read[k]].RealPath)
	})
	for _, i := range read {
		looks[i].r, _ = a.subscriptionRead(subs[i], subs[i].RealPath, looks[i].fi, looks[i].r, looks[i].err)
	}
	out := make(map[string]*subscribe.Record, len(subs))
	for i, m := range subs {
		if looks[i].r != nil {
			out[m.ID] = looks[i].r
		}
	}
	return out
}

// SubscriptionOf reads provenance only for live subscriptions. A damaged record is
// surfaced by Subscriptions; library rows can still be drawn without provenance.
func (a *App) SubscriptionOf(m *store.Mod) *subscribe.Record {
	if !subscriptionSource(m) {
		return nil
	}
	r, _ := a.subscriptionRecord(m, m.RealPath)
	return r
}

func (a *App) Subscriptions() ([]Subscription, error) {
	ix, err := a.Index()
	if err != nil {
		return nil, err
	}
	var out []Subscription
	for _, m := range ix.Mods {
		if !subscriptionSource(m) {
			continue
		}
		dir := ix.ModDir(m)
		r, err := a.subscriptionRecord(m, dir)
		if err != nil {
			return nil, err
		}
		if r != nil {
			out = append(out, Subscription{m, ix.Ref(m.ID), dir, r})
		}
	}
	return out, nil
}

// chooseSubscribedDir chooses the subscription folder for the first install (not for a
// preview); the install stores it (installedSubscription, 11 §1 item 3), and drop forgets
// it otherwise.
func (a *App) chooseSubscribedDir(dryRun bool) *downloadChoice {
	if dryRun {
		return nil
	}
	return a.chooseDownloadDir(subscribedDownloads)
}

// installedSubscription is a Git or page install whose folder is in place: the
// subscription folder's choice is stored, with its note, and the folder is registered as
// src:subscribed.
func (a *App) installedSubscription(op *SubscribeOp, choice *downloadChoice) error {
	note, err := choice.keep()
	if err != nil {
		return err
	}
	if note != "" {
		op.Notes = append(op.Notes, note)
	}
	_, err = a.sharedSource(SubscribedLabel, a.SubscribedDir())
	return err
}

// subscriptionDirReady makes the subscription folder for an install whose source is
// registered only once the Mod is in it (installedSubscription).
func (a *App) subscriptionDirReady(dir string) error {
	if err := a.checkRoots(dir); err != nil {
		return err
	}
	return os.MkdirAll(dir, 0o755)
}

// failUnsettled gives the items an error left without a result that error as their
// reason, so the row has a failed step for them (13 §1.3).
func failUnsettled(op *SubscribeOp, err error) {
	if op == nil || err == nil || errors.Is(err, context.Canceled) {
		return
	}
	for i := range op.Items {
		if op.Items[i].Result == "" {
			op.Items[i].Result = "failed: " + err.Error()
		}
	}
}

func (a *App) subscribedRootReady() error {
	dir := a.SubscribedDir()
	if err := a.managedRootReady(SubscribedLabel, dir); err != nil {
		return err
	}
	d, err := a.managedDirectory(SubscribedLabel)
	if err != nil {
		return err
	}
	return a.validateDirectory(d, dir)
}

// SubscribeGit installs a Git subscription. page is the download page that linked the
// repository (SubscribePage --git): it goes into the record with the install, so the row
// closes after every write.
func (a *App) SubscribeGit(url, refType, ref string, dryRun bool, page ...string) (_ *SubscribeOp, subscribeErr error) {
	if refType == "" {
		refType = "branch"
	}
	if refType == "commit" {
		ref = strings.ToLower(ref)
	}
	if err := subscribe.Validate(url, refType, ref); err != nil {
		return nil, err
	}
	if _, err := a.Env(); err != nil {
		return nil, err
	}
	choice := a.chooseSubscribedDir(dryRun)
	defer choice.drop()
	if err := a.subscribedRootReady(); err != nil {
		return nil, err
	}
	dir := a.SubscribedDir()
	if err := checkGitSubscription(dir, url, refType, ref); err != nil {
		return nil, err
	}
	name := subscribe.FolderName(url)
	target, err := subscriptionTarget(dir, name)
	if err != nil {
		return nil, err
	}
	op := &SubscribeOp{Action: "git", DryRun: dryRun, Items: []SubscribeItem{{Name: name, Folder: target}}}
	if dryRun {
		return op, nil
	}
	h := a.subscribeLog(oplog.SubscriptionAdd, []string{url})
	defer func() {
		failUnsettled(op, subscribeErr)
		a.endSubscribe(h, oplog.SubscriptionAdd, op, subscribeErr)
	}()
	if err := a.subscriptionDirReady(dir); err != nil {
		return nil, err
	}
	tmp, err := os.MkdirTemp(dir, ".archo-tmp-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(tmp)
	commit, err := a.cloneSubscription(url, refType, ref, tmp)
	if err != nil {
		return nil, err
	}
	if err := gitRootMod(tmp); err != nil {
		return nil, err
	}
	r := &subscribe.Record{Kind: "git", URL: url, RefType: refType, Ref: ref, Installed: commit, InstalledAt: a.Now()}
	if len(page) > 0 && page[0] != "" {
		r.URL, r.Repo = page[0], url
	}
	if err := subscribe.Write(tmp, r); err != nil {
		return nil, err
	}
	if _, err := os.Stat(filepath.Join(tmp, ".gitmodules")); err == nil {
		op.Notes = append(op.Notes, "Git submodules are not downloaded.")
	}
	if b, _ := os.ReadFile(filepath.Join(tmp, ".gitattributes")); strings.Contains(string(b), "filter=lfs") {
		op.Notes = append(op.Notes, "Git LFS content is not downloaded; LFS files remain pointers.")
	}
	target, err = publishGitSubscription(dir, name, tmp, r)
	if err != nil {
		return nil, err
	}
	op.Items[0].Folder, op.Items[0].To, op.Items[0].Record = target, commit, r
	op.Items[0].Result = "installed" // on disk: an error after this makes the row partial
	return a.indexGitSubscription(op, choice)
}

type existingGitSubscription struct {
	path   string
	record *subscribe.Record
}

func (e *existingGitSubscription) Error() string {
	r := e.record
	return fmt.Sprintf("%s (%s %q) is subscribed already at %s", r.GitURL(), r.RefType, r.Ref, e.path)
}

func checkGitSubscription(dir, url, refType, ref string) error {
	entries, _, err := source.List(dir)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	repo := subscribe.NormalizeRepo(url)
	var match *existingGitSubscription
	for _, e := range entries {
		r, err := subscribe.Read(e.Path)
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return fmt.Errorf("Subscription %s: %w", e.Path, err)
		}
		if r.Kind == "git" && r.RefType == refType && r.Ref == ref && subscribe.NormalizeRepo(r.GitURL()) == repo {
			if match != nil || e.IsLink {
				return fmt.Errorf("ambiguous or linked Git subscription at %s", e.Path)
			}
			match = &existingGitSubscription{e.Path, r}
		}
	}
	if match != nil {
		return match
	}
	return nil
}

// Clones may overlap. Serialize only the final identity check, name choice
// and publication, including across homes sharing a subscription directory.
func publishGitSubscription(dir, name, tmp string, r *subscribe.Record) (string, error) {
	root, err := source.RealPath(dir)
	if err != nil {
		return "", err
	}
	unlock, err := pollWorkspaceLock(workspaceLockWait, func() (func(), error) {
		return lockGameLinks(root)
	}, nil)
	if err != nil {
		return "", err
	}
	defer unlock()
	if err := checkGitSubscription(dir, r.GitURL(), r.RefType, r.Ref); err != nil {
		return "", err
	}
	target, err := subscriptionTarget(dir, name)
	if err != nil {
		return "", err
	}
	return target, renameFresh(os.Rename, tmp, target)
}

func (a *App) indexGitSubscription(op *SubscribeOp, choice *downloadChoice) (*SubscribeOp, error) {
	target := op.Items[0].Folder
	if err := a.installedSubscription(op, choice); err != nil {
		return op, err
	}
	if _, err := a.Scan(false); err != nil {
		return op, err
	}
	ix, err := a.Index()
	if err != nil {
		return op, err
	}
	for _, m := range ix.Mods {
		if subscriptionSource(m) && samePath(ix.ModDir(m), target) {
			op.Items[0].ID, op.Items[0].Ref, op.Items[0].Name = m.ID, ix.Ref(m.ID), m.DisplayName()
			return op, nil
		}
	}
	return op, fmt.Errorf("Installed at %s, but the scan found no working copy", target)
}

// gitRootMod refuses a cloned repository whose root is not a Mod, naming the Mod
// subdirectories it holds.
func gitRootMod(tmp string) error {
	if source.AboutState(tmp) == source.AboutPresent {
		return nil
	}
	var mods []string
	if err := filepath.WalkDir(tmp, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if !d.IsDir() {
			return nil
		}
		if d.Name() == ".git" || d.Name() == ".rimarcho" {
			return filepath.SkipDir
		}
		if p != tmp && source.AboutState(p) == source.AboutPresent {
			rel, _ := filepath.Rel(tmp, p)
			mods = append(mods, rel)
		}
		return nil
	}); err != nil {
		return err
	}
	return fmt.Errorf("Repository root has no About/About.xml · mod subfolders: %s", strings.Join(mods, ", "))
}

func subscriptionTarget(dir, name string) (string, error) {
	for n := 1; ; n++ {
		base := name
		if n > 1 {
			base = fmt.Sprintf("%s-%d", name, n)
		}
		p := filepath.Join(dir, base)
		if _, err := os.Lstat(p); errors.Is(err, os.ErrNotExist) {
			return p, nil
		} else if err != nil {
			return "", err
		}
	}
}

func (a *App) selectSubscriptions(refs []string) ([]Subscription, error) {
	if len(refs) == 0 {
		return a.Subscriptions()
	}
	ix, err := a.Index()
	if err != nil {
		return nil, err
	}
	var out []Subscription
	seen := map[string]bool{}
	for _, ref := range refs {
		m, err := ix.ResolveOne(ref)
		if err != nil {
			return nil, err
		}
		r, err := a.subscriptionRecord(m, ix.ModDir(m))
		if err != nil {
			return nil, err
		}
		if r == nil {
			return nil, fmt.Errorf("%s is not a subscription", ref)
		}
		if !seen[m.ID] {
			out = append(out, Subscription{m, ix.Ref(m.ID), ix.ModDir(m), r})
			seen[m.ID] = true
		}
	}
	return out, nil
}

func subscriptionItem(s Subscription) SubscribeItem {
	return SubscribeItem{ID: s.Mod.ID, Ref: s.Ref, Name: s.Mod.DisplayName(), Folder: s.Folder, From: s.Record.Installed, To: s.Record.Latest, Record: s.Record}
}

func (a *App) CheckSubscriptions(refs []string, pageReader ...func(string) (*subscribe.PageInfo, error)) (*SubscribeOp, error) {
	ss, err := a.selectSubscriptions(refs)
	if err != nil {
		return nil, err
	}
	op := &SubscribeOp{Action: "check"}
	if len(refs) > 0 {
		for _, s := range ss {
			if s.Record.Kind != "git" && s.Record.Kind != "page" {
				return nil, fmt.Errorf("%s: update check unavailable offline for %s", s.Ref, s.Record.Kind)
			}
		}
	}
	var failures []error
	for _, s := range ss {
		it := subscriptionItem(s)
		r := s.Record
		if r.Kind == "git" || r.Kind == "page" {
			var commit string
			var checkErr error
			if r.Kind == "git" {
				ctx, cancel := context.WithTimeout(a.subscriptionContext(), 30*time.Second)
				commit, checkErr = a.remoteCommit(ctx, r.GitURL(), r.RefType, r.Ref)
				cancel()
			} else {
				var page *subscribe.PageInfo
				if len(pageReader) > 0 {
					page, checkErr = pageReader[0](r.URL)
				} else {
					page, checkErr = a.readSubscriptionPage(r.URL)
				}
				if checkErr == nil {
					commit = page.Stamp()
					// the check reads the page anyway: its text comes along, for the details
					// of subscriptions made before it was kept (16 §4.3)
					if t := page.PageText(r.URL, a.Now()); t != nil {
						if err := subscribe.WritePageText(s.Folder, t); err != nil {
							return op, err
						}
					}
				}
			}
			r.CheckedAt, r.CheckError = a.Now(), ""
			if checkErr != nil {
				r.CheckError = checkErr.Error()
				if r.Kind == "git" {
					failures = append(failures, fmt.Errorf("%s: %w", s.Ref, checkErr))
				}
			} else {
				r.Latest = commit
			}
			if err := subscribe.Write(s.Folder, r); err != nil {
				return op, err
			}
			delete(a.subscriptionCache, s.Folder)
			it.To, it.Result = r.Latest, "up to date"
			if r.HasUpdate() {
				it.Result = "update available"
			}
			if checkErr != nil {
				it.Result = "check failed: " + checkErr.Error()
			}
		} else {
			it.Result = "skipped: update check unavailable offline for " + r.Kind
		}
		op.Items = append(op.Items, it)
	}
	return op, errors.Join(failures...)
}

func (a *App) UpdateSubscriptions(refs []string, dryRun bool) (*SubscribeOp, error) {
	return a.UpdateSubscriptionsWith(refs, dryRun, BatchCalls{})
}

// UpdateSubscriptionsWith is UpdateSubscriptions reporting on each reference through calls,
// by its index in refs (a background task's items). SteamCMD items between Git items are
// downloaded in one SteamCMD run per content root (11 §1), so a task of many items is one
// batch, not one run per item.
func (a *App) UpdateSubscriptionsWith(refs []string, dryRun bool, calls BatchCalls) (result *SubscribeOp, updateErr error) {
	return a.updateSubscriptions(refs, dryRun, calls, len(refs) != 1)
}

// UpdateAllSubscriptions retains batch intent even when filtering, splitting
// providers or retrying a task leaves just one subscription.
func (a *App) UpdateAllSubscriptions(refs []string, dryRun bool, calls BatchCalls) (*SubscribeOp, error) {
	return a.updateSubscriptions(refs, dryRun, calls, true)
}

func (a *App) updateSubscriptions(refs []string, dryRun bool, calls BatchCalls, batch bool) (result *SubscribeOp, updateErr error) {
	if !dryRun {
		defer a.recordModUpdatesPending()
	}
	ss, err := a.selectSubscriptions(refs)
	if err != nil {
		return nil, err
	}
	if err := a.refuseSubscriptionGameRunning(); err != nil {
		return nil, err
	}
	slots, err := a.subscriptionSlots(refs, ss)
	if err != nil {
		return nil, err
	}
	u := &subscriptionUpdate{a: a, ss: ss, slots: slots, calls: calls, op: &SubscribeOp{Action: "update", DryRun: dryRun}, batch: batch}
	if err := u.excludePaused(); err != nil {
		return nil, err
	}
	ss = u.ss
	gitDry, err := u.planItems(refs, dryRun)
	if err != nil {
		return nil, err
	}
	if dryRun {
		return u.op, u.previewGit(gitDry)
	}
	// Registered before the refresh below, so the row sees its error too (13 §1.3).
	// --all asks with no references: the row names what was selected instead of "0 mods"
	asked := refs
	if len(asked) == 0 {
		for _, s := range ss {
			asked = append(asked, s.Ref)
		}
	}
	h := a.subscribeLog(oplog.SubscriptionUpdate, asked)
	defer func() { a.endSubscribe(h, oplog.SubscriptionUpdate, u.op, updateErr) }()
	// Git failures still prevent later work. Skipped download-page subscriptions
	// do not split SteamCMD groups; only Git updates are ordering barriers.
	defer func() {
		if u.changed {
			updateErr = errors.Join(updateErr, a.refreshWorkshop(u.op))
		}
	}()
	for i := 0; i < len(ss); {
		if u.stopped() {
			break
		}
		s := ss[i]
		if s.Record.Kind == "steamcmd" {
			end := i + 1
			for end < len(ss) && ss[end].Record.Kind != "git" {
				end++
			}
			if err := u.updateSteamCMD(i, end); err != nil {
				return u.op, err
			}
			i = end
			continue
		}
		if s.Record.Kind != "git" {
			i++
			continue
		}
		if err := u.updateGit(i); err != nil {
			return u.op, err
		}
		i++
	}
	return u.op, errors.Join(u.failures...)
}

// subscriptionUpdate is one run of UpdateSubscriptionsWith: the selected subscriptions, the
// task items each reports to, and what has happened so far.
type subscriptionUpdate struct {
	a        *App
	batch    bool
	ss       []Subscription
	slots    [][]int
	calls    BatchCalls
	op       *SubscribeOp
	changed  bool // a copy changed: the Workshop view is refreshed
	failures []error
}

// start reports subscription j's task items as started.
func (u *subscriptionUpdate) start(j int) {
	if u.calls.Start != nil {
		for _, i := range u.slots[j] {
			u.calls.Start(i)
		}
	}
}

// done reports subscription j's task items as done.
func (u *subscriptionUpdate) done(j int, err error) {
	if u.calls.Done != nil {
		for _, i := range u.slots[j] {
			u.calls.Done(i, err)
		}
	}
}

// step reports SteamCMD's step for subscription j's running task items (TaskItem.Step).
func (u *subscriptionUpdate) step(j int, it TaskItem) {
	if u.calls.Step != nil {
		for _, i := range u.slots[j] {
			u.calls.Step(i, it.Step, it.Got, it.Size, it.Moved)
		}
	}
}

// stopped reports whether the task was asked to stop.
func (u *subscriptionUpdate) stopped() bool { return u.calls.Stopped != nil && u.calls.Stopped() }

// planItems lists an item per subscription and returns the indices of the Git items a
// preview asks for their remote commit. A named subscription that cannot be updated in
// place is refused.
func (u *subscriptionUpdate) planItems(refs []string, dryRun bool) ([]int, error) {
	op := u.op
	var gitDry []int
	for _, s := range u.ss {
		it := subscriptionItem(s)
		if s.Record.Kind != "git" && s.Record.Kind != "steamcmd" {
			if len(refs) > 0 {
				return nil, fmt.Errorf("%s: updating %s requires --from <zip|folder>", s.Ref, s.Record.Kind)
			}
			it.Result = "skipped: update requires --from <zip|folder>"
			op.Items = append(op.Items, it)
			continue
		}
		if dryRun && s.Record.Kind == "git" {
			gitDry = append(gitDry, len(op.Items))
		}
		if s.Record.Kind == "steamcmd" {
			it.Result = "would download Workshop " + s.Record.WorkshopID + " with SteamCMD"
		}
		op.Items = append(op.Items, it)
	}
	return gitDry, nil
}

// previewGit asks for the Git items' remote commits. They are network round trips: asked
// side by side, so a preview of many Git subscriptions does not wait for each in turn.
func (u *subscriptionUpdate) previewGit(gitDry []int) error {
	op := u.op
	errs := make([]error, len(op.Items))
	var wg sync.WaitGroup
	sem := make(chan struct{}, 8)
	for _, j := range gitDry {
		wg.Add(1)
		go func(j int) {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()
			r := op.Items[j].Record
			op.Items[j].To, errs[j] = u.a.remoteCommit(u.a.subscriptionContext(), r.GitURL(), r.RefType, r.Ref)
		}(j)
	}
	wg.Wait()
	return errors.Join(errs...)
}

// updateGit updates Git subscription i. An error stops the update; it is returned joined
// with the failures so far.
func (u *subscriptionUpdate) updateGit(i int) error {
	a, s, op := u.a, u.ss[i], u.op
	u.start(i)
	ctx, cancel := context.WithTimeout(a.subscriptionContext(), 20*time.Minute)
	defer cancel()
	end := netcfg.Work(s.Record.GitURL(), "git-update", "network", a.operationObserver())
	commit, err := a.updateGitTree(ctx, s.Folder, s.Record)
	end(err)
	if err != nil {
		op.Items[i].Result = "failed: " + err.Error()
		u.done(i, err)
		return errors.Join(append(u.failures, err)...)
	}
	u.changed = true
	r := s.Record
	if commit != r.Installed {
		r.Previous, r.PreviousAt = r.Installed, r.InstalledAt
	}
	r.Installed, r.Latest, r.InstalledAt, r.CheckedAt, r.CheckError = commit, commit, a.Now(), a.Now(), ""
	// updated once its record says so: without it the copy is at a commit RimArcho does
	// not know
	err = subscribe.Write(s.Folder, r)
	delete(a.subscriptionCache, s.Folder)
	if err != nil {
		op.Items[i].Result = "failed: " + err.Error()
		u.done(i, err)
		return errors.Join(append(u.failures, err)...)
	}
	op.Items[i].To, op.Items[i].Result = commit, "updated"
	u.done(i, nil)
	return nil
}

// steamCMDGroupKey is one SteamCMD run: a content root and an account.
type steamCMDGroupKey struct {
	root  string
	login workshopAccount
}

// steamCMDGroup is the Workshop IDs one SteamCMD run downloads, and the subscriptions they
// are.
type steamCMDGroup struct {
	key     steamCMDGroupKey
	ids     []string
	indices []int
}

// updateSteamCMD updates the SteamCMD subscriptions in ss[i:end], one SteamCMD run per
// content root. Only a missing account stops the update; it is returned joined with the
// failures so far.
func (u *subscriptionUpdate) updateSteamCMD(i, end int) error {
	ss := u.ss
	login, accountErr := u.a.workshopLogin("")
	if accountErr != nil {
		for j := i; j < end; j++ {
			if ss[j].Record.Kind == "steamcmd" {
				u.done(j, accountErr)
			}
		}
		return errors.Join(append(u.failures, accountErr)...)
	}
	var groups []*steamCMDGroup
	byKey := map[steamCMDGroupKey]*steamCMDGroup{}
	for j := i; j < end; j++ {
		if ss[j].Record.Kind != "steamcmd" {
			continue
		}
		root := realOrAbs(filepath.Dir(ss[j].Folder))
		key := steamCMDGroupKey{env.PathKey(root), login}
		g := byKey[key]
		if g == nil {
			g = &steamCMDGroup{key: steamCMDGroupKey{root, login}}
			groups = append(groups, g)
			byKey[key] = g
		}
		if !slices.Contains(g.ids, ss[j].Record.WorkshopID) {
			g.ids = append(g.ids, ss[j].Record.WorkshopID)
		}
		g.indices = append(g.indices, j)
	}
	for _, g := range groups {
		if u.stopped() {
			break
		}
		u.downloadGroup(g)
	}
	return nil
}

// apply takes SteamCMD's outcome for subscription j; a failed item's reason is returned.
func (u *subscriptionUpdate) apply(j int, item SubscribeItem) error {
	op, ss := u.op, u.ss
	op.Items[j].To, op.Items[j].Result = item.To, item.Result
	op.Items[j].Record, op.Items[j].Links = item.Record, item.Links
	delete(u.a.subscriptionCache, ss[j].Folder)
	delete(u.a.subscriptionCache, realOrAbs(ss[j].Folder))
	u.changed = u.changed || item.To != ""
	if why, failed := strings.CutPrefix(item.Result, "failed: "); failed {
		return errors.New(why)
	}
	return nil
}

// watchStop cancels the context once the task is asked to stop, until watched closes.
func (u *subscriptionUpdate) watchStop(watched <-chan struct{}, cancel context.CancelFunc) {
	// not scheduled: checks the task's stop request while SteamCMD runs the group
	tick := time.NewTicker(250 * time.Millisecond)
	defer tick.Stop()
	for {
		select {
		case <-watched:
			return
		case <-tick.C:
			if u.stopped() {
				cancel()
				return
			}
		}
	}
}

// downloadGroup runs SteamCMD for one group. Each Mod is shown as worked on when SteamCMD
// starts it and done when it is confirmed, not all of them at the group's start and end;
// stop ends SteamCMD.
func (u *subscriptionUpdate) downloadGroup(g *steamCMDGroup) {
	unlock := lockRevisionRoot(g.key.root)
	defer unlock()
	if u.batch && !u.stillUpdating(g) {
		return
	}
	ss := u.ss
	ctx, cancel := context.WithCancel(context.Background())
	watched := make(chan struct{})
	go u.watchStop(watched, cancel)
	byID := map[string][]int{}
	for _, j := range g.indices {
		byID[ss[j].Record.WorkshopID] = append(byID[ss[j].Record.WorkshopID], j)
	}
	reported := map[int]bool{}
	transfer := u.groupTransfer(ctx, g, byID, reported)
	download, err := u.a.downloadWorkshopGroup(g.ids, g.key.root, g.key.login, false, false, transfer)
	close(watched)
	halted := ctx.Err() != nil
	cancel()
	if err != nil && !(halted && errors.Is(err, context.Canceled)) {
		u.failures = append(u.failures, err)
	}
	for _, j := range g.indices {
		if reported[j] {
			continue
		}
		if halted {
			u.op.Items[j].Result = cancelledResult // stopped before it was confirmed: not done
			continue
		}
		if download == nil {
			u.op.Items[j].To = ""
			u.op.Items[j].Result = "failed: " + itemFailure(err)
			u.done(j, err)
			continue
		}
		var itemErr error = fmt.Errorf("SteamCMD did not report Workshop %s", ss[j].Record.WorkshopID)
		for _, item := range download.Items {
			if item.Record.WorkshopID == ss[j].Record.WorkshopID {
				itemErr = u.apply(j, item)
			}
		}
		u.done(j, itemErr)
	}
}

// groupTransfer is the transfer through which SteamCMD reports a group's Mods as it starts
// and settles them; byID maps a Workshop ID to its subscriptions, and reported records the
// ones settled.
func (u *subscriptionUpdate) groupTransfer(ctx context.Context, g *steamCMDGroup, byID map[string][]int, reported map[int]bool) *workshopTransfer {
	transfer := &workshopTransfer{ctx: ctx, items: make([]TaskItem, len(g.ids))}
	for k, id := range g.ids {
		transfer.items[k] = TaskItem{Ref: "ws:" + id, State: ItemWait}
	}
	startedIDs := map[string]bool{}
	transfer.changed = func(items []TaskItem) {
		for _, it := range items {
			if id := strings.TrimPrefix(it.Ref, "ws:"); it.State == ItemRun && !startedIDs[id] {
				startedIDs[id] = true
				for _, j := range byID[id] {
					u.start(j)
				}
			}
		}
	}
	transfer.step = func(id string, it TaskItem) {
		for _, j := range byID[id] {
			u.step(j, it)
		}
	}
	transfer.settled = func(item SubscribeItem) {
		for _, j := range byID[item.Record.WorkshopID] {
			if strings.HasPrefix(item.Result, "failed") && ctx.Err() != nil {
				continue // stopped before it was confirmed: left as not done (downloadGroup)
			}
			itemErr := u.apply(j, item)
			reported[j] = true
			u.done(j, itemErr)
		}
	}
	return transfer
}

// subscriptionSlots maps each selected subscription to the indices in refs that name it
// (two references to one copy report together). Without refs, each is its own slot.
func (a *App) subscriptionSlots(refs []string, ss []Subscription) ([][]int, error) {
	slots := make([][]int, len(ss))
	if len(refs) == 0 {
		for j := range ss {
			slots[j] = []int{j}
		}
		return slots, nil
	}
	ix, err := a.Index()
	if err != nil {
		return nil, err
	}
	at := make(map[string]int, len(ss))
	for j, s := range ss {
		at[s.Mod.ID] = j
	}
	for i, ref := range refs {
		m, err := ix.ResolveOne(ref)
		if err != nil {
			return nil, err
		}
		if j, ok := at[m.ID]; ok {
			slots[j] = append(slots[j], i)
		}
	}
	return slots, nil
}

func (a *App) RemoveSubscriptions(refs []string, dryRun bool) (*SubscribeOp, error) {
	return a.RemoveSubscriptionsWith(refs, RemoveSubscriptionOptions{DryRun: dryRun}, BatchCalls{})
}

type RemoveSubscriptionOptions struct {
	DryRun    bool
	Permanent bool
	Workers   int
}

func (a *App) RemoveSubscriptionsWith(refs []string, opts RemoveSubscriptionOptions, calls BatchCalls) (*SubscribeOp, error) {
	if opts.Workers > 1 {
		return a.removeSubscriptionsParallel(refs, opts, calls)
	}
	if len(refs) == 0 {
		return nil, fmt.Errorf("Give at least one subscription reference")
	}
	// Each subscription is a subscription.remove row with its recycle or delete as a step
	// (13 §1.3); a refusal before anything changed is a refused row for each (a dry run
	// writes none).
	var ss []Subscription
	refuse := func(err error) (*SubscribeOp, error) {
		if opts.DryRun {
			return nil, err
		}
		if len(ss) == 0 {
			a.Ops.Add(oplog.Row{Op: oplog.SubscriptionRemove, EnvID: a.opEnv(), Subject: strings.Join(refs, ", "), Result: oplog.Refused, Detail: err.Error()})
		}
		for _, s := range ss {
			a.Ops.Add(oplog.Row{Op: oplog.SubscriptionRemove, EnvID: a.opEnv(), Subject: s.Mod.DisplayName(), Target: s.Folder, Result: oplog.Refused, Detail: err.Error()})
		}
		return nil, err
	}
	ss, err := a.selectSubscriptions(refs)
	if err != nil {
		return refuse(err)
	}
	st, err := a.Loadout()
	if err != nil {
		return refuse(err)
	}
	op := &SubscribeOp{Action: "remove", DryRun: opts.DryRun}
	subscribed := a.SubscribedDir()
	for _, s := range ss {
		it := subscriptionItem(s)
		it.Links, err = a.PlanIncomingLinks(s.Folder, "")
		if err != nil {
			return refuse(err)
		}
		if it.UsedBy, err = a.usedBy(st, s.Mod.ID); err != nil {
			return refuse(err)
		}
		if !samePath(filepath.Dir(s.Folder), subscribed) && s.Mod.Kind != source.SteamCMD {
			return refuse(fmt.Errorf("%s is not directly inside a subscription source", s.Ref))
		}
		op.Items = append(op.Items, it)
	}
	if opts.DryRun {
		return op, nil
	}
	var failures []error
	remove := func(worker *App, i int) {
		if calls.Start != nil {
			calls.Start(i)
		}
		it := &op.Items[i]
		how := ""
		if opts.Permanent {
			how = oplog.Permanent
		}
		run := worker.opStart(false, func() oplog.Row {
			return oplog.Row{Op: oplog.SubscriptionRemove, EnvID: worker.opEnv(), Subject: it.Name, Target: it.Folder, Detail: how}
		})
		_, err := worker.removeMod(run.parent(), st.Ix, ss[i].Mod, it.Folder, opts.Permanent)
		if err != nil && !refusedRemoval(err) {
			run.begin()
		}
		run.end(err, how)
		if err == nil {
			it.Result = "moved to recycle bin"
			if opts.Permanent {
				it.Result = "permanently deleted"
			}
		}
		if err != nil {
			failures = append(failures, err)
		}
		if calls.Done != nil {
			calls.Done(i, err)
		}
	}
	for i := range op.Items {
		if calls.Stopped != nil && calls.Stopped() {
			break
		}
		remove(a, i)
	}
	for _, it := range op.Items {
		delete(a.subscriptionCache, it.Folder)
	}
	return op, errors.Join(failures...)
}

// SubscriptionLineages reads just the live subscription rows needed by the add page.
// Names and tie ordering match Library, including non-subscribed primary copies.
func (a *App) SubscriptionLineages() ([]*LibLineage, error) {
	ix, err := a.Index()
	if err != nil {
		return nil, err
	}
	srcKind := a.libSourceKinds(ix)
	byLin := map[string]*LibLineage{}
	for _, m := range ix.Mods {
		r := a.SubscriptionOf(m)
		if srcKind[m.SourceID] == "" || r == nil || r.InstalledAt.IsZero() {
			continue
		}
		l := byLin[m.LineageID]
		if l == nil {
			l = &LibLineage{ID: m.LineageID}
			for _, other := range ix.ByLineage[m.LineageID] {
				if other.Status == identity.Live && other.Kind != source.Official && srcKind[other.SourceID] != "" {
					l.Instances = append(l.Instances, &LibInstance{Mod: other})
					break
				}
			}
			l.Name, l.OriginalName = libName(ix, m.LineageID, l)
			l.Instances = nil
			byLin[m.LineageID] = l
		}
		kind := srcKind[m.SourceID]
		if r.Kind == LibGit || r.Kind == LibPage {
			kind = r.Kind
		}
		l.Instances = append(l.Instances, &LibInstance{Mod: m, Ref: ix.Ref(m.ID), Source: kind, order: srcKind[m.SourceID], Subscription: r, Created: libCreated(m)})
	}
	ls := make([]*LibLineage, 0, len(byLin))
	for _, l := range byLin {
		sortLibInstances(l.Instances)
		ls = append(ls, l)
	}
	sortLineages(ls, "name")
	return ls, nil
}

// SubscriptionInventoryKey watches the disk state Library reads in addition to the
// scanned inventory: provenance, Steam subscriptions and packs that use the mods.
func (a *App) SubscriptionInventoryKey(ix *Index) string {
	var key strings.Builder
	// the record files are looked at up to 8 at a time (18 §2 "Mod library, first open")
	stamps := func(paths []string) {
		fis := make([]os.FileInfo, len(paths))
		errs := make([]error, len(paths))
		parallelEach(len(paths), func(k int) { fis[k], errs[k] = os.Stat(paths[k]) })
		for k, path := range paths {
			if errs[k] != nil {
				fmt.Fprintf(&key, "%s:%v;", path, errs[k])
				continue
			}
			fmt.Fprintf(&key, "%s:%d:%d;", path, fis[k].ModTime().UnixNano(), fis[k].Size())
		}
	}
	var paths []string
	for _, m := range ix.Mods {
		if subscriptionSource(m) {
			paths = append(paths, filepath.Join(m.RealPath, subscribe.File))
		}
	}
	for _, src := range ix.Sources {
		if src.Kind == source.Workshop {
			paths = append(paths, scan.ACFPathFor(src.Root))
		}
	}
	// The root catches additions/removals; manifests catch edits inside existing packs.
	packs := a.PacksDir()
	stamps(append(paths, packs))
	entries, err := os.ReadDir(packs)
	if err != nil {
		fmt.Fprintf(&key, "packs:%v;", err)
	}
	paths = nil
	for _, entry := range entries {
		if entry.IsDir() && !strings.HasSuffix(entry.Name(), TmpSuffix) {
			paths = append(paths, filepath.Join(packs, entry.Name(), "pack.json"))
		}
	}
	stamps(paths)
	return key.String()
}

// subscriptionCacheSize bounds the records kept by folder. It holds a large library's every
// subscribed Mod: at 256 a library of 1,000 SteamCMD Mods was read again, a file a Mod, on
// each board (18 §2 "List switch").
const subscriptionCacheSize = 16384
