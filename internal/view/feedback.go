package view

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/buildinfo"
	"github.com/ToumanLin/RimArcho/internal/feedback"
	"github.com/ToumanLin/RimArcho/internal/source"
)

// Settings > Feedback (16 §2.14): a GitHub issue written in RimArcho, sent through the feedback
// relay (no GitHub account needed) or opened in the browser. RimArcho, the game and the
// system always go with it; the enabled mods, the paths, the game log's errors and the recent
// operations (13 §1.3) only when the player ticks them, and the page shows the whole text first.

// FeedbackOptions are the attachments the player ticked, and what the report's template
// attaches by itself: the kind (its own basic lines), the diagnosis and the Mod it is about.
type FeedbackOptions struct {
	Mods     bool   `json:"mods"`
	Paths    bool   `json:"paths"`
	Log      bool   `json:"log"`
	Ops      bool   `json:"ops"`
	Problems bool   `json:"problems"`
	Kind     string `json:"kind,omitempty"`
	Finding  string `json:"finding,omitempty"`
	Mod      string `json:"mod,omitempty"`
	// Refs: the reference numbers a translation fix names (feedback.RefCodes).
	Refs []string `json:"refs,omitempty"`
}

// FeedbackPart is one optional attachment: its name, what it holds, and whether there is any.
type FeedbackPart struct {
	Key   string `json:"key"` // mods, paths, log, ops, problems
	Label string `json:"label"`
	Note  string `json:"note"`
	None  bool   `json:"none,omitempty"` // nothing to attach (no game, no log yet)
}

// FeedbackAttach is what goes with the report under the given options.
type FeedbackAttach struct {
	Basic    []string           `json:"basic"`
	Parts    []FeedbackPart     `json:"parts"`
	Sections []feedback.Section `json:"sections"`
	// Pending: the game log is still being analysed; ask again.
	Pending bool `json:"pending,omitempty"`
	// Send: RimArcho has a feedback relay, so send is offered (feedback.RelayURL).
	Send bool `json:"send,omitempty"`
}

