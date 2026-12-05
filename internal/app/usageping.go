package app

// The daily usage count (16 §2.14 "Usage count", 16 §2.16.1 A17): one anonymous record a
// UTC day from the window or the interactive TUI, through the feedback relay.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"runtime"
	"strings"
	"time"

	"github.com/ToumanLin/RimArcho/internal/env"
	"github.com/ToumanLin/RimArcho/internal/feedback"
	"github.com/ToumanLin/RimArcho/internal/l10ndata"
	"github.com/ToumanLin/RimArcho/internal/selfupdate"
)

// UsagePingKey is the meta record of the usage count: days and tries.
const UsagePingKey = "usage:ping"

// UsageIDKey holds the install's random ID (feedback.NewID), made the first time it is needed.
const UsageIDKey = "usage:id"

// UsageAskedKey records the PingSet the one-time card asked about (16 §2.14).
const UsageAskedKey = "usage:asked"

// UsagePingOn is the stored value of a yes for the current kinds of data (cmds.consents).
var UsagePingOn = fmt.Sprintf("on:%d", feedback.PingSet)

// pingTries and pingRetry: after a failure, again an hour later, at most 3 tries a day.
const (
	pingTries   = 3
	pingRetry   = time.Hour
	pingTimeout = 10 * time.Second
)

// UsagePing is the usage count's record in meta: the UTC days of the first and last count
// that arrived, the day of today's tries and how many, and when the last one began.
type UsagePing struct {
	First string    `json:"first,omitempty"`
	Last  string    `json:"last,omitempty"`
	Day   string    `json:"day,omitempty"`
	Tries int       `json:"tries,omitempty"`
	TryAt time.Time `json:"try_at,omitzero"`
	Done  bool      `json:"done,omitempty"` // today ended without a count (the relay refused)
}

// UsagePingState reads the record.
func (a *App) UsagePingState() UsagePing {
	var p UsagePing
	_ = json.Unmarshal([]byte(a.Store.Meta(UsagePingKey)), &p)
	return p
}

// UsagePingChosen says whether the player said yes to the current kinds of data.
func (a *App) UsagePingChosen() bool { return a.Store.Meta("cfg:usage.ping") == UsagePingOn }

// UsagePingDecided says whether the player has answered for the current kinds of data: a
// yes for them, or a no (which is never asked about again).
func (a *App) UsagePingDecided() bool {
	v := a.Store.Meta("cfg:usage.ping")
	return v == UsagePingOn || v == "off"
}

// usagePingRelease: development builds (non-semantic versions) never count.
func (a *App) usagePingRelease() bool {
	_, ok := selfupdate.Compare(a.SelfVersionNow(), a.SelfVersionNow())
	return ok
}

// UsagePingDue says whether surface (gui or tui) should send the count now.
func (a *App) UsagePingDue(surface string) bool {
	if surface != "gui" && surface != "tui" || !a.AutomaticEnabled() || !a.UsagePingChosen() ||
		!a.usagePingRelease() || feedback.PingURL() == "" {
		return false
	}
	now := a.Now().UTC()
	today := now.Format(time.DateOnly)
	p := a.UsagePingState()
	if p.Last == today {
		return false
	}
	if p.Day == today && (p.Done || p.Tries >= pingTries || now.Sub(p.TryAt) < pingRetry) {
		return false
	}
	return true
}

// UsageID is the install's random ID, made and stored the first time it is asked for.
func (a *App) UsageID() string {
	if id := a.Store.Meta(UsageIDKey); feedback.ValidID(id) {
		return id
	}
	id := feedback.NewID()
	// a second window may have made one at the same moment: the stored one wins
	_, _ = a.Store.DB.Exec(`INSERT OR IGNORE INTO meta(key,value) VALUES(?, ?)`, UsageIDKey, id)
	_, _ = a.Store.DB.Exec(`UPDATE meta SET value=? WHERE key=? AND value NOT GLOB '????????-????-4???-????-????????????'`, id, UsageIDKey)
	if v := a.Store.Meta(UsageIDKey); feedback.ValidID(v) {
		return v
	}
	return id
}

// ResetUsageID gives the install a new random ID: what the relay holds under the old one is
// no longer linked to this install, and expires with the retention period (or Forget it first).
func (a *App) ResetUsageID() (string, error) {
	id := feedback.NewID()
	if err := a.Store.SetMeta(UsageIDKey, id); err != nil {
		return "", err
	}
	// the new ID has sent nothing: today may count it again
	return id, a.Store.SetMeta(UsagePingKey, "{}")
}

