package app

// The daily usage count (16 §2.14 "Usage count", 16 §2.16.1 A17): one pseudonymous record a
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
	"github.com/ToumanLin/RimArcho/internal/netcfg"
	"github.com/ToumanLin/RimArcho/internal/selfupdate"
)

// UsagePingKey is the meta record of the usage count: days and tries.
const UsagePingKey = "usage:ping"

// UsageIDKey holds the install's random ID (feedback.NewID), made the first time it is needed.
const UsageIDKey = "usage:id"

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
	Version string    `json:"version,omitempty"`
	HasBeta bool      `json:"has_beta,omitempty"`
	Enabled bool      `json:"enabled,omitempty"`
	Failed  int       `json:"failed,omitempty"`
	Base    int       `json:"base,omitempty"`
	OK      int       `json:"ok,omitempty"`
	First   string    `json:"first,omitempty"`
	Last    string    `json:"last,omitempty"`
	Day     string    `json:"day,omitempty"`
	Tries   int       `json:"tries,omitempty"`
	TryAt   time.Time `json:"try_at,omitzero"`
	Done    bool      `json:"done,omitempty"` // today ended without a count (the relay refused)
}

// UsagePingState reads the record.
func (a *App) UsagePingState() UsagePing {
	var p UsagePing
	_ = json.Unmarshal([]byte(a.Store.Meta(UsagePingKey)), &p)
	return p
}

// UsagePingChosen says whether the player said yes to the current kinds of data.
func (a *App) UsagePingChosen() bool {
	switch a.Store.Meta("cfg:network.fallback") {
	case netcfg.FallbackOn, "on:2":
		// This shared consent covers the current ping schema. Expand both
		// versions together when adding a field (16 §2.14).
		return feedback.PingSet == 1
	case "off":
		return false
	default:
		return a.Store.Meta("cfg:usage.ping") == UsagePingOn
	}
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
	if p.Last == today && p.Version == a.SelfVersionNow() &&
		p.HasBeta == a.ResearchChosen() && p.Enabled == a.NetworkBetaChosen() {
		return false
	}
	if p.Day == today && (p.Done || p.Tries >= pingTries || p.Tries > 0 && now.Sub(p.TryAt) < pingRetry) {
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
	if _, err := a.Store.DB.Exec("DELETE FROM meta WHERE key IN (?,?)", betaExpected, betaErrors); err != nil {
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
		return 0, errors.New("No feedback relay to ask")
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
		return feedback.Held{}, errors.New("No feedback relay to ask")
	}
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	return feedback.Mine(ctx, a.httpClient(), url, "RimArcho/"+a.SelfVersionNow(), a.UsageID())
}

// BuildUsagePing is the record the next count would carry, for surface; the preview ("what
// is sent") shows it and the send sends its Body.
func (a *App) BuildUsagePing(surface string) feedback.Ping {
	return a.usagePing(surface, a.UsageID())
}

// PreviewUsagePing is read-only, even if this install has no ID yet.
func (a *App) PreviewUsagePing(surface string) feedback.Ping {
	id := a.Store.Meta(UsageIDKey)
	if !feedback.ValidID(id) {
		id = "<random install ID>"
	}
	return a.usagePing(surface, id)
}

func (a *App) usagePing(surface, id string) feedback.Ping {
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
		Beta: a.betaCounts(a.UsagePingState()),
		Kind: "ping", Format: feedback.PingFormat, ID: id, App: strings.TrimPrefix(version, "v"), Build: build,
		Surface: surface, OS: feedback.PingOS(runtime.GOOS, windowsBuild()),
		Lang: feedback.PingLang(l10ndata.ResolveLang(uiLang)), LangAuto: uiLang == "" || uiLang == "auto",
		SysLang: feedback.PingSysLang(l10ndata.SystemLanguage()), Games: feedback.PingGames(games),
	}
}

// SendUsagePing sends today's count when it is due (UsagePingDue), claiming the record first
// so windows sharing the database send one. It reports whether a count arrived; failures are
// only recorded, never shown.
func (a *App) SendUsagePing(ctx context.Context, surface string) (bool, error) {
	old := a.Store.Meta(UsagePingKey)
	if ctx.Err() != nil || !a.UsagePingDue(surface) {
		return false, ctx.Err()
	}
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
	claim := b
	ping := a.BuildUsagePing(surface)
	body := ping.Body()
	sendCtx, cancel := context.WithTimeout(ctx, pingTimeout)
	defer cancel()
	sendCtx, allowed, stop := watchResearch(sendCtx, func() bool {
		return a.AutomaticEnabled() && a.UsagePingChosen() && a.Store.Meta(UsageIDKey) == ping.ID &&
			(ping.Beta == nil || a.ResearchChosen() && a.NetworkBetaChosen() == ping.Beta.Enabled)
	})
	defer stop()
	if !allowed() {
		return false, sendCtx.Err()
	}
	sendErr := feedback.SendPing(sendCtx, a.httpClient(), feedback.PingURL(), "RimArcho/"+a.SelfVersionNow(), body)
	switch {
	case sendErr == nil:
		if p.First == "" {
			p.First = today
		}
		p.Version, p.HasBeta = a.SelfVersionNow(), ping.Beta != nil
		p.Enabled = p.HasBeta && ping.Beta.Enabled
		// Roll the acknowledged baseline even if today's first count
		// omits Beta. A later replacement must not replay yesterday.
		if p.Last != today {
			p.Base, p.OK = p.Failed, 0
		}
		if ping.Beta != nil {
			p.Failed = p.Base + ping.Beta.Failed
			p.OK = ping.Beta.OK
		}
		p.Last, p.Tries, p.Done = today, 0, false
	case !errors.Is(sendErr, feedback.ErrPingRetry):
		p.Done = true // the relay refused it (its route off, or a bad record): not again today
	}
	b, _ = json.Marshal(p)
	res, err = a.Store.DB.Exec("UPDATE meta SET value=? WHERE key=? AND value=?", string(b), UsagePingKey, string(claim))
	if err == nil && sendErr == nil && ping.Beta != nil {
		if n, _ := res.RowsAffected(); n == 1 {
			_, err = a.Store.DB.Exec("DELETE FROM meta WHERE key=? AND value=?", betaExpected, ping.App)
		}
	}
	return sendErr == nil, errors.Join(sendErr, err)
}