// FeedbackAttachments reads the attachments: always the basic lines and the parts' notes,
// the template's own sections (the diagnosis, the Mod) and the sections the options ask for.
// n is Can it run as last built, for the problems and the diagnosis (nil: not built yet).
// Paths in sections show the home folder as %USERPROFILE%.
func FeedbackAttachments(a *app.App, st *app.LoadoutState, o FeedbackOptions, n *Needs) *FeedbackAttach {
	out := &FeedbackAttach{Send: feedback.RelayURL() != ""}
	if o.Kind != "" {
		out.Basic = append(out.Basic, Tf("Report: %s", Fragment(T(feedback.TemplateOf(o.Kind).Label))))
	}
	out.Basic = append(out.Basic, "RimArcho "+buildinfo.String())
	if st != nil && st.Ix != nil && st.Ix.Env != nil && st.Ix.Env.GameVersion != "" {
		out.Basic = append(out.Basic, "RimWorld "+st.Ix.Env.GameVersion)
	}
	out.Basic = append(out.Basic, feedback.System())
	if st != nil && st.Ix != nil && st.Ix.Env != nil {
		out.Basic = append(out.Basic, feedbackCheckLine(a, st))
	}
	if o.Kind == feedback.KindData {
		out.Basic = append(out.Basic, feedbackDataLines(a)...)
	}
	if o.Kind == feedback.KindL10n {
		out.Basic = append(out.Basic, Tf("Interface language: %s", Lang()))
	}
	home, _ := os.UserHomeDir()
	scrub := func(lines []string) []string {
		for i := range lines {
			lines[i] = feedback.Scrub(lines[i], home)
		}
		return lines
	}
	loaded := st != nil && st.Ix != nil && st.Ix.Env != nil
	if f := strings.TrimSpace(o.Finding); f != "" {
		out.Sections = append(out.Sections, feedback.Section{Key: "finding", Heading: Tf("The diagnosis %s", f), Lines: scrub(feedbackFinding(a, st, n, f))})
	}
	if len(o.Refs) > 0 {
		var lines []string
		for _, r := range RefNums(a, o.Refs) {
			lines = append(lines, r.Line())
		}
		out.Sections = append(out.Sections, feedback.Section{Key: "refnums", Heading: Tf("Reference numbers (%d)", len(o.Refs)), Lines: scrub(lines)})
	}
	if m := strings.TrimSpace(o.Mod); m != "" {
		out.Sections = append(out.Sections, feedback.Section{Key: "mod", Heading: Tf("The Mod %s", m), Lines: scrub(feedbackMod(a, st, m))})
	}

	mods := FeedbackPart{Key: "mods", Label: T("Enabled mods"), Note: T("No game config yet"), None: true}
	if loaded && st.Plan != nil {
		mods.Note, mods.None = Tf("List “%s” · %d mods", st.Plan.Name, len(st.List)), false
		if o.Mods {
			out.Sections = append(out.Sections, feedback.Section{Key: "mods", Heading: Tf("Enabled mods (list “%s”, %d)", st.Plan.Name, len(st.List)), Lines: feedbackMods(st)})
		}
	}
	paths := FeedbackPart{Key: "paths", Label: T("Paths"), Note: T("The game, its data, the mod folders and RimArcho's data · the user name becomes %USERPROFILE%")}
	if o.Paths {
		out.Sections = append(out.Sections, feedback.Section{Key: "paths", Heading: T("Paths"), Lines: scrub(feedbackPaths(a, st))})
	}
	logPart := FeedbackPart{Key: "log", Label: T("Game log"), Note: T("No game log yet"), None: true}
	if loaded {
		if files := LogFiles(a, st); len(files) > 0 {
			logPart.Note, logPart.None = Tf("Errors in Player.log of %s", files[0].When), false
			if o.Log {
				lines, pending := feedbackLog(a, st)
				out.Pending = pending
				if !pending {
					out.Sections = append(out.Sections, feedback.Section{Key: "log", Heading: Tf("Game log errors (Player.log of %s)", files[0].When), Lines: scrub(lines)})
				}
			}
		}
	}
	ops := FeedbackPart{Key: "ops", Label: T("Recent operations"), Note: T("Nothing recorded yet"), None: true}
	if n := min(a.Ops.Count(), FeedbackOps); n > 0 {
		ops.Note, ops.None = Tf("Newest %d of RimArcho's file operations", n), false
		if o.Ops {
			out.Sections = append(out.Sections, feedback.Section{Key: "ops", Heading: Tf("Recent operations (the newest %d)", n), Lines: scrub(OpsLines(a, FeedbackOps))})
		}
	}
	probs := FeedbackPart{Key: "problems", Label: T("Problems"), Note: T("Open Diagnostics first"), None: true}
	if n != nil {
		lines := feedbackProblems(n)
		probs.Note, probs.None = Tf("Diagnostics: %d items", len(lines)), len(lines) == 0
		if len(lines) == 0 {
			probs.Note = T("Diagnostics shows nothing")
		}
		if o.Problems && len(lines) > 0 {
			out.Sections = append(out.Sections, feedback.Section{Key: "problems", Heading: Tf("Diagnostics (%d)", len(lines)), Lines: scrub(lines)})
		}
	}
	out.Parts = []FeedbackPart{mods, paths, logPart, ops, probs}
	return out
}

