package app

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/ToumanLin/RimArcho/internal/accounts"
	"github.com/ToumanLin/RimArcho/internal/deps"
	"github.com/ToumanLin/RimArcho/internal/env"
	"github.com/ToumanLin/RimArcho/internal/l10ndata"
)

func (a *App) AccountsDir() string { return filepath.Join(a.LocalDir(), "accounts") }

type SteamAccountStatus struct {
	Account          string    `json:"account"`
	Path             string    `json:"path"`
	Source           string    `json:"source"`
	Managed          bool      `json:"managed"`
	State            string    `json:"state"`
	Verified         time.Time `json:"verified"`
	LoggedIn         bool      `json:"loggedIn"`
	OwnsRimWorld     bool      `json:"ownsRimWorld"`
	OwnershipChecked time.Time `json:"ownershipChecked"`
}

func steamStateKey(exe, account string) string {
	h := sha256.Sum256([]byte(strings.ToLower(exe) + "\x00" + account))
	return "account:steamcmd:" + hex.EncodeToString(h[:])
}
func (a *App) steamRecordKey(exe, account string) string {
	return steamStateKey(exe, account) + ":" + a.Store.Meta(steamStateKey(exe, "cache-generation"))
}
func (a *App) SteamAccountStatus() SteamAccountStatus {
	i := a.Deps().Status(deps.SteamCMD)
	account, _ := a.SteamCMDAccount("")
	s := SteamAccountStatus{Account: account, Path: i.Path, Source: i.Source, Managed: i.Own, State: "account not checked yet"}
	var saved SteamAccountStatus
	hasRecord := json.Unmarshal([]byte(a.Store.Meta(a.steamRecordKey(i.Path, account))), &saved) == nil
	if hasRecord {
		s.State, s.Verified = saved.State, saved.Verified
		s.LoggedIn, s.OwnsRimWorld, s.OwnershipChecked = saved.LoggedIn, saved.OwnsRimWorld, saved.OwnershipChecked
		if l10ndata.LegacyEnglish(saved.State) == "signed in" {
			s.LoggedIn = true
		}
	}
	if account == "anonymous" {
		s.State = "anonymous"
		s.LoggedIn, s.OwnsRimWorld = false, false
	} else if !hasRecord && i.Own {
		if _, err := os.Stat(filepath.Join(i.Dir, "config", "config.vdf")); err == nil {
			s.State = "possible cached login, not checked yet"
		}
	}
	if i.Path == "" {
		s.State = "SteamCMD is not installed"
	}
	return s
}

// steamStateNetwork is the account state after a network failure: the login may still be good.
const steamStateNetwork = "network error; login status unknown"

func (a *App) steamAccountRecord(exe, account, state string, success bool) {
	var s SteamAccountStatus
	key := a.steamRecordKey(exe, account)
	_ = json.Unmarshal([]byte(a.Store.Meta(key)), &s)
	s.State = state
	switch {
	case success:
		s.LoggedIn = account != "anonymous"
		s.Verified = a.Now().UTC()
	case state != steamStateNetwork:
		s.LoggedIn = false
	} // a network failure says nothing about the login: keep what was known (11 §3)
	b, _ := json.Marshal(s)
	_ = a.Store.SetMeta(key, string(b))
}

