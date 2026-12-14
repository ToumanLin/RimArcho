package view

import (
	"context"
	"errors"
	"sort"
	"strings"

	"github.com/ToumanLin/RimArcho/internal/identity"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/feedback"
)

// Reporting a suspicious Mod (16 §2.14 Feedback, §4.5): a kind of its own on the Feedback
// page and in the TUI's feedback panel, and `archo security report`, show the whole of what
// is sent before it is sent, and say afterwards that it is reviewed by hand and where Steam's
// own report is. Can it run's "Send for review" and the details' "Report suspicious mod…"
// open Feedback on it with the Mod chosen.

// ActReportSuspect opens Feedback's report of Refs[0], ws:<Workshop ID> (Can it run's high
// items: "Send for review").
const ActReportSuspect = "report-suspect"

// FieldActSuspect is the details' "Report suspicious mod…" on the "Can do" row (16 §4.1);
// its Arg is ws:<Workshop ID>.
const FieldActSuspect = "suspect"

// FeedbackSuspect is the kind's key on the Feedback page, beside the report templates.
const FeedbackSuspect = "suspect"

// SuspectChoices is what the Feedback kind's Mod picker offers: every Workshop Mod RimArcho
// knows, by name (ID is the Workshop ID); Send is false when RimArcho has no relay to send to.
type SuspectChoices struct {
	Send  bool             `json:"send"`
	Label string           `json:"label"`
	Lead  string           `json:"lead"`
	Mods  []FeedbackChoice `json:"mods"`
}

// SuspectChoicesOf lists the Workshop Mods of the index, one per Workshop ID, by name.
func SuspectChoicesOf(st *app.LoadoutState) SuspectChoices {
	out := SuspectChoices{Send: feedback.SuspectURL() != "", Label: T("Report a suspicious mod"), Lead: T("Reviewed by hand · not public"), Mods: []FeedbackChoice{}}
	if st == nil || st.Ix == nil {
		return out
	}
	seen := map[string]bool{}
	for _, m := range st.Ix.Mods {
		ws := m.WorkshopID()
		if !IsNumber(ws) || seen[ws] || m.Status != identity.Live {
			continue
		}
		seen[ws] = true
		out.Mods = append(out.Mods, FeedbackChoice{ID: ws, Text: m.DisplayName()})
	}
	sort.SliceStable(out.Mods, func(i, j int) bool { return strings.ToLower(out.Mods[i].Text) < strings.ToLower(out.Mods[j].Text) })
	return out
}

// SuspectRef is the reference of a picker's answer: a Workshop ID, or already a reference.
func SuspectRef(v string) string {
	v = strings.TrimSpace(v)
	if IsNumber(v) {
		return "ws:" + v
	}
	return v
}

// SuspectPreview is what the report of one Mod sends, and the words around it.
type SuspectPreview struct {
	Name     string `json:"name"`
	Workshop string `json:"workshop"`
	// Body is exactly what is sent (feedback.Suspect.Body), the note included.
	Body  string `json:"body"`
	Intro string `json:"intro"`
	// Steam is the Workshop item's page, where Steam's own report is.
	Steam string `json:"steam"`
	// Done and After say what happened once it was sent (SendSuspect only).
	Done  string `json:"done,omitempty"`
	After string `json:"after,omitempty"`
}

// suspectFor builds the report of the Mod ref names.
func suspectFor(a *app.App, ref, note string) (*SuspectPreview, feedback.Suspect, error) {
	st, err := a.Loadout()
	if err != nil {
		return nil, feedback.Suspect{}, err
	}
	mod, err := st.Ix.ResolveOne(ref)
	if err != nil {
		return nil, feedback.Suspect{}, err
	}
	s, err := a.SuspectFor(mod, note)
	if errors.Is(err, app.ErrNotWorkshop) {
		return nil, s, errors.New(T("Only Steam Workshop mods can be reported"))
	}
	if err != nil {
		return nil, s, err
	}
	return &SuspectPreview{Name: mod.DisplayName(), Workshop: s.Workshop, Body: s.Body(), Steam: feedback.WorkshopItemURL(s.Workshop),
		Intro: T("RimArcho's author reviews it by hand. Only what is below is sent: no files, folders, mod lists or accounts.")}, s, nil
}

// BuildSuspect is the preview of the report of ref with note.
func BuildSuspect(a *app.App, ref, note string) (*SuspectPreview, error) {
	p, _, err := suspectFor(a, ref, note)
	return p, err
}

// SendSuspect sends the report of ref with note, built again from the stored report so it is
// what the preview showed.
func SendSuspect(ctx context.Context, a *app.App, ref, note string) (*SuspectPreview, error) {
	p, s, err := suspectFor(a, ref, note)
	if err != nil {
		return nil, err
	}
	if err := a.SendSuspect(ctx, s, p.Name); err != nil {
		return p, suspectSendError(err)
	}
	p.Done = T("Sent for review")
	p.After = T("Nothing in RimArcho changes because of a report: only a confirmed entry on the signed known-bad list does. It can also be reported to Steam on its Workshop page.")
	return p, nil
}

// suspectSendError says a refusal in the player's words.
func suspectSendError(err error) error {
	var re *feedback.RelayError
	if !errors.As(err, &re) {
		return errors.New(Tf("Couldn't reach the feedback relay: %v", err))
	}
	switch re.Code {
	case "slow_down":
		return errors.New(T("One report a minute. Send it again in a moment."))
	case "ip_daily":
		return errors.New(T("This computer has sent enough mod reports today. Send it tomorrow."))
	case "daily":
		return errors.New(T("RimArcho has had too many mod reports today. Send it tomorrow."))
	case "not_found":
		return errors.New(T("The feedback relay doesn't take mod reports yet"))
	}
	return errors.New(Tf("Couldn't send the report (%s)", re.Code))
}

// reportSuspect is Can it run's "Send for review" on a high security item of a Workshop Mod:
// Feedback's report of it.
func reportSuspect(workshop string) Action {
	return Action{Kind: ActReportSuspect, Key: "R", Label: T("Send for review"), Refs: []string{"ws:" + workshop}}
}