// feedbackCheckLine is the open list's last finished Mod check: when, how many operations,
// how long the patches took, the slowest operation and how many were not simulated, so a
// report about a check that stops tells a slow operation from one that never ends (05 §3).
func feedbackCheckLine(a *app.App, st *app.LoadoutState) string {
	s, err := a.Analysis(st)
	if err != nil || s == nil || s.Run == nil {
		return T("Mod check: none finished yet")
	}
	r := s.Run
	line := Tf("Mod check: finished %s · %d operations · %d ms", r.Finished.Local().Format("2006-01-02 15:04"), r.Stats.TopOps, r.Stats.PatchMs)
	if r.Stats.SlowestOp != "" {
		line += "; " + Tf("slowest %s, %d ms", r.Stats.SlowestOp, r.Stats.SlowestMs)
	}
	if r.Stats.SlowOps > 0 {
		line += "; " + Tf("%d not simulated (too slow)", r.Stats.SlowOps)
	}
	if !s.Fresh {
		line += "; " + T("the list changed since")
	}
	return line
}

// feedbackDataLines are the versions of the data a report about outdated data is about: the
// shared-log data in use and the replacement library.
func feedbackDataLines(a *app.App) []string {
	out := []string{corpusChip(a).Tip}
	if di := a.DataStatus()["replacements"]; di != nil {
		out = append(out, Tf("Replacement library: %d entries · %s", di.Entries, ShortDate(di.Fetched)))
	} else {
		out = append(out, T("Replacement library: not downloaded"))
	}
	return out
}

// feedbackProblems are Can it run's items, one line each: the ID and the sentence.
func feedbackProblems(n *Needs) []string {
	var out []string
	for _, it := range n.Items {
		if !it.Counted {
			continue
		}
		out = append(out, it.ID+"  "+truncateRunes(it.Text, 200))
	}
	return out
}

// feedbackFinding is the chosen diagnosis as Can it run shows it; an ID not there (one
// RimArcho missed, or gone since) is said as it is.
func feedbackFinding(a *app.App, st *app.LoadoutState, n *Needs, id string) []string {
	if strings.HasPrefix(id, LogFindingPrefix) {
		return feedbackLogCluster(a, st, id)
	}
	if n != nil {
		for _, it := range n.Items {
			if it.ID != id {
				continue
			}
			out := []string{"id: " + it.ID}
			if it.Kind != "" {
				out = append(out, "kind: "+it.Kind)
			}
			if it.Title != "" {
				out = append(out, it.Title)
			}
			out = append(out, it.Text)
			if it.Why != "" && it.Why != it.Text {
				out = append(out, it.Why)
			}
			if len(it.Mods) > 0 {
				out = append(out, "mods: "+strings.Join(it.Mods, ", "))
			}
			if e := it.Evidence; e != nil {
				out = append(out, strings.TrimSpace("evidence: "+e.Kind+"  "+e.Source))
			}
			// the findings' own claims: one sentence on Can it run can stand for several
			// reasons (GitHub #59), and the claim names which one RimArcho went by
			for _, c := range needClaims(&it) {
				out = append(out, "claim: "+truncateRunes(c, 300))
			}
			return out
		}
	}
	return []string{T("Not on Diagnostics now")}
}

// LogFindingPrefix starts the diagnosis ID of a game log cluster, "log:Player.log:E3": the
// flag on the Game log page's cluster details reports it (16 §2.10).
const LogFindingPrefix = "log:"

// LogFinding is the diagnosis ID of cluster id in the log at path.
func LogFinding(path, id string) string {
	return LogFindingPrefix + filepath.Base(path) + ":" + id
}

