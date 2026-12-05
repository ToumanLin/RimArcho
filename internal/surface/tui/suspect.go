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
// whole of what is sent; enter asks for an optional note and sends it off the key path; once
// sent it says the report is reviewed by hand, and w opens the Workshop page for Steam's own
// report. Can it run's "send for review" (R) and `:security report <mod>` open it with the Mod
// chosen.

// suspectSentMsg is the relay's answer to a report.
type suspectSentMsg struct {
	p   *view.SuspectPreview
	err error
}

// reportSuspect opens the kind with the Mod ref names chosen.
func (m *model) reportSuspect(ref string) tea.Cmd { return m.suspectPanel(ref, nil) }

// suspectPanel is the kind: ref the Mod chosen ("" none yet), sent the last send's answer.
func (m *model) suspectPanel(ref string, sent *view.SuspectPreview) tea.Cmd {
	ch := view.SuspectChoicesOf(m.st)
	var b strings.Builder
	tpls := view.FeedbackTemplates()
	for i, t := range tpls {
		fmt.Fprintf(&b, "  %d %s  %s\n", i+1, t.Label, t.Lead)
	}
	fmt.Fprintf(&b, "> %d %s  %s\n\n", len(tpls)+1, ch.Label, ch.Lead)
	var p *view.SuspectPreview
	if ref != "" {
		var err error
		if p, err = view.BuildSuspect(m.app, view.SuspectRef(ref), ""); err != nil {
			m.say(sayFail, m.humanize(err.Error()))
			ref = ""
		}
	}
	if p != nil {
		fmt.Fprintf(&b, "%s  %s  %s\n", T("which mod"), p.Name, p.Workshop)
	} else {
		fmt.Fprintf(&b, "%s  %s\n", T("which mod"), T("choose a Workshop mod first"))
	}
	b.WriteString(T("m: choose a Workshop mod by name or ID") + "\n\n")
	b.WriteString(m.panelWrap(T("RimArcho's author reviews it by hand. Only what is below is sent: no files, folders, mod lists or accounts.")) + "\n\n")
	b.WriteString(T("what is sent") + "\n")
	if p != nil {
		b.WriteString(p.Body + "\n\n")
	} else {
		b.WriteString("  " + T("choose a Workshop mod first") + "\n\n")
	}
	switch {
	case sent != nil:
		b.WriteString(sent.Done + "\n" + m.panelWrap(sent.After) + "\n" + T("w: report it on Steam too") + "  " + sent.Steam + "\n")
	case !ch.Send:
		b.WriteString(T("this build has no feedback relay to send it to") + "\n")
	case p != nil:
		b.WriteString(T("enter: add a note and send it for review") + "\n")
	}
	m.openPanel(T("feedback"), b.String())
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
		url := sent.Steam
		m.panel.keys["w"] = func(m *model) tea.Cmd { return m.open(url) }
	}
	if p == nil || !ch.Send {
		return nil
	}
	ref = view.SuspectRef(p.Workshop)
	m.panel.onEnter = func(m *model) tea.Cmd {
		m.prompt = &prompt{label: T("note for the author (optional)") + ": ", submit: func(m *model, note string) tea.Cmd {
			m.say(sayBusy, T("sending…"))
			snap := m.snapshot() // a session of its own: keys go on using m.app
			return func() tea.Msg {
				a, err := snap.ReadSession()
				if err != nil {
					return suspectSentMsg{nil, err}
				}
				defer a.Close()
				r, err := view.SendSuspect(context.Background(), a, ref, note)
				return suspectSentMsg{r, err}
			}
		}}
		return nil
	}
	return nil
}

// chooseSuspect asks for the Mod on the input line: a Workshop ID, or a name (whole, or a part
// only one Workshop Mod's name has).
func (m *model) chooseSuspect(ch view.SuspectChoices) tea.Cmd {
	m.prompt = &prompt{label: T("which mod") + ": ", submit: func(m *model, v string) tea.Cmd {
		id := pickSuspect(ch.Mods, v)
		if id == "" {
			m.say(sayFail, Tf("no Workshop mod is called %q", strings.TrimSpace(v)))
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
	if msg.err != nil {
		m.say(sayFail, msg.err.Error())
		return
	}
	m.say(sayOK, msg.p.Done)
	m.suspectPanel(msg.p.Workshop, msg.p)
}

// panelWrap breaks a sentence to the panel's width: panelLines cuts a longer line.
func (m *model) panelWrap(s string) string {
	return strings.Join(wrap(s, max(m.w-4, 10)), "\n")
}
