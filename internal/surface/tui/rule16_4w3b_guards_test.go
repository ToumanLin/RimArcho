package tui

import (
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"
	"github.com/mattn/go-runewidth"

	"github.com/ToumanLin/RimArcho/internal/bbcode"
)

// rule164W3BLines renders BBCode as the TUI's details do, without styles.
func rule164W3BLines(src string, w int, full bool) []string {
	var out []string
	for _, l := range (&model{}).renderBlocks(bbcode.Parse(src), w, detailOpts{full: full}) {
		out = append(out, strings.TrimRight(ansi.Strip(l.text), " "))
	}
	return out
}

// 16 §4.3 item 5: i and u are plain text (only b and headings are bold); a url shows its
// text and then its domain, muted, in the TUI; a table wider than the pane truncates its
// cells to the width. 16 §4.4: the TUI draws no picture: an image is a textual
// [image <host>] line in full details and one [images ×N] line in compact ones.
func TestRule164W3BBBCodeInTheTUI(t *testing.T) {
	t.Parallel()
	for _, b := range bbcode.Parse("[i]slanted[/i] and [u]under[/u] and [b]bold[/b]") {
		for _, s := range b.Spans {
			if s.Bold != (s.Text == "bold") {
				t.Errorf("span %q bold=%v: i and u stay plain", s.Text, s.Bold)
			}
		}
	}
	if got := strings.Join(rule164W3BLines("see [url=https://example.invalid/page]the page[/url]", 60, false), "\n"); !strings.Contains(got, "the page (example.invalid)") {
		t.Errorf("url in the TUI: %q", got)
	}
	table := "[table][tr][th]name[/th][th]what[/th][/tr][tr][td]" + strings.Repeat("long cell text ", 6) + "[/td][td]" + strings.Repeat("more words here ", 6) + "[/td][/tr][/table]"
	for _, l := range rule164W3BLines(table, 40, false) {
		if runewidth.StringWidth(l) > 40 {
			t.Errorf("table line wider than the pane (%d): %q", runewidth.StringWidth(l), l)
		}
	}
	if got := strings.Join(rule164W3BLines(table, 40, false), "\n"); !strings.Contains(got, "…") {
		t.Errorf("a wide table cell must be truncated:\n%s", got)
	}
	img := "text\n[img]https://i.imgur.com/a.png[/img]\n[img]https://i.imgur.com/b.png[/img]"
	full := strings.Join(rule164W3BLines(img, 60, true), "\n")
	if strings.Count(full, "[image  i.imgur.com]") != 2 || strings.Contains(full, "\x1b_G") || strings.Contains(full, "\x1bP") {
		t.Errorf("full details list a textual placeholder per image:\n%s", full)
	}
	if compact := strings.Join(rule164W3BLines(img, 60, false), "\n"); !strings.Contains(compact, "[images ×2]") || strings.Contains(compact, "[image  ") {
		t.Errorf("compact details count the images in one line:\n%s", compact)
	}
}

// 16 §4.5: the TUI's command line `:security report <ref>` opens Feedback's report of a
// suspicious Mod.
func TestRule164W3BSecurityReportCommandLine(t *testing.T) {
	t.Parallel()
	m := rule164W2Model(t)
	typeText(m, ":")
	typeText(m, "security report ws:1001")
	keyCmd(m, tea.KeyEnter)
	if m.panel == nil || m.panel.title != T("feedback") || !strings.Contains(strings.Join(m.panel.lines, "\n"), "Alpha") {
		t.Fatalf(":security report did not open the report: %+v", m.panel)
	}
}