// feedbackLogCluster is the cluster a report names, as the Game log page shows it: its
// kind, count and first line, then who it is attributed to and why.
func feedbackLogCluster(a *app.App, st *app.LoadoutState, ref string) []string {
	file, id, ok := strings.Cut(strings.TrimPrefix(ref, LogFindingPrefix), ":")
	gone := []string{T("Not in the game log now")}
	if !ok || st == nil || st.Ix == nil || st.Ix.Env == nil {
		return gone
	}
	for _, f := range playerLogFiles(a, st) {
		if !strings.EqualFold(filepath.Base(f.Path), file) {
			continue
		}
		r, err := a.AnalyzeLog(f.Path)
		if err != nil {
			return []string{err.Error()}
		}
		for _, lc := range r.Clusters {
			if lc.ID != id {
				continue
			}
			out := []string{"id: " + ref, fmt.Sprintf("kind: %s  ×%d", lc.Class, lc.Count), truncateRunes(SpanText(LogSpans(lc.First.Message, 400)), 400)}
			for _, at := range lc.Attr {
				name := at.Instance
				if m := st.Ix.ByID[at.Instance]; m != nil {
					name = m.DisplayName() + "  " + m.PackageID
				}
				out = append(out, strings.TrimSpace("attributed to: "+name+"  ("+at.Role+")"))
				for _, e := range at.Evidence {
					out = append(out, "  "+e)
				}
			}
			if lc.Confidence != "" {
				out = append(out, strings.TrimSpace("confidence: "+lc.Confidence+"  "+lc.Why))
			}
			return out
		}
	}
	return gone
}

// feedbackMod is the installed Mod a report about outdated data names, by packageId or
// Workshop ID: its name, ids, where it comes from and its folder.
func feedbackMod(a *app.App, st *app.LoadoutState, id string) []string {
	if st != nil && st.Ix != nil {
		for _, m := range st.Ix.Mods {
			if !strings.EqualFold(m.PackageID, id) && m.WorkshopID() != id {
				continue
			}
			out := []string{m.DisplayName(), "packageId: " + m.PackageID}
			if w := m.WorkshopID(); w != "" {
				out = append(out, "Workshop: "+w)
			}
			out = append(out, "source: "+string(m.Kind))
			if r := a.ReplacementFor(m.WorkshopID(), m.PackageID); r != nil {
				out = append(out, strings.TrimSpace(fmt.Sprintf("replacement library: %s  %s  %s", r.NewName, r.NewPackageID, r.NewWorkshopID)))
			} else {
				out = append(out, "replacement library: none")
			}
			return out
		}
	}
	return []string{T("not installed here")}
}

// FeedbackOps is how many operation-log rows the feedback attachment holds (16 §2.14).
const FeedbackOps = 30

// feedbackMods is the current list in load order: name, packageId, Workshop ID.
func feedbackMods(st *app.LoadoutState) []string {
	var out []string
	for i, e := range st.List {
		if m := st.Ix.ByID[e.Instance]; e.Instance != "" && m != nil {
			out = append(out, strings.TrimSpace(fmt.Sprintf("%d. %s  %s  %s", i+1, m.DisplayName(), m.PackageID, m.WorkshopID())))
			continue
		}
		name := e.Name
		if name == "" {
			name = e.Missing
		}
		out = append(out, fmt.Sprintf("%d. %s  (%s)", i+1, name, T("Not installed")))
	}
	return out
}

// feedbackPaths: the game, its data folder, every mod folder and RimArcho's data.
func feedbackPaths(a *app.App, st *app.LoadoutState) []string {
	var out []string
	if st != nil && st.Ix != nil && st.Ix.Env != nil {
		e := st.Ix.Env
		out = append(out, "game: "+e.GameRoot, "game data: "+e.UserDataRoot)
		for _, s := range st.Ix.Sources {
			if s.Status != source.StatusRetired {
				out = append(out, string(s.Kind)+": "+s.Root)
			}
		}
	}
	return append(out, "RimArcho: "+a.Home)
}

// feedbackLog is the newest Player.log's error groups as the Game log page lists them, at most
// 40, each one line.
func feedbackLog(a *app.App, st *app.LoadoutState) ([]string, bool) {
	p, err := BuildLogPage(a, st, "", nil)
	if err != nil {
		return []string{err.Error()}, false
	}
	if p.Pending != "" {
		return nil, true
	}
	var out []string
	for _, r := range p.Rows {
		if r.Info {
			continue
		}
		if len(out) == 40 {
			out = append(out, Tf("… %d more error groups", len(p.Rows)-40))
			break
		}
		line := fmt.Sprintf("%s ×%d  %s", r.ID, r.Count, truncateRunes(r.Text, 200))
		if r.Mods != "" {
			line += "  [" + r.Mods + "]"
		}
		out = append(out, line)
	}
	if len(out) == 0 {
		out = append(out, T("No errors"))
	}
	return out, false
}

