package app

// Automatic maintenance runs only while an interactive surface is open (16 §2.16).

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"sync"
	"time"

	"github.com/ToumanLin/RimArcho/internal/accounts"
	"github.com/ToumanLin/RimArcho/internal/netcfg"
	"github.com/ToumanLin/RimArcho/internal/selfupdate"
	"github.com/ToumanLin/RimArcho/internal/subscribe"
)

var AutomaticKinds = []string{"session", "mods", "tools", "data", "self"}

type AutomaticStatus struct {
	Kind      string    `json:"kind"`
	Checked   time.Time `json:"checked"`
	Completed time.Time `json:"completed"`
	Pending   int       `json:"pending"`
	State     string    `json:"state"`
	// Latest is the newest RimArcho release the "self" check found (17 §5.1): a notice is
	// due again when it changes even though Pending stays 1.
	Latest string `json:"latest,omitempty"`
	// Lease is when a running check claimed the record (RFC 3339), empty when none runs.
	// Checked moves only when a check finishes, so a check that was killed delays nothing;
	// a lease older than automaticLeaseTTL, or whose process is gone, belongs to such a check.
	Lease string `json:"lease,omitempty"`
	// LeaseBy names the process that claimed it, "pid.start" (as a task's owner): once that
	// process is gone the check was cut off, however young the lease. Empty in a record an
	// earlier release wrote: then only the lease's age tells.
	LeaseBy string `json:"leaseBy,omitempty"`
}

// automaticLeaseTTL is how long a claimed check keeps other windows from starting the same
// one; longer than any check runs, short enough that a killed one is retried the same day.
const automaticLeaseTTL = 30 * time.Minute

func (s AutomaticStatus) leaseLive(now time.Time) bool {
	t, err := time.Parse(time.RFC3339Nano, s.Lease)
	return err == nil && now.Sub(t) < automaticLeaseTTL && !leaseHolderGone(s.LeaseBy)
}

// leaseHolderGone reports whether the process that claimed a check has ended (its window was
// closed, killed or crashed); false when by names none.
func leaseHolderGone(by string) bool {
	var pid uint32
	var start int64
	if _, err := fmt.Sscanf(by, "%d.%d", &pid, &start); err != nil {
		return false
	}
	now, alive := processStart(pid)
	return !alive || start != 0 && now != 0 && now != start
}

// Started is when the running check, or the one a closed window cut off, claimed the
// record; zero when none did.
func (s AutomaticStatus) Started() time.Time {
	t, err := time.Parse(time.RFC3339Nano, s.Lease)
	if err != nil {
		return time.Time{}
	}
	return t
}

func (a *App) AutomaticEnabled() bool { return a.Store.Meta("cfg:updates.auto") != "off" }

// A single interval preset scales the defaults without four independent switches.
func (a *App) AutomaticInterval(kind string) time.Duration {
	base := 24 * time.Hour
	switch kind {
	case "session":
		base = 4 * time.Hour
	case "tools":
		base = 7 * 24 * time.Hour
	}
	switch a.Store.Meta("cfg:updates.interval") {
	case "frequent":
		base /= 2
	case "relaxed":
		base *= 2
	}
	return base
}

func (a *App) AutomaticStatus(kind string) AutomaticStatus {
	s := AutomaticStatus{Kind: kind, State: "not checked yet"}
	_ = json.Unmarshal([]byte(a.Store.Meta("automatic:"+kind)), &s)
	if s.State == "checking" && !s.leaseLive(a.Now()) {
		s.State = "check interrupted" // the window running it closed or was killed
	}
	return s
}

func (a *App) AutomaticDue(kind string) bool {
	if !a.AutomaticEnabled() {
		return false
	}
	st := a.AutomaticStatus(kind)
	if st.leaseLive(a.Now()) {
		return false // another window is checking
	}
	last := st.Checked
	interval := a.AutomaticInterval(kind)
	if kind == "session" {
		if a.Store.Meta("account:loverslab:enabled") != "true" {
			return false
		}
		s, err := accounts.Open(a.AccountsDir())
		if err != nil {
			return last.IsZero() || a.Now().Sub(last) >= a.AutomaticInterval(kind)
		}
		if !s.HasCookies() && s.Status().State == "not connected" {
			return false
		}
		if s.Status().Verified.After(last) {
			last = s.Status().Verified
		}
		if expiry := s.RenewalExpiry(); !expiry.IsZero() && expiry.After(a.Now()) && expiry.Before(a.Now().Add(2*interval)) {
			interval = min(interval, max(5*time.Minute, expiry.Sub(a.Now())/2))
		}
	}
	if kind == "self" {
		// A development build has no release to compare with; a manual check counts too.
		if _, ok := selfupdate.Compare(a.SelfVersionNow(), a.SelfVersionNow()); !ok {
			return false
		}
		if c := a.SelfUpdateInfo().Checked; c.After(last) {
			last = c
		}
	}
	if kind == "data" {
		// A manual download/check satisfies the automatic schedule too.
		infos := a.DataStatus()
		oldest := a.Now()
		for _, d := range Datasets {
			info := infos[d.Key]
			if info == nil || info.Source != a.DataSource(d) {
				oldest = time.Time{}
				break
			}
			checked := info.Checked
			if checked.IsZero() {
				checked = info.Fetched
			}
			if checked.Before(oldest) {
				oldest = checked
			}
		}
		if oldest.After(last) {
			last = oldest
		}
	}
	return last.IsZero() || a.Now().Sub(last) >= interval
}

