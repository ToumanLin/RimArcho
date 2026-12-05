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
	if m.panel == nil || m.panel.title != "feedback" || !strings.Contains(panel(), "> 7 report a suspicious mod") ||
		!strings.Contains(panel(), "which mod  Fixer  3004") || !strings.Contains(panel(), `"workshop": "3004"`) {
		t.Fatalf("R:\n%v", m.panel)
	}
	// 1 goes back to the templates, whose list has the kind as 7
	press(m, "1")
	if !strings.Contains(panel(), "> 1 ") || !strings.Contains(panel(), "  7 report a suspicious mod") {
		t.Fatalf("templates:\n%s", panel())
	}
	press(m, "7")
	if !strings.Contains(panel(), "which mod  choose a Workshop mod first") || m.panel.onEnter != nil {
		t.Fatalf("7 without a Mod:\n%s", panel())
	}
	// m: a part of the name picks the one Workshop Mod; a local Mod is never offered
	press(m, "m")
	if m.prompt == nil {
		t.Fatal("m asks for the Mod")
	}
	m.prompt.submit(m, "fix")
	if !strings.Contains(panel(), "which mod  Fixer  3004") {
		t.Fatalf("m fix:\n%s", panel())
	}
	ch := view.SuspectChoicesOf(m.st)
	if pickSuspect(ch.Mods, "Local") != "" || pickSuspect(ch.Mods, "3004") != "3004" || pickSuspect(ch.Mods, "ws:3004") != "3004" {
		t.Fatalf("pickSuspect %+v", ch.Mods)
	}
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
	if !strings.Contains(panel(), "sent for review") || !strings.Contains(panel(), "w: report it on Steam too") {
		t.Fatalf("sent:\n%s", panel())
	}
	m.panel.keys["w"](m)
	if opened != "https://steamcommunity.com/sharedfiles/filedetails/?id=3004" {
		t.Fatalf("w opened %q", opened)
	}
	// the details' row names the command that opens it
	m.panel = nil
	m.reportSuspect("ws:3004")
	if m.panel == nil || !strings.Contains(panel(), "which mod  Fixer  3004") {
		t.Fatal(":security report ws:3004")
	}
}