func truncateRunes(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n]) + "…"
}

// ComposeFeedback is the issue for what the player wrote and the attachments read last.
func ComposeFeedback(title, text string, at *FeedbackAttach) feedback.Result {
	d := feedback.Draft{Title: title, Text: text, Paste: T("The full text was too long for the link. RimArcho copied it: paste it here.")}
	if at != nil {
		d.Basic, d.Sections = at.Basic, at.Sections
	}
	return feedback.Compose(d)
}

// FeedbackPreview is the report as the player reads it (the TUI's panel; the window builds
// the same from FeedbackAttach): what happened, then the basic lines and each attachment
// under its heading, indented. No Markdown or HTML: that is only in the body sent.
func FeedbackPreview(text string, at *FeedbackAttach) string {
	var parts []string
	if t := strings.TrimSpace(text); t != "" {
		parts = append(parts, t)
	}
	part := func(heading string, lines []string) {
		p := heading
		for _, l := range lines {
			p += "\n  " + l
		}
		parts = append(parts, p)
	}
	if at != nil {
		part(T("Basic information"), at.Basic)
		for _, s := range at.Sections {
			part(s.Heading, s.Lines)
		}
	}
	return strings.Join(parts, "\n\n") + "\n"
}

// SendFeedback files the report through the feedback relay: the title (or the first line of
// what happened), the whole body cut to the relay's limit, and the contact, which the relay
// keeps for the maintainer and never puts in the public issue.
func SendFeedback(ctx context.Context, title, text, contact string, at *FeedbackAttach) (feedback.Sent, error) {
	relay := feedback.RelayURL()
	if relay == "" {
		return feedback.Sent{}, errors.New(T("RimArcho has no feedback relay. Open GitHub instead."))
	}
	title = strings.TrimSpace(title)
	if title == "" {
		first, _, _ := strings.Cut(strings.TrimSpace(text), "\n")
		title = truncateRunes(strings.TrimSpace(first), 60)
	}
	if title == "" {
		return feedback.Sent{}, errors.New(T("Write a title or what happened first"))
	}
	d := feedback.Draft{Title: title, Text: text, More: T("… %d more lines")}
	if at != nil {
		d.Basic, d.Sections = at.Basic, at.Sections
	}
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	r := feedback.Report{Title: title, Body: d.SendBody(feedback.MaxBody), Contact: strings.TrimSpace(contact)}
	ctx = feedback.WithDeliveryIntent(ctx, []any{title, text, contact})
	s, err := feedback.Send(ctx, relay, "RimArcho/"+buildinfo.Version, r)
	if err != nil {
		return s, feedbackSendError(err)
	}
	return s, nil
}

// feedbackSendError says a refusal in the player's words; the caps point to GitHub.
func feedbackSendError(err error) error {
	var re *feedback.RelayError
	if !errors.As(err, &re) {
		return errors.New(Tf("Couldn't reach the feedback relay: %v", err))
	}
	switch re.Code {
	case "slow_down":
		return errors.New(T("One report a minute. Send it again in a moment."))
	case "ip_daily":
		return errors.New(T("This computer reached today's report limit. Send it tomorrow or open GitHub."))
	case "daily":
		return errors.New(T("RimArcho received too many reports today. Send it tomorrow or open GitHub."))
	case "too_long":
		return errors.New(T("The report is too long. Untick an attachment or shorten the contact."))
	case "delivery_pending":
		return errors.New(T("Feedback not confirmed yet. Send the unchanged draft again to check."))
	case "delivery_unconfirmed":
		return errors.New(T("Feedback not confirmed. Check the repository before sending it again."))
	case "follow_gone":
		return errors.New(T("This report no longer takes follow-ups. Send it as a new report."))
	case "one_at_a_time":
		return errors.New(T("The feedback relay takes one problem at a time for now. Send them one by one."))
	}
	return errors.New(Tf("The feedback relay couldn't file it (%s). Open GitHub instead.", re.Code))
}

