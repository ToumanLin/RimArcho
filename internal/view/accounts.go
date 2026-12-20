package view

import (
	"runtime"
	"strings"

	"github.com/ToumanLin/RimArcho/internal/accounts"
	"github.com/ToumanLin/RimArcho/internal/app"
)

func SteamAccountLine(s app.SteamAccountStatus) string {
	if !s.Managed && s.Path != "" {
		return T("External SteamCMD manages its own login")
	}
	if !s.LoggedIn || s.Account == "anonymous" {
		return T("Mod downloads available · not logged in")
	}
	if s.OwnershipChecked.IsZero() {
		return Tf("Mod downloads available · game downloads not checked · account: %s", s.Account)
	}
	if s.OwnsRimWorld {
		return Tf("Mod downloads available · game downloads available · account: %s", s.Account)
	}
	return Tf("Mod downloads available · game downloads unavailable · account: %s", s.Account)
}

func LoversLabLine(a *app.App) (string, bool) {
	if a.Store.Meta("account:loverslab:enabled") == "true" {
		if session, err := accounts.Open(a.AccountsDir()); err == nil {
			st := session.Status()
			if s := a.AutomaticStatus("session"); s.Pending > 0 && !st.Verified.After(s.Completed) {
				return T("Session needs confirmation. Log in again."), true
			}
			if session.HasCookies() && st.State == "available" {
				expiry := "N/A"
				if !st.Expiry.IsZero() {
					expiry = a.FormatTime(st.Expiry)
				}
				return Tf("Available · Cookie expires %s", expiry), true
			}
		}
	}
	if a.Store.Meta("account:loverslab:enabled") != "true" {
		return "", false
	}
	return T("Unavailable · not logged in"), false
}

// keyringNotice is the first login's word on where the session's key goes when the desktop
// asks for a password itself: on Linux a desktop without a keyring pops "Choose password for
// new keyring" with nothing from RimArcho first (Linux VM round 2026-12-15, board
// cmxomu77eu5hz). Windows (DPAPI) asks nothing; macOS's login keychain is open.
func keyringNotice(goos string) string {
	if goos == "linux" {
		return "On Linux the login is kept with your desktop's keyring: if it has none yet, the desktop asks you to choose a password for a new one."
	}
	return ""
}

func AccountGroup(a *app.App) SettingGroup {
	s := a.SteamAccountStatus()
	action := func(service, verb, label, confirm string) SettingAction {
		return SettingAction{Label: T(label), Argv: []string{"account", service, verb}, Confirm: T(confirm)}
	}
	steam := SettingItem{Key: "account.steamcmd", Label: "SteamCMD", Note: SteamAccountLine(s)}
	if s.Managed || s.Path == "" {
		label := "Log in"
		if s.LoggedIn {
			label = "Log in again"
		}
		login := action("steamcmd", "login", label, "")
		name := s.Account
		if name == "anonymous" {
			name = ""
		}
		login.Input = &name
		steam.Actions = []SettingAction{login}
		if s.LoggedIn {
			steam.Actions = append(steam.Actions, action("steamcmd", "logout", "Log out", "Signs out of SteamCMD. If Steam can't confirm the logout, offline included, RimArcho forgets this managed SteamCMD's local login cache for all accounts. Other devices are unaffected."))
		}
	}
	line, signedIn := LoversLabLine(a)
	label := "Log in"
	if signedIn {
		label = "Log in again"
	}
	confirm := ""
	if a.Store.Meta("account:loverslab:consent") != "true" && a.Store.Meta("account:loverslab:enabled") != "true" {
		confirm = "LoversLab has adult content and its own access conditions and rules. Use a personal account and follow the site's rules and file licenses. Login cookies are encrypted for the current user on this device; passwords stay on the site."
	}
	login := action("loverslab", "login", label, confirm)
	if confirm != "" {
		if k := keyringNotice(runtime.GOOS); k != "" {
			login.Confirm += " " + T(k)
		}
	}
	ll := SettingItem{Key: "account.loverslab", Label: "LoversLab", Note: line, Actions: []SettingAction{login}}
	if line != "" {
		checked := a.AutomaticStatus("session").Checked
		if session, err := accounts.Open(a.AccountsDir()); err == nil && session.Status().Verified.After(checked) {
			checked = session.Status().Verified
		}
		if text := withInterrupted(a, "session", lastChecked(a, checked)); text != "" {
			ll.Note += "  " + text
		}
	}
	if signedIn {
		ll.Actions = append(ll.Actions, action("loverslab", "forget", "Log out", "Forget the local LoversLab session. Other devices are unaffected."))
	}
	g := SettingGroup{Key: GroupAccounts, Title: T("Accounts"), Attention: AttentionNone, Items: []SettingItem{steam, ll}}
	if runtime.GOOS == "windows" && runtime.GOARCH == "amd64" {
		row := SettingItem{Key: "account.connector", Label: "RimArcho Steam Connector (RSC)", Note: T("No saved login. Each Workshop action needs approval."),
			Actions: []SettingAction{action("connector", "login", "Log in", "")}}
		if a.WorkshopLoginSaved() {
			row.Note = T("Login saved on this device. Each Workshop action needs approval.")
			row.Actions = []SettingAction{action("connector", "login", "Log in again", ""),
				action("connector", "forget", "Forget login", "Remove the saved Connector login from this device? SteamCMD and Steam stay signed in.")}
		}
		g.Items = append(g.Items, row)
	}
	// "SteamCMD: anonymous", then LoversLab when it is set up; a session to confirm is amber
	who := T("anonymous")
	if !s.Managed && s.Path != "" {
		who = T("external")
	} else if s.LoggedIn && s.Account != "anonymous" {
		who = s.Account
	}
	g.Summary = facts(Tf("SteamCMD: %s", who))
	if line != "" {
		g.Summary = append(g.Summary, "LoversLab")
		if strings.HasPrefix(line, T("Session needs confirmation. Log in again.")) {
			g.Attention = AttentionAmber
		}
	}
	return g
}
