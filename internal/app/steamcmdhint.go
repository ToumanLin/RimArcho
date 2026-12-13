package app

import (
	"strings"
	"sync"
	"sync/atomic"

	"github.com/ToumanLin/RimArcho/internal/l10ndata"
)

// SteamCMD's password prompt (11 §3 "Password prompt"): SteamCMD shows nothing while the
// password is typed, and with an input method on the keystrokes may never reach it; Enter
// then sends an empty or wrong password. RimArcho never asks for the password itself, so
// every surface says the same three things before a signed-in SteamCMD run may prompt.

// SteamCMDPasswordHints are those three things, in English (the interface translates them).
var SteamCMDPasswordHints = []string{
	"The password stays hidden while typing. Type it, then press Enter.",
	"Switch the input method to English first",
	"Right-click pastes into that window",
}

// SteamPasswordRefused is the failure text of a refused password: the hints again (#19).
// SteamRefusedUntyped is the failure text when Steam refused the password although none was
// typed: SteamCMD's window never showed its password prompt and RimArcho typed nothing, or it
// closed faster than anyone can type (11 §3 "Password prompt").
const SteamRefusedUntyped = "SteamCMD's window closed before any password was typed: Steam refused the sign-in on its own (SteamCMD reported a wrong password without asking for one). Try signing in again. If it happens again, send feedback."

const SteamPasswordRefused = "Steam did not accept the password. SteamCMD shows nothing while the password is typed: switch the input method to English, type the password (or right-click to paste it), then press Enter."

// SteamNotSignedIn is the failure text of a signed-in run with no console to ask in, ended
// because SteamCMD had no cached sign-in and asked for the password (11 §3).
const SteamNotSignedIn = "SteamCMD is not signed in to this account and cannot ask for the password here. Sign in first (Settings › Accounts › Log in) or run the command in a terminal."

// SteamCMDSignsIn reports whether SteamCMD signs in as account, so it may ask for the
// password and the Steam Guard code.
func SteamCMDSignsIn(account string) bool {
	account = strings.TrimSpace(account)
	return account != "" && !strings.EqualFold(account, "anonymous")
}

// steamConsoleTitleKey is the console window's title in the locale's supplemental table.
const steamConsoleTitleKey = "@steamcmd.title"

// steamConsoleTitleEN is the title without a translation.
const steamConsoleTitleEN = "SteamCMD: password hidden while typing; English input; right-click pastes"

// consoleTitle is the title the next SteamCMD console window gets (console_windows.go).
var consoleTitle atomic.Pointer[string]

// steamConsoleTitle is the SteamCMD console window's title in the player's language.
func (a *App) steamConsoleTitle() string {
	lang := l10ndata.ResolveLang(a.Store.Meta("cfg:ui.lang"))
	if v := l10ndata.Extra(lang, steamConsoleTitleKey); v != steamConsoleTitleKey {
		return v
	}
	return steamConsoleTitleEN
}

// steamSignIn tells the surface that a SteamCMD run that may ask for the password starts
// (App.SteamCMDSignIn) and sets the console title; the returned func says it ended (once).
func (a *App) steamSignIn(signsIn bool) (end func()) {
	if a.Store != nil {
		t := a.steamConsoleTitle()
		consoleTitle.Store(&t)
	}
	if !signsIn || a.SteamCMDSignIn == nil {
		return func() {}
	}
	f := a.SteamCMDSignIn
	f(true)
	var once sync.Once
	return func() { once.Do(func() { f(false) }) }
}