// FeedbackProblem is one problem of a report: its template, the title, the answers by
// question key and the attachments. Sent, each problem becomes its own issue ("one report,
// one topic", 16 §2.14).
type FeedbackProblem struct {
	Kind    string            `json:"kind"`
	Title   string            `json:"title"`
	Answers map[string]string `json:"answers"`
	Opts    FeedbackOptions   `json:"opts"`
	// Follow is the report (its issue number) this is a follow-up to: sent, it becomes a
	// comment there, not an issue of its own.
	Follow int `json:"follow,omitempty"`
}

// FeedbackTemplate is a report kind in the player's language.
type FeedbackTemplate = feedback.Template

// FeedbackTemplates are the report kinds translated, in the page's order.
func FeedbackTemplates() []FeedbackTemplate {
	out := make([]FeedbackTemplate, len(feedback.Templates))
	for i, t := range feedback.Templates {
		if t.Kind == feedback.KindL10n && MachineTranslated() {
			// Claude translated this language: say so, and ask for corrections (16 §2.14)
			t.Lead, t.Note = feedback.L10nLeadMT, feedback.L10nNoteMT
		}
		t.Label, t.Lead = T(t.Label), T(t.Lead)
		if t.Note != "" {
			t.Note = T(t.Note)
		}
		qs := make([]feedback.Question, len(t.Questions))
		for j, q := range t.Questions {
			q.Label = T(q.Label)
			if q.Hint != "" {
				q.Hint = T(q.Hint)
			}
			cs := make([]string, len(q.Choices))
			for k, c := range q.Choices {
				cs[k] = T(c)
			}
			q.Choices = cs
			qs[j] = q
		}
		t.Questions = qs
		out[i] = t
	}
	return out
}

// Options are the problem's attachments with what its template adds by itself: the kind,
// the diagnosis or Mod it names, and the recent operations when files were changed or lost.
func (p FeedbackProblem) Options() FeedbackOptions {
	o := p.Opts
	o.Kind = feedback.TemplateOf(p.Kind).Kind
	o.Finding, o.Mod, o.Refs = "", "", nil
	switch o.Kind {
	case feedback.KindDiagnosis:
		o.Finding = strings.TrimSpace(p.Answers["finding"])
	case feedback.KindL10n:
		o.Refs = feedback.RefCodes(p.Answers[feedback.L10nQuestion])
	case feedback.KindData:
		o.Mod = strings.TrimSpace(p.Answers["mod"])
		// reported from a Can it run item or a Mod's details: the item that showed the data
		// goes with it, so the maintainer reads which data (feedback.DataFinding)
		o.Finding = strings.TrimSpace(p.Answers[feedback.DataFinding])
	}
	if feedback.Priority(o.Kind, p.Answers) {
		o.Ops = true
	}
	if p.Follow > 0 {
		o.Kind = "" // no template: the issue already says what it is
	}
	return o
}

// Text is what the player wrote, each answer under its question in the player's language
// (feedback.AnswersText); a ticked box comes first.
func (p FeedbackProblem) Text() string {
	t := feedback.TemplateOf(p.Kind)
	var as []feedback.Answer
	var checks []string
	for _, q := range t.Questions {
		v := strings.TrimSpace(p.Answers[q.Key])
		if v == "" {
			continue
		}
		switch q.Form {
		case feedback.FormCheck:
			if feedback.Priority(t.Kind, map[string]string{q.Key: v}) || v == "yes" {
				checks = append(checks, T(q.Label))
			}
			continue
		}
		label := T(q.Label)
		if t.Kind == feedback.KindOther {
			label = "" // one question: the words alone
		}
		as = append(as, feedback.Answer{Label: label, Text: v})
	}
	return feedback.AnswersText(as, checks)
}

