package tui

import (
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/testkit"
	"github.com/ToumanLin/RimArcho/internal/view"
)

// 16 §2.14 "Report a suspicious Mod": a kind of the feedback panel (7); R on Can it run's high
// item opens it with the Mod chosen; m picks a Workshop Mod by name or ID; enter asks for the
// note and sends; the answer stays in the kind with w for the Workshop page.
func TestFeedbackSuspect(t *testing.T) {
	view.SetLang("en")
	b, err := os.ReadFile(filepath.Join(testkit.DotnetBin(), "sec", "SecDownloadrun.dll"))
	if err != nil {
		t.Fatal(err)
	}
	e := testkit.New(t)
	e.AddWorkshop("3004", testkit.Mod{PackageID: "tester.fixer", Name: "Fixer", Files: map[string]string{"Assemblies/Fixer.dll": string(b)}})
	e.WriteMod(filepath.Join(e.Game, "Mods", "Local"), testkit.Mod{PackageID: "tester.local", Name: "Local"})
	e.WriteModsConfig("1.6.4633 rev1261", "ludeon.rimworld", "tester.fixer", "tester.local")
	e.AddEnv(false)
	e.MustRun("scan")
	if _, _, err := e.App.SecurityScanLibrary(time.Minute); err != nil {
		t.Fatal(err)
	}
	var posted string
	relay := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got, _ := io.ReadAll(r.Body)
		posted = string(got)
		w.Write([]byte(`{"ok":true}`))
	}))
	defer relay.Close()
	t.Setenv("RIMARCHO_SUSPECT_URL", relay.URL+"/suspect")
	var opened string
	oldOpen := openURL
	openURL = func(u string) error { opened = u; return nil }
	t.Cleanup(func() { openURL = oldOpen })

	m := direct(t, e, 110, 40)
	panel := func() string { return strings.Join(m.panel.lines, "\n") }

	// send for review on the item: Feedback's kind, the Mod chosen
	press(m, "@")
	press(m, "R")
	if m.panel == nil || m.panel.title != "feedback" || !strings.Contains(panel(), "> 7 Report a suspicious mod") ||
		!strings.Contains(panel(), "Which mod  Fixer  3004") || !strings.Contains(panel(), `"workshop": "3004"`) {
		t.Fatalf("R:\n%v", m.panel)
	}
	// 1 goes back to the templates, whose list has the kind as 7
	press(m, "1")
	if !strings.Contains(panel(), "> 1 ") || !strings.Contains(panel(), "  7 Report a suspicious mod") {
		t.Fatalf("templates:\n%s", panel())
	}
	press(m, "7")
	if !strings.Contains(panel(), "Which mod  Choose a Workshop mod first") || m.panel.onEnter != nil {
		t.Fatalf("7 without a Mod:\n%s", panel())
	}
	// m: a part of the name picks the one Workshop Mod; a local Mod is never offered
	press(m, "m")
	if m.prompt == nil {
		t.Fatal("m asks for the Mod")
	}
	m.prompt.submit(m, "fix")
	if !strings.Contains(panel(), "Which mod  Fixer  3004") {
		t.Fatalf("m fix:\n%s", panel())
	}
	ch := view.SuspectChoicesOf(m.st)
	if pickSuspect(ch.Mods, "Local") != "" || pickSuspect(ch.Mods, "3004") != "3004" || pickSuspect(ch.Mods, "ws:3004") != "3004" {
		t.Fatalf("pickSuspect %+v", ch.Mods)
	}
	if m.panel.keys["u"] != nil || !strings.Contains(panel(), "without files") || !strings.Contains(panel(), "file-1") || strings.Contains(panel(), "Assemblies/Fixer.dll") {
		t.Fatalf("unavailable upload:\n%s", panel())
	}
	// Enter at the separate upload confirmation cancels, even with a note.
	preview, err := view.BuildSuspect(e.App, "ws:3004", "")
	if err != nil {
		t.Fatal(err)
	}
	if body := strings.Join(m.panel.lines[m.panel.exact:m.panel.exactEnd], "\n"); body != preview.Body {
		t.Fatalf("preview changed in panel: %s", body)
	}
	m.confirmSuspectFiles(preview, "a note")
	if !strings.Contains(panel(), "enter: Cancel") || !strings.Contains(panel(), "Assemblies/Fixer.dll") {
		t.Fatalf("confirmation: %+v", m.panel)
	}
	if cmd := m.panelKey("enter"); cmd != nil || posted != "" || m.panel.onEnter == nil {
		t.Fatal("default choice must cancel")
	}
	m.w, m.h = 80, 24
	for len(preview.Files) < 12 {
		f := preview.Files[0]
		f.Path = strings.Repeat("x", 145) + ".cmd"
		preview.Files = append(preview.Files, f)
	}
	m.confirmSuspectFiles(preview, "a note")
	m.panelKey("down")
	if m.panelKey("u") != nil || strings.Contains(m.View(), "u: Send report and files") {
		t.Fatal("hidden send")
	}
	m.panelKey("pgdown")
	m.panelKey("pgdown")
	if !strings.Contains(m.View(), "u: Send report and files") {
		t.Fatal(m.View())
	}
	if cmd := m.panelKey("u"); cmd == nil {
		t.Fatal("confirmed upload did not schedule a command")
	}
	m.reportSuspect("3004")
	// enter: the note, then the send off the key path
	m.panel.onEnter(m)
	if m.prompt == nil {
		t.Fatal("enter asks for the note")
	}
	cmd := m.prompt.submit(m, "a re-upload")
	msg, ok := cmd().(suspectSentMsg)
	if !ok || msg.err != nil {
		t.Fatalf("send %+v", msg)
	}
	m.suspectSent(msg)
	if !strings.Contains(posted, `"workshop":"3004"`) || !strings.Contains(posted, `"note":"a re-upload"`) {
		t.Fatalf("posted %s", posted)
	}
	if !strings.Contains(panel(), "Sent for review") || !strings.Contains(panel(), "w: report it on Steam too") {
		t.Fatalf("sent:\n%s", panel())
	}
	m.panel.keys["w"](m)
	if opened != "https://steamcommunity.com/sharedfiles/filedetails/?id=3004" {
		t.Fatalf("w opened %q", opened)
	}
	// An accepted report can never be posted again from its result panel.
	if m.panel.onEnter != nil || m.panel.keys["u"] != nil {
		t.Fatal("sent report still offers send")
	}
	failed := &app.SuspectUploadError{Number: 44}
	msg.p.Done, msg.retry = view.SuspectFailure(e.App.Home, view.SuspectRetry{}, failed)
	msg.err = failed
	m.suspectSent(msg)
	if m.panel.keys["r"] == nil || m.panel.onEnter != nil {
		t.Fatal("only attachment retry should be offered")
	}
	posted = ""
	retry := m.panel.keys["r"](m)().(suspectSentMsg)
	m.suspectSent(retry)
	if retry.err == nil || m.panel.keys["r"] != nil || posted != "" {
		t.Fatalf("expired retry sent a report: %+v", retry)
	}
	// the details' row names the command that opens it
	m.panel = nil
	m.reportSuspect("ws:3004")
	if m.panel == nil || !strings.Contains(panel(), "Which mod  Fixer  3004") {
		t.Fatal(":security report ws:3004")
	}
}
