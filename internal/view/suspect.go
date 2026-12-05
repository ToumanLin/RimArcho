package view

import (
	"context"
	"errors"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/feedback"
)

// Reporting a suspicious Mod (16 §4.5 "Report a suspicious Mod"): the window's dialog, the
// TUI's panel and `archo security report` show the whole of what is sent before it is sent,
// and say afterwards that it is reviewed by hand and where Steam's own report is.

// ActReportSuspect opens the report of Refs[0] (Can it run's high items: "send for review").
const ActReportSuspect = "report-suspect"

// FieldActSuspect is the details' "report suspicious mod…" on the "can do" row (16 §4.1).
const FieldActSuspect = "suspect"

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
		return nil, s, errors.New(T("only a Steam Workshop mod can be reported"))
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
	if err := a.SendSuspect(ctx, s); err != nil {
		return p, suspectSendError(err)
	}
	p.Done = T("sent for review")
	p.After = T("Nothing in RimArcho changes because of a report: only a confirmed entry on the signed known-bad list does. You can also report it to Steam on its Workshop page.")
	return p, nil
}

// suspectSendError says a refusal in the player's words.
func suspectSendError(err error) error {
	var re *feedback.RelayError
	if !errors.As(err, &re) {
		return errors.New(Tf("could not reach the feedback relay: %v", err))
	}
	switch re.Code {
	case "slow_down":
		return errors.New(T("one report a minute; send it again in a moment"))
	case "ip_daily":
		return errors.New(T("this computer has sent enough mod reports today; send it tomorrow"))
	case "daily":
		return errors.New(T("RimArcho has had too many mod reports today; send it tomorrow"))
	case "not_found":
		return errors.New(T("the feedback relay does not take mod reports yet"))
	}
	return errors.New(Tf("could not send the report (%s)", re.Code))
}

// reportSuspect is Can it run's "send for review" on a high security item of a Workshop Mod.
func reportSuspect(st *app.LoadoutState, tok string) Action {
	return Action{Kind: ActReportSuspect, Key: "R", Label: T("send for review"), Refs: []string{TokRef(st, tok)}}
}
