package view

import (
	"context"
	"encoding/json"
	"errors"
	"sort"
	"strings"
	"time"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/cmds"
	"github.com/ToumanLin/RimArcho/internal/feedback"
	"github.com/ToumanLin/RimArcho/internal/store"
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
		if !app.ReportableMod(m) || seen[ws] {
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
	// Body is the metadata-only preview. UploadBody includes actual relative paths.
	UploadBody string                 `json:"uploadBody,omitempty"`
	Body       string                 `json:"body"`
	Files      []feedback.SuspectFile `json:"files"`
	CanUpload  bool                   `json:"canUpload"`
	TooLarge   bool                   `json:"tooLarge"`
	Intro      string                 `json:"intro"`
	// Steam is the Workshop item's page, where Steam's own report is.
	Steam string `json:"steam"`
	// Done and After say what happened once it was sent.
	Done  string `json:"done,omitempty"`
	After string `json:"after,omitempty"`
}

// suspectFor builds the report of the Mod ref names.
func suspectFor(a *app.App, ref, note string) (*SuspectPreview, feedback.Suspect, *store.Mod, error) {
	st, err := a.Loadout()
	if err != nil {
		return nil, feedback.Suspect{}, nil, err
	}
	mod, err := st.Ix.ResolveOne(ref)
	if err != nil {
		return nil, feedback.Suspect{}, nil, err
	}
	s, err := a.SuspectFor(mod, note)
	if errors.Is(err, app.ErrNotWorkshop) {
		return nil, s, nil, errors.New(T("Only Steam Workshop mods can be reported"))
	}
	if err != nil {
		return nil, s, nil, err
	}
	p := &SuspectPreview{Name: mod.DisplayName(), Workshop: s.Workshop, Body: s.Metadata().Body(), Steam: feedback.WorkshopItemURL(s.Workshop),
		Intro: SuspectIntro()}
	p.setFiles(s, app.SuspectUploadAvailable() && cmds.PlayerSuspectUpload(a))
	return p, s, mod, nil
}

func SuspectIntro() string {
	return T("RimArcho's author reviews the report by hand. File contents are sent only if you choose to upload them.")
}

func (p *SuspectPreview) setFiles(s feedback.Suspect, available bool) {
	p.Files = append([]feedback.SuspectFile{}, s.Files...)
	p.TooLarge = cmds.SuspectTooLarge(s)
	p.CanUpload = available && len(s.Files) > 0 && !s.Truncated && !p.TooLarge
	p.UploadBody = ""
	if p.CanUpload {
		p.UploadBody = s.Body()
	}
}

// BuildSuspect is the preview of the report of ref with note.
func BuildSuspect(a *app.App, ref, note string) (*SuspectPreview, error) {
	p, _, _, err := suspectFor(a, ref, note)
	return p, err
}

// SendSuspect sends metadata only. Interactive callers supply the original
// preview so a changed scan cannot add paths or hashes without review.
func SendSuspect(ctx context.Context, a *app.App, ref, note string, body ...string) (*SuspectPreview, error) {
	p, s, _, err := suspectFor(a, ref, note)
	if err != nil {
		return nil, err
	}
	if len(body) > 0 && (len(body) != 1 || !matchesPreview(body[0], s.Metadata())) {
		return nil, errors.New(T("Source data changed. Preview it again."))
	}
	if err := a.SendSuspect(ctx, s, p.Name); err != nil {
		if errors.Is(err, app.ErrSuspectReceipt) {
			p.sent()
			p.Done = receiptWarning()
			return p, nil
		}
		return p, suspectSendError(err)
	}
	p.sent()
	return p, nil
}

func receiptWarning() string {
	return T("Report sent, but the receipt could not be saved. The verdict will not appear in My reports.")
}

func (p *SuspectPreview) sent() {
	p.Done = T("Sent for review")
	p.After = T("Nothing in RimArcho changes because of a report: only a confirmed entry on the signed known-bad list does. It can also be reported to Steam on its Workshop page.")
}

// matchesPreview accepts only the original preview, with the player's new note.
// The report and paths passed to the app always come from a fresh scan record.
func matchesPreview(body string, current feedback.Suspect) bool {
	var original feedback.Suspect
	if json.Unmarshal([]byte(body), &original) != nil || original.Body() != body {
		return false
	}
	original.Note = current.Note
	return original.Body() == current.Body()
}

func UploadSuspect(ctx context.Context, a *app.App, ref, note, body string, progress func(int64, int64)) (*SuspectPreview, error) {
	p, s, m, err := suspectFor(a, ref, note)
	if err != nil {
		return nil, err
	}
	if !matchesPreview(body, s) {
		return nil, errors.New(T("The report changed. Review it again before uploading."))
	}
	if !p.CanUpload || cmds.IsMCP(ctx) {
		return nil, errors.New(T("These files cannot be uploaded. You can still send the report."))
	}
	p.Body = s.Body()
	if err = a.UploadSuspect(ctx, m, s, progress); err != nil {
		var accepted *app.SuspectUploadError
		if errors.As(err, &accepted) || errors.Is(err, app.ErrSuspectReceipt) {
			p.sent()
			return p, err
		}
		var relay *feedback.RelayError
		if errors.As(err, &relay) {
			return nil, suspectSendError(err)
		}
		return nil, errors.New(Text(err.Error()))
	}
	p.sent()
	p.Done = T("Report and files sent for review")
	return p, nil
}

// SuspectRetry lasts only in the window or terminal that sent the report.
// The app owns the encrypted sample and the upload token.
type SuspectRetry struct {
	Number int
	Home   string
	Until  time.Time
}

func (r SuspectRetry) Available(home string) bool {
	return r.Number > 0 && r.Home == home && time.Now().Before(r.Until)
}

// SuspectFailure distinguishes an accepted report from a failed submission.
// Retrying never extends the lifetime of the original attachment.
func SuspectFailure(home string, prior SuspectRetry, err error) (string, SuspectRetry) {
	var accepted *app.SuspectUploadError
	if errors.As(err, &accepted) {
		if prior.Number == 0 {
			prior = SuspectRetry{Home: home, Until: time.Now().Add(30 * time.Minute)}
		}
		prior.Number = accepted.Number
	} else if errors.Is(err, app.ErrSuspectReceipt) {
		return T("Report and files sent for review") + " " + receiptWarning(), SuspectRetry{}
	} else if prior.Number == 0 {
		return err.Error(), SuspectRetry{}
	} else {
		return T("Report sent, but the files were not uploaded."), SuspectRetry{}
	}
	reason := T("Report sent, but the files were not uploaded.")
	if errors.Is(err, app.ErrSuspectReceipt) {
		reason += " " + receiptWarning()
	}
	return reason, prior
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