// ForgetUsageData asks the relay to delete everything it holds under this install's ID, then
// gives the install a new ID. It answers how many records the relay deleted.
func (a *App) ForgetUsageData(ctx context.Context) (int, error) {
	url := feedback.PingURL()
	if url == "" {
		return 0, errors.New("there is no feedback relay to ask")
	}
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	n, err := feedback.Forget(ctx, a.httpClient(), url, "RimArcho/"+a.SelfVersionNow(), a.UsageID())
	if err != nil {
		return 0, err
	}
	_, err = a.ResetUsageID()
	return n, err
}

// UsageHeld asks the relay what it holds under this install's ID.
func (a *App) UsageHeld(ctx context.Context) (feedback.Held, error) {
	url := feedback.PingURL()
	if url == "" {
		return feedback.Held{}, errors.New("there is no feedback relay to ask")
	}
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	return feedback.Mine(ctx, a.httpClient(), url, "RimArcho/"+a.SelfVersionNow(), a.UsageID())
}

// BuildUsagePing is the record the next count would carry, for surface; the preview ("what
// is sent") shows it and the send sends its Body.
func (a *App) BuildUsagePing(surface string) feedback.Ping {
	version := a.SelfVersionNow()
	build := "stable"
	if strings.Contains(version, "-") {
		build = "prerelease"
	}
	uiLang := a.Store.Meta("cfg:ui.lang")
	var games []string
	if envs, err := a.Store.Envs(); err == nil {
		for _, e := range envs {
			games = append(games, env.MajorMinor(e.GameVersion))
		}
	}
	if surface != "tui" {
		surface = "gui"
	}
	return feedback.Ping{
		Kind: "ping", Format: feedback.PingFormat, ID: a.UsageID(), App: strings.TrimPrefix(version, "v"), Build: build,
		Surface: surface, OS: feedback.PingOS(runtime.GOOS, windowsBuild()),
		Lang: l10ndata.ResolveLang(uiLang), LangAuto: uiLang == "" || uiLang == "auto",
		SysLang: feedback.PingSysLang(l10ndata.SystemLanguage()), Games: feedback.PingGames(games),
	}
}

// SendUsagePing sends today's count when it is due (UsagePingDue), claiming the record first
// so windows sharing the database send one. It reports whether a count arrived; failures are
// only recorded, never shown.
func (a *App) SendUsagePing(ctx context.Context, surface string) (bool, error) {
	if ctx.Err() != nil || !a.UsagePingDue(surface) {
		return false, ctx.Err()
	}
	old := a.Store.Meta(UsagePingKey)
	p := a.UsagePingState()
	now := a.Now().UTC()
	today := now.Format(time.DateOnly)
	if p.Day != today {
		p.Day, p.Tries, p.Done = today, 0, false
	}
	p.Tries++
	p.TryAt = now
	b, _ := json.Marshal(p)
	if _, err := a.Store.DB.Exec(`INSERT OR IGNORE INTO meta(key,value) VALUES(?, '')`, UsagePingKey); err != nil {
		return false, err
	}
	res, err := a.Store.DB.Exec(`UPDATE meta SET value=? WHERE key=? AND value=?`, string(b), UsagePingKey, old)
	if err != nil {
		return false, err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return false, nil // another window claimed it
	}
	body := a.BuildUsagePing(surface).Body()
	sendCtx, cancel := context.WithTimeout(ctx, pingTimeout)
	defer cancel()
	sendErr := feedback.SendPing(sendCtx, a.httpClient(), feedback.PingURL(), "RimArcho/"+a.SelfVersionNow(), body)
	switch {
	case sendErr == nil:
		if p.First == "" {
			p.First = today
		}
		p.Last, p.Tries, p.Done = today, 0, false
	case !errors.Is(sendErr, feedback.ErrPingRetry):
		p.Done = true // the relay refused it (its route off, or a bad record): not again today
	}
	b, _ = json.Marshal(p)
	return sendErr == nil, errors.Join(sendErr, a.Store.SetMeta(UsagePingKey, string(b)))
}

// UsageCardDue says whether the one-time card should ask surface's player: automatic checks
// are on (otherwise nothing would be sent), the player has not answered for the current
// kinds of data and the card has not asked about them yet.
func (a *App) UsageCardDue(surface string) bool {
	return (surface == "gui" || surface == "tui") && a.AutomaticEnabled() && a.usagePingRelease() &&
		feedback.PingURL() != "" && !a.UsagePingDecided() && a.Store.Meta(UsageAskedKey) != fmt.Sprint(feedback.PingSet)
}

// UsageCardShown records that the card asked about the current kinds of data, so it never
// comes again for them, answered or closed.
func (a *App) UsageCardShown() error {
	return a.Store.SetMeta(UsageAskedKey, fmt.Sprint(feedback.PingSet))
}

// UsagePingAskedBefore says whether a yes for earlier kinds of data is stored: the card then
// names what is new.
func (a *App) UsagePingAskedBefore() bool {
	v := a.Store.Meta("cfg:usage.ping")
	return strings.HasPrefix(v, "on:") && v != UsagePingOn
}