// FeedbackSkeleton is Text with each unanswered question (not a box) as a bold heading over
// an empty line: the link to GitHub carries it for the player to answer there.
func FeedbackSkeleton(p FeedbackProblem) string {
	var parts []string
	if t := p.Text(); t != "" {
		parts = append(parts, t)
	}
	if feedback.TemplateOf(p.Kind).Kind == feedback.KindOther && len(parts) > 0 {
		return parts[0]
	}
	for _, q := range feedback.TemplateOf(p.Kind).Questions {
		if q.Form == feedback.FormCheck || strings.TrimSpace(p.Answers[q.Key]) != "" {
			continue
		}
		parts = append(parts, "**"+T(q.Label)+"**\n")
	}
	return strings.Join(parts, "\n\n")
}

// TitleOrFirst is the title, or the first line of the first answer, up to 60 characters.
func (p FeedbackProblem) TitleOrFirst() string {
	if t := strings.TrimSpace(p.Title); t != "" {
		return t
	}
	for _, q := range feedback.TemplateOf(p.Kind).Questions {
		if q.Form == feedback.FormCheck || q.Form == feedback.FormChoice {
			continue
		}
		if v := strings.TrimSpace(p.Answers[q.Key]); v != "" {
			first, _, _ := strings.Cut(v, "\n")
			return truncateRunes(strings.TrimSpace(first), 60)
		}
	}
	return ""
}

// Empty: nothing written yet.
func (p FeedbackProblem) Empty() bool { return p.TitleOrFirst() == "" }

// ComposeProblem is the issue for one problem with its attachments (Compose: body and link).
func ComposeProblem(p FeedbackProblem, at *FeedbackAttach) feedback.Result {
	return ComposeFeedback(p.Title, p.Text(), at)
}

// SendFeedbackProblems files each problem as its own issue through the relay, in one request
// (the relay creates them one by one). ats[i] are problem i's attachments. Issues filed
// before a failure come back with the error; the caller keeps the rest of the draft. A
// follow-up goes to its report's issue, with that report's token from the record.
func SendFeedbackProblems(ctx context.Context, a *app.App, ps []FeedbackProblem, ats []*FeedbackAttach, contact string) ([]feedback.Sent, error) {
	relay := feedback.RelayURL()
	if relay == "" {
		return nil, errors.New(T("RimArcho has no feedback relay. Open GitHub instead."))
	}
	if len(ps) == 0 {
		return nil, errors.New(T("Write a title or what happened first"))
	}
	if len(ps) > feedback.MaxSplit {
		return nil, errors.New(Tf("At most %d problems at once", feedback.MaxSplit))
	}
	var rs []feedback.Report
	for i, p := range ps {
		title := p.TitleOrFirst()
		if title == "" {
			return nil, errors.New(T("Write a title or what happened first"))
		}
		d := feedback.Draft{Title: title, Text: p.Text(), More: T("… %d more lines")}
		if i < len(ats) && ats[i] != nil {
			d.Basic, d.Sections = ats[i].Basic, ats[i].Sections
		}
		r := feedback.Report{Title: title, Body: d.SendBody(feedback.MaxBody), Kind: feedback.TemplateOf(p.Kind).Kind, Priority: feedback.Priority(p.Kind, p.Answers)}
		if p.Follow > 0 {
			rec, ok := sentReport(a, p.Follow)
			if !ok {
				return nil, feedbackSendError(&feedback.RelayError{Code: "follow_gone"})
			}
			r.Follow = &feedback.Follow{Number: rec.Number, Token: rec.Token}
			// for a relay from before follow-ups, which opens an issue
			r.Title = FollowUpTitle(rec.Number, rec.Title)
		}
		rs = append(rs, r)
	}
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second*time.Duration(len(rs)))
	defer cancel()
	ctx = feedback.WithDeliveryIntent(ctx, []any{ps, strings.TrimSpace(contact)})
	sent, err := feedback.SendAll(ctx, relay, "RimArcho/"+buildinfo.Version, rs, strings.TrimSpace(contact))
	if err != nil {
		return sent, feedbackSendError(err)
	}
	return sent, nil
}

