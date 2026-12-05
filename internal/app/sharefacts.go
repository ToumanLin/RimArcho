package app

// Shared Mod facts (16 §2.14 "Shared Mod facts"): after a separate yes, the window and the
// interactive TUI send, once a UTC day with the usage count's schedule, up to
// feedback.FactsPerDay public facts about Workshop items this install has, under the same
// random install ID: an item's packageId where steamDB lacks it or names another item, and a
// translation pack with the Mod it translates. Each fact goes once per install.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/ToumanLin/RimArcho/internal/feedback"
	"github.com/ToumanLin/RimArcho/internal/identity"
)

// FactsKey is the meta record of the facts upload: today's tries (as UsagePing) and the keys
// of the facts already sent.
const FactsKey = "facts:share"

// FactsOn is the stored value of a yes for the current kinds of facts (cmds.consents).
var FactsOn = fmt.Sprintf("on:%d", feedback.FactSet)

// factsSentMax bounds the remembered keys; the oldest are dropped (and might be sent again).
const factsSentMax = 5000

// FactsState is the record: the schedule fields of UsagePing and the facts sent.
type FactsState struct {
	UsagePing
	Sent []string `json:"sent,omitempty"`
}

// FactsStateNow reads the record.
func (a *App) FactsStateNow() FactsState {
	var s FactsState
	_ = json.Unmarshal([]byte(a.Store.Meta(FactsKey)), &s)
	return s
}

// FactsChosen says whether the player said yes to the current kinds of facts.
func (a *App) FactsChosen() bool { return a.Store.Meta("cfg:facts.share") == FactsOn }

// FactsDue says whether surface (gui or tui) should send facts now: as the usage count's
// schedule, but on the facts' own yes.
func (a *App) FactsDue(surface string) bool {
	if surface != "gui" && surface != "tui" || !a.AutomaticEnabled() || !a.FactsChosen() ||
		!a.usagePingRelease() || feedback.FactsURL() == "" {
		return false
	}
	now := a.Now().UTC()
	today := now.Format(time.DateOnly)
	p := a.FactsStateNow().UsagePing
	if p.Last == today {
		return false
	}
	return !(p.Day == today && (p.Done || p.Tries >= pingTries || now.Sub(p.TryAt) < pingRetry))
}

// ShareableFacts are the facts of the active Game Config's Workshop items not sent yet, at
// most n, pkg facts first by Workshop id, then packs.
func (a *App) ShareableFacts(n int) []feedback.Fact {
	ix, err := a.Index()
	if err != nil || n <= 0 {
		return nil
	}
	sent := map[string]bool{}
	for _, k := range a.FactsStateNow().Sent {
		sent[k] = true
	}
	var pkgs, packs []feedback.Fact
	byPkg := map[string]string{} // packageId → Workshop id of a live Workshop copy
	for _, m := range ix.Mods {
		w := m.WorkshopID()
		if !m.Kind.WorkshopLike() || m.Status != identity.Live || m.Residue || m.PackageID == "" || m.ACFTimeUpdated <= 0 {
			continue
		}
		pkg := dependencyPackage(m.PackageID)
		byPkg[pkg] = w
		if e, ok := a.WorkshopFor(pkg); ok && e.WorkshopID == w {
			continue // steamDB already says so
		}
		f := feedback.Fact{Kind: "pkg", A: w, B: pkg, C: strconv.FormatInt(m.ACFTimeUpdated, 10)}
		if f.Valid() && !sent[f.Key()] {
			pkgs = append(pkgs, f)
		}
	}
	if tr, err := a.Translations(ix); err == nil && tr != nil {
		for _, m := range ix.Mods {
			lf := tr.Of(m.ID)
			if !lf.IsPack() || lf.Player != "" || !m.Kind.WorkshopLike() || m.Status != identity.Live {
				continue // only what the rules alone say: the player's word is theirs
			}
			for _, t := range lf.Targets {
				tw := byPkg[dependencyPackage(t)]
				if tw == "" {
					if e, ok := a.WorkshopFor(t); ok {
						tw = e.WorkshopID
					}
				}
				f := feedback.Fact{Kind: "pack", A: m.WorkshopID(), B: tw, C: tr.Lang.Key}
				if f.Valid() && !sent[f.Key()] {
					packs = append(packs, f)
				}
			}
		}
	}
	byID := func(x, y feedback.Fact) int {
		if c := len(x.A) - len(y.A); c != 0 {
			return c
		}
		return strings.Compare(x.Key(), y.Key())
	}
	slices.SortFunc(pkgs, byID)
	slices.SortFunc(packs, byID)
	out := slices.CompactFunc(append(pkgs, packs...), func(x, y feedback.Fact) bool { return x.Key() == y.Key() })
	return out[:min(n, len(out))]
}

// BuildFacts is the upload the next send would carry.
func (a *App) BuildFacts() feedback.Facts {
	return feedback.Facts{Format: 1, ID: a.UsageID(), Facts: a.ShareableFacts(feedback.FactsPerDay)}
}

// SendFacts sends today's facts when due (FactsDue), claiming the record first as
// SendUsagePing does. A day with nothing new to send counts as sent. It reports how many
// facts arrived.
func (a *App) SendFacts(ctx context.Context, surface string) (int, error) {
	if ctx.Err() != nil || !a.FactsDue(surface) {
		return 0, ctx.Err()
	}
	old := a.Store.Meta(FactsKey)
	s := a.FactsStateNow()
	now := a.Now().UTC()
	today := now.Format(time.DateOnly)
	if s.Day != today {
		s.Day, s.Tries, s.Done = today, 0, false
	}
	s.Tries++
	s.TryAt = now
	b, _ := json.Marshal(s)
	if _, err := a.Store.DB.Exec(`INSERT OR IGNORE INTO meta(key,value) VALUES(?, '')`, FactsKey); err != nil {
		return 0, err
	}
	res, err := a.Store.DB.Exec(`UPDATE meta SET value=? WHERE key=? AND value=?`, string(b), FactsKey, old)
	if err != nil {
		return 0, err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return 0, nil // another window claimed it
	}
	up := a.BuildFacts()
	var sendErr error
	if len(up.Facts) > 0 {
		sendCtx, cancel := context.WithTimeout(ctx, pingTimeout)
		defer cancel()
		sendErr = feedback.SendFacts(sendCtx, a.httpClient(), feedback.FactsURL(), "RimArcho/"+a.SelfVersionNow(), up.Body())
	}
	switch {
	case sendErr == nil:
		s.Last, s.Tries, s.Done = today, 0, false
		if s.First == "" {
			s.First = today
		}
		for _, f := range up.Facts {
			s.Sent = append(s.Sent, f.Key())
		}
		if len(s.Sent) > factsSentMax {
			s.Sent = s.Sent[len(s.Sent)-factsSentMax:]
		}
	case !errors.Is(sendErr, feedback.ErrPingRetry):
		s.Done = true
	}
	b, _ = json.Marshal(s)
	n := 0
	if sendErr == nil {
		n = len(up.Facts)
	}
	return n, errors.Join(sendErr, a.Store.SetMeta(FactsKey, string(b)))
}
