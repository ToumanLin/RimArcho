package tui

import (
	"context"
	"fmt"
	"strings"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/ToumanLin/RimArcho/internal/view"
)

// Report a suspicious Mod in the terminal (16 §2.14, §4.5): a kind of the feedback panel, after
// the templates. The panel names the Mod (m picks a Workshop Mod by name or ID) and shows the
// whole of what is sent; Enter sends metadata, u asks for consent to include files. Once
// sent it says the report is reviewed by hand, and w opens the Workshop page for Steam's own
// report. Can it run's "Send for review" (R) and `:security report <mod>` open it with the Mod
// chosen.

// suspectSentMsg is the relay's answer to a report.
type suspectSentMsg struct {
	p     *view.SuspectPreview
	err   error
	retry view.SuspectRetry
}

// reportSuspect opens the kind with the Mod ref names chosen.
func (m *model) reportSuspect(ref string) tea.Cmd { return m.suspectPanel(ref, nil) }

// suspectPanel is the kind: ref the Mod chosen ("" none yet), sent the last send's answer.
func (m *model) suspectPanel(ref string, sent *suspectSentMsg) tea.Cmd {
	ch := view.SuspectChoicesOf(m.st)
	var b strings.Builder
	tpls := view.FeedbackTemplates()
	for i, t := range tpls {
		fmt.Fprintf(&b, "  %d %s  %s\n", i+1, t.Label, t.Lead)
	}
	fmt.Fprintf(&b, "> %d %s  %s\n\n", len(tpls)+1, ch.Label, T("Suspicious mod reports go only to RimArcho's author and are not public."))
	var p *view.SuspectPreview
	if sent != nil {
		p = sent.p
	} else if ref != "" {
		var err error
		if p, err = view.BuildSuspect(m.app, view.SuspectRef(ref), ""); err != nil {
			m.say(sayFail, m.humanize(err.Error()))
		}
	}
	if p != nil {
		fmt.Fprintf(&b, "%s  %s  %s\n", T("Which mod"), p.Name, p.Workshop)
	} else {
		fmt.Fprintf(&b, "%s  %s\n", T("Which mod"), T("Choose a Workshop mod first"))
	}
	b.WriteString(T("m: choose a Workshop mod by name or ID") + "\n\n")
	b.WriteString(m.panelWrap(view.SuspectIntro()) + "\n\n")
	if sent != nil {
		b.WriteString(m.panelWrap(p.Done) + "\n" + m.panelWrap(p.After) + "\n" + T("w: report it on Steam too") + "  " + p.Steam + "\n")
		if sent.retry.Available(m.app.Home) {
			b.WriteString(m.panelWrap(T("r: retry the file upload in this session within 30 minutes")) + "\n")
		}
	} else if !ch.Send {
		b.WriteString(T("This build has no feedback relay to send it to") + "\n")
	} else if p != nil {
		b.WriteString(m.panelWrap(T("enter: add a note and send the report without files")) + "\n")
		if p.CanUpload {
			b.WriteString(m.panelWrap(T("u: add a note, send the report and upload the listed files encrypted")) + "\n")
			b.WriteString(m.panelWrap(T("Attachments are retained for up to 30 days.")) + "\n")
		} else if p.TooLarge {
			b.WriteString(m.panelWrap(T("The files exceed the 20 MiB limit. Only the report can be sent.")) + "\n")
		} else if len(p.Files) > 0 {
			b.WriteString(m.panelWrap(T("File upload is unavailable. Only the report can be sent.")) + "\n")
		}
	}
	b.WriteString(T("What is sent") + "\n")
	bodyStart := strings.Count(b.String(), "\n")
	if p != nil {
		b.WriteString(p.Body)
	} else {
		b.WriteString("  " + T("Choose a Workshop mod first") + "\n\n")
	}
	m.openPanel(T("feedback"), b.String())
	if p != nil {
		m.panel.exact, m.panel.exactEnd = bodyStart, len(m.panel.lines)
	}
	m.panel.keys = map[string]func(*model) tea.Cmd{
		"m": func(m *model) tea.Cmd { return m.chooseSuspect(ch) },
	}
	for i, t := range tpls {
		kind := t.Kind
		m.panel.keys[fmt.Sprint(i+1)] = func(m *model) tea.Cmd {
			return m.feedbackPanel(view.FeedbackProblem{Kind: kind, Answers: seedOf(m.fbSeed, kind), Opts: templateOpts(kind)})
		}
	}
	if sent != nil {
		m.panel.keys["w"] = func(m *model) tea.Cmd { return m.open(p.Steam) }
		if sent.retry.Available(m.app.Home) {
			m.panel.keys["r"] = func(m *model) tea.Cmd {
				if !sent.retry.Available(m.app.Home) {
					m.say(sayFail, T("Nothing to retry"))
					return nil
				}
				return m.sendSuspect(p, "", true, sent.retry)
			}
		}
		return nil
	}
	if p == nil || !ch.Send {
		return nil
	}
	promptSend := func(upload bool) func(*model) tea.Cmd {
		return func(m *model) tea.Cmd {
			label := T("Note for the author (optional)")
			if upload {
				label = T("Send report and encrypted files (optional note)")
			}
			m.prompt = &prompt{label: label + ": ", submit: func(m *model, note string) tea.Cmd {
				if upload {
					return m.confirmSuspectFiles(p, note)
				}
				return m.sendSuspect(p, note, false, view.SuspectRetry{})
			}}
			return nil
		}
	}
	m.panel.onEnter = promptSend(false)
	if p.CanUpload {
		m.panel.keys["u"] = promptSend(true)
	}
	return nil
}