// RunAutomatic records attempts before I/O, using compare-and-swap to coalesce
// concurrent windows. Callbacks allow surface task tracking and synthetic tests.
func (a *App) RunAutomatic(ctx context.Context, kind string, run func(context.Context) (int, string, error)) (bool, error) {
	return a.runAutomatic(netcfg.WithPriority(ctx, netcfg.PriorityBackground), kind, run, false)
}

// RunAutomaticNow runs a check the player asked for (`archo update --check`, the window's
// "check for updates"): recorded like the automatic one, without its switch or interval.
func (a *App) RunAutomaticNow(ctx context.Context, kind string) (bool, error) {
	return a.runAutomatic(ctx, kind, nil, true)
}

func (a *App) runAutomatic(ctx context.Context, kind string, run func(context.Context) (int, string, error), now bool) (bool, error) {
	key := "automatic:" + kind
	old := a.Store.Meta(key)
	if ctx.Err() != nil || !now && !a.AutomaticDue(kind) {
		return false, ctx.Err()
	}
	s := a.AutomaticStatus(kind)
	if s.leaseLive(a.Now()) {
		return false, nil // another window is checking; its result will be recorded
	}
	started := a.Now().UTC()
	s.Lease, s.State = started.Format(time.RFC3339Nano), "checking"
	s.LeaseBy = fmt.Sprintf("%d.%d", os.Getpid(), selfStart())
	lease := s.Lease
	b, _ := json.Marshal(s)
	_, err := a.Store.DB.Exec(`INSERT OR IGNORE INTO meta(key,value) VALUES(?, '')`, key)
	if err != nil {
		return false, err
	}
	result, err := a.Store.DB.Exec(`UPDATE meta SET value=? WHERE key=? AND value=?`, string(b), key, old)
	if err != nil {
		return false, err
	}
	n, _ := result.RowsAffected()
	if n == 0 {
		return false, nil
	}
	if run == nil {
		run = func(ctx context.Context) (int, string, error) { return a.automaticCheck(ctx, kind) }
	}
	a.ApplyNetwork() // the network settings another program may have changed since this one read them
	previousCtx := a.checkContext
	a.checkContext = ctx
	defer func() { a.checkContext = previousCtx }()
	pending, state, checkErr := run(ctx)
	s.Pending, s.State = pending, state
	if kind == "self" {
		s.Latest = ""
		if r := a.SelfUpdateInfo().Release; r != nil {
			s.Latest = r.Version
		}
	}
	if checkErr != nil && s.State == "" {
		s.State = "check unavailable offline"
	}
	s.Checked, s.Completed, s.Lease, s.LeaseBy = started, a.Now().UTC(), "", ""
	b, _ = json.Marshal(s)
	// The result is written while this window still holds the lease: other writers of the record (a
	// pending count after an update) keep the lease, a newer claim from another window
	// after a long suspension replaces it and wins.
	_, err = a.Store.DB.Exec(`UPDATE meta SET value=? WHERE key=? AND json_extract(value, '$.lease')=?`, string(b), key, lease)
	return true, errors.Join(checkErr, err)
}