// SteamAccountAction is player-only; it must run outside the GUI mutex.
func (a *App) SteamAccountAction(action string) error {
	i := a.Deps().Status(deps.SteamCMD)
	if action == "anonymous" {
		return a.Store.SetMeta("cfg:steamcmd.account", "")
	}
	if i.Path == "" {
		return ErrNoSteamCMD
	}
	un := accounts.Lock(i.Path)
	defer un()
	account, err := a.SteamCMDAccount("")
	if err != nil {
		return err
	}
	if !i.Own {
		return errors.New(ErrExternalSteamCMDLogin)
	}
	if action == "local-forget" {
		if err := a.forgetManagedSteam(); err != nil {
			return err
		}
		a.steamAccountRecord(i.Path, account, "login required", false)
		return a.Store.SetMeta("cfg:steamcmd.account", "")
	}
	if action != "login" && action != "verify" && action != "logout" {
		return errors.New("unknown account action")
	}
	if action == "login" && account == "anonymous" {
		return errors.New("enter a Steam account name first")
	}
	var windowErr *DownloadError // a login failure the sign-in window showed
	run := func(args []string, console bool) ([]string, error) {
		log := steamCMDConsoleLog(i.Path)
		var off int64
		if st, e := os.Stat(log); e == nil {
			off = st.Size()
		}
		p, e := a.steamCMD().start(i.Path, args, console)
		if e != nil {
			return nil, e
		}
		e = p.Wait()
		tail := &logTail{path: log, off: off}
		lines := tail.lines()
		if tail.partial != "" {
			lines = append(lines, tail.partial)
		}
		return lines, e
	}
	if action == "logout" {
		lines, runErr := run([]string{"+logout", "+quit"}, false)
		confirmed := false
		for _, line := range lines {
			low := strings.ToLower(line)
			confirmed = confirmed || strings.Contains(low, "logged out") || strings.Contains(low, "logging off")
		}
		if runErr != nil || !confirmed {
			if err := a.forgetManagedSteam(); err != nil {
				return err
			}
		}
		a.steamAccountRecord(i.Path, account, "signed out", false)
		return a.Store.SetMeta("cfg:steamcmd.account", "")
	}
	if action == "login" {
		var done, signedIn bool
		if windowErr, signedIn, done, err = a.steamLoginWindow(i.Path, account); done {
			return err
		}
		// The cached check runs only after the window signed in: with no cached login,
		// SteamCMD asks for a password, reads none and sends Steam an empty one, a failed
		// sign-in for the account (11 §3 "Account management").
		if !signedIn {
			state := "login required"
			if windowErr != nil && windowErr.Kind == "network" {
				state = steamStateNetwork
			}
			a.steamAccountRecord(i.Path, account, state, false)
			switch {
			case windowErr == nil:
				return errors.New("SteamCMD window did not complete; try signing in again")
			case windowErr.Kind == "password" || windowErr.Kind == "password-untyped" || windowErr.Kind == "guard":
				return windowErr
			}
			return errors.New(state + "; sign in again to complete password and Steam Guard verification")
		}
	}
	// The cached check never receives a password and cannot prompt in the GUI process.
	lines, runErr := run([]string{"+login", account, "+licenses_print", "+quit"}, false)
	var libraries *steamCMDLibraryError
	if errors.As(runErr, &libraries) {
		return libraries
	}
	login := steamLogin{account: account}
	for _, line := range lines {
		if !login.ready {
			login.read(line)
		}
	}
	if login.ready && login.err == nil && runErr == nil {
		a.steamAccountRecord(i.Path, account, "signed in", true)
		key := a.steamRecordKey(i.Path, account)
		var saved SteamAccountStatus
		_ = json.Unmarshal([]byte(a.Store.Meta(key)), &saved)
		saved.OwnsRimWorld = account != "anonymous" && steamOwnsRimWorld(strings.Join(lines, "\n"))
		saved.OwnershipChecked = a.Now().UTC()
		b, _ := json.Marshal(saved)
		return a.Store.SetMeta(key, string(b))
	}
	state := "login required"
	if login.err != nil && login.err.Kind == "network" {
		state = steamStateNetwork
	}
	a.steamAccountRecord(i.Path, account, state, false)
	return errors.New(state + "; sign in again to complete password and Steam Guard verification")
}

// steamLoginWindow is the sign-in window: SteamCMD `+login <name> +quit` in a console of
// its own, where RimArcho types the password and the Steam Guard code when they are asked
// for and given (watchSteamPrompts), else the player does (11 §3). refused is a login
// failure its screen or log showed; signedIn: its log shows the login steps and the user
// info OK; done: return err at once.
func (a *App) steamLoginWindow(exe, account string) (refused *DownloadError, signedIn, done bool, err error) {
	log := steamCMDConsoleLog(exe)
	var off int64
	if st, e := os.Stat(log); e == nil {
		off = st.Size()
	}
	end := a.steamSignIn(true)
	defer end()
	// +quit: the window closes once SteamCMD signed in or refused.
	p, err := a.steamCMD().start(exe, []string{"+login", account, "+quit"}, true)
	var libraries *steamCMDLibraryError
	if err != nil {
		if errors.As(err, &libraries) {
			return nil, false, true, libraries
		}
		a.steamAccountRecord(exe, account, "login required", false)
		return nil, false, true, errors.New("SteamCMD window did not complete; try signing in again")
	}
	// Closing the console with X can return a nonzero exit code even after
	// authentication: the log decides, and the cached check confirms it.
	started := time.Now() // the real time the window was open, not the App's clock
	stop := a.watchSteamPrompts(p, false)
	werr := p.Wait()
	w := stop()
	if errors.As(werr, &libraries) {
		return nil, false, true, libraries
	}
	tail := &logTail{path: log, off: off}
	window := steamLogin{account: account}
	for _, line := range append(tail.lines(), tail.partial) {
		if !window.ready {
			window.read(line)
		}
	}
	// The log decides: the screen can show a Guard prompt the watch takes for a refusal.
	if window.ready {
		return nil, true, false, nil
	}
	refused = w.refused
	if refused == nil {
		refused = window.err
	}
	if refused != nil && refused.Kind == "password" && steamRefusedUntyped(w, time.Since(started)) {
		refused = &DownloadError{Kind: "password-untyped", Line: refused.Line}
	}
	return refused, false, false, nil
}