// MachineTranslated: the interface language is one Claude translated (feedback.MachineLangs),
// whose players are asked for corrections.
func MachineTranslated() bool {
	l := Lang()
	for _, m := range feedback.MachineLangs {
		if l == m || strings.HasPrefix(l, m+"-") {
			return true
		}
	}
	return false
}

// RefNum is one reference number (ctrl+\, refnums.js) as this computer recorded it: where
// the element sits in the page and its text when it was last numbered. Found is false for a
// code this computer never showed.
type RefNum struct {
	Code  string `json:"code"`
	Where string `json:"where,omitempty"`
	Text  string `json:"text,omitempty"`
	Found bool   `json:"found"`
}

// Line is the entry as the report carries it: the code, where it sits and its text quoted.
func (r RefNum) Line() string {
	if !r.Found {
		return r.Code + "  " + T("not numbered on this computer")
	}
	return r.Code + "  " + r.Where + "  " + strconv.Quote(r.Text)
}

// refBook is the GUI setting ui.gui.refnums: per page prefix, the next number and each
// element's [number, where, text] by its signature.
const refBook = "ui.gui.refnums"

// RefNums looks the codes up in the reference numbers the window keeps (the setting
// ui.gui.refnums, written whenever ctrl+\ numbers a page), so a report needs no refnums
// file and only the entries named leave the computer. The text's home folder becomes
// %USERPROFILE%.
func RefNums(a *app.App, codes []string) []RefNum {
	var book map[string]struct {
		Seen map[string][]any `json:"seen"`
	}
	if a != nil && a.Store != nil {
		_ = json.Unmarshal([]byte(a.Store.Meta(refBook)), &book)
	}
	home, _ := os.UserHomeDir()
	out := make([]RefNum, 0, len(codes))
	for _, c := range codes {
		r := RefNum{Code: c}
		i := strings.IndexFunc(c, func(ch rune) bool { return ch >= '0' && ch <= '9' })
		if i > 0 {
			n, err := strconv.Atoi(c[i:])
			for _, rec := range book[c[:i]].Seen {
				if err != nil || len(rec) < 3 {
					break
				}
				if f, ok := rec[0].(float64); ok && int(f) == n {
					w, _ := rec[1].(string)
					t, _ := rec[2].(string)
					r.Where, r.Text, r.Found = w, feedback.Scrub(t, home), true
					break
				}
			}
		}
		out = append(out, r)
	}
	return out
}

// CommunityLink is one of RimArcho's public places, shown on the Feedback page (16 §2.14): a
// web page (URL) or, for a QQ group, a number the player copies (Copy).
type CommunityLink struct {
	Label string `json:"label"`
	URL   string `json:"url,omitempty"`
	Copy  string `json:"copy,omitempty"`
}

// CommunityLinks: the Discord server and the GitHub repository; in Chinese also the QQ group.
func CommunityLinks() []CommunityLink {
	ls := []CommunityLink{{Label: "Discord", URL: feedback.Discord}, {Label: "GitHub", URL: feedback.Repo}}
	if strings.HasPrefix(Lang(), "zh") {
		ls = append(ls, CommunityLink{Label: T("QQ group") + " " + feedback.QQGroup, Copy: feedback.QQGroup})
	}
	return ls
}
