package view

import (
	"fmt"
	"strings"
	"time"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/modchanges"
	"github.com/ToumanLin/RimArcho/internal/source"
	"github.com/ToumanLin/RimArcho/internal/subscribe"
)

// SubscribeRequest is what the add a subscription card decided (16 §2.9): the source and its one
// choice. The window sends it as JSON; the TUI builds it from its card.
type SubscribeRequest struct {
	Kind     string `json:"kind"`
	URL      string `json:"url"`
	RefType  string `json:"refType"`
	Ref      string `json:"ref"`
	Git      bool   `json:"git"`
	From     string `json:"from"`
	SteamCMD bool   `json:"steamcmd"`
	Batch    bool   `json:"batch"`
	// AddTo: once installed, the Mods go into this list ("current": the list open when the
	// request is queued); Add limits that to these Workshop IDs, and Collection, a
	// collection that list follows, places them in its order (11 §2.2, 07 §7.6).
	AddTo      string   `json:"addTo,omitempty"`
	Add        []string `json:"add,omitempty"`
	Collection string   `json:"collection,omitempty"`
}

// SubscribeArgv is the archo subscribe command of a request (its preview adds --dry-run).
func SubscribeArgv(r SubscribeRequest) ([]string, error) {
	args := []string{"subscribe", r.Kind}
	switch r.Kind {
	case "git":
		args = append(args, r.URL)
		if r.RefType != "" && (r.Ref != "" || r.RefType != "branch") {
			args = append(args, "--"+r.RefType, r.Ref)
		}
	case "page":
		args = append(args, r.URL)
		if r.Git {
			args = append(args, "--git")
		}
		if r.From != "" {
			args = append(args, "--from", r.From)
		}
	case "local":
		args = append(args, r.From)
	case "workshop":
		args = append(args, strings.Fields(r.URL)...)
		if r.SteamCMD {
			args = append(args, "--steamcmd")
		}
		// a task follows Steam's download to the end (11 §2.2)
		args = append(args, "--wait")
		if r.AddTo != "" {
			args = append(args, "--add-to="+r.AddTo)
			if len(r.Add) > 0 {
				args = append(args, "--add="+strings.Join(r.Add, ","))
			}
			if r.Collection != "" {
				args = append(args, "--collection="+r.Collection)
			}
		}
	default:
		return nil, fmt.Errorf("unknown subscription kind %q", r.Kind)
	}
	return args, nil
}

// WorkshopUpdatePreview is the confirmation of update for a Workshop item the Steam client
// keeps (16 §2.9): installed → latest, and that Steam downloads it. Refused while a game
// runs, like the update itself.
func WorkshopUpdatePreview(a *app.App, refs ...string) (*Preview, error) {
	if err := a.UpdateWorkshopClients(refs, true); err != nil {
		return nil, err
	}
	ix, err := a.Index()
	if err != nil {
		return nil, err
	}
	latestOf := a.SubscriptionSourceCheck("workshop").Latest
	var lines []string
	for _, ref := range refs {
		m, err := ix.ResolveOne(ref)
		if err != nil {
			return nil, err
		}
		lines = append(lines, m.DisplayName())
		if latest := latestOf[m.ID]; latest > 0 {
			lines = append(lines, a.FormatTime(time.Unix(m.ACFTimeUpdated, 0))+" → "+a.FormatTime(time.Unix(latest, 0)))
		}
	}
	if len(refs) == 1 {
		lines = append(lines, T("Steam will download this Workshop update"))
	} else {
		lines = append(lines, Tf("Steam will download these %d Workshop updates", len(refs)))
	}
	return &Preview{What: OpSubUpdate, Title: T("Update subscription"), Apply: true, Lines: lines}, nil
}

// SubscriptionUpdatePreview is the one confirmation of update / update all (16 §2.9) on
// one session: Workshop client copies as WorkshopUpdatePreview, the rest as one dry run
// (LibPreview). Download-page copies say they need a file first.
func SubscriptionUpdatePreview(a *app.App, refs []string) (*Preview, error) {
	return subscriptionUpdatePreview(a, refs, false)
}

// SubscriptionUpdateAllPreview excludes paused copies before splitting the
// selection by provider. Ok refers to the original, unsplit selection.
func SubscriptionUpdateAllPreview(a *app.App, refs []string) (*Preview, error) {
	return subscriptionUpdatePreview(a, refs, true)
}

func subscriptionUpdatePreview(a *app.App, refs []string, all bool) (*Preview, error) {
	ix, err := a.Index()
	if err != nil {
		return nil, err
	}
	var ws, rest []string
	p := &Preview{What: OpSubUpdate, Title: T("Update subscription"), Apply: true}
	for i, ref := range refs {
		m, err := ix.ResolveOne(ref)
		if err != nil {
			return nil, err
		}
		if all && m.Kind == source.SteamCMD && a.WorkshopUpdatesPaused(m.ID) {
			p.Lines = append(p.Lines, m.DisplayName()+": "+T("Automatic updates paused for this copy."))
			continue
		}
		if all {
			p.Ok = append(p.Ok, i)
		}
		if m.Kind == source.Workshop {
			ws = append(ws, ref)
		} else {
			rest = append(rest, ref)
		}
	}
	if all && len(p.Ok) == 0 {
		p.Apply = false
		return p, nil
	}
	if len(rest) > 0 {
		lp, err := LibPreview(a, OpSubUpdate, rest)
		if err != nil {
			return nil, err
		}
		p.Lines, p.Apply = append(p.Lines, lp.Lines...), lp.Apply
	}
	if len(ws) > 0 {
		wp, err := WorkshopUpdatePreview(a, ws...)
		if err != nil {
			return nil, err
		}
		p.Lines = append(p.Lines, wp.Lines...)
	}
	return p, nil
}

// SourceCheckResult checks one source of updates (check, 16 §2.9) and words the result as
// the page does: "Everything is up to date" or "N updates available", never "check complete"; a failure keeps its reason.
func SourceCheckResult(a *app.App, kind string, pageReader ...func(string) (*subscribe.PageInfo, error)) (string, error) {
	if err := a.CheckSubscriptionSource(kind, pageReader...); err != nil {
		return "", err
	}
	st, err := a.Loadout()
	if err != nil {
		return "", err
	}
	page, err := BuildSubscriptions(a, st, modchanges.Opts{})
	if err != nil {
		return "", err
	}
	for _, source := range page.Sources {
		if source.Key == kind {
			return source.Result, nil
		}
	}
	return "", nil
}

// TaskQueuedText is the status line after queuing a task: "update subscription, Git Mod: queued in files".
func TaskQueuedText(t app.Task) string {
	lane, _ := TaskLaneText(t.Lane)
	return Tf("%s, %s: in the %s queue", TaskTitle(t.Kind), t.Obj, lane)
}