// steamQuickClose: a sign-in window that closed sooner than this cannot have had a password
// typed into it by the player.
const steamQuickClose = 2 * time.Second

// steamRefusedUntyped: Steam refused the password although nobody typed one (11 §3 "Password
// prompt"). RimArcho typed none, and either its look at the window never saw the password
// prompt, or, when it could not look, the window closed faster than a person types.
func steamRefusedUntyped(w steamWatch, open time.Duration) bool {
	if w.typed {
		return false
	}
	if w.looked {
		return !w.prompted
	}
	return open < steamQuickClose
}

// ErrExternalSteamCMDLogin refuses account actions on a SteamCMD RimArcho did not install
// (a path set by hand or found on PATH, 11 §3): it says what the player can do instead.
const ErrExternalSteamCMDLogin = "this SteamCMD was not installed by RimArcho, so RimArcho does not sign in to it; sign in in that SteamCMD yourself, or clear steamcmd.path (Settings › external tools › use default) to use RimArcho's own"

// Never select config/PATH instances, read token contents or leave auth backups. The
// managed folder is the default one or the one RimArcho moved its copy to (17 §2.1).
func (a *App) forgetManagedSteam() (result error) {
	dir := a.Deps().Status(deps.SteamCMD).Dir
	defer func() {
		if result == nil {
			result = a.Store.SetMeta(steamStateKey(filepath.Join(dir, deps.SteamCMDExecutable()), "cache-generation"), time.Now().UTC().Format(time.RFC3339Nano))
		}
	}()
	if _, err := os.Lstat(dir); errors.Is(err, os.ErrNotExist) {
		return nil
	}
	// The folder itself must not be a link (its parents may be): resolving it must give the
	// same path as resolving its parent and appending its name.
	resolved, err := filepath.EvalSymlinks(dir)
	parent, perr := filepath.EvalSymlinks(filepath.Dir(dir))
	if err != nil || perr != nil || env.PathKey(resolved) != env.PathKey(filepath.Join(parent, filepath.Base(dir))) {
		return errors.New("managed SteamCMD path was redirected; restore it before signing out")
	}
	var paths []string
	for _, pattern := range []string{"config/config.vdf", "ssfn*", "*.sentry", "config/*.sentry", "config/ssfn*"} {
		ms, e := filepath.Glob(filepath.Join(dir, filepath.FromSlash(pattern)))
		if e != nil {
			return errors.New("authentication cache cleanup failed")
		}
		paths = append(paths, ms...)
	}
	for _, p := range paths {
		r, e := filepath.EvalSymlinks(p)
		if e != nil || !samePath(r, p) {
			return errors.New("authentication cache path was redirected; nothing was removed")
		}
		fi, e := os.Lstat(p)
		if e != nil || fi.IsDir() {
			return errors.New("unknown authentication cache layout; sign out in SteamCMD and retry")
		}
	}
	for _, p := range paths {
		if os.Remove(p) != nil {
			return errors.New("authentication cache cleanup failed; close SteamCMD and retry")
		}
	}
	return nil
}
func (a *App) ForgetAccounts() error {
	un := accounts.Lock(filepath.Join(a.Deps().Status(deps.SteamCMD).Dir, deps.SteamCMDExecutable()))
	defer un()
	unLL := accounts.Lock(a.AccountsDir())
	defer unLL()
	if err := accounts.Forget(a.AccountsDir()); err != nil {
		return err
	}
	if err := a.forgetManagedSteam(); err != nil {
		return err
	}
	return a.Store.SetMeta("cfg:steamcmd.account", "")
}