func (a *App) automaticCheck(ctx context.Context, kind string) (int, string, error) {
	switch kind {
	case "mods":
		unlock := sync.OnceFunc(accounts.Lock(a.AccountsDir()))
		defer unlock()
		var ll *subscribe.LoversLab
		if a.Store.Meta("account:loverslab:enabled") == "true" {
			if s, err := accounts.Open(a.AccountsDir()); err == nil && s.HasCookies() {
				ll = subscribe.NewLoversLab(s, a.OperationClient("page").Transport)
			}
		}
		var failures []error
		for _, source := range []string{LibSteamCMD, LibGit, LibPage} {
			if ctx.Err() != nil {
				return 0, "check interrupted", ctx.Err()
			}
			failures = append(failures, a.checkSubscriptionSource(source, true, func(page string) (*subscribe.PageInfo, error) {
				if ll != nil && subscribe.LoversLabPage(page) {
					return ll.PageInfo(ctx, page)
				}
				return subscribe.ReadPage(ctx, a.OperationClient("page"), page)
			}))
		}
		pending, err := a.PendingSubscriptionUpdates()
		unlock() // the notes need no account
		if pending > 0 && ctx.Err() == nil {
			a.PrefetchChangeNotes(NotesPrefetch) // the waiting updates' notes (16 §2.9); one at a time
		}
		if ctx.Err() == nil {
			a.BehindPrefetch(2 * NotesPrefetch) // the SteamCMD copies the check found behind (GitHub #80)
		}
		joined := errors.Join(append(failures, err)...)
		state := "check complete"
		if joined != nil {
			state = "some checks failed"
		}
		return pending, state, joined
	case "tools":
		return a.CheckToolUpdates(ctx)
	case "session":
		unlock := accounts.Lock(a.AccountsDir())
		defer unlock()
		s, err := accounts.Open(a.AccountsDir())
		if err != nil {
			return 1, "login required", nil
		}
		if !s.HasCookies() {
			return 1, "login required", nil
		}
		ll := subscribe.NewLoversLab(s, a.OperationClient("page").Transport)
		verifyCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
		err = ll.Verify(verifyCtx)
		cancel()
		st := s.Status()
		if st.State != "available" {
			return 1, "login required", err
		}
		if expiry := s.RenewalExpiry(); !expiry.IsZero() && expiry.Before(a.Now().Add(24*time.Hour)) {
			return 1, "session expires soon", err
		}
		if err != nil {
			return a.AutomaticStatus(kind).Pending, "check unavailable offline", err
		}
		return 0, "available", err
	case "self":
		pending, state, err := a.CheckSelfUpdate(ctx)
		// The signed known-bad list rides the same check, at most daily (05 §5.7); its own
		// failure is recorded in meta "known-bad" and does not fail the update check.
		if ctx.Err() == nil {
			_, _ = a.FetchKnownBad(ctx, false)
		}
		return pending, state, err
	case "data":
		res, err := a.UpdateData(nil, false)
		// Archo Monitor's corpus data for players without the Workshop item (19 §6).
		_, ferr := a.FetchMonitorAnonymous(ctx)
		if err != nil {
			return 0, "stored data kept", errors.Join(err, ferr)
		}
		if ferr != nil {
			return 0, "community data updated; Archo Monitor data not fetched", ferr
		}
		if DataUnchanged(res) {
			return 0, "community data is up to date", nil
		}
		return 0, "community data updated", nil
	}
	return 0, "", errors.New("unknown automatic check")
}

// RunAutomaticCycle owns this detached App; never call it on a page's connection.
func (a *App) RunAutomaticCycle(ctx context.Context, observe func(string, func() error)) {
	for _, kind := range AutomaticKinds {
		if ctx.Err() != nil {
			return
		}
		if !a.AutomaticDue(kind) {
			continue
		}
		run := func() error { _, err := a.RunAutomatic(ctx, kind, nil); return err }
		if observe != nil {
			observe(kind, run)
		} else {
			_ = run()
		}
	}
}

func (a *App) subscriptionContext() context.Context {
	if a.checkContext != nil {
		return a.checkContext
	}
	return context.Background()
}

func (a *App) PendingSubscriptionUpdates() (int, error) {
	ss, err := a.Subscriptions()
	if err != nil {
		return 0, err
	}
	check := a.SubscriptionSourceCheck(LibSteamCMD)
	paused, err := a.pausedSubscriptions(ss)
	if err != nil {
		return 0, err
	}
	latest := check.Latest
	n := 0
	for _, s := range ss {
		if paused[pausePrefix+s.Mod.ID] != "" {
			continue
		}
		if changed, known := check.ManifestUpdate(s.Mod.ID, s.Record); known {
			if changed {
				n++
			}
			continue
		}
		if s.Record.HasUpdate() {
			n++
			continue
		}
		if s.Record.Kind == "steamcmd" && !check.Current(s.Mod) {
			installed := max(s.Mod.ACFTimeUpdated, s.Record.InstalledAt.Unix())
			if installed > 0 && latest[s.Mod.ID] > installed {
				n++
			}
		}
	}
	return n, nil
}

func (a *App) recordModUpdatesPending() {
	if a.Store.Meta("automatic:mods") == "" {
		return
	}
	if n, err := a.PendingSubscriptionUpdates(); err == nil {
		s := a.AutomaticStatus("mods")
		s.Pending = n
		b, _ := json.Marshal(s)
		_ = a.Store.SetMeta("automatic:mods", string(b))
	}
}