// Use the scrollable text panel so even a full manifest is readable. Enter
// cancels; the explicit upload key works only with both actions in view.
func (m *model) confirmSuspectFiles(p *view.SuspectPreview, note string) tea.Cmd {
	lines := []string{p.Workshop, T("Attachments are retained for up to 30 days."), T("Relative paths are sent with files, not with a report alone.")}
	for _, f := range p.Files {
		lines = append(lines, view.SizeText(f.Size)+"  "+f.Path)
	}
	lines = append(lines, "enter: "+T("Cancel"), "u: "+T("Send report and files"))
	m.panel = &panel{title: T("Upload flagged files"), lines: lines, exactEnd: len(lines),
		onEnter: func(m *model) tea.Cmd { return m.reportSuspect(p.Workshop) },
		keys: map[string]func(*model) tea.Cmd{"u": func(m *model) tea.Cmd {
			rows := m.h - bodyTop - 4
			end := len(m.panelText())
			if rows < 2 || m.w < 10 || m.panel.off+rows < end || m.panel.off > end-2 ||
				width.StringWidth(lines[len(lines)-1]) > m.w-4 || width.StringWidth(lines[len(lines)-2]) > m.w-4 {
				return nil
			}
			return m.sendSuspect(p, note, true, view.SuspectRetry{})
		}}}
	return nil
}

// sendSuspect runs off the key path. A retry never rebuilds or resends the report.
func (m *model) sendSuspect(p *view.SuspectPreview, note string, upload bool, retry view.SuspectRetry) tea.Cmd {
	m.panel = nil
	if upload && retry.Number == 0 {
		m.say(sayBusy, T("Sending the report and uploading the encrypted files…"))
	} else if retry.Number > 0 {
		m.say(sayBusy, T("Uploading files…"))
	} else {
		m.say(sayBusy, T("Sending…"))
	}
	snap := m.snapshot()
	return func() tea.Msg {
		a, err := snap.ReadSession()
		if err != nil {
			return suspectSentMsg{err: err}
		}
		defer a.Close()
		ctx := context.Background()
		ref := view.SuspectRef(p.Workshop)
		var r *view.SuspectPreview
		switch {
		case retry.Number > 0:
			cp := *p
			r = &cp
			err = a.RetrySuspectUpload(ctx, retry.Number, nil)
			if err == nil {
				r.Done = T("Report and files sent for review")
			}
		case upload:
			r, err = view.UploadSuspect(ctx, a, ref, note, p.UploadBody, nil)
		default:
			r, err = view.SendSuspect(ctx, a, ref, note, p.Body)
		}
		if err != nil && upload && r != nil {
			r.Done, retry = view.SuspectFailure(a.Home, retry, err)
			return suspectSentMsg{p: r, err: err, retry: retry}
		}
		return suspectSentMsg{p: r, err: err}
	}
}

// chooseSuspect asks for the Mod on the input line: a Workshop ID, or a name (whole, or a part
// only one Workshop Mod's name has).
func (m *model) chooseSuspect(ch view.SuspectChoices) tea.Cmd {
	m.prompt = &prompt{label: T("Which mod") + ": ", submit: func(m *model, v string) tea.Cmd {
		id := pickSuspect(ch.Mods, v)
		if id == "" {
			m.say(sayFail, Tf("No Workshop mod is called %q", strings.TrimSpace(v)))
			return m.suspectPanel("", nil)
		}
		return m.suspectPanel(id, nil)
	}}
	return nil
}

// pickSuspect is the Workshop ID v names among mods, "" when none or several.
func pickSuspect(mods []view.FeedbackChoice, v string) string {
	v = strings.TrimPrefix(strings.TrimSpace(v), "ws:")
	if v == "" {
		return ""
	}
	low := strings.ToLower(v)
	var part []string
	for _, c := range mods {
		if c.ID == v || strings.ToLower(c.Text) == low {
			return c.ID
		}
		if strings.Contains(strings.ToLower(c.Text), low) {
			part = append(part, c.ID)
		}
	}
	if len(part) == 1 {
		return part[0]
	}
	return ""
}

// suspectSent shows the answer: the kind again, with what happened under it.
func (m *model) suspectSent(msg suspectSentMsg) {
	if msg.err != nil && (msg.p == nil || msg.p.Done == "") {
		m.say(sayFail, msg.err.Error())
		return
	}
	if msg.err != nil {
		m.say(sayFail, msg.p.Done)
	} else {
		m.say(sayOK, msg.p.Done)
	}
	m.suspectPanel(msg.p.Workshop, &msg)
}

// panelWrap breaks a sentence to the panel's width: panelLines cuts a longer line.
func (m *model) panelWrap(s string) string {
	return strings.Join(wrap(s, max(m.w-4, 10)), "\n")
}
