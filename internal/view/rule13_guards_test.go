package view_test

import (
	"strings"
	"testing"
	"unicode"

	"github.com/ToumanLin/RimArcho/internal/oplog"
	"github.com/ToumanLin/RimArcho/internal/testkit"
	"github.com/ToumanLin/RimArcho/internal/view"
)

// 13 §1.3: the feedback form attaches the newest 30 operation-log rows, and says how many
// older ones it left out.
func TestRule13FeedbackAttachesNewest30Rows(t *testing.T) {
	e := testkit.New(t)
	for i := 0; i < 35; i++ {
		e.App.Ops.Add(oplog.Row{Op: oplog.Trash, Subject: "Mod"})
	}
	at := view.FeedbackAttachments(e.App, nil, view.FeedbackOptions{Ops: true}, nil)
	for _, s := range at.Sections {
		if s.Key != "ops" {
			continue
		}
		rows := 0
		for _, l := range s.Lines {
			if strings.HasPrefix(l, "#") {
				rows++
			}
		}
		if rows != 30 || !strings.Contains(strings.Join(s.Lines, "\n"), "5 older rows") {
			t.Fatalf("%d rows attached, want 30 and a note of 5 older:\n%s", rows, strings.Join(s.Lines, "\n"))
		}
		return
	}
	t.Fatal("no operations section")
}

// 13 §1.1: CLI and MCP text uses a fixed English vocabulary: in a process whose interface
// language is Chinese (the TUI's and the window's command panel), command output stays
// English. (`feedback <kind>` drafts are the exception the code makes: see 13§1.1#10b.)
func TestRule13CommandOutputStaysEnglish(t *testing.T) {
	e := testkit.New(t)
	e.WriteModsConfig("1.6.4633", "ludeon.rimworld")
	e.AddEnv(false)
	e.MustRun("scan")
	view.SetLang("zh")
	t.Cleanup(func() { view.SetLang("en") })
	for _, argv := range [][]string{{"help"}, {"feedback"}, {"ops"}, {"list"}, {"problems"}, {"config", "get"}, {"status"}, {"changes"}, {"plan", "list"}, {"env", "list"}} {
		out, _ := e.Run(argv...)
		for _, r := range out {
			if unicode.Is(unicode.Han, r) {
				t.Errorf("archo %s prints Chinese with a Chinese interface:\n%s", strings.Join(argv, " "), out)
				break
			}
		}
	}
}
